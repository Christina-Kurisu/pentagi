package mcp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

var ErrResultUnavailable = errors.New("MCP operator result unavailable")

func resultName(owner WorkspaceOwner, binding uint64, callID string) string {
	raw, _ := json.Marshal([]any{owner, binding, callID})
	sum := sha256.Sum256(raw)
	return "result-" + hex.EncodeToString(sum[:]) + ".json"
}

func resultRoot(j *bindingJournal, create bool) (*os.Root, error) {
	root, err := os.OpenRoot(j.dir)
	if err != nil {
		return nil, ErrResultUnavailable
	}
	defer root.Close()
	if create {
		if err := root.Mkdir("results", 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, ErrResultUnavailable
		}
	}
	info, err := root.Lstat("results")
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, ErrResultUnavailable
	}
	files, err := root.OpenRoot("results")
	if err != nil {
		return nil, ErrResultUnavailable
	}
	return files, nil
}

// resultUsage includes orphan/pending files; callers hold the journal lock.
func resultUsage(root *os.Root) (int, int64, error) {
	directory, err := root.Open(".")
	if err != nil {
		return 0, 0, ErrResultUnavailable
	}
	defer directory.Close()
	entries, err := directory.ReadDir(129)
	if err != nil && !errors.Is(err, io.EOF) || len(entries) > 128 {
		return 0, 0, ErrResultUnavailable
	}
	total := int64(0)
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || !strings.HasPrefix(entry.Name(), "result-") && !strings.HasPrefix(entry.Name(), ".pending-") || info.Size() < 0 || info.Size() > 33554432-total {
			return 0, 0, ErrResultUnavailable
		}
		total += info.Size()
	}
	return len(entries), total, nil
}

func resultCapacity(j *bindingJournal) bool {
	root, err := os.OpenRoot(j.dir)
	if err != nil {
		return false
	}
	defer root.Close()
	if info, err := root.Lstat("."); err != nil || info.Mode().Perm() != 0700 {
		return false
	}
	if _, err := root.Lstat("results"); errors.Is(err, os.ErrNotExist) {
		return true
	}
	files, err := resultRoot(j, false)
	if err != nil {
		return false
	}
	defer files.Close()
	count, total, err := resultUsage(files)
	return err == nil && count < 128 && total <= 33554432-2097152
}

func readResult(root *os.Root, name string, size int64, digest string) (json.RawMessage, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != size || size < 1 || size > 2097152 {
		return nil, ErrResultUnavailable
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, ErrResultUnavailable
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 2097153))
	sum := sha256.Sum256(raw)
	if err != nil || int64(len(raw)) != size || hex.EncodeToString(sum[:]) != digest || !json.Valid(raw) {
		return nil, ErrResultUnavailable
	}
	return raw, nil
}

func operatorInvocation(data journalData, owner WorkspaceOwner, callID string, generation uint64) (int, journalRecord) {
	for i, inv := range data.Invocations {
		if inv.CallID != callID {
			continue
		}
		for _, r := range data.Records {
			if r.ID == inv.BindingID && r.Owner == owner && r.Identity.Generation == generation {
				return i, r
			}
		}
	}
	return -1, journalRecord{}
}

