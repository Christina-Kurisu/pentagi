package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"unicode/utf8"
)

var (
	ErrJournalUnavailable = errors.New("MCP workspace journal unavailable")
	ErrJournalInUse       = errors.New("MCP workspace journal is locked")
	ErrJournalCorrupt     = errors.New("MCP workspace journal is invalid")
	ErrRecoveryRequired   = errors.New("MCP workspace requires verified recovery")
)

type journalRecord struct {
	ID                uint64            `json:"id"`
	Version           uint64            `json:"revision"`
	Config            ServerConfig      `json:"config"`
	Owner             WorkspaceOwner    `json:"owner"`
	Identity          WorkspaceIdentity `json:"identity"`
	Operation         uint64            `json:"operation"`
	Pending           bool              `json:"pending"`
	LastOutcome       Outcome           `json:"last_outcome"`
	UnknownWork       bool              `json:"unknown_work"`
	CleanupRequired   bool              `json:"cleanup_required"`
	Closed            bool              `json:"closed"`
	LocalCloseDone    bool              `json:"local_close_done"`
	Released          bool              `json:"released"`
	ReleaseGeneration uint64            `json:"release_generation"`
	VerificationRef   string            `json:"verification_ref"`
	CatalogRevision   string            `json:"catalog_revision"`
	PolicyRevision    uint64            `json:"policy_revision"`
}

type journalData struct {
	Version     int                `json:"version"`
	Revision    uint64             `json:"revision"`
	LastID      uint64             `json:"last_id"`
	Records     []journalRecord    `json:"records"`
	Invocations []invocationRecord `json:"invocations,omitempty"`
}

type bindingJournal struct {
	mu     sync.Mutex
	dir    string
	lock   *os.File
	data   journalData
	closed bool
	failed bool
}

// CreateDurableWorkspaceRegistry creates a new private journal directory. It
// refuses existing paths; never use it as a fallback for a failed Open.
func CreateDurableWorkspaceRegistry(path string) (*WorkspaceRegistry, error) {
	return durableRegistry(path, true)
}

// OpenDurableWorkspaceRegistry requires an existing valid journal. Restoration
// reserves persisted owners and never reconnects or enables dispatch by itself.
func OpenDurableWorkspaceRegistry(path string) (*WorkspaceRegistry, error) {
	return durableRegistry(path, false)
}

func durableRegistry(path string, create bool) (*WorkspaceRegistry, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || len(path) > 4096 {
		return nil, ErrJournalUnavailable
	}
	if create {
		if os.Mkdir(path, 0700) != nil {
			return nil, ErrJournalUnavailable
		}
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, ErrJournalUnavailable
	}
	lock, err := lockJournal(filepath.Join(path, "writer.lock"), create)
	if err != nil {
		return nil, err
	}
	j := &bindingJournal{dir: path, lock: lock}
	if create {
		j.data = journalData{Version: 1, Records: []journalRecord{}}
		err = j.commitLocked(j.data)
		if err == nil {
			parent, openErr := os.Open(filepath.Dir(path))
			if openErr != nil {
				err = ErrJournalUnavailable
			} else {
				if parent.Sync() != nil {
					err = ErrJournalUnavailable
				}
				parent.Close()
			}
		}
	} else {
		err = j.load()
	}
	if err != nil {
		lock.Close()
		return nil, err
	}
	r := NewWorkspaceRegistry()
	r.journal = j
	return r, nil
}

func (j *bindingJournal) load() error {
	path := filepath.Join(j.dir, "bindings.json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 16777216 {
		return ErrJournalCorrupt
	}
	file, err := os.Open(path)
	if err != nil {
		return ErrJournalUnavailable
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 16777217))
	if err != nil {
		return ErrJournalUnavailable
	}
	if _, err := parseBoundedJSON(raw, false); err != nil {
		return ErrJournalCorrupt
	}
	if checkJSONValue(json.NewDecoder(bytes.NewReader(raw)), 0) != nil {
		return ErrJournalCorrupt
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&j.data) != nil || decoder.Decode(new(any)) != io.EOF || !exactJSONFields(raw, reflect.TypeOf(j.data)) || !validJournal(j.data) {
		return ErrJournalCorrupt
	}
	return nil
}

func validJournal(data journalData) bool {
	if data.Version != 1 || data.Records == nil || len(data.Records) > 1024 || !validInvocations(data) {
		return false
	}
	instances, endpoints, flows := map[string]bool{}, map[string]bool{}, map[flowKey]bool{}
	previous, active := uint64(0), 0
	for _, record := range data.Records {
		if record.ID <= previous || record.ID > data.LastID || record.Version == 0 || record.Version > data.Revision || !validJournalConfig(record.Config) || !validBindingMetadata(record.Identity, record.Owner) ||
			(record.LastOutcome != NotDispatched && record.LastOutcome != Unknown && record.LastOutcome != ReplyReceived) ||
			(record.Pending && (record.Operation == 0 || !record.UnknownWork || record.LastOutcome != Unknown)) ||
			(record.CatalogRevision != "" && !approvalDigestPattern.MatchString(record.CatalogRevision)) || record.VerificationRef != "" && !recoveryReferencePattern.MatchString(record.VerificationRef) {
			return false
		}
		previous = record.ID
		if record.Released {
			if !record.Closed || !record.LocalCloseDone || record.Pending || record.UnknownWork || record.CleanupRequired || record.ReleaseGeneration <= record.Identity.Generation || record.VerificationRef == "" {
				return false
			}
			continue
		}
		if record.UnknownWork != (record.LastOutcome == Unknown) || record.LocalCloseDone && !record.Closed || record.ReleaseGeneration != 0 ||
			record.LastOutcome != NotDispatched && (record.Operation == 0 || !record.CleanupRequired) {
			return false
		}
		flow := flowKey{tenant: record.Owner.TenantID, flow: record.Owner.FlowID}
		if instances[record.Identity.InstanceID] || endpoints[record.Config.URL] || flows[flow] {
			return false
		}
		instances[record.Identity.InstanceID], endpoints[record.Config.URL], flows[flow] = true, true, true
		active++
	}
	for _, current := range data.Records {
		if current.Released {
			continue
		}
		for _, retired := range data.Records {
			if retired.Released && (retired.Identity.InstanceID == current.Identity.InstanceID || retired.Config.URL == current.Config.URL) && current.Identity.Generation < retired.ReleaseGeneration {
				return false
			}
		}
	}
	return active <= 16 && (len(data.Records) == 0 && data.LastID == 0 || len(data.Records) > 0 && previous == data.LastID)
}

