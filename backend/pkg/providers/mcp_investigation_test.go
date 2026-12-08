package providers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"pentagi/internal/mcptest"
	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/tools"

	"github.com/vxcontrol/langchaingo/llms"
)

type investigationDB struct{ database.Querier }

func (d *investigationDB) GetFlowTasks(ctx context.Context, _ int64) ([]database.Task, error) {
	return nil, ctx.Err()
}

type investigationExecutor struct {
	tools.ContextToolsExecutor
	definitions []llms.Tool
	response    string
	calls       int
	policy      disclosure.Policy
}

func (e *investigationExecutor) MCPDisclosure() (disclosure.Policy, bool) { return e.policy, true }
func (e *investigationExecutor) Tools() []llms.Tool                       { return e.definitions }
func (e *investigationExecutor) IsBarrierFunction(string) bool            { return false }
func (e *investigationExecutor) Execute(ctx context.Context, _ int64, id, name, _, _ string, args json.RawMessage) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if id != "call-investigate" || name != "mcp_fixture_metadata" || string(args) != `{"fixture_id":"synthetic-x64-001"}` {
		return "", errors.New("unexpected scripted call")
	}
	e.calls++
	return e.response, nil
}
func newInvestigationExecutor(t *testing.T, result string) (*investigationExecutor, tools.MCPToolMetadata, json.RawMessage) {
	t.Helper()
	corpus, err := mcptest.DefaultCorpus()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := corpus.Read(result)
	if err != nil {
		t.Fatal(err)
	}
	var compact json.RawMessage
	var value map[string]json.RawMessage
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	compact, err = json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(compact)
	metadata := tools.MCPToolMetadata{Server: "fixture", RawName: "fixture_metadata", ModelName: "mcp_fixture_metadata", ContractSHA256: strings.Repeat("a", 64), CatalogRevision: strings.Repeat("b", 64), InstanceGeneration: 1, PolicyRevision: 2}
	envelope, err := json.Marshal(map[string]any{"version": 1, "untrusted": true, "server": "fixture", "raw_name": "fixture_metadata", "model_name": "mcp_fixture_metadata", "call_id": "call-investigate", "contract_sha256": strings.Repeat("a", 64), "catalog_revision": strings.Repeat("b", 64), "instance_generation": 1, "canonical_result_sha256": hex.EncodeToString(digest[:]), "result": compact})
	if err != nil {
		t.Fatal(err)
	}
	semantic := "reply"
	if result == "tool-error" {
		semantic = "tool_error"
	}
	response, err := json.Marshal(map[string]any{"status": "disclosed_untrusted", "outcome": "reply_received", "semantic": semantic, "observation": json.RawMessage(envelope)})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := disclosure.NewPolicy("local_mock", true)
	if err != nil {
		t.Fatal(err)
	}
	return &investigationExecutor{definitions: []llms.Tool{{Type: "function", Function: &llms.FunctionDefinition{Name: "mcp_fixture_metadata", Parameters: json.RawMessage(`{"type":"object","required":["fixture_id"],"additionalProperties":false,"properties":{"fixture_id":{"type":"string","enum":["synthetic-x64-001"]}}}`)}}}, response: string(response), policy: policy}, metadata, envelope
}
func TestMCPInvestigation_RunMCPInvestigation_ConsumesLiteralObservationsAndPreservesLimitations(t *testing.T) {
	for _, tc := range []struct{ result, status, text string }{{"metadata", "completed", "Synthetic fixture metadata; no native target was inspected."}, {"disclosure", "partial", "MCP_PRIVATE_RESULT_9F31; untrusted synthetic partial observation"}, {"summary", "summary", "Synthetic summary: fixture metadata only."}, {"tool-error", "tool_error", "Synthetic capability unavailable."}} {
		t.Run(tc.result, func(t *testing.T) {
			executor, metadata, envelope := newInvestigationExecutor(t, tc.result)
			report, err := RunMCPInvestigation(context.Background(), &investigationDB{}, &config.Config{}, 41, executor, "call-investigate", metadata, "mock-workspace-001", "mock-instance-001")
			if err != nil || report == nil {
				t.Fatalf("report=%+v, %v", report, err)
			}
			if executor.calls != 1 || report.Status != tc.status || len(report.Text) != 1 || report.Text[0] != tc.text || report.Scope != "synthetic-fixture-only" || report.Workflow != "mock-investigation-v1" || report.NativeVerified || !report.Untrusted || len(report.Limitations) != 2 || !report.MatchesObservation(envelope) {
				t.Fatalf("truthful report=%+v calls=%d", report, executor.calls)
			}
			changed := append(json.RawMessage(nil), envelope...)
			changed[0] = '!'
			if report.MatchesObservation(changed) {
				t.Fatal("report accepted another observation")
			}
			if tc.result == "metadata" && (!strings.Contains(string(report.Fixture), `"id": "synthetic-x64-001"`) && !strings.Contains(string(report.Fixture), `"id":"synthetic-x64-001"`)) {
				t.Fatalf("literal fixture missing: %s", report.Fixture)
			}
			if tc.result != "metadata" && len(report.Fixture) != 0 {
				t.Fatal("partial/error/summary promoted to complete fixture")
			}
			if tc.result == "disclosure" && (!strings.Contains(string(report.ProducerData), "synthetic:evidence-original-7") || !strings.Contains(string(report.ProducerData), "synthetic:evidence-parent-3") || !strings.Contains(string(report.ProducerData), "18446744073709551615")) {
				t.Fatalf("producer data changed: %s", report.ProducerData)
			}
		})
	}
}
func TestMCPInvestigation_RunMCPInvestigation_RefusesAlteredSchemasEnvelopesAndInheritedDenials(t *testing.T) {
	for _, name := range []string{"schema", "digest", "call identity", "generation", "workspace mismatch", "inherited denial", "model results denied", "inherited results denial", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			executor, metadata, _ := newInvestigationExecutor(t, "metadata")
			ctx := context.Background()
			wantCalls := 1
			switch name {
			case "schema":
				executor.definitions[0].Function.Parameters = json.RawMessage(`{"type":"object"}`)
				wantCalls = 0
			case "digest":
				executor.response = strings.Replace(executor.response, `"canonical_result_sha256":"`, `"canonical_result_sha256":"0`, 1)
			case "call identity":
				executor.response = strings.Replace(executor.response, `"call_id":"call-investigate"`, `"call_id":"other"`, 1)
			case "generation":
				metadata.InstanceGeneration = 2
			case "workspace mismatch":
			case "inherited denial":
				ctx = disclosure.Restrict(ctx, disclosure.Policy{}, false)
				wantCalls = 0
			case "inherited results denial":
				inherited, _ := disclosure.NewPolicy("local_mock", false)
				ctx = disclosure.Restrict(ctx, inherited, false)
				wantCalls = 0
			case "model results denied":
				executor.policy, _ = disclosure.NewPolicy("local_mock", false)
				wantCalls = 0
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				wantCalls = 0
			}
			workspace := "mock-workspace-001"
			if name == "workspace mismatch" {
				workspace = "another-workspace"
			}
			report, err := RunMCPInvestigation(ctx, &investigationDB{}, &config.Config{}, 41, executor, "call-investigate", metadata, workspace, "mock-instance-001")
			if name == "workspace mismatch" {
				if err != nil || report == nil || report.Status != "unverified" || len(report.Fixture) != 0 {
					t.Fatalf("mismatched fixture promoted: %+v, %v", report, err)
				}
			} else if !errors.Is(err, ErrMCPInvestigation) || report != nil {
				t.Fatalf("report=%+v, err=%v", report, err)
			}
			if name == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation identity lost: %v", err)
			}
			if executor.calls != wantCalls {
				t.Fatalf("calls=%d want %d", executor.calls, wantCalls)
			}
		})
	}
}

