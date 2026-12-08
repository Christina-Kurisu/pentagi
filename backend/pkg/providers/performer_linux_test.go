package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pentagi/internal/mcptest"
	"pentagi/pkg/config"
	"pentagi/pkg/csum"
	"pentagi/pkg/mcp"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/providers/pconfig"
	"pentagi/pkg/providers/provider"
	"pentagi/pkg/providers/tester/mock"
	"pentagi/pkg/schema"
	"pentagi/pkg/templates"
	"pentagi/pkg/tools"

	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
)

type performerMCPModel struct {
	*mock.Provider
	name       string
	args, echo string
	fail       error
	chains     [][]llms.MessageContent
}

func (m *performerMCPModel) CallWithTools(ctx context.Context, _ pconfig.ProviderOptionsType, chain []llms.MessageContent, _ []llms.Tool, cb streaming.Callback) (*llms.ContentResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cb != nil {
		if err := cb(ctx, streaming.Chunk{Type: streaming.ChunkTypeText, Content: "MCP_PRIVATE_STREAM_7D12"}); err != nil {
			return nil, err
		}
	}
	m.chains = append(m.chains, slices.Clone(chain))
	if m.fail != nil {
		return nil, m.fail
	}
	name, args, id := m.name, `{"fixture_id":"synthetic-x64-001"}`, "call-mcp"
	if m.args != "" {
		args = m.args
	}
	if len(m.chains) > 1 {
		name, args, id = "done", `{"message":"MCP_PRIVATE_DERIVED_1A92"}`, "call-done"
	}
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: m.echo, ToolCalls: []llms.ToolCall{{ID: id, Type: "function", FunctionCall: &llms.FunctionCall{Name: name, Arguments: args}}}}}}, nil
}

type performerMCPExecutor struct {
	tools.ContextToolsExecutor
	repairs int
}

func (e *performerMCPExecutor) IsBarrierFunction(name string) bool { return name == "done" }
func (e *performerMCPExecutor) GetToolSchema(string) (*schema.Schema, error) {
	e.repairs++
	return nil, errors.New("automatic argument repair forbidden")
}

func (e *performerMCPExecutor) MCPDisclosure() (disclosure.Policy, bool) {
	return e.ContextToolsExecutor.(interface {
		MCPDisclosure() (disclosure.Policy, bool)
	}).MCPDisclosure()
}

type performerMCPLog struct {
	puts, updates int
	fail          bool
	args          []json.RawMessage
	results       []string
}

func (l *performerMCPLog) PutLog(ctx context.Context, _, _ string, args json.RawMessage, _, _ *int64) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	l.puts++
	l.args = append(l.args, append(json.RawMessage(nil), args...))
	return int64(l.puts), nil
}
func (l *performerMCPLog) UpdateLogSuccess(ctx context.Context, _ int64, result string, _ float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.updates++
	l.results = append(l.results, result)
	if l.fail && l.updates == 1 {
		return errors.New("native persistence unavailable")
	}
	return nil
}
func (l *performerMCPLog) UpdateLogFailed(ctx context.Context, id int64, result string, duration float64) error {
	return l.UpdateLogSuccess(ctx, id, result, duration)
}

func TestPerformer_PerformAgentChain_ConsumesTerminalMCPOutcomesWithoutRepairOrReplay(t *testing.T) {
	for _, tc := range []struct {
		name, fault, outcome string
		logFailure           bool
	}{
		{"reply", "none", "reply_received", false}, {"native persistence failure", "none", "reply_received", true}, {"uncertain work", "disconnect", "unknown", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newPerformerMCPRig(t, "local_mock", "metadata", tc.fault, false, tc.logFailure)
			fp, executor, model, log, server := rig.fp, rig.executor, rig.model, rig.log, rig.server

			if err := fp.performAgentChain(context.Background(), pconfig.OptionsTypePentester, 1, nil, nil, nil, executor, nil); err != nil {
				t.Fatal(err)
			}
			if len(model.chains) != 2 || executor.repairs != 0 || *rig.nativeCalls != 0 || log.puts != 1 || server.Snapshot().Counters.Started != 1 {
				t.Fatalf("repair/replay changed: models=%d repairs=%d native=%d logs=%d started=%d", len(model.chains), executor.repairs, *rig.nativeCalls, log.puts, server.Snapshot().Counters.Started)
			}
			last := model.chains[1][len(model.chains[1])-1]
			response, ok := last.Parts[0].(llms.ToolCallResponse)
			if !ok || response.ToolCallID != "call-mcp" || !strings.Contains(response.Content, `"outcome":"`+tc.outcome+`"`) || !strings.Contains(response.Content, `"status":"withheld"`) || strings.Contains(response.Content, "synthetic-x64-001") || string(log.args[0]) != `{}` {
				t.Fatalf("agent disposition = %+v", last)
			}
			if tc.logFailure && !strings.Contains(response.Content, `"native_log_confirmed":false`) {
				t.Fatal("native write failure disguised")
			}
		})
	}
}

