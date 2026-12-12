package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"pentagi/pkg/database"
	"pentagi/pkg/mcp"
	"pentagi/pkg/mcp/disclosure"

	"github.com/vxcontrol/langchaingo/llms"
)

func TestMCP_GetCustomExecutor_RegistersCopiedApprovedPreviewsAndBlocksBeforeSinks(t *testing.T) {
	rig := newMCPPreviewRig(t)
	cfg := CustomExecutorConfig{Builtin: []string{"done"}, Barriers: []string{"done"}, Handlers: map[string]ExecutorHandler{}, MCPPreview: &MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller}}
	before := rig.server.Snapshot().Counters.Received
	executor, err := rig.fte.GetCustomExecutor(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(executor.Tools()) != 2 || !executor.IsFunctionExists(rig.tool.ModelName) || executor.IsFunctionExists("fixture_metadata") || executor.IsBarrierFunction(rig.tool.ModelName) || !executor.IsBarrierFunction("done") {
		t.Fatal("native/remote registration or barrier mapping changed")
	}
	typed := executor.(MCPPreviewExecutor)
	if typed.GetToolType(rig.tool.ModelName).String() != "mcp" || GetToolType(rig.tool.ModelName) != NoneToolType || typed.GetToolType("done") != BarrierToolType {
		t.Fatal("classification escaped the executor scope")
	}
	descriptors := typed.MCPTools()
	if len(descriptors) != 1 || descriptors[0].RawName != "fixture_metadata" || descriptors[0].PolicyRevision != 2 || descriptors[0].InstanceGeneration != 1 {
		t.Fatalf("descriptor = %+v", descriptors)
	}
	descriptors[0].RawName = "changed"
	for _, tool := range executor.Tools() {
		if tool.Function.Name == rig.tool.ModelName {
			tool.Function.Name = "terminal"
			tool.Function.Parameters.(json.RawMessage)[0] = '!'
		} else if tool.Function.Name == "done" {
			tool.Function.Name = rig.tool.ModelName
		}
	}
	definition, err := executor.GetToolSchema(rig.tool.ModelName)
	schemaBytes, marshalErr := json.Marshal(definition)
	if err != nil || marshalErr != nil || typed.MCPTools()[0].RawName != "fixture_metadata" || !strings.Contains(string(schemaBytes), "fixture_id") {
		t.Fatalf("review DTO mutated owned registration: %v", err)
	}
	if _, exists := cfg.Handlers[rig.tool.ModelName]; exists {
		t.Fatal("registration mutated caller handler map")
	}
	response, err := executor.Execute(context.Background(), 1, "call-preview", rig.tool.ModelName, rig.tool.ModelName, "PRIVATE_SENTINEL", json.RawMessage(`{"message":"PRIVATE_SENTINEL"}`))
	if err != nil || response != `{"status":"blocked","outcome":"not_dispatched","reason":"mcp_execution_not_enabled"}` {
		t.Fatalf("preview result = %q, %v", response, err)
	}
	if rig.log.puts != 0 || rig.messages.puts != 0 || len(rig.log.success) != 0 || len(rig.log.failed) != 0 || rig.server.Snapshot().Counters.Received != before || rig.server.Snapshot().Counters.Started != 0 {
		t.Fatal("preview reached persistence or remote dispatch")
	}
	if response, err := executor.Execute(context.Background(), 1, "call-native", "done", "done", "", json.RawMessage(`{}`)); err != nil || response != "native result" || rig.log.puts != 1 {
		t.Fatalf("native tool changed: %q, %v", response, err)
	}
	if _, err := rig.deployment.ReplacePolicy("fixture", 2, mcp.AuthorizationPolicy{}); err != nil {
		t.Fatal(err)
	}
	if next, err := rig.fte.GetCustomExecutor(cfg); next != nil || !errors.Is(err, mcp.ErrNotApproved) {
		t.Fatalf("stale preview accepted after revocation: %v", err)
	}
}

