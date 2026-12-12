package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pentagi/internal/mcptest"
	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/graph/subscriptions"
	"pentagi/pkg/mcp"
)

func TestMCP_Run_UsesOwnedNativePipelineAndRetainsOneIdempotentResult(t *testing.T) {
	rig := newMCPRuntimeRig(t, mcptest.Options{Result: "disclosure"})
	if err := rig.runtime.Run(context.Background(), 7, 41, rig.action); err != nil {
		t.Fatal(err)
	}
	if err := rig.runtime.Run(context.Background(), 7, 41, rig.action); err != nil {
		t.Fatal(err)
	}
	state, err := rig.runtime.State(context.Background(), 7, 41)
	if err != nil || state.Readiness != "mock_ready" || len(state.LogStates) != 1 || state.LogStates[0].NativeLog != "consistent" || !state.LogStates[0].ResultRetained || state.NativeReadiness != "unverified" {
		t.Fatalf("state=%+v, %v", state, err)
	}
	raw, err := rig.runtime.Result(context.Background(), 7, 41, state.LogStates[0].CallID, 1)
	if err != nil || !strings.Contains(string(raw), "MCP_PRIVATE_RESULT_9F31") || !strings.Contains(string(raw), "18446744073709551615") {
		t.Fatalf("result=%s, %v", raw, err)
	}
	if rig.server.Snapshot().Counters.Started != 1 || len(rig.db.rows) != 1 {
		t.Fatal("repeated operator request replayed work")
	}
	for _, row := range rig.db.rows {
		if string(row.Args) != "{}" || strings.Contains(row.Result, "MCP_PRIVATE_") {
			t.Fatal("native log contains private output")
		}
	}
	before := rig.server.Snapshot().Counters.Received
	for _, tc := range []struct{ user, flow int64 }{{8, 41}, {7, 42}} {
		if _, err := rig.runtime.State(context.Background(), tc.user, tc.flow); !errors.Is(err, ErrMCPDenied) {
			t.Fatalf("foreign read: %v", err)
		}
		if err := rig.runtime.Halt(context.Background(), tc.user, tc.flow, 1); !errors.Is(err, ErrMCPDenied) {
			t.Fatalf("foreign halt: %v", err)
		}
	}
	stale := rig.action
	stale.Generation = 2
	stale.RequestID = "a8b1ec7d-b804-4d7c-9d50-e6990add3687"
	if err := rig.runtime.Run(context.Background(), 7, 41, stale); !errors.Is(err, ErrMCPDenied) {
		t.Fatalf("stale run: %v", err)
	}
	if rig.server.Snapshot().Counters.Received != before {
		t.Fatal("foreign/stale request dispatched")
	}
	if err := rig.runtime.Halt(context.Background(), 7, 41, 1); err != nil {
		t.Fatal(err)
	}
	if err := rig.runtime.Run(context.Background(), 7, 41, rig.action); !errors.Is(err, ErrMCPNotReady) {
		t.Fatalf("halt replayed: %v", err)
	}
}

func TestMCP_Run_SealsAfterPrivatePublicationFailureWithoutLosingKnownReply(t *testing.T) {
	rig := newMCPRuntimeRig(t, mcptest.Options{Result: "disclosure"})
	rig.db.afterFinish = func() {
		if err := os.Mkdir(filepath.Join(rig.state, "results"), 0755); err != nil {
			t.Error(err)
		}
	}
	if err := rig.runtime.Run(context.Background(), 7, 41, rig.action); !errors.Is(err, ErrMCPNotReady) {
		t.Fatalf("publication failure: %v", err)
	}
	state, err := rig.runtime.State(context.Background(), 7, 41)
	if err != nil || !state.HaltRequested || len(state.Invocations) != 1 || state.Invocations[0].Outcome != "reply_received" || !state.Invocations[0].Complete || state.Invocations[0].ResultRetained {
		t.Fatalf("publication state=%+v, %v", state, err)
	}
	if _, err := rig.runtime.Result(context.Background(), 7, 41, state.Invocations[0].CallID, 1); !errors.Is(err, ErrMCPNotReady) {
		t.Fatalf("unretained result served: %v", err)
	}
	if err := rig.runtime.Run(context.Background(), 7, 41, rig.action); !errors.Is(err, ErrMCPNotReady) {
		t.Fatalf("sealed publication replay: %v", err)
	}
	if rig.server.Snapshot().Counters.Started != 1 {
		t.Fatal("publication failure replayed work")
	}
}