type performerMCPRig struct {
	fp          *flowProvider
	executor    *performerMCPExecutor
	model       *performerMCPModel
	log         *performerMCPLog
	db          *performerScopeQuerier
	server      *mcptest.Server
	state       string
	nativeCalls *int
}

func newPerformerMCPRig(t *testing.T, profile, result, fault string, share, logFailure bool) performerMCPRig {
	t.Helper()
	server, err := mcptest.Start(mcptest.Options{Token: "fixture-token", Result: result, Fault: fault, Access: &mcptest.WorkspaceAccess{Owner: mcptest.AccessPrincipal{TenantID: "lab", UserID: 7, FlowID: 41}, WorkspaceID: "mock-workspace-001", InstanceID: "mock-instance-001", Generation: 1}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Close(ctx)
	})
	root := t.TempDir()
	token, path, state := filepath.Join(root, "token"), filepath.Join(root, "deployment.json"), filepath.Join(root, "state")
	if err := os.WriteFile(token, []byte("fixture-token"), 0600); err != nil {
		t.Fatal(err)
	}
	document := map[string]any{"version": 1, "profile": "fixed-owner-v1", "servers": []any{map[string]any{"name": "fixture", "url": server.URL(), "token_file": token}}, "workspaces": []any{map[string]any{"server": "fixture", "tenant_id": "lab", "user_id": 7, "flow_id": 41, "workspace_id": "mock-workspace-001", "instance_id": "mock-instance-001", "generation": 1, "roles": []string{"pentester"}, "disclosure": profile, "approvals": []any{}}}}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	registry, err := mcp.CreateDurableWorkspaceRegistry(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	deployment, err := mcp.OpenDeployment(true, path, state, "lab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = deployment.Shutdown(ctx)
	})
	caller := mcp.WorkspaceCaller{AuthorizationContext: mcp.AuthorizationContext{Principal: mcp.Principal{TenantID: "lab", UserID: 7, AgentRole: "pentester"}, PolicyRevision: 1}, FlowID: 41, InstanceGeneration: 1}
	if err := deployment.Connect(context.Background(), "fixture", caller); err != nil {
		t.Fatal(err)
	}
	catalog, err := deployment.RefreshCatalog(context.Background(), "fixture", caller, mcp.CatalogOptions{Profile: mcp.PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	var descriptor mcp.CatalogTool
	for _, tool := range catalog.Tools {
		if tool.RawName == "fixture_metadata" {
			descriptor = tool
		}
	}
	if _, err := deployment.ReplacePolicy("fixture", 1, mcp.AuthorizationPolicy{Enabled: true, Approvals: []mcp.ScopedToolApproval{{ToolApproval: mcp.ToolApproval{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: descriptor.ContractSHA256}, Principals: []mcp.Principal{caller.Principal}}}}); err != nil {
		t.Fatal(err)
	}
	caller.PolicyRevision = 2
	factory, err := tools.NewFlowToolsExecutor(nil, &config.Config{TenantID: "lab"}, nil, nil, 7, 41)
	if err != nil {
		t.Fatal(err)
	}
	log := &performerMCPLog{fail: logFailure}
	factory.SetToolCallLogProvider(log)
	nativeCalls := 0
	real, err := factory.GetCustomExecutor(tools.CustomExecutorConfig{Definitions: []llms.FunctionDefinition{{Name: "done", Parameters: map[string]any{"type": "object"}}}, Handlers: map[string]tools.ExecutorHandler{"done": func(context.Context, string, json.RawMessage) (string, error) {
		nativeCalls++
		return "native completion", nil
	}}, MCPPreview: &tools.MCPPreviewConfig{Deployment: deployment, Server: "fixture", Caller: caller, MockExecution: true, ShareResults: share}})
	if err != nil {
		t.Fatal(err)
	}
	executor := &performerMCPExecutor{ContextToolsExecutor: real}
	model := &performerMCPModel{Provider: mock.NewProvider(provider.ProviderOpenAI, "openai", "gpt-5.6-sol"), name: descriptor.ModelName}
	fp := newFlowProvider()
	db := &performerScopeQuerier{}
	fp.db = db
	fp.flowID, fp.Provider, fp.prompter = 41, model, templates.NewDefaultPrompter()
	return performerMCPRig{fp, executor, model, log, db, server, state, &nativeCalls}
}

type performerPrivateSummary struct{ calls int }

func (s *performerPrivateSummary) SummarizeChain(ctx context.Context, _ csum.SummarizeHandler, chain []llms.MessageContent, _ string) ([]llms.MessageContent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.calls++
	return chain, nil
}

type performerUnmarkedModel struct {
	provider.Provider
	calls int
}

func (m *performerUnmarkedModel) CallWithTools(context.Context, pconfig.ProviderOptionsType, []llms.MessageContent, []llms.Tool, streaming.Callback) (*llms.ContentResponse, error) {
	m.calls++
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: "MCP_PRIVATE_UNQUALIFIED_MODEL"}}}, nil
}