func (j *bindingJournal) bind(config ServerConfig, identity WorkspaceIdentity, owner WorkspaceOwner) (journalRecord, bool, error) {
	if !validJournalConfig(config) {
		return journalRecord{}, false, ErrInvalidWorkspace
	}
	records, err := j.records()
	if err != nil {
		return journalRecord{}, false, err
	}
	record, restored, err := checkJournalClaim(records, config, identity, owner)
	if err != nil || restored {
		return record, restored, err
	}
	record, err = j.change(0, 0, func(data *journalData, _ int) error {
		if len(data.Records) >= 1024 || data.LastID == math.MaxUint64 {
			return ErrJournalUnavailable
		}
		data.LastID++
		data.Records = append(data.Records, journalRecord{ID: data.LastID, Version: data.Revision + 1, Config: config, Owner: owner, Identity: identity, LastOutcome: NotDispatched})
		return nil
	})
	return record, false, err
}

func validJournalConfig(config ServerConfig) bool {
	if len(config.URL) > 4096 || len(config.TokenFile) > 4096 || !utf8.ValidString(config.URL) || !utf8.ValidString(config.TokenFile) {
		return false
	}
	client, err := NewClient(config)
	if err != nil {
		return false
	}
	client.cancel()
	return true
}

func (j *bindingJournal) usable() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return !j.closed && !j.failed
}

func (j *bindingJournal) records() ([]journalRecord, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.failed {
		return nil, ErrJournalUnavailable
	}
	return append([]journalRecord(nil), j.data.Records...), nil
}

func (j *bindingJournal) change(id, version uint64, edit func(*journalData, int) error) (journalRecord, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.failed || j.data.Revision == math.MaxUint64 {
		return journalRecord{}, ErrJournalUnavailable
	}
	next := j.data
	next.Records = append([]journalRecord{}, j.data.Records...)
	next.Invocations = append([]invocationRecord(nil), j.data.Invocations...)
	index := -1
	if id != 0 {
		for i := range next.Records {
			if next.Records[i].ID == id && next.Records[i].Version == version {
				index = i
			}
		}
		if index < 0 {
			return journalRecord{}, ErrRecoveryRequired
		}
	}
	if err := edit(&next, index); err != nil {
		return journalRecord{}, err
	}
	next.Revision++
	if index >= 0 {
		next.Records[index].Version = next.Revision
	}
	if !validJournal(next) {
		return journalRecord{}, ErrJournalCorrupt
	}
	if err := j.commitLocked(next); err != nil {
		j.failed = true
		return journalRecord{}, err
	}
	j.data = next
	if index >= 0 {
		return next.Records[index], nil
	}
	return next.Records[len(next.Records)-1], nil
}

func (j *bindingJournal) commitLocked(next journalData) error {
	raw, err := json.Marshal(next)
	if err != nil || len(raw) > 16777216 {
		return ErrJournalUnavailable
	}
	if _, err := parseBoundedJSON(raw, false); err != nil {
		return ErrJournalUnavailable
	}
	file, err := os.CreateTemp(j.dir, ".bindings-*")
	if err != nil {
		return ErrJournalUnavailable
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.Write(raw); err != nil {
		return ErrJournalUnavailable
	}
	if file.Sync() != nil || file.Close() != nil || os.Rename(file.Name(), filepath.Join(j.dir, "bindings.json")) != nil {
		return ErrJournalUnavailable
	}
	dir, err := os.Open(j.dir)
	if err != nil {
		return ErrJournalUnavailable
	}
	defer dir.Close()
	if dir.Sync() != nil {
		return ErrJournalUnavailable
	}
	return nil
}

func (j *bindingJournal) close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return nil
	}
	j.closed = true
	if j.lock.Close() != nil {
		return ErrJournalUnavailable
	}
	return nil
}

func checkJournalClaim(records []journalRecord, config ServerConfig, identity WorkspaceIdentity, owner WorkspaceOwner) (journalRecord, bool, error) {
	active := 0
	for _, record := range records {
		resource := record.Identity.InstanceID == identity.InstanceID || record.Config.URL == config.URL
		if record.Released {
			if resource && identity.Generation < record.ReleaseGeneration {
				return journalRecord{}, false, ErrWorkspaceInUse
			}
			continue
		}
		active++
		if resource || record.Owner.TenantID == owner.TenantID && record.Owner.FlowID == owner.FlowID {
			if record.Owner == owner && record.Identity == identity && record.Config == config {
				return record, true, nil
			}
			return journalRecord{}, false, ErrWorkspaceInUse
		}
	}
	if active >= 16 {
		return journalRecord{}, false, ErrWorkspaceInUse
	}
	if len(records) >= 1024 {
		return journalRecord{}, false, ErrJournalUnavailable
	}
	return journalRecord{}, false, nil
}