func TestMCP_Halt_SealsInFlightWorkWithoutClaimingNativeCancellation(t *testing.T) {
	gate := mcptest.NewGate()
	defer gate.Release()
	rig := newMCPRuntimeRig(t, mcptest.Options{BeforeResult: gate, Fault: "late-completion"})
	done := make(chan error, 1)
	go func() { done <- rig.runtime.Run(context.Background(), 7, 41, rig.action) }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// late-completion waits for caller cancellation before reaching the result gate.
	for {
		state, err := rig.runtime.State(ctx, 7, 41)
		if err != nil {
			t.Fatal(err)
		}
		if len(state.Invocations) > 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("invocation intent was not recorded")
		case <-time.After(5 * time.Millisecond):
		}
	}
	for rig.server.Snapshot().Counters.Started != 1 {
		select {
		case <-ctx.Done():
			t.Fatal("native mock operation did not start")
		case <-time.After(5 * time.Millisecond):
		}
	}
	if _, err := rig.deployment.ReplacePolicy("fixture", 2, mcp.AuthorizationPolicy{}); err != nil {
		t.Fatal(err)
	}
	if err := rig.runtime.Halt(ctx, 7, 41, 1); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("local run was not stopped")
	}
	state, err := rig.runtime.State(ctx, 7, 41)
	if err != nil || !state.HaltRequested || state.NativeCancellation != "unconfirmed" || state.NativeReadiness != "unverified" || !state.CleanupRequired {
		t.Fatalf("halt truth=%+v, %v", state, err)
	}
	if rig.server.Snapshot().Counters.Started != 1 {
		t.Fatal("halt/revocation replayed work")
	}
}

func TestMCP_Reconcile_RepairsOnlyMatchingSealedNativeLogs(t *testing.T) {
	rig := newMCPRuntimeRig(t, mcptest.Options{})
	rig.db.failFinish = true
	if err := rig.runtime.Run(context.Background(), 7, 41, rig.action); err != nil {
		t.Fatal(err)
	}
	state, err := rig.runtime.State(context.Background(), 7, 41)
	if err != nil || len(state.LogStates) != 1 || state.LogStates[0].NativeLog != "running" {
		t.Fatalf("missing failed-write state: %+v, %v", state, err)
	}
	rig.db.failFinish = false
	if err := rig.runtime.Reconcile(context.Background(), 7, 41, rig.action); !errors.Is(err, ErrMCPNotReady) {
		t.Fatalf("unsealed repair: %v", err)
	}
	if err := rig.runtime.Halt(context.Background(), 7, 41, 1); err != nil {
		t.Fatal(err)
	}
	rig.db.failFinish = false
	rig.db.foreign = true
	if err := rig.runtime.Reconcile(context.Background(), 7, 41, rig.action); !errors.Is(err, ErrMCPNotReady) {
		t.Fatalf("foreign native row accepted: %v", err)
	}
	rig.db.foreign = false
	if err := rig.runtime.Reconcile(context.Background(), 7, 41, rig.action); err != nil {
		t.Fatal(err)
	}
	state, err = rig.runtime.State(context.Background(), 7, 41)
	if err != nil || state.LogStates[0].NativeLog != "consistent" || rig.server.Snapshot().Counters.Started != 1 {
		t.Fatalf("repaired state=%+v, %v", state, err)
	}
	rig.db.mu.Lock()
	row := rig.db.rows[1]
	row.Result = `{"outcome":"unknown","semantic":"unresolved","toolcall_id":1}`
	row.Status = database.ToolcallStatusFailed
	rig.db.rows[1] = row
	before := rig.db.writes
	rig.db.mu.Unlock()
	if err := rig.runtime.Reconcile(context.Background(), 7, 41, rig.action); err != nil {
		t.Fatal(err)
	}
	if rig.db.writes != before {
		t.Fatal("conflicting known native result was overwritten")
	}
}

