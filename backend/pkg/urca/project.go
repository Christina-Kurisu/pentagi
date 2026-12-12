package urca

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrProjectEvidence = errors.New("urca_project_evidence_unverified")

type Project struct {
	store       *Store
	binding     *Binding
	scope       string
	read, write Authorize
}

type ProjectRef struct {
	Scope, Conversation, Operation, Evidence string
}

type ProjectView struct {
	Scope, Profile string
	Context        Object
	Conversations  []string
	Incompatible   []string
	Records        []ProjectRef
	Next           int
}

type RetainedRecord struct {
	Ref                                         ProjectRef
	Operation                                   Object
	Facts                                       Object
	SourceSHA256, CaptureKind, Format, Validity string
}

type EvidenceLink struct {
	Ref      ProjectRef
	Relation string
}

type Interpretation struct {
	ID, Kind, Text               string
	Revision                     int
	Author                       Owner
	Conversation                 string
	WrittenAt                    time.Time
	Links                        []EvidenceLink
	Basis, Limitations, Validity string
}

// OpenProject takes the host's trusted configuration and access checks. A nil write check disables edits.
func (s *Store) OpenProject(ctx context.Context, owner Owner, path string, read, write Authorize, roots ...string) (*Project, error) {
	cfg, _, pins, err := readConfig(path, roots...)
	if err != nil || cfg.File == nil || owner != cfg.Owner || read == nil || read(ctx, owner) != nil {
		return nil, ErrDenied
	}
	return s.bindProject(ctx, cfg, pins, read, write)
}
func (s *Store) bindProject(ctx context.Context, cfg Config, pins map[string]string, read, write Authorize) (*Project, error) {
	owner := cfg.Owner
	var seq int
	var name, location string
	if err := s.db.QueryRowContext(ctx, "PRAGMA database_list").Scan(&seq, &name, &location); err != nil {
		return nil, ErrUnavailable
	}
	a, err := os.Stat(location)
	if err != nil {
		return nil, ErrUnavailable
	}
	b, err := os.Stat(filepath.Join(cfg.StateDirectory, "turns.db"))
	if err != nil || !os.SameFile(a, b) {
		return nil, ErrDenied
	}
	f := cfg.File
	scope := digest(encode([]any{"file-project-v1", owner, f.DomainOwner, f.Profile, f.Context}))
	p := &Project{s, &Binding{Config: cfg, snapshots: pins}, scope, read, write}
	if _, err = s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS project_entries_v1(scope TEXT NOT NULL,id TEXT NOT NULL,revision INTEGER NOT NULL,body BLOB NOT NULL,PRIMARY KEY(scope,id,revision))`); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Project) check(ctx context.Context, o Owner, edit bool) error {
	if o != p.binding.Config.Owner || p.read(ctx, o) != nil || edit && (p.write == nil || p.write(ctx, o) != nil) {
		return ErrDenied
	}
	return p.binding.Check(ctx)
}

func (p *Project) linked(c Conversation) bool {
	f := p.binding.Config.File
	return c.Profile == f.Profile && bytes.Equal(encode(c.Context), encode(f.Context))
}

func (p *Project) step(c Conversation, s Step) (ProjectRef, bool) {
	op := s.Operation
	f := p.binding.Config.File
	if s.Tool != "artifact_inspect" || s.Key == "" || op["client_operation_key"] != s.Key || op["owner_ref"] != f.DomainOwner || op["profile_id"] != f.Profile || !bytes.Equal(encode(op["context"]), encode(f.Context)) || !bytes.Equal(encode(op["capability"]), encode(fileIdentity())) || text(op, "operation_ref") == "" {
		return ProjectRef{}, false
	}
	return ProjectRef{p.scope, c.ID, text(op, "operation_ref"), text(op, "evidence_ref")}, true
}

// View lists retained host references. Resolving a reference separately verifies current RDS access.
func (p *Project) View(ctx context.Context, o Owner, offset, limit int) (ProjectView, error) {
	if err := p.check(ctx, o, false); err != nil {
		return ProjectView{}, err
	}
	list, err := p.store.List(ctx, o)
	if err != nil {
		return ProjectView{}, err
	}
	f := p.binding.Config.File
	v := ProjectView{Scope: p.scope, Profile: f.Profile, Context: objectCopy(f.Context)}
	for i := len(list) - 1; i >= 0; i-- {
		c := list[i]
		if !p.linked(c) {
			if c.Profile == f.Profile && c.Context["project_ref"] == f.Context["project_ref"] {
				v.Incompatible = append(v.Incompatible, c.ID)
			}
			continue
		}
		v.Conversations = append(v.Conversations, c.ID)
		for _, turn := range c.Turns {
			for _, s := range turn.Steps {
				if ref, ok := p.step(c, s); ok {
					v.Records = append(v.Records, ref)
				}
			}
		}
	}
	if offset < 0 || offset > len(v.Records) || limit < 1 || limit > 64 {
		return ProjectView{}, ErrDenied
	}
	end := min(offset+limit, len(v.Records))
	if end < len(v.Records) {
		v.Next = end
	}
	v.Records = v.Records[offset:end]
	return v, nil
}

func objectCopy(o Object) Object {
	v := Object{}
	for k, x := range o {
		v[k] = x
	}
	return v
}

func (p *Project) Resolve(ctx context.Context, o Owner, ref ProjectRef) (RetainedRecord, error) {
	if err := p.check(ctx, o, false); err != nil {
		return RetainedRecord{}, err
	}
	if ref.Scope != p.scope {
		return RetainedRecord{}, ErrConflict
	}
	c, err := p.store.Read(ctx, ref.Conversation, o)
	if err != nil || !p.linked(c) {
		return RetainedRecord{}, ErrDenied
	}
	for _, turn := range c.Turns {
		for _, step := range turn.Steps {
			if saved, ok := p.step(c, step); ok && saved == ref {
				return p.resolve(ctx, o, ref, step)
			}
		}
	}
	return RetainedRecord{}, ErrDenied
}

func (p *Project) resolve(ctx context.Context, o Owner, ref ProjectRef, step Step) (RetainedRecord, error) {
	client := NewClient(p.binding)
	f := p.binding.Config.File
	op, err := client.call(ctx, "operation_get", Object{"context": f.Context, "selector": Object{"operation_ref": ref.Operation}})
	if err != nil {
		return RetainedRecord{}, err
	}
	if op["operation_ref"] != ref.Operation || op["client_operation_key"] != step.Key || op["profile_id"] != f.Profile || op["owner_ref"] != f.DomainOwner || !bytes.Equal(encode(op["context"]), encode(f.Context)) || !bytes.Equal(encode(op["capability"]), encode(fileIdentity())) || op["intent_sha256"] != step.Operation["intent_sha256"] || text(op, "intent_sha256") == "" {
		return RetainedRecord{}, ErrConflict
	}
	if step.Operation["phase"] == "terminal" && !bytes.Equal(encode(op), encode(step.Operation)) {
		return RetainedRecord{}, ErrConflict
	}
	result := RetainedRecord{Ref: ref, Operation: op, Validity: "historical"}
	if ref.Evidence == "" {
		if op["evidence_ref"] != nil || object(op["outcomes"])["retention"] == "saved" {
			return RetainedRecord{}, ErrProjectEvidence
		}
		if err = p.check(ctx, o, false); err != nil {
			return RetainedRecord{}, err
		}
		return result, nil
	}
	sha := strings.TrimPrefix(ref.Evidence, "fe-")
	if len(sha) != 64 || sha == ref.Evidence || op["evidence_ref"] != ref.Evidence || object(op["outcomes"])["retention"] != "saved" {
		return RetainedRecord{}, ErrProjectEvidence
	}
	var raw []byte
	total := 0
	for {
		if err = p.check(ctx, o, false); err != nil {
			return RetainedRecord{}, err
		}
		page, e := client.call(ctx, "evidence_read", Object{"context": f.Context, "evidence_ref": ref.Evidence, "expected_sha256": sha, "offset": len(raw), "limit": 16384})
		if e != nil {
			return RetainedRecord{}, errors.Join(ErrProjectEvidence, e)
		}
		var part struct {
			Offset int    `json:"offset"`
			Total  int    `json:"total_bytes"`
			Next   *int   `json:"next_offset"`
			Data   []byte `json:"data_base64"`
		}
		if json.Unmarshal(encode(page), &part) != nil || page["sha256"] != sha || page["evidence_ref"] != ref.Evidence || page["offset"] == nil || part.Offset != len(raw) || part.Total > 2097152 || part.Total < 1 || total != 0 && part.Total != total || len(part.Data) != min(16384, part.Total-len(raw)) {
			return RetainedRecord{}, ErrProjectEvidence
		}
		total = part.Total
		raw = append(raw, part.Data...)
		if part.Next == nil {
			break
		}
		if *part.Next != len(raw) || len(raw) >= total {
			return RetainedRecord{}, ErrProjectEvidence
		}
	}
	if len(raw) != total || digest(raw) != sha {
		return RetainedRecord{}, ErrProjectEvidence
	}
	value, err := strict(raw, 2097152)
	envelope := object(value)
	facts := object(envelope["facts"])
	source, e := base64.StdEncoding.Strict().DecodeString(text(envelope, "source_base64"))
	if err != nil || e != nil || len(source) == 0 || !bytes.Equal(encode(envelope["source_bytes"]), encode(len(source))) || digest(source) != envelope["source_sha256"] || envelope["operation_ref"] != ref.Operation || !bytes.Equal(encode(envelope["context"]), encode(f.Context)) || !bytes.Equal(encode(envelope["provider_binding"]), encode(f.Context)) || op["result"] != nil && !bytes.Equal(encode(op["result"]), encode(facts)) {
		return RetainedRecord{}, ErrProjectEvidence
	}
	if facts["artifact_ref"] != nil && facts["artifact_ref"] != f.Context["artifact_ref"] {
		return RetainedRecord{}, ErrConflict
	}
	if version := text(facts, "artifact_sha256"); facts["artifact_sha256"] != nil {
		if _, e := hex.DecodeString(version); e != nil || len(version) != 64 {
			return RetainedRecord{}, ErrProjectEvidence
		}
	}
	if err = p.check(ctx, o, false); err != nil {
		return RetainedRecord{}, err
	}
	result.Facts = facts
	result.SourceSHA256 = digest(source)
	result.Format = text(envelope, "format")
	result.CaptureKind = text(envelope, "source_capture_kind")
	return result, nil
}

// Write appends an authored revision. A finding can only be created by Accept.
func (p *Project) Write(ctx context.Context, o Owner, in Interpretation) (Interpretation, error) {
	if err := p.check(ctx, o, true); err != nil {
		return Interpretation{}, err
	}
	switch in.Kind {
	case "note", "hypothesis", "proposal":
	case "correlation":
		if len(in.Links) < 2 || strings.TrimSpace(in.Basis) == "" || strings.TrimSpace(in.Limitations) == "" || strings.TrimSpace(in.Validity) == "" {
			return Interpretation{}, ErrDenied
		}
	default:
		return Interpretation{}, ErrDenied
	}
	if strings.TrimSpace(in.Text) == "" || !utf8.ValidString(in.Text+in.Basis+in.Limitations+in.Validity) || len(in.Text)+len(in.Basis)+len(in.Limitations)+len(in.Validity) > 8192 || len(in.Links) < 1 || len(in.Links) > 8 {
		return Interpretation{}, ErrDenied
	}
	if in.ID == "" {
		if in.Revision != 0 {
			return Interpretation{}, ErrConflict
		}
		in.ID = reference()
	} else {
		old, e := p.latest(ctx, in.ID)
		if e != nil || old.Revision != in.Revision || old.Kind != in.Kind {
			return Interpretation{}, ErrConflict
		}
	}
	return p.appendEntry(ctx, o, in)
}

func (p *Project) latest(ctx context.Context, id string) (Interpretation, error) {
	var raw []byte
	var entry Interpretation
	if p.store.db.QueryRowContext(ctx, "SELECT body FROM project_entries_v1 WHERE scope=? AND id=? ORDER BY revision DESC LIMIT 1", p.scope, id).Scan(&raw) != nil || json.Unmarshal(raw, &entry) != nil || entry.ID != id || entry.Author != p.binding.Config.Owner {
		return Interpretation{}, ErrDenied
	}
	return entry, nil
}

func (p *Project) Accept(ctx context.Context, o Owner, id string, revision int) (Interpretation, error) {
	if err := p.check(ctx, o, true); err != nil {
		return Interpretation{}, err
	}
	entry, e := p.latest(ctx, id)
	if e != nil || entry.Kind != "proposal" || entry.Revision != revision {
		return Interpretation{}, ErrConflict
	}
	entry.Kind = "finding"
	return p.appendEntry(ctx, o, entry)
}

func (p *Project) appendEntry(ctx context.Context, o Owner, in Interpretation) (Interpretation, error) {
	c, e := p.store.Read(ctx, in.Conversation, o)
	if e != nil || !p.linked(c) {
		return Interpretation{}, ErrDenied
	}
	seen := map[string]bool{}
	for _, link := range in.Links {
		if link.Ref.Evidence == "" || seen[link.Ref.Evidence] || link.Relation != "supports" && link.Relation != "contradicts" {
			return Interpretation{}, ErrDenied
		}
		if _, e = p.Resolve(ctx, o, link.Ref); e != nil {
			return Interpretation{}, e
		}
		seen[link.Ref.Evidence] = true
	}
	if e = p.check(ctx, o, true); e != nil {
		return Interpretation{}, e
	}
	in.Revision++
	in.Author = o
	in.WrittenAt = time.Now().UTC()
	result, e := p.store.db.ExecContext(ctx, "INSERT INTO project_entries_v1(scope,id,revision,body) VALUES(?,?,?,?) ON CONFLICT(scope,id,revision) DO NOTHING", p.scope, in.ID, in.Revision, encode(in))
	if e != nil {
		return Interpretation{}, e
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return Interpretation{}, ErrConflict
	}
	return in, nil
}

func (p *Project) Entries(ctx context.Context, o Owner, after, limit int) ([]Interpretation, error) {
	if err := p.check(ctx, o, false); err != nil {
		return nil, err
	}
	if after < 0 || limit < 1 || limit > 64 {
		return nil, ErrDenied
	}
	rows, e := p.store.db.QueryContext(ctx, "SELECT body FROM project_entries_v1 WHERE scope=? ORDER BY rowid LIMIT ? OFFSET ?", p.scope, limit, after)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var list []Interpretation
	for rows.Next() {
		var raw []byte
		var entry Interpretation
		if rows.Scan(&raw) != nil || json.Unmarshal(raw, &entry) != nil || entry.Author != o {
			return nil, ErrUnavailable
		}
		list = append(list, entry)
	}
	return list, rows.Err()
}

// FromConversation checks the destination independently of the originating conversation.
func (p *Project) FromConversation(ctx context.Context, o Owner, id string, ref ProjectRef) (RetainedRecord, error) {
	if err := p.check(ctx, o, false); err != nil {
		return RetainedRecord{}, err
	}
	c, err := p.store.Read(ctx, id, o)
	if err != nil || !p.linked(c) {
		return RetainedRecord{}, ErrDenied
	}
	return p.Resolve(ctx, o, ref)
}
