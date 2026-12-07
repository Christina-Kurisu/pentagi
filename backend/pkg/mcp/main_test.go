package mcp

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("PENTAGI_MCP_JOURNAL_WORKER") == "1" {
		os.Exit(runJournalCrashWorker())
	}
	os.Exit(m.Run())
}

func runJournalCrashWorker() int {
	registry, err := OpenDurableWorkspaceRegistry(os.Getenv("PENTAGI_MCP_JOURNAL_PATH"))
	if err != nil {
		return 2
	}
	authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true})
	if err != nil {
		return 3
	}
	config := ServerConfig{Name: "fixture", URL: os.Getenv("PENTAGI_MCP_JOURNAL_URL"), TokenFile: os.Getenv("PENTAGI_MCP_JOURNAL_TOKEN_FILE"), ConnectTimeout: 5 * time.Second, DiscoveryTimeout: 5 * time.Second, CallTimeout: 30 * time.Second, MaxCatalogBytes: 4096, MaxResultBytes: 4096, MaxTools: 128, MaxPages: 32}
	owner := WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: 41}
	identity := WorkspaceIdentity{WorkspaceID: "mock-workspace-001", InstanceID: "mock-instance-001", Generation: 1}
	binding, err := registry.Bind(config, identity, owner, authority)
	if err != nil {
		return 4
	}
	caller := WorkspaceCaller{AuthorizationContext: AuthorizationContext{Principal: Principal{TenantID: "lab", UserID: 7, AgentRole: "pentester"}, PolicyRevision: 1}, FlowID: 41, InstanceGeneration: 1}
	if binding.Connect(context.Background(), caller) != nil {
		return 5
	}
	catalog, err := binding.RefreshCatalog(context.Background(), caller, CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		return 6
	}
	for _, tool := range catalog.Tools {
		if tool.RawName != "fixture_metadata" {
			continue
		}
		_, err := authority.Replace(1, AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{{ToolApproval: ToolApproval{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: tool.ContractSHA256}, Principals: []Principal{caller.Principal}}}})
		if err != nil {
			return 7
		}
		caller.PolicyRevision = 2
		_, _ = binding.CallTool(context.Background(), caller, tool.ModelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
		return 8
	}
	return 9
}