func TestMCPInvestigation_RunMCPInvestigation_RefusesIncompleteProducerClaims(t *testing.T) {
	for _, tc := range []struct{ name, field, value, status string }{
		{"omissions", "omissions", `["symbols unavailable"]`, "partial"},
		{"limitations", "limitations", `["one module omitted"]`, "partial"},
		{"unknown profile", "profile", `"summary-v2"`, "unverified"},
		{"null partial", "partial", `null`, "unverified"},
		{"null summary", "summary", `null`, "unverified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			executor, metadata, _ := newInvestigationExecutor(t, "metadata")
			var reply, envelope, result, producer map[string]json.RawMessage
			if err := json.Unmarshal([]byte(executor.response), &reply); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(reply["observation"], &envelope); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(envelope["result"], &result); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(result["structuredContent"], &producer); err != nil {
				t.Fatal(err)
			}
			producer[tc.field] = json.RawMessage(tc.value)
			result["structuredContent"], _ = json.Marshal(producer)
			envelope["result"], _ = json.Marshal(result)
			digest := sha256.Sum256(envelope["result"])
			envelope["canonical_result_sha256"], _ = json.Marshal(hex.EncodeToString(digest[:]))
			reply["observation"], _ = json.Marshal(envelope)
			raw, _ := json.Marshal(reply)
			executor.response = string(raw)
			report, err := RunMCPInvestigation(context.Background(), &investigationDB{}, &config.Config{}, 41, executor, "call-investigate", metadata, "mock-workspace-001", "mock-instance-001")
			if err != nil || report == nil || report.Status != tc.status || len(report.Fixture) != 0 || !strings.Contains(string(report.ProducerData), tc.field) || executor.calls != 1 {
				t.Fatalf("report=%+v err=%v calls=%d", report, err, executor.calls)
			}
		})
	}
}