func TestMCP_Investigate_PublishesAnOwnedAttributableReportWithoutReplaying(t *testing.T) {
	for _, tc := range []struct{ result, status string }{{"metadata", "completed"}, {"disclosure", "partial"}, {"summary", "summary"}, {"tool-error", "tool_error"}} {
		t.Run(tc.result, func(t *testing.T) {
			rig := newMCPRuntimeRig(t, mcptest.Options{Result: tc.result})
			if err := rig.runtime.Investigate(context.Background(), 7, 41, rig.action); err != nil {
				t.Fatal(err)
			}
			state, err := rig.runtime.State(context.Background(), 7, 41)
			if err != nil || len(state.Invocations) != 1 || !state.Invocations[0].ResultRetained || len(state.LogStates) != 1 || state.LogStates[0].NativeLog != "consistent" {
				t.Fatalf("state=%+v, %v", state, err)
			}
			id := state.Invocations[0].CallID
			raw, err := rig.runtime.Result(context.Background(), 7, 41, id, 1)
			if err != nil {
				t.Fatal(err)
			}
			var artifact struct {
				Report struct {
					Status, Workflow, Scope string
					CallID                  string `json:"call_id"`
					Untrusted               bool
					NativeVerified          bool            `json:"native_verified"`
					ResultSHA256            string          `json:"canonical_result_sha256"`
					Fixture                 json.RawMessage `json:"observed_fixture"`
					Text                    []string        `json:"literal_text"`
				} `json:"workflow_report"`
				Result json.RawMessage `json:"result"`
				CallID string          `json:"call_id"`
				Digest string          `json:"canonical_result_sha256"`
			}
			if err := json.Unmarshal(raw, &artifact); err != nil {
				t.Fatal(err)
			}
			if artifact.Report.Status != tc.status || artifact.Report.Workflow != "mock-investigation-v1" || artifact.Report.Scope != "synthetic-fixture-only" || !artifact.Report.Untrusted || artifact.Report.NativeVerified || artifact.Report.CallID != id || artifact.CallID != id || artifact.Report.ResultSHA256 != artifact.Digest || len(artifact.Report.Text) != 1 {
				t.Fatalf("report=%s", raw)
			}
			if tc.result == "metadata" && (!strings.Contains(string(artifact.Report.Fixture), `"bytes":61`) || !strings.Contains(string(artifact.Report.Fixture), "synthetic-x64-001")) {
				t.Fatalf("literal fixture missing: %s", raw)
			}
			if tc.result != "metadata" && len(artifact.Report.Fixture) != 0 {
				t.Fatal("limited reply became full fixture")
			}
			if tc.result == "disclosure" && (!strings.Contains(string(raw), "synthetic:evidence-original-7") || !strings.Contains(string(raw), "synthetic:evidence-parent-3") || !strings.Contains(string(raw), "18446744073709551615")) {
				t.Fatalf("opaque provenance changed: %s", raw)
			}
			if err := rig.runtime.Investigate(context.Background(), 7, 41, rig.action); err != nil {
				t.Fatal(err)
			}
			repeat, err := rig.runtime.Result(context.Background(), 7, 41, id, 1)
			if err != nil || string(raw) != string(repeat) || rig.server.Snapshot().Counters.Started != 1 {
				t.Fatal("report retrieval/repeated request changed observation")
			}
			if _, err := rig.runtime.Result(context.Background(), 8, 41, id, 1); !errors.Is(err, ErrMCPDenied) {
				t.Fatalf("foreign report read: %v", err)
			}
			for _, row := range rig.db.rows {
				if string(row.Args) != "{}" || strings.Contains(row.Result, "workflow_report") || strings.Contains(row.Result, "MCP_PRIVATE_") {
					t.Fatal("private report entered native database logs")
				}
			}
			if tc.result == "metadata" {
				if err := rig.runtime.Run(context.Background(), 7, 41, rig.action); err != nil {
					t.Fatal(err)
				}
				if rig.server.Snapshot().Counters.Started != 2 {
					t.Fatal("different action shared an invocation key")
				}
				if err := rig.deployment.Shutdown(context.Background()); err != nil {
					t.Fatal(err)
				}
				restored, err := mcp.OpenDeployment(true, filepath.Join(filepath.Dir(rig.state), "deployment.json"), rig.state, "lab")
				if err != nil {
					t.Fatal(err)
				}
				defer restored.Shutdown(context.Background())
				runtime := NewMCPRuntime(rig.db, &config.Config{TenantID: "lab"}, subscriptions.NewSubscriptionsController(), restored)
				stored, err := runtime.Result(context.Background(), 7, 41, id, 1)
				if err != nil || string(stored) != string(raw) || rig.server.Snapshot().Counters.Started != 2 {
					t.Fatalf("restart changed report or replayed: %v", err)
				}
			}
		})
	}
}

