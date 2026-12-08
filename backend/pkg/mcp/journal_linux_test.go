package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"pentagi/internal/mcptest"
)

func TestJournal_CreateDurableWorkspaceRegistry_RequiresPrivateFreshState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	registry, err := CreateDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Shutdown(context.Background()) })
	for _, file := range []string{path, filepath.Join(path, "writer.lock"), filepath.Join(path, "bindings.json")} {
		info, err := os.Stat(file)
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("journal permissions = %+v, %v", info, err)
		}
	}
	if other, err := OpenDurableWorkspaceRegistry(path); other != nil || !errors.Is(err, ErrJournalInUse) {
		t.Fatalf("second writer = %+v, %v", other, err)
	}
	if other, err := CreateDurableWorkspaceRegistry(path); other != nil || !errors.Is(err, ErrJournalUnavailable) {
		t.Fatalf("existing journal recreated = %+v, %v", other, err)
	}
	if other, err := OpenDurableWorkspaceRegistry(filepath.Join(t.TempDir(), "missing")); other != nil || !errors.Is(err, ErrJournalUnavailable) {
		t.Fatalf("missing journal became empty = %+v, %v", other, err)
	}
	if err := registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0755); err != nil {
		t.Fatal(err)
	}
	if other, err := OpenDurableWorkspaceRegistry(path); other != nil || !errors.Is(err, ErrJournalUnavailable) {
		t.Fatalf("public journal accepted = %+v, %v", other, err)
	}
}

func TestJournal_OpenDurableWorkspaceRegistry_RejectsCorruptionWithoutFallback(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(string)
	}{
		{"missing snapshot", func(path string) { _ = os.Remove(filepath.Join(path, "bindings.json")) }},
		{"missing lock", func(path string) { _ = os.Remove(filepath.Join(path, "writer.lock")) }},
		{"malformed", func(path string) { _ = os.WriteFile(filepath.Join(path, "bindings.json"), []byte(`{"version":`), 0600) }},
		{"case aliased format", func(path string) {
			_ = os.WriteFile(filepath.Join(path, "bindings.json"), []byte(`{"Version":1,"revision":0,"last_id":0,"records":[]}`), 0600)
		}},
		{"unknown format", func(path string) {
			_ = os.WriteFile(filepath.Join(path, "bindings.json"), []byte(`{"version":2,"revision":0,"last_id":0,"records":[]}`), 0600)
		}},
		{"duplicate key", func(path string) {
			_ = os.WriteFile(filepath.Join(path, "bindings.json"), []byte(`{"version":2,"version":1,"revision":0,"last_id":0,"records":[]}`), 0600)
		}},
		{"null records", func(path string) {
			_ = os.WriteFile(filepath.Join(path, "bindings.json"), []byte(`{"version":1,"revision":0,"last_id":0,"records":null}`), 0600)
		}},
		{"unknown field", func(path string) {
			_ = os.WriteFile(filepath.Join(path, "bindings.json"), []byte(`{"version":1,"revision":0,"last_id":0,"records":[],"secret":"rejected"}`), 0600)
		}},
		{"symlink snapshot", func(path string) {
			_ = os.Rename(filepath.Join(path, "bindings.json"), filepath.Join(path, "saved"))
			_ = os.Symlink("saved", filepath.Join(path, "bindings.json"))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state")
			registry, err := CreateDurableWorkspaceRegistry(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := registry.Shutdown(context.Background()); err != nil {
				t.Fatal(err)
			}
			test.edit(path)
			other, err := OpenDurableWorkspaceRegistry(path)
			if other != nil {
				_ = other.Shutdown(context.Background())
				t.Fatal("corrupt journal opened")
			}
			if !errors.Is(err, ErrJournalCorrupt) && !errors.Is(err, ErrJournalUnavailable) {
				t.Fatalf("corruption error = %v", err)
			}
			if strings.Contains(err.Error(), path) || strings.Contains(err.Error(), "rejected") {
				t.Fatal("journal error disclosed path/data")
			}
		})
	}
}

