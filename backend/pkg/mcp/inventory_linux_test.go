package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"pentagi/internal/mcptest"
)

func TestInventory_ApprovedTools_CopiesOnlyCurrentExactScopedGrants(t *testing.T) {
	fixture := newBoundMock(t, mcptest.Options{})
	document := deploymentDocumentJSON(fixture.config.URL, fixture.config.TokenFile)
	deploymentScope(document)["roles"] = []any{"pentester", "coder"}
	state := filepath.Join(t.TempDir(), "state")
	registry, err := CreateDurableWorkspaceRegistry(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	deployment, err := OpenDeployment(true, writeDeployment(t, document), state, "lab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = deployment.Shutdown(context.Background()) })
	caller := fixture.caller
	caller.PolicyRevision = 1
	if inventory, err := deployment.ApprovedTools("fixture", caller); inventory != nil || !errors.Is(err, ErrNotApproved) {
		t.Fatalf("missing catalog = %+v, %v", inventory, err)
	}
	if err := deployment.Connect(context.Background(), "fixture", caller); err != nil {
		t.Fatal(err)
	}
	catalog, err := deployment.RefreshCatalog(context.Background(), "fixture", caller, CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	before := fixture.server.Snapshot().Counters.Received
	if inventory, err := deployment.ApprovedTools("fixture", caller); err != nil || len(inventory.Tools) != 0 {
		t.Fatalf("discovery granted tools: %+v, %v", inventory, err)
	}
	var tool CatalogTool
	for _, candidate := range catalog.Tools {
		if candidate.RawName == "fixture_metadata" {
			tool = candidate
		}
	}
	policy := AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{{ToolApproval: ToolApproval{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: tool.ContractSHA256}, Principals: []Principal{caller.Principal}}}}
	if _, err := deployment.ReplacePolicy("fixture", 1, policy); err != nil {
		t.Fatal(err)
	}
	if inventory, err := deployment.ApprovedTools("fixture", caller); inventory != nil || !errors.Is(err, ErrNotApproved) {
		t.Fatalf("stale policy produced metadata: %+v, %v", inventory, err)
	}
	caller.PolicyRevision = 2
	inventory, err := deployment.ApprovedTools("fixture", caller)
	if err != nil || len(inventory.Tools) != 1 || inventory.Tools[0].RawName != "fixture_metadata" || inventory.PolicyRevision != 2 || inventory.InstanceGeneration != 1 || inventory.CatalogRevision == "" {
		t.Fatalf("approved inventory = %+v, %v", inventory, err)
	}
	inventory.Tools[0].ProviderSchema[0] = '!'
	inventory.Tools[0].ModelName = "overwritten"
	again, err := deployment.ApprovedTools("fixture", caller)
	if err != nil || !json.Valid(again.Tools[0].ProviderSchema) || again.Tools[0].ModelName == "overwritten" {
		t.Fatalf("inventory aliases owned data: %+v, %v", again, err)
	}
	coder := caller
	coder.Principal.AgentRole = "coder"
	if inventory, err := deployment.ApprovedTools("fixture", coder); err != nil || len(inventory.Tools) != 0 {
		t.Fatalf("other role inherited grants: %+v, %v", inventory, err)
	}
	policy.Approvals[0].ContractSHA256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := deployment.ReplacePolicy("fixture", 2, policy); err != nil {
		t.Fatal(err)
	}
	caller.PolicyRevision = 3
	if inventory, err := deployment.ApprovedTools("fixture", caller); err != nil || len(inventory.Tools) != 0 {
		t.Fatalf("wrong contract inherited grant: %+v, %v", inventory, err)
	}
	if _, err := deployment.ReplacePolicy("fixture", 3, AuthorizationPolicy{}); err != nil {
		t.Fatal(err)
	}
	caller.PolicyRevision = 4
	if inventory, err := deployment.ApprovedTools("fixture", caller); inventory != nil || !errors.Is(err, ErrNotApproved) {
		t.Fatalf("disabled authority produced metadata: %+v, %v", inventory, err)
	}
	if fixture.server.Snapshot().Counters.Received != before || fixture.server.Snapshot().Counters.Started != 0 {
		t.Fatal("inventory inspection performed network/tool work")
	}
}
