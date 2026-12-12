package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pentagi/internal/mcptest"
)

func TestInvocation_InvokeMockTool_CommitsIntentAndLinkBeforeDispatchAndRestoresWithoutReplay(t *testing.T) {
	gate := mcptest.NewGate()
	defer gate.Release()
	fixture, deployment, request, path := newInvocationRig(t, mcptest.Options{BeforeResult: gate})
	done := make(chan InvocationOutcome, 1)
	go func() {
		out, _ := deployment.InvokeMockTool(context.Background(), "fixture", fixture.caller, request, func(ctx context.Context) (int64, error) {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			raw, err := os.ReadFile(filepath.Join(path, "bindings.json"))
			var data journalData
			if err != nil || json.Unmarshal(raw, &data) != nil || len(data.Invocations) != 1 || data.Invocations[0].Complete || data.Invocations[0].Outcome != "unknown" || data.Invocations[0].ToolcallID != 0 || fixture.server.Snapshot().Counters.Started != 0 {
				return 0, errors.New("intent missing before native link")
			}
			return 37, nil
		})
		done <- out
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := gate.WaitEntered(ctx); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(path, "bindings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var data journalData
	if err := json.Unmarshal(raw, &data); err != nil || len(data.Invocations) != 1 || data.Invocations[0].ToolcallID != 37 || data.Invocations[0].Complete {
		t.Fatalf("link not durable before HTTP: %v, %s", err, raw)
	}
	duplicate, err := deployment.InvokeMockTool(ctx, "fixture", fixture.caller, request, func(context.Context) (int64, error) { t.Error("duplicate invoked link"); return 0, ErrInvocation })
	if err != nil || !duplicate.Duplicate || duplicate.Outcome != "unknown" || duplicate.ToolcallID != 37 || fixture.server.Snapshot().Counters.Started != 1 {
		t.Fatalf("inflight duplicate = %+v, %v", duplicate, err)
	}
	crashPath := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(crashPath, 0700); err != nil {
		t.Fatal(err)
	}
	for name, bytes := range map[string][]byte{"writer.lock": {}, "bindings.json": raw} {
		if err := os.WriteFile(filepath.Join(crashPath, name), bytes, 0600); err != nil {
			t.Fatal(err)
		}
	}
	document := deploymentDocumentJSON(fixture.config.URL, fixture.config.TokenFile)
	server := document["servers"].([]any)[0].(map[string]any)
	server["connect_timeout_seconds"], server["discovery_timeout_seconds"], server["call_timeout_seconds"] = 2, 1, 5
	server["max_catalog_bytes"], server["max_result_bytes"], server["max_tools"], server["max_pages"] = 4096, 4096, 128, 32
	deploymentScope(document)["approvals"] = []any{map[string]any{"raw_name": "fixture_metadata", "contract_sha256": request.ContractSHA256}}
	restored, err := OpenDeployment(true, writeDeployment(t, document), crashPath, "lab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restored.Shutdown(context.Background()) })
	caller := fixture.caller
	caller.PolicyRevision = 1
	before := fixture.server.Snapshot().Counters.Received
	duplicate, err = restored.InvokeMockTool(ctx, "fixture", caller, request, func(context.Context) (int64, error) { t.Error("restored intent invoked link"); return 0, ErrInvocation })
	if err != nil || !duplicate.Duplicate || duplicate.Outcome != "unknown" || duplicate.ToolcallID != 37 {
		t.Fatalf("restored intent = %+v, %v", duplicate, err)
	}
	request.CallID = "call-dependent"
	out, err := restored.InvokeMockTool(ctx, "fixture", caller, request, func(context.Context) (int64, error) { t.Error("restored owner invoked link"); return 0, ErrInvocation })
	if !errors.Is(err, ErrRecoveryRequired) || out.Outcome != "not_dispatched" || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("restored owner ran: %+v, %v", out, err)
	}
	gate.Release()
	select {
	case out := <-done:
		if out.Outcome != "reply_received" || out.ToolcallID != 37 || !out.JournalConfirmed {
			t.Fatalf("completion = %+v", out)
		}
	case <-ctx.Done():
		t.Fatal("original invocation did not finish")
	}
	if err := deployment.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	completed, err := OpenDeployment(true, writeDeployment(t, document), path, "lab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = completed.Shutdown(context.Background()) })
	request.CallID = "call-durable"
	out, err = completed.InvokeMockTool(ctx, "fixture", caller, request, func(context.Context) (int64, error) {
		t.Error("completed delivery invoked link")
		return 0, ErrInvocation
	})
	if err != nil || !out.Duplicate || out.Outcome != "reply_received" || out.Semantic != "reply" || out.ToolcallID != 37 || fixture.server.Snapshot().Counters.Started != 1 {
		t.Fatalf("completed restoration = %+v, %v", out, err)
	}
}

func TestInvocation_InvokeMockTool_RefusesUnpinnedDescriptorsAndFailedIntentWrites(t *testing.T) {
	for _, kind := range []string{"contract", "catalog", "name", "missing link", "nonloopback", "journal unavailable", "link journal unavailable", "invalid native row"} {
		t.Run(kind, func(t *testing.T) {
			fixture, deployment, request, path := newInvocationRig(t, mcptest.Options{})
			link := func(ctx context.Context) (int64, error) {
				if err := ctx.Err(); err != nil {
					return 0, err
				}
				if kind == "link journal unavailable" {
					if err := os.Rename(path, path+"-offline"); err != nil {
						return 0, err
					}
					return 37, nil
				}
				if kind == "invalid native row" {
					return 0, nil
				}
				t.Error("refused invocation linked a row")
				return 1, nil
			}
			switch kind {
			case "contract":
				request.ContractSHA256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			case "catalog":
				request.CatalogRevision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			case "name":
				request.ModelName = "fixture_metadata"
			case "missing link":
				link = nil
			case "nonloopback":
				fixture.binding.config.URL = "https://example.invalid/mcp"
			case "link journal unavailable":
				defer os.Rename(path+"-offline", path)
			case "journal unavailable":
				if err := os.Rename(path, path+"-offline"); err != nil {
					t.Fatal(err)
				}
				defer os.Rename(path+"-offline", path)
			}
			before := fixture.server.Snapshot().Counters.Received
			out, err := deployment.InvokeMockTool(context.Background(), "fixture", fixture.caller, request, link)
			if err == nil || !errors.Is(err, ErrInvocation) && !errors.Is(err, ErrJournalUnavailable) || out.Outcome != "not_dispatched" || fixture.server.Snapshot().Counters.Received != before {
				t.Fatalf("refused descriptor = %+v, %v", out, err)
			}
		})
	}
}

func TestInvocation_OpenDurableWorkspaceRegistry_RejectsCorruptInvocationMetadata(t *testing.T) {
	fixture, deployment, request, path := newInvocationRig(t, mcptest.Options{})
	if out, err := deployment.InvokeMockTool(context.Background(), "fixture", fixture.caller, request, func(ctx context.Context) (int64, error) { return 37, ctx.Err() }); err != nil || out.Outcome != "reply_received" {
		t.Fatalf("setup = %+v, %v", out, err)
	}
	if err := deployment.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(path, "bindings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var original journalData
	if err := json.Unmarshal(raw, &original); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(*journalData)
	}{
		{"missing binding", func(d *journalData) { d.Invocations[0].BindingID = 999 }},
		{"duplicate identity", func(d *journalData) { d.Invocations = append(d.Invocations, d.Invocations[0]) }},
		{"unlinked reply", func(d *journalData) { d.Invocations[0].ToolcallID = 0 }},
		{"invalid outcome", func(d *journalData) { d.Invocations[0].Outcome = "success" }},
		{"incomplete reply", func(d *journalData) { d.Invocations[0].Complete = false }},
		{"invalid semantic", func(d *journalData) { d.Invocations[0].Semantic = "verified_analysis" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := original
			data.Invocations = append([]invocationRecord(nil), original.Invocations...)
			tc.edit(&data)
			bytes, err := json.Marshal(data)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(path, "bindings.json"), bytes, 0600); err != nil {
				t.Fatal(err)
			}
			registry, err := OpenDurableWorkspaceRegistry(path)
			if registry != nil {
				_ = registry.Shutdown(context.Background())
			}
			if !errors.Is(err, ErrJournalCorrupt) {
				t.Fatalf("corrupt ledger accepted: %v", err)
			}
		})
	}
}

func TestInvocation_InvokeMockTool_RechecksREAProfileBeforeDurableLinkAndDispatch(t *testing.T) {
	for _, fault := range []string{"normal", "schema", "identity", "budget"} {
		t.Run(fault, func(t *testing.T) {
			d, _, caller, peer, tool, revision := newREAQualificationRig(t, fault)
			linked := false
			out, err := d.InvokeMockTool(context.Background(), "fixture", caller, InvocationRequest{CallID: "call-rea-profile", ModelName: tool.ModelName, ContractSHA256: tool.ContractSHA256, CatalogRevision: revision, Arguments: json.RawMessage(`{}`)}, func(ctx context.Context) (int64, error) { linked = true; return 37, ctx.Err() })
			calls := 0
			for _, request := range peer.snapshot() {
				if request.Method == "tools/call" {
					calls++
				}
			}
			if fault == "normal" {
				if err != nil || out.Outcome != ReplyReceived || !linked || calls != 1 {
					t.Fatalf("valid invocation: %+v %v linked=%t calls=%d", out, err, linked, calls)
				}
			} else if !errors.Is(err, ErrInvocation) || out.Outcome != NotDispatched || linked || calls != 0 {
				t.Fatalf("invalid invocation %s: %+v %v linked=%t calls=%d", fault, out, err, linked, calls)
			}
		})
	}
}

func TestInvocation_InvokeMockTool_DeniesRealLabBeforeIntentOrLink(t *testing.T) {
	d, _, caller, peer, tool, revision := newREAQualificationRig(t, "normal")
	d.entries["fixture"].binding.mu.Lock()
	d.entries["fixture"].binding.disclosure = REALabProfile
	d.entries["fixture"].binding.mu.Unlock()
	linked := false
	result, err := d.InvokeMockTool(context.Background(), "fixture", caller, InvocationRequest{CallID: "call_real_lab_denied", ModelName: tool.ModelName, ContractSHA256: tool.ContractSHA256, CatalogRevision: revision, Arguments: json.RawMessage(`{}`)}, func(ctx context.Context) (int64, error) { linked = true; return 1, ctx.Err() })
	if !errors.Is(err, ErrInvocation) || result.Outcome != NotDispatched || linked {
		t.Fatalf("mock entry admitted lab: %+v %v linked=%v", result, err, linked)
	}
	for _, request := range peer.snapshot() {
		if request.Method == "tools/call" {
			t.Fatal("mock entry dispatched real lab")
		}
	}
}