func TestMCP_Investigate_KeepsFaultsUnknownAndDenialsUndispatched(t *testing.T) {
	for _, name := range []string{"disconnect", "malformed-json", "missing-content", "rpc-error", "unapproved", "stale generation", "stale policy", "foreign owner", "cancelled", "cancel after observation", "publication failure"} {
		t.Run(name, func(t *testing.T) {
			options := mcptest.Options{}
			if name == "disconnect" || name == "malformed-json" || name == "missing-content" || name == "rpc-error" {
				options.Fault = name
			}
			rig := newMCPRuntimeRig(t, options)
			action := rig.action
			ctx := context.Background()
			user := int64(7)
			wantStarted := int64(1)
			switch name {
			case "unapproved":
				revision, err := rig.deployment.ReplacePolicy("fixture", 2, mcp.AuthorizationPolicy{Enabled: true})
				if err != nil {
					t.Fatal(err)
				}
				action.PolicyRevision = revision
				wantStarted = 0
			case "stale generation":
				action.Generation = 2
				wantStarted = 0
			case "stale policy":
				action.PolicyRevision = 1
				wantStarted = 0
			case "foreign owner":
				user = 8
				wantStarted = 0
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				wantStarted = 0
			case "cancel after observation":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				defer cancel()
				rig.db.afterFinish = cancel
			case "publication failure":
				rig.db.afterFinish = func() {
					if err := os.Mkdir(filepath.Join(rig.state, "results"), 0755); err != nil {
						t.Error(err)
					}
				}
			}
			err := rig.runtime.Investigate(ctx, user, 41, action)
			if wantStarted == 0 || name == "publication failure" || name == "cancel after observation" {
				if !errors.Is(err, ErrMCPDenied) && !errors.Is(err, ErrMCPNotReady) {
					t.Fatalf("denied investigation: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if int64(rig.server.Snapshot().Counters.Started) != wantStarted {
				t.Fatalf("started=%d want=%d", rig.server.Snapshot().Counters.Started, wantStarted)
			}
			state, err := rig.runtime.State(context.Background(), 7, 41)
			if err != nil {
				t.Fatal(err)
			}
			if wantStarted == 0 {
				if len(state.Invocations) != 0 {
					t.Fatal("denied invocation created intent")
				}
				return
			}
			if name == "cancel after observation" {
				if len(state.Invocations) != 1 || !state.Invocations[0].ResultRetained || state.Invocations[0].Outcome != "reply_received" || !state.HaltRequested {
					t.Fatalf("cancel lost observation: %+v", state)
				}
				raw, err := rig.runtime.Result(context.Background(), 7, 41, state.Invocations[0].CallID, 1)
				if err != nil || !strings.Contains(string(raw), "synthetic-x64-001") || strings.Contains(string(raw), "workflow_report") {
					t.Fatalf("cancelled report=%s, %v", raw, err)
				}
				if err := rig.runtime.Investigate(context.Background(), 7, 41, action); !errors.Is(err, ErrMCPNotReady) {
					t.Fatalf("cancelled replay=%v", err)
				}
				if rig.server.Snapshot().Counters.Started != 1 {
					t.Fatal("cancellation replayed work")
				}
				return
			}
			if len(state.Invocations) != 1 || state.Invocations[0].ResultRetained {
				t.Fatalf("fabricated report: %+v", state)
			}
			wantOutcome := "unknown"
			if name == "rpc-error" || name == "publication failure" {
				wantOutcome = "reply_received"
			}
			if string(state.Invocations[0].Outcome) != wantOutcome {
				t.Fatalf("outcome=%s want=%s", state.Invocations[0].Outcome, wantOutcome)
			}
			if wantOutcome == "unknown" && (!state.UnknownWork || state.Readiness != "recovery_required") {
				t.Fatalf("unknown work admitted: %+v", state)
			}
			if name == "publication failure" && !state.HaltRequested {
				t.Fatal("publication failure did not seal admission")
			}
			if _, err := rig.runtime.Result(context.Background(), 7, 41, state.Invocations[0].CallID, 1); !errors.Is(err, ErrMCPNotReady) {
				t.Fatalf("unobserved result served: %v", err)
			}
			if name != "rpc-error" {
				if err := rig.runtime.Investigate(context.Background(), 7, 41, action); !errors.Is(err, ErrMCPNotReady) {
					t.Fatalf("blocked replay=%v", err)
				}
			}
			if rig.server.Snapshot().Counters.Started != 1 {
				t.Fatal("fault caused replay")
			}
		})
	}
}

func TestMCP_Run_RefusesKnownUnavailableArtifactStorageBeforeDispatch(t *testing.T) {
	for _, name := range []string{"insecure", "unwritable", "entry capacity", "byte capacity", "unexpected entry"} {
		t.Run(name, func(t *testing.T) {
			rig := newMCPRuntimeRig(t, mcptest.Options{})
			dir := filepath.Join(rig.state, "results")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "insecure":
				if err := os.Chmod(dir, 0755); err != nil {
					t.Fatal(err)
				}
			case "unwritable":
				if err := os.Chmod(dir, 0500); err != nil {
					t.Fatal(err)
				}
				defer os.Chmod(dir, 0700)
			case "entry capacity":
				for i := 0; i < 128; i++ {
					if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("result-%03d", i)), nil, 0600); err != nil {
						t.Fatal(err)
					}
				}
			case "byte capacity":
				file, err := os.OpenFile(filepath.Join(dir, "result-orphan"), os.O_CREATE|os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				err = file.Truncate(32505856)
				file.Close()
				if err != nil {
					t.Fatal(err)
				}
			case "unexpected entry":
				if err := os.WriteFile(filepath.Join(dir, "unexpected"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			state, err := rig.runtime.State(context.Background(), 7, 41)
			if err != nil || state.StorageAvailable || state.Readiness != "storage_unavailable" {
				t.Fatalf("storage state=%+v err=%v", state, err)
			}
			if err := rig.runtime.Run(context.Background(), 7, 41, rig.action); !errors.Is(err, ErrMCPNotReady) {
				t.Fatalf("storage admission=%v", err)
			}
			if rig.server.Snapshot().Counters.Started != 0 || len(rig.db.rows) != 0 {
				t.Fatal("known unavailable storage dispatched work")
			}
		})
	}
}