func TestPerformer_PerformAgentChain_QuarantinesMCPDataAcrossSinks(t *testing.T) {
	for _, tc := range []struct {
		name    string
		share   bool
		args    string
		started int
	}{{"metadata only", false, "", 1}, {"explicit result grant", true, "", 1}, {"malformed arguments", false, `{"fixture_id":"MCP_PRIVATE_ARGUMENTS_22"`, 0}} {
		share := tc.share
		t.Run(tc.name, func(t *testing.T) {
			rig := newPerformerMCPRig(t, "local_mock", "disclosure", "none", share, false)
			rig.model.echo = "MCP_PRIVATE_DERIVED_1A92"
			rig.model.args = tc.args
			graph, episodes := performerGraphitiServing(t)
			rig.fp.graphitiClient = graph
			hook := logtest.NewGlobal()
			defer hook.Reset()
			streams := 0
			rig.fp.streamCb = func(context.Context, *StreamMessageChunk) error { streams++; return nil }
			summary := &performerPrivateSummary{}
			if err := rig.fp.performAgentChain(context.Background(), pconfig.OptionsTypePentester, 1, nil, nil, []llms.MessageContent{llms.TextParts(llms.ChatMessageTypeHuman, "MCP_PRIVATE_INPUT_3B22")}, rig.executor, summary); err != nil {
				t.Fatal(err)
			}
			if len(rig.model.chains) != 2 || rig.executor.repairs != 0 || rig.server.Snapshot().Counters.Started != tc.started || rig.log.puts != 1 || *rig.nativeCalls != 0 {
				t.Fatal("MCP workflow dispatched a native/duplicate call or entered repair")
			}
			shown := rig.model.chains[1][len(rig.model.chains[1])-1].Parts[0].(llms.ToolCallResponse).Content
			if strings.Contains(shown, "MCP_PRIVATE_RESULT_9F31") != share || strings.Contains(shown, "MCP_PRIVATE_META_8D12") != share {
				t.Fatalf("model result violated the explicit grant: %s", shown)
			}
			if rig.db.chainWrites != 0 || len(rig.db.updates) != 0 || streams != 0 || summary.calls != 0 || len(episodes()) != 0 {
				t.Fatalf("disallowed sink called: db=%d stream=%d summary=%d graph=%d", rig.db.chainWrites, streams, summary.calls, len(episodes()))
			}
			for _, entry := range hook.AllEntries() {
				raw, _ := json.Marshal(entry.Data)
				if strings.Contains(string(raw)+fmt.Sprint(entry.Data)+entry.Message, "MCP_PRIVATE_") {
					t.Fatal("private data reached global logging")
				}
			}
			for _, value := range rig.log.results {
				if strings.Contains(value, "MCP_PRIVATE_") {
					t.Fatal("private data reached native status log")
				}
			}
			raw, err := os.ReadFile(filepath.Join(rig.state, "bindings.json"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "MCP_PRIVATE_") {
				t.Fatal("private data reached invocation snapshot")
			}
			if tc.args != "" {
				var snapshot struct {
					Invocations []struct {
						ArgumentsSHA string `json:"arguments_sha256"`
					} `json:"invocations"`
				}
				if err := json.Unmarshal(raw, &snapshot); err != nil || len(snapshot.Invocations) != 1 || snapshot.Invocations[0].ArgumentsSHA != "ba696cd3e986d611a11956d73452d640e57cea3e0b2df435909014c59a0decf0" {
					t.Fatal("model arguments were repaired or rewritten before admission")
				}
			}
		})
	}
}

func TestPerformer_PerformAgentChain_RefusesUnqualifiedModelAndSanitizesScopedErrors(t *testing.T) {
	for _, kind := range []string{"operator only", "unmarked model", "private setup error"} {
		t.Run(kind, func(t *testing.T) {
			profile := "local_mock"
			if kind == "operator only" {
				profile = "operator_only"
			}
			rig := newPerformerMCPRig(t, profile, "metadata", "none", false, false)
			hook := logtest.NewGlobal()
			defer hook.Reset()
			unmarked := &performerUnmarkedModel{Provider: rig.model}
			if kind == "unmarked model" {
				rig.fp.Provider = unmarked
			}
			if kind == "private setup error" {
				rig.db.flowTasksErr = errors.New("MCP_PRIVATE_SETUP_ERROR_22")
			}
			err := rig.fp.performAgentChain(context.Background(), pconfig.OptionsTypePentester, 1, nil, nil, nil, rig.executor, nil)
			if !errors.Is(err, disclosure.ErrDenied) || strings.Contains(err.Error(), "MCP_PRIVATE_") || unmarked.calls != 0 || len(rig.model.chains) != 0 || rig.log.puts != 0 || rig.server.Snapshot().Counters.Started != 0 {
				t.Fatalf("disclosure admission leaked or called model: %v", err)
			}
			for _, entry := range hook.AllEntries() {
				raw, _ := json.Marshal(entry.Data)
				if strings.Contains(string(raw)+fmt.Sprint(entry.Data)+entry.Message, "MCP_PRIVATE_") {
					t.Fatal("private setup error escaped through logging")
				}
			}
		})
	}
}