// StoreOperatorResult publishes an immutable private artifact before its receipt.
// A crash between these commits leaves an unserved orphan, never a replayable call.
func (d *Deployment) StoreOperatorResult(ctx context.Context, owner WorkspaceOwner, callID string, generation uint64, raw json.RawMessage) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !callIDPattern.MatchString(callID) || len(raw) == 0 || len(raw) > 2097152 {
		return ErrResultUnavailable
	}
	if _, err := parseBoundedJSON(raw, false); err != nil {
		return ErrResultUnavailable
	}
	server, caller, err := d.OwnerRoute(owner)
	if err != nil {
		return err
	}
	b, err := d.workspace(server, caller, true)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	j := b.registry.journal
	if j == nil {
		return ErrResultUnavailable
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.failed {
		return ErrJournalUnavailable
	}
	index, record := operatorInvocation(j.data, owner, callID, generation)
	if index < 0 {
		return ErrResultUnavailable
	}
	inv := j.data.Invocations[index]
	if !inv.Complete || inv.Outcome != ReplyReceived {
		return ErrResultUnavailable
	}
	var envelope struct {
		Version    int             `json:"version"`
		Untrusted  bool            `json:"untrusted"`
		Server     string          `json:"server"`
		CallID     string          `json:"call_id"`
		Generation uint64          `json:"instance_generation"`
		Contract   string          `json:"contract_sha256"`
		ModelName  string          `json:"model_name"`
		RawName    string          `json:"raw_name"`
		Catalog    string          `json:"catalog_revision"`
		Digest     string          `json:"canonical_result_sha256"`
		Result     json.RawMessage `json:"result"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Version != 1 || !envelope.Untrusted || envelope.Server != record.Config.Name || envelope.CallID != callID || envelope.Generation != generation || envelope.Contract != inv.ContractSHA256 || envelope.ModelName != inv.ModelName {
		return ErrResultUnavailable
	}
	canonical := sha256.Sum256(envelope.Result)
	var result struct {
		IsError bool              `json:"isError"`
		Content []json.RawMessage `json:"content"`
	}
	if !qualificationTool(b.disclosure, envelope.RawName) || catalogModelName(record.Config.Name, envelope.RawName) != inv.ModelName || envelope.Catalog != inv.CatalogRevision || envelope.Digest != hex.EncodeToString(canonical[:]) || json.Unmarshal(envelope.Result, &result) != nil || result.Content == nil || inv.Semantic != "reply" && inv.Semantic != "tool_error" || result.IsError != (inv.Semantic == "tool_error") {
		return ErrResultUnavailable
	}
	raw = append(json.RawMessage(nil), raw...)
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	if inv.ResultSHA256 != "" {
		if inv.ResultSHA256 == digest && inv.ResultBytes == int64(len(raw)) {
			root, err := resultRoot(j, false)
			if err != nil {
				return err
			}
			defer root.Close()
			_, err = readResult(root, resultName(owner, record.ID, callID), inv.ResultBytes, inv.ResultSHA256)
			return err
		}
		return ErrResultUnavailable
	}
	root, err := resultRoot(j, true)
	if err != nil {
		return err
	}
	defer root.Close()
	name := resultName(owner, record.ID, callID)
	if _, err := root.Lstat(name); err == nil {
		existing, err := readResult(root, name, int64(len(raw)), digest)
		if err != nil || !bytes.Equal(existing, raw) {
			return ErrResultUnavailable
		}
	} else {
		count, total, err := resultUsage(root)
		if err != nil || count >= 128 {
			return ErrResultUnavailable
		}
		if total+int64(len(raw)) > 33554432 {
			return ErrResultUnavailable
		}
		nonce := make([]byte, 16)
		if _, err := rand.Read(nonce); err != nil {
			return ErrResultUnavailable
		}
		temporary := ".pending-" + hex.EncodeToString(nonce)
		file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return ErrResultUnavailable
		}
		defer root.Remove(temporary)
		if _, err := file.Write(raw); err != nil {
			file.Close()
			return ErrResultUnavailable
		}
		if err := file.Sync(); err != nil {
			file.Close()
			return ErrResultUnavailable
		}
		if file.Close() != nil {
			return ErrResultUnavailable
		}
		if root.Link(temporary, name) != nil {
			return ErrResultUnavailable
		}
		if root.Remove(temporary) != nil {
			return ErrResultUnavailable
		}
		directory, err := root.Open(".")
		if err != nil {
			return ErrResultUnavailable
		}
		err = directory.Sync()
		directory.Close()
		if err != nil {
			return ErrResultUnavailable
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	next := j.data
	next.Invocations = append([]invocationRecord(nil), j.data.Invocations...)
	next.Invocations[index].ResultSHA256, next.Invocations[index].ResultBytes = digest, int64(len(raw))
	next.Revision++
	if next.Revision == 0 || !validJournal(next) {
		return ErrJournalUnavailable
	}
	if err := j.commitLocked(next); err != nil {
		j.failed = true
		b.blocked = true
		return err
	}
	j.data = next
	return nil
}

func (d *Deployment) ReadOperatorResult(ctx context.Context, owner WorkspaceOwner, callID string, generation uint64) (json.RawMessage, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !callIDPattern.MatchString(callID) {
		return nil, ErrResultUnavailable
	}
	server, caller, err := d.OwnerRoute(owner)
	if err != nil {
		return nil, err
	}
	b, err := d.workspace(server, caller, true)
	if err != nil {
		return nil, err
	}
	j := b.registry.journal
	if j == nil {
		return nil, ErrResultUnavailable
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.failed {
		return nil, ErrJournalUnavailable
	}
	index, record := operatorInvocation(j.data, owner, callID, generation)
	if index < 0 {
		return nil, ErrResultUnavailable
	}
	inv := j.data.Invocations[index]
	if inv.ResultSHA256 == "" {
		return nil, ErrResultUnavailable
	}
	root, err := resultRoot(j, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readResult(root, resultName(owner, record.ID, callID), inv.ResultBytes, inv.ResultSHA256)
}

func (d *Deployment) LinkOperatorInvocation(owner WorkspaceOwner, callID string, generation uint64, row int64) error {
	if row <= 0 {
		return ErrInvocation
	}
	server, caller, err := d.OwnerRoute(owner)
	if err != nil {
		return err
	}
	b, err := d.workspace(server, caller, true)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.closed || !b.record.LocalCloseDone || len(b.operation) != 0 {
		return ErrRecoveryRequired
	}
	j := b.registry.journal
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.failed {
		return ErrJournalUnavailable
	}
	index, _ := operatorInvocation(j.data, owner, callID, generation)
	if index < 0 {
		return ErrInvocation
	}
	old := j.data.Invocations[index]
	if old.ToolcallID != 0 {
		return ErrInvocation
	}
	next := j.data
	next.Invocations = append([]invocationRecord(nil), next.Invocations...)
	next.Invocations[index].ToolcallID = row
	next.Revision++
	if next.Revision == 0 || !validJournal(next) {
		return ErrInvocation
	}
	if err := j.commitLocked(next); err != nil {
		j.failed = true
		return err
	}
	j.data = next
	return nil
}