func TestJournal_Bind_RestoresOwnerAndBlocksEveryAttempt(t *testing.T) {
	fixture, path := newDurableBoundMock(t, mcptest.Options{})
	prepareBoundMock(t, &fixture)
	if _, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); err != nil {
		t.Fatal(err)
	}
	status, err := fixture.binding.RecoveryStatus(fixture.caller)
	if err != nil || status.LastOutcome != "reply_received" || status.Pending || status.Operation != 3 || status.CatalogRevision == "" {
		t.Fatalf("durable outcome = %+v, %v", status, err)
	}
	raw, err := os.ReadFile(filepath.Join(path, "bindings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "fixture-secret-token") || strings.Contains(string(raw), "synthetic-x64-001") {
		t.Fatal("journal persisted credentials or invocation arguments")
	}
	if err := fixture.registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	beforeShutdownReuse := fixture.server.Snapshot().Counters.Received
	if err := fixture.binding.Connect(context.Background(), fixture.caller); !errors.Is(err, ErrNotApproved) || fixture.server.Snapshot().Counters.Received != beforeShutdownReuse {
		t.Fatalf("stale process handle dispatched: %v", err)
	}
	restored, err := OpenDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restored.Shutdown(context.Background()) })
	authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	other := fixture.owner
	other.FlowID = 42
	if binding, err := restored.Bind(fixture.config, fixture.identity, other, authority); binding != nil || !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("restored owner stolen: %+v, %v", binding, err)
	}
	binding, err := restored.Restore("mock-instance-001", fixture.owner, authority)
	if err != nil {
		t.Fatal(err)
	}
	caller := fixture.caller
	caller.PolicyRevision = 1
	before := fixture.server.Snapshot().Counters.Received
	if err := binding.Connect(context.Background(), caller); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("restored client reconnected: %v", err)
	}
	if _, err := binding.RefreshCatalog(context.Background(), caller, CatalogOptions{Profile: PortableObjectV1}); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("restored discovery dispatched: %v", err)
	}
	if _, err := binding.CallTool(context.Background(), caller, fixture.modelName, json.RawMessage(`{}`)); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("restored invocation replayed: %v", err)
	}
	if fixture.server.Snapshot().Counters.Received != before {
		t.Fatal("restore performed network I/O")
	}
	if status, err := binding.RecoveryStatus(caller); err != nil || !status.RestoredOrBlocked || status.LastOutcome != "reply_received" {
		t.Fatalf("restore relabeled historical result: %+v, %v", status, err)
	}
}

