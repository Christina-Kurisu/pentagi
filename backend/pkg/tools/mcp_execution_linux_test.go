package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pentagi/internal/mcptest"
	"pentagi/pkg/mcp"
	"pentagi/pkg/mcp/disclosure"
)

func TestMCPExecution_Execute_PersistsTypedOutcomesWithoutReplayOrRawSinks(t *testing.T) {
	for _, tc := range []struct{ name, result, fault, outcome, semantic string }{
		{"reply", "metadata", "none", "reply_received", "reply"},
		{"tool error", "tool-error", "none", "reply_received", "tool_error"},
		{"rpc error", "metadata", "rpc-error", "reply_received", "rpc_error"},
		{"disconnect", "metadata", "disconnect", "unknown", "unresolved"},
		{"malformed", "metadata", "malformed-json", "unknown", "unresolved"},
		{"cancelled", "metadata", "none", "unknown", "unresolved"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := mcptest.Options{Result: tc.result, Fault: tc.fault}
			var gate *mcptest.Gate
			if tc.name == "cancelled" {
				gate = mcptest.NewGate()
				opts.BeforeResult = gate
				defer gate.Release()
			}
			rig := newMCPPreviewRig(t, opts)
			cfg := MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller, MockExecution: true}
			executor, err := rig.fte.GetCustomExecutor(CustomExecutorConfig{MCPPreview: &cfg})
			if err != nil {
				t.Fatal(err)
			}
			cfg.MockExecution = false
			ctx := context.Background()
			var cancelled chan error
			if gate != nil {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				defer cancel()
				cancelled = make(chan error, 1)
				go func() {
					wait, stop := context.WithTimeout(context.Background(), 5*time.Second)
					defer stop()
					err := gate.WaitEntered(wait)
					cancel()
					cancelled <- err
				}()
			}
			response, err := executor.Execute(ctx, 0, "call-once", rig.tool.ModelName, "PRIVATE_SENTINEL", "PRIVATE_SENTINEL", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			if cancelled != nil {
				select {
				case waitErr := <-cancelled:
					if waitErr != nil {
						t.Fatal(waitErr)
					}
				case <-time.After(6 * time.Second):
					t.Fatal("cancellation observer did not finish")
				}
			}
			var terminal *MCPExecutionError
			if !errors.As(err, &terminal) || string(terminal.Disposition.Outcome) != tc.outcome || terminal.Disposition.Semantic != tc.semantic || !terminal.Disposition.JournalConfirmed || !terminal.NativeLogConfirmed || terminal.Disposition.ToolcallID != 1 || terminal.Disposition.Duplicate {
				t.Fatalf("terminal = %s, %v", response, err)
			}
			if strings.Contains(response, "PRIVATE_SENTINEL") || strings.Contains(response, "synthetic-x64-001") || rig.messages.puts != 0 || rig.log.puts != 1 || len(rig.log.args) != 1 || string(rig.log.args[0]) != `{}` || rig.server.Snapshot().Counters.Started != 1 {
				t.Fatal("remote data escaped the status-only path or dispatch count changed")
			}
			if tc.semantic == "reply" {
				if len(rig.log.success) != 1 || len(rig.log.failed) != 0 {
					t.Fatal("known reply has incorrect native status")
				}
			} else if len(rig.log.failed) != 1 || len(rig.log.success) != 0 {
				t.Fatal("tool/RPC error or unknown work appeared as a successful native log")
			}
			raw, err := os.ReadFile(filepath.Join(rig.state, "bindings.json"))
			if err != nil {
				t.Fatal(err)
			}
			var snapshot struct {
				Invocations []struct {
					CallID     string `json:"call_id"`
					ToolcallID int64  `json:"toolcall_id"`
					Complete   bool   `json:"complete"`
					Outcome    string `json:"outcome"`
					Semantic   string `json:"semantic"`
				} `json:"invocations"`
			}
			if err := json.Unmarshal(raw, &snapshot); err != nil || len(snapshot.Invocations) != 1 {
				t.Fatalf("ledger = %s, %v", raw, err)
			}
			stored := snapshot.Invocations[0]
			if stored.CallID != "call-once" || stored.ToolcallID != 1 || !stored.Complete || stored.Outcome != tc.outcome || stored.Semantic != tc.semantic || strings.Contains(string(raw), "synthetic-x64-001") {
				t.Fatalf("stored = %+v", stored)
			}
			before := rig.server.Snapshot().Counters.Received
			_, err = executor.Execute(context.Background(), 0, "call-once", rig.tool.ModelName, "", "", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			if !errors.As(err, &terminal) || !terminal.Disposition.Duplicate || string(terminal.Disposition.Outcome) != tc.outcome || rig.server.Snapshot().Counters.Received != before || rig.log.puts != 1 {
				t.Fatalf("duplicate resent: %+v, %v", terminal, err)
			}
			_, err = executor.Execute(context.Background(), 0, "call-once", rig.tool.ModelName, "", "", json.RawMessage(`{"fixture_id":"changed"}`))
			if !errors.As(err, &terminal) || terminal.Disposition.Outcome != "not_dispatched" || rig.server.Snapshot().Counters.Received != before {
				t.Fatal("changed duplicate ran")
			}
			if tc.outcome == "unknown" {
				_, err = executor.Execute(context.Background(), 0, "call-dependent", rig.tool.ModelName, "", "", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
				if !errors.As(err, &terminal) || terminal.Disposition.Outcome != "not_dispatched" || rig.log.puts != 1 || rig.server.Snapshot().Counters.Received != before {
					t.Fatal("unresolved work admitted a dependent call")
				}
			}
		})
	}
}

func TestMCPExecution_Execute_PreservesKnownReplyWhenPersistenceFails(t *testing.T) {
	for _, journalFailure := range []bool{false, true} {
		t.Run(map[bool]string{false: "native log", true: "journal"}[journalFailure], func(t *testing.T) {
			gate := mcptest.NewGate()
			defer gate.Release()
			rig := newMCPPreviewRig(t, mcptest.Options{BeforeWrite: gate})
			if !journalFailure {
				rig.log.successErr = errors.New("write unavailable")
			}
			executor, err := rig.fte.GetCustomExecutor(CustomExecutorConfig{MCPPreview: &MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller, MockExecution: true}})
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := executor.Execute(context.Background(), 0, "call-persist", rig.tool.ModelName, "", "", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
				done <- err
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := gate.WaitEntered(ctx); err != nil {
				t.Fatal(err)
			}
			if journalFailure {
				if err := os.Rename(rig.state, rig.state+"-offline"); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := os.Rename(rig.state+"-offline", rig.state); err != nil {
						t.Error(err)
					}
				}()
			}
			gate.Release()
			select {
			case err = <-done:
			case <-ctx.Done():
				t.Fatal("invocation did not settle")
			}
			var terminal *MCPExecutionError
			if !errors.As(err, &terminal) || terminal.Disposition.Outcome != "reply_received" || terminal.Disposition.Semantic != "reply" || terminal.Disposition.JournalConfirmed == journalFailure || !journalFailure && terminal.NativeLogConfirmed || rig.server.Snapshot().Counters.Started != 1 {
				t.Fatalf("known reply lost = %+v, %v", terminal, err)
			}
			_, err = executor.Execute(context.Background(), 0, "call-persist", rig.tool.ModelName, "", "", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			if !errors.As(err, &terminal) || rig.server.Snapshot().Counters.Started != 1 || rig.log.puts != 1 {
				t.Fatal("failed persistence replayed a call")
			}
		})
	}
}

func TestMCPExecution_Execute_BlocksWithoutDurableNativeLink(t *testing.T) {
	for _, tc := range []string{"log refused", "cancelled", "stale policy", "bad arguments", "empty identity"} {
		t.Run(tc, func(t *testing.T) {
			rig := newMCPPreviewRig(t)
			executor, err := rig.fte.GetCustomExecutor(CustomExecutorConfig{MCPPreview: &MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller, MockExecution: true}})
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			args, id := json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`), "call-denied"
			switch tc {
			case "log refused":
				rig.log.putErr = errors.New("write unavailable")
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "stale policy":
				if _, err := rig.deployment.ReplacePolicy("fixture", 2, mcp.AuthorizationPolicy{}); err != nil {
					t.Fatal(err)
				}
			case "bad arguments":
				args = json.RawMessage(`[]`)
			case "empty identity":
				id = ""
			}
			_, err = executor.Execute(ctx, 0, id, rig.tool.ModelName, "", "PRIVATE_SENTINEL", args)
			var terminal *MCPExecutionError
			if !errors.As(err, &terminal) || terminal.Disposition.Outcome != "not_dispatched" || rig.server.Snapshot().Counters.Started != 0 || rig.messages.puts != 0 {
				t.Fatalf("local refusal = %+v, %v", terminal, err)
			}
		})
	}
}

func TestMCPExecution_Execute_DisclosesOnlyToExplicitDestinationsAndPreservesOriginalResult(t *testing.T) {
	for _, tc := range []struct {
		name, profile, result, fault         string
		share, model, wantBody, failOperator bool
	}{
		{"operator default", "operator_only", "disclosure", "none", false, false, false, false},
		{"local metadata only", "local_mock", "disclosure", "none", false, true, false, false},
		{"local model opt in", "local_mock", "disclosure", "none", true, true, true, false},
		{"operator entry cannot publish to model", "local_mock", "disclosure", "none", true, false, false, false},
		{"text only error", "local_mock", "tool-error", "none", true, true, true, false},
		{"operator callback failure", "local_mock", "disclosure", "none", true, true, true, true},
		{"unknown has no fabricated result", "local_mock", "disclosure", "disconnect", true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newMCPRig(t, tc.profile, mcptest.Options{Result: tc.result, Fault: tc.fault})
			deliveries := 0
			var operator json.RawMessage
			executor, err := rig.fte.GetCustomExecutor(CustomExecutorConfig{Builtin: []string{"done"}, MCPPreview: &MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller, MockExecution: true, ShareResults: tc.share, OperatorResult: func(ctx context.Context, raw json.RawMessage) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				deliveries++
				operator = append(json.RawMessage(nil), raw...)
				raw[0] = '!'
				if tc.failOperator {
					return errors.New("MCP_PRIVATE_CALLBACK_ERROR")
				}
				return nil
			}}})
			if err != nil {
				t.Fatal(err)
			}
			policy, _ := executor.(interface {
				MCPDisclosure() (disclosure.Policy, bool)
			}).MCPDisclosure()
			ctx := disclosure.Restrict(context.Background(), policy, tc.model)
			response, err := executor.Execute(ctx, 0, "call-disclosure", rig.tool.ModelName, "PRIVATE_OBSERVATION", "PRIVATE_THINKING", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			var terminal *MCPExecutionError
			if !errors.As(err, &terminal) {
				t.Fatalf("nonterminal result: %v", err)
			}
			var data struct {
				Status      string          `json:"status"`
				Observation json.RawMessage `json:"observation"`
				Operator    *bool           `json:"operator_result_confirmed"`
			}
			if err := json.Unmarshal([]byte(response), &data); err != nil {
				t.Fatal(err)
			}
			if (len(data.Observation) > 0) != tc.wantBody {
				t.Fatalf("unexpected model body: %s", response)
			}
			if tc.fault == "disconnect" {
				if deliveries != 0 || len(operator) != 0 || terminal.Disposition.Outcome != "unknown" {
					t.Fatal("unknown operation fabricated an observation")
				}
			} else {
				if deliveries != 1 || data.Operator == nil || *data.Operator == tc.failOperator || terminal.Disposition.Outcome != "reply_received" {
					t.Fatalf("operator acknowledgment changed delivery truth: %s", response)
				}
				var envelope struct {
					Version   int             `json:"version"`
					Untrusted bool            `json:"untrusted"`
					RawName   string          `json:"raw_name"`
					Result    json.RawMessage `json:"result"`
					Omissions []string        `json:"omissions"`
				}
				if err := json.Unmarshal(operator, &envelope); err != nil || envelope.Version != 1 || !envelope.Untrusted || envelope.RawName != "fixture_metadata" || len(envelope.Omissions) != 2 {
					t.Fatalf("untruthful envelope: %s, %v", operator, err)
				}
				if tc.wantBody && string(operator) != string(data.Observation) {
					t.Fatal("operator mutation changed model copy")
				}
				var result struct {
					Content []struct {
						Text string `json:"text"`
					} `json:"content"`
					IsError    bool `json:"isError"`
					Structured struct {
						Evidence  string      `json:"evidence_id"`
						Parent    string      `json:"parent_id"`
						Partial   bool        `json:"partial"`
						Omissions []string    `json:"omissions"`
						Address   json.Number `json:"address"`
					} `json:"structuredContent"`
					Meta map[string]string `json:"_meta"`
				}
				if err := json.Unmarshal(envelope.Result, &result); err != nil {
					t.Fatal(err)
				}
				if tc.result == "tool-error" {
					if !result.IsError || len(result.Content) != 1 || result.Content[0].Text != "Synthetic capability unavailable." || terminal.Disposition.Semantic != "tool_error" || len(rig.log.failed) != 1 {
						t.Fatal("text-only tool error turned into success")
					}
				} else if result.Structured.Evidence != "synthetic:evidence-original-7" || result.Structured.Parent != "synthetic:evidence-parent-3" || !result.Structured.Partial || len(result.Structured.Omissions) != 1 || result.Structured.Omissions[0] != "symbols unavailable" || result.Structured.Address != "18446744073709551615" || result.Meta["provenance"] != "MCP_PRIVATE_META_8D12" {
					t.Fatalf("original result/provenance was rewritten: %s", envelope.Result)
				}
			}
			for _, value := range append(append([]string{}, rig.log.success...), rig.log.failed...) {
				if strings.Contains(value, "MCP_PRIVATE_") {
					t.Fatal("raw result reached native tool log")
				}
			}
			raw, err := os.ReadFile(filepath.Join(rig.state, "bindings.json"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "MCP_PRIVATE_") || rig.messages.puts != 0 || rig.server.Snapshot().Counters.Started != 1 || rig.log.puts != 1 {
				t.Fatal("raw result escaped durable metadata path")
			}
			native, err := executor.Execute(ctx, 0, "call-native-private", "done", "done", "", json.RawMessage(`{"message":"MCP_PRIVATE_DERIVED_1A92"}`))
			if err != nil || native != `{"status":"blocked","outcome":"not_dispatched","reason":"mcp_disclosure_native_tool_denied"}` || rig.log.puts != 1 {
				t.Fatal("native tool bypassed disclosure policy")
			}
			_, _ = executor.Execute(ctx, 0, "call-disclosure", rig.tool.ModelName, "", "", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			wantDeliveries := 1
			if tc.fault == "disconnect" {
				wantDeliveries = 0
			}
			if deliveries != wantDeliveries || rig.server.Snapshot().Counters.Started != 1 {
				t.Fatal("duplicate replayed publication or execution")
			}
		})
	}
}