func TestMCP_GetCustomExecutor_RejectsForeignScopesAndCollisions(t *testing.T) {
	rig := newMCPPreviewRig(t)
	for _, tc := range []struct {
		name string
		edit func(*MCPPreviewConfig)
	}{
		{"tenant", func(c *MCPPreviewConfig) { c.Caller.Principal.TenantID = "other" }}, {"user", func(c *MCPPreviewConfig) { c.Caller.Principal.UserID = 8 }},
		{"flow", func(c *MCPPreviewConfig) { c.Caller.FlowID = 42 }}, {"role", func(c *MCPPreviewConfig) { c.Caller.Principal.AgentRole = "coder" }},
		{"generation", func(c *MCPPreviewConfig) { c.Caller.InstanceGeneration = 2 }}, {"revision", func(c *MCPPreviewConfig) { c.Caller.PolicyRevision = 1 }},
		{"server", func(c *MCPPreviewConfig) { c.Server = "missing" }}, {"missing deployment", func(c *MCPPreviewConfig) { c.Deployment = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller}
			tc.edit(&cfg)
			before := rig.server.Snapshot().Counters.Received
			executor, err := rig.fte.GetCustomExecutor(CustomExecutorConfig{MCPPreview: &cfg})
			if executor != nil || err == nil || !strings.Contains(err.Error(), "MCP") || rig.server.Snapshot().Counters.Received != before {
				t.Fatalf("scope accepted = %v, %v", executor, err)
			}
		})
	}
	for _, tc := range []struct {
		name string
		edit func(*flowToolsExecutor)
	}{
		{"executor tenant", func(f *flowToolsExecutor) { f.cfg.TenantID = "other" }},
		{"executor user", func(f *flowToolsExecutor) { f.userID = 8 }},
		{"executor flow", func(f *flowToolsExecutor) { f.flowID = 42 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			factory := *rig.fte
			ownerConfig := *rig.fte.cfg
			factory.cfg = &ownerConfig
			tc.edit(&factory)
			executor, err := factory.GetCustomExecutor(CustomExecutorConfig{MCPPreview: &MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller}})
			if executor != nil || !errors.Is(err, ErrMCPPreview) {
				t.Fatalf("inventory entered a foreign executor: %v, %v", executor, err)
			}
		})
	}
	native := map[string]ExecutorHandler{rig.tool.ModelName: func(context.Context, string, json.RawMessage) (string, error) { return "native", nil }}
	executor, err := rig.fte.GetCustomExecutor(CustomExecutorConfig{Definitions: []llms.FunctionDefinition{{Name: rig.tool.ModelName}}, Handlers: native, MCPPreview: &MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller}})
	if executor != nil || !errors.Is(err, ErrMCPPreview) || len(native) != 1 {
		t.Fatalf("collision overwrote native registration: %v, %v", executor, err)
	}
	plain, err := rig.fte.GetCustomExecutor(CustomExecutorConfig{})
	if err != nil || len(plain.Tools()) != 0 || plain.IsFunctionExists(rig.tool.ModelName) {
		t.Fatalf("MCP preview activated implicitly: %v, %v", plain, err)
	}
}

func TestMCP_GetPentesterExecutor_UsesTheSameScopedPreviewRegistration(t *testing.T) {
	rig := newMCPPreviewRig(t)
	rig.fte.db = &fakeContainerDB{row: &database.Container{ID: 1, LocalID: sql.NullString{String: "sandbox", Valid: true}, Status: database.ContainerStatusRunning}}
	rig.fte.docker = &fakeDockerClient{}
	handler := func(context.Context, string, json.RawMessage) (string, error) { return "native", nil }
	factoryConfig := PentesterExecutorConfig{Adviser: handler, Coder: handler, Installer: handler, Memorist: handler, Searcher: handler, HackResult: handler, MCPPreview: &MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller}}
	executor, err := rig.fte.GetPentesterExecutor(factoryConfig)
	if err != nil || !executor.IsFunctionExists(rig.tool.ModelName) || !executor.IsFunctionExists("terminal") || !executor.IsFunctionExists("file") || !executor.IsBarrierFunction("hack_result") || executor.IsBarrierFunction(rig.tool.ModelName) {
		t.Fatalf("pentester preview registration = %v, %v", executor, err)
	}
	factoryConfig.MCPPreview.Caller.FlowID = 42
	if denied, err := rig.fte.GetPentesterExecutor(factoryConfig); denied != nil || !errors.Is(err, ErrMCPPreview) {
		t.Fatalf("foreign preview produced an executor: %v, %v", denied, err)
	}
}

func TestMCP_GetCustomExecutor_RejectsConstructorDisclosureWidening(t *testing.T) {
	for _, tc := range []struct {
		profile string
		execute bool
		lab     bool
	}{{"operator_only", true, false}, {"local_mock", false, false}, {"rea_lab", true, false}, {"rea_lab", false, false}, {"local_mock", false, true}, {"rea_mock", false, true}, {"rea_lab", true, true}} {
		rig := newMCPRig(t, tc.profile)
		executor, err := rig.fte.GetCustomExecutor(CustomExecutorConfig{MCPPreview: &MCPPreviewConfig{Deployment: rig.deployment, Server: "fixture", Caller: rig.caller, MockExecution: tc.execute, LabExecution: tc.lab, ShareResults: true}})
		if executor != nil || !errors.Is(err, disclosure.ErrDenied) || rig.server.Snapshot().Counters.Started != 0 {
			t.Fatalf("constructor widened disclosure: %v", err)
		}
	}
}