func TestJournal_CallTool_FailsClosedBeforeDispatchWhenStorageFails(t *testing.T) {
	fixture, path := newDurableBoundMock(t, mcptest.Options{})
	prepareBoundMock(t, &fixture)
	moved := path + "-moved"
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	before := fixture.server.Snapshot().Counters.Received
	_, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
	var failure *RequestError
	if !errors.Is(err, ErrJournalUnavailable) || !errors.As(err, &failure) || failure.Outcome != "not_dispatched" || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("failed intent dispatched: %v", err)
	}
	if _, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{}`)); !errors.Is(err, ErrJournalUnavailable) {
		t.Fatalf("failed journal remained usable: %v", err)
	}
	_ = fixture.registry.Shutdown(context.Background())
	reopened, err := OpenDurableWorkspaceRegistry(moved)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Shutdown(context.Background()) })
	other := fixture.owner
	other.FlowID = 42
	if binding, err := reopened.Bind(fixture.config, fixture.identity, other, fixture.authority); binding != nil || !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("I/O failure lost reservation: %+v, %v", binding, err)
	}
}

func TestJournal_OpenDurableWorkspaceRegistry_RetainsUnknownWorkAfterProcessDeath(t *testing.T) {
	gate := mcptest.NewGate()
	fixture := newBoundMock(t, mcptest.Options{Fault: "late-completion", BeforeResult: gate})
	path := filepath.Join(t.TempDir(), "state")
	registry, err := CreateDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	cmd.Env = append(os.Environ(), "PENTAGI_MCP_JOURNAL_WORKER=1", "PENTAGI_MCP_JOURNAL_PATH="+path, "PENTAGI_MCP_JOURNAL_URL="+fixture.config.URL, "PENTAGI_MCP_JOURNAL_TOKEN_FILE="+fixture.config.TokenFile)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	if _, err := fixture.server.Wait(ctx, func(state mcptest.Snapshot) bool { return state.Counters.Started == 1 }); err != nil {
		_ = cmd.Process.Kill()
		waitErr := cmd.Wait()
		t.Fatalf("worker did not reach native work: %v, exit %v, output %s", err, waitErr, output.String())
	}
	if other, err := OpenDurableWorkspaceRegistry(path); other != nil || !errors.Is(err, ErrJournalInUse) {
		t.Fatalf("live process writer not fenced: %+v, %v", other, err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	var exit *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &exit) || !exit.Sys().(syscall.WaitStatus).Signaled() || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatalf("worker did not die by SIGKILL: %v", err)
	}
	if err := gate.WaitEntered(ctx); err != nil {
		t.Fatal(err)
	}
	restored, err := OpenDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restored.Shutdown(context.Background()) })
	binding, err := restored.Restore("mock-instance-001", fixture.owner, fixture.authority)
	if err != nil {
		t.Fatal(err)
	}
	status, err := binding.RecoveryStatus(fixture.caller)
	if err != nil || status.LastOutcome != "unknown" || !status.Pending || !status.UnknownWork || !status.RestoredOrBlocked {
		t.Fatalf("crash lost dispatch intent: %+v, %v", status, err)
	}
	before := fixture.server.Snapshot().Counters.Received
	if _, err := binding.CallTool(context.Background(), fixture.caller, "cached_name", json.RawMessage(`{}`)); !errors.Is(err, ErrRecoveryRequired) || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("crash triggered replay: %v", err)
	}
	gate.Release()
	waitMockState(t, fixture.server, func(s mcptest.Snapshot) bool { return s.Counters.CleanupSettled == 1 && s.Active == 0 })
	if fixture.server.Snapshot().Counters.Started != 1 {
		t.Fatal("crashed invocation was executed more than once")
	}
}

func TestJournal_CallTool_PreservesReceivedResultWhenCompletionWriteFails(t *testing.T) {
	gate := mcptest.NewGate()
	fixture, path := newDurableBoundMock(t, mcptest.Options{BeforeWrite: gate})
	prepareBoundMock(t, &fixture)
	done := make(chan clientCallResult, 1)
	go func() {
		result, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
		done <- clientCallResult{result: result, err: err}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := gate.WaitEntered(ctx); err != nil {
		t.Fatal(err)
	}
	moved := path + "-moved"
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	gate.Release()
	result := awaitClientCall(t, done)
	var failure *RequestError
	if result.result == nil || !errors.Is(result.err, ErrJournalUnavailable) || !errors.As(result.err, &failure) || failure.Outcome != "reply_received" {
		t.Fatalf("completion storage failure relabeled received result: %+v", result)
	}
	before := fixture.server.Snapshot().Counters.Received
	if _, err := fixture.binding.CallTool(ctx, fixture.caller, fixture.modelName, json.RawMessage(`{}`)); !errors.Is(err, ErrJournalUnavailable) || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("failed result write allowed dependent work: %v", err)
	}
	_ = fixture.registry.Shutdown(ctx)
	registry, err := OpenDurableWorkspaceRegistry(moved)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Shutdown(context.Background()) })
	binding, err := registry.Restore("mock-instance-001", fixture.owner, fixture.authority)
	if err != nil {
		t.Fatal(err)
	}
	status, err := binding.RecoveryStatus(fixture.caller)
	if err != nil || status.LastOutcome != "unknown" || !status.Pending || !status.RestoredOrBlocked {
		t.Fatalf("uncommitted completion survived crash as success: %+v, %v", status, err)
	}
}

func TestJournal_OpenDurableWorkspaceRegistry_RejectsInconsistentOutcomeFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]any)
	}{
		{"unknown without work", func(r map[string]any) { r["last_outcome"], r["operation"] = "unknown", 1 }},
		{"known with unknown work", func(r map[string]any) { r["unknown_work"] = true }},
		{"active release floor", func(r map[string]any) { r["release_generation"] = 2 }},
		{"local close without seal", func(r map[string]any) { r["closed"] = false }},
		{"pending without cleanup", func(r map[string]any) {
			r["last_outcome"], r["operation"], r["pending"], r["unknown_work"], r["cleanup_required"] = "unknown", 1, true, true, false
		}},
		{"reply without cleanup", func(r map[string]any) {
			r["last_outcome"], r["operation"], r["cleanup_required"] = "reply_received", 1, false
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture, path := newDurableBoundMock(t, mcptest.Options{})
			if err := fixture.registry.Shutdown(context.Background()); err != nil {
				t.Fatal(err)
			}
			snapshot := filepath.Join(path, "bindings.json")
			raw, err := os.ReadFile(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			var document map[string]any
			if err := json.Unmarshal(raw, &document); err != nil {
				t.Fatal(err)
			}
			tc.edit(document["records"].([]any)[0].(map[string]any))
			raw, err = json.Marshal(document)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(snapshot, raw, 0600); err != nil {
				t.Fatal(err)
			}
			restored, err := OpenDurableWorkspaceRegistry(path)
			if restored != nil {
				_ = restored.Shutdown(context.Background())
			}
			if restored != nil || !errors.Is(err, ErrJournalCorrupt) {
				t.Fatalf("inconsistent record opened: %v, %v", restored, err)
			}
		})
	}
}

func TestJournal_Bind_RejectsSnapshotsBeyondReaderBudget(t *testing.T) {
	fixture, path := newDurableBoundMock(t, mcptest.Options{})
	journal := fixture.registry.journal
	journal.mu.Lock()
	data := journal.data
	journal.mu.Unlock()
	first := data.Records[0]
	for i := 1; i < 1023; i++ {
		record := first
		record.ID = uint64(i + 1)
		record.Identity.InstanceID = fmt.Sprintf("retired-%d", i)
		record.Config.URL = fmt.Sprintf("%s/retired/%d", first.Config.URL, i)
		record.Released, record.Closed, record.LocalCloseDone = true, true, true
		record.ReleaseGeneration, record.VerificationRef = 2, "synthetic:budget"
		data.Records = append(data.Records, record)
	}
	data.LastID, data.Revision = 1023, 10000
	for i := 0; i < 2365; i++ {
		data.Invocations = append(data.Invocations, invocationRecord{BindingID: first.ID, CallID: fmt.Sprintf("retained-%d", i), Role: "pentester", ModelName: "mcp_fixture_metadata", ContractSHA256: strings.Repeat("a", 64), CatalogRevision: strings.Repeat("a", 64), ArgumentsSHA256: strings.Repeat("a", 64), PolicyRevision: 1, Complete: true, Outcome: NotDispatched, Semantic: "not_evaluated"})
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseBoundedJSON(raw, false); err != nil {
		t.Fatalf("budget fixture must be readable before adding a binding: %v", err)
	}
	if err := os.WriteFile(filepath.Join(path, "bindings.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	journal.mu.Lock()
	journal.data = data
	journal.mu.Unlock()
	config := fixture.config
	config.URL += "/additional"
	binding, err := fixture.registry.Bind(config, WorkspaceIdentity{WorkspaceID: "additional-workspace", InstanceID: "additional-instance", Generation: 1}, WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: 42}, fixture.authority)
	if binding != nil || !errors.Is(err, ErrJournalUnavailable) {
		t.Fatalf("unreadable snapshot committed: binding=%v, error=%v", binding, err)
	}
	after, err := os.ReadFile(filepath.Join(path, "bindings.json"))
	if err != nil || !bytes.Equal(raw, after) {
		t.Fatalf("failed transaction replaced readable state: %v", err)
	}
	_ = fixture.registry.Shutdown(context.Background())
	reopened, err := OpenDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatalf("last valid snapshot cannot reopen: %v", err)
	}
	if err := reopened.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
