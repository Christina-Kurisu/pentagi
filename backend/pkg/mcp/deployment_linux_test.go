package mcp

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
)

func TestDeployment_OpenDeployment_LeavesDisabledAndInvalidStateUntouched(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if deployment, err := OpenDeployment(false, filepath.Join(root, "missing"), state, "lab"); deployment != nil || err != nil {
		t.Fatalf("disabled startup = %v, %v", deployment, err)
	}
	if _, err := os.Stat(state); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disabled startup created state: %v", err)
	}
	path := writeDeployment(t, deploymentDocumentJSON("https://example.invalid/mcp", "/missing-token"))
	if deployment, err := OpenDeployment(true, path, state, "lab"); deployment != nil || !errors.Is(err, ErrJournalUnavailable) {
		t.Fatalf("missing journal became fresh: %v, %v", deployment, err)
	}
	if _, err := os.Stat(state); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed Open created state: %v", err)
	}
}

func TestDeployment_OpenDeployment_RejectsUnreviewedScopeBeforeReservation(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]any)
	}{
		{"case aliased root", func(d map[string]any) { d["Version"] = 1 }},
		{"case aliased roles", func(d map[string]any) { deploymentScope(d)["ROLES"] = []any{"pentester"} }},
		{"case aliased owner", func(d map[string]any) { deploymentScope(d)["User_ID"] = 7 }},
		{"profile", func(d map[string]any) { d["profile"] = "standard-mcp" }},
		{"version", func(d map[string]any) { d["version"] = 2 }},
		{"unknown field", func(d map[string]any) { d["token"] = "do-not-disclose" }},
		{"missing workspace", func(d map[string]any) { d["workspaces"] = []any{} }},
		{"tenant", func(d map[string]any) { deploymentScope(d)["tenant_id"] = "other" }},
		{"owner", func(d map[string]any) { deploymentScope(d)["user_id"] = 0 }},
		{"generation", func(d map[string]any) { deploymentScope(d)["generation"] = 0 }},
		{"server", func(d map[string]any) { deploymentScope(d)["server"] = "other" }},
		{"disclosure", func(d map[string]any) { deploymentScope(d)["disclosure"] = "model" }},
		{"missing roles", func(d map[string]any) { deploymentScope(d)["roles"] = []any{} }},
		{"duplicate roles", func(d map[string]any) { deploymentScope(d)["roles"] = []any{"pentester", "pentester"} }},
		{"null grants", func(d map[string]any) { deploymentScope(d)["approvals"] = nil }},
		{"missing grants", func(d map[string]any) { delete(deploymentScope(d), "approvals") }},
		{"bad grant", func(d map[string]any) {
			deploymentScope(d)["approvals"] = []any{map[string]any{"raw_name": "fixture_metadata", "contract_sha256": "wrong"}}
		}},
		{"plaintext credential", func(d map[string]any) { d["servers"].([]any)[0].(map[string]any)["token"] = "do-not-disclose" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := filepath.Join(t.TempDir(), "state")
			registry, err := CreateDurableWorkspaceRegistry(state)
			if err != nil {
				t.Fatal(err)
			}
			if err := registry.Shutdown(context.Background()); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(filepath.Join(state, "bindings.json"))
			if err != nil {
				t.Fatal(err)
			}
			document := deploymentDocumentJSON("https://example.invalid/mcp", "/missing-token")
			tc.edit(document)
			deployment, err := OpenDeployment(true, writeDeployment(t, document), state, "lab")
			if deployment != nil || !errors.Is(err, ErrInvalidDeployment) {
				t.Fatalf("unreviewed configuration admitted: %v, %v", deployment, err)
			}
			if strings.Contains(err.Error(), "do-not-disclose") {
				t.Fatal("error disclosed configuration")
			}
			after, err := os.ReadFile(filepath.Join(state, "bindings.json"))
			if err != nil || string(after) != string(before) {
				t.Fatalf("invalid input mutated reservations: %v", err)
			}
		})
	}
}

func TestDeployment_OpenDeployment_EnforcesConfiguredScopeAndBlocksRestart(t *testing.T) {
	fixture := newBoundMock(t, mcptest.Options{})
	prepareBoundMock(t, &fixture)
	catalog, _, err := fixture.binding.Catalog(fixture.caller)
	if err != nil {
		t.Fatal(err)
	}
	digest := ""
	for _, tool := range catalog.Tools {
		if tool.RawName == "fixture_metadata" {
			digest = tool.ContractSHA256
		}
	}
	if digest == "" {
		t.Fatal("fixture tool missing")
	}
	if err := fixture.binding.Close(context.Background(), fixture.caller); err != nil {
		t.Fatal(err)
	}
	document := deploymentDocumentJSON(fixture.config.URL, fixture.config.TokenFile)
	deploymentScope(document)["approvals"] = []any{map[string]any{"raw_name": "fixture_metadata", "contract_sha256": digest}}
	path := writeDeployment(t, document)
	state := filepath.Join(t.TempDir(), "state")
	registry, err := CreateDurableWorkspaceRegistry(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	before := fixture.server.Snapshot().Counters.Received
	deployment, err := OpenDeployment(true, path, state, "lab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = deployment.Shutdown(context.Background()) })
	if fixture.server.Snapshot().Counters.Received != before {
		t.Fatal("startup performed network I/O")
	}
	caller := fixture.caller
	caller.PolicyRevision = 1
	for _, tc := range []struct {
		name          string
		edit          func(*WorkspaceCaller)
		statusAllowed bool
	}{
		{"role", func(c *WorkspaceCaller) { c.Principal.AgentRole = "coder" }, false},
		{"flow", func(c *WorkspaceCaller) { c.FlowID = 42 }, false},
		{"user", func(c *WorkspaceCaller) { c.Principal.UserID = 8 }, false},
		{"tenant", func(c *WorkspaceCaller) { c.Principal.TenantID = "other" }, false},
		{"generation", func(c *WorkspaceCaller) { c.InstanceGeneration = 2 }, false},
		{"revision", func(c *WorkspaceCaller) { c.PolicyRevision = 2 }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wrong := caller
			tc.edit(&wrong)
			if err := deployment.Connect(context.Background(), "fixture", wrong); err == nil {
				t.Fatal("wrong scope connected")
			}
			if _, err := deployment.CallTool(context.Background(), "fixture", wrong, fixture.modelName, json.RawMessage(`{}`)); err == nil {
				t.Fatal("wrong scope invoked")
			}
			if _, err := deployment.RecoveryStatus("fixture", wrong); (err == nil) != tc.statusAllowed {
				t.Fatalf("cleanup status access = %v", err)
			}
			if fixture.server.Snapshot().Counters.Received != before {
				t.Fatal("wrong scope sent HTTP")
			}
		})
	}
	if err := deployment.Connect(context.Background(), "fixture", caller); err != nil {
		t.Fatal(err)
	}
	fresh, err := deployment.RefreshCatalog(context.Background(), "fixture", caller, CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	modelName := ""
	for _, tool := range fresh.Tools {
		if tool.RawName == "fixture_metadata" {
			modelName = tool.ModelName
		}
	}
	before = fixture.server.Snapshot().Counters.Received
	if _, err := deployment.CallTool(context.Background(), "fixture", caller, "fixture_metadata", json.RawMessage(`{}`)); !errors.Is(err, ErrNotApproved) || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("raw name bypass: %v", err)
	}
	result, err := deployment.CallTool(context.Background(), "fixture", caller, modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
	if err != nil || result == nil || fixture.server.Snapshot().Counters.Started != 1 {
		t.Fatalf("approved call = %+v, %v", result, err)
	}
	if result.StructuredContent.(map[string]any)["workspace"] != "mock-workspace-001" {
		t.Fatal("wrong workspace attribution")
	}
	if err := deployment.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	restored, err := OpenDeployment(true, path, state, "lab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restored.Shutdown(context.Background()) })
	before = fixture.server.Snapshot().Counters.Received
	if err := restored.Connect(context.Background(), "fixture", caller); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("restart silently reconnected: %v", err)
	}
	if _, err := restored.CallTool(context.Background(), "fixture", caller, modelName, json.RawMessage(`{}`)); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("restart replayed: %v", err)
	}
	if status, err := restored.RecoveryStatus("fixture", caller); err != nil || !status.RestoredOrBlocked || status.LastOutcome != "reply_received" || !status.CleanupRequired {
		t.Fatalf("restored status = %+v, %v", status, err)
	}
	if fixture.server.Snapshot().Counters.Received != before {
		t.Fatal("restart sent HTTP")
	}
	if err := restored.Recover(context.Background(), "fixture", caller, RecoveryRelease, ServerConfig{}, recoveryVerifierFunc(verifiedRecovery)); err != nil {
		t.Fatal(err)
	}
	if _, err := restored.CallTool(context.Background(), "fixture", caller, modelName, json.RawMessage(`{}`)); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("released deployment revived: %v", err)
	}
	if err := deployment.Connect(context.Background(), "fixture", caller); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("shutdown handle revived: %v", err)
	}
}

func TestDeployment_Connect_DeniesUnavailableCredentialsAndRetainsOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, value, outcome string
		exists               bool
		received, status     int
	}{
		{"missing", "", "not_dispatched", false, 0, 0},
		{"empty", "  ", "not_dispatched", true, 0, 0},
		{"wrong", "wrong-credential", "unknown", true, 1, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newBoundMock(t, mcptest.Options{})
			token := filepath.Join(t.TempDir(), "credential")
			if tc.exists {
				if err := os.WriteFile(token, []byte(tc.value), 0600); err != nil {
					t.Fatal(err)
				}
			}
			document := deploymentDocumentJSON(fixture.config.URL, token)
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
			if fixture.server.Snapshot().Counters.Received != 0 {
				t.Fatal("startup contacted endpoint")
			}
			caller := fixture.caller
			caller.PolicyRevision = 1
			err = deployment.Connect(context.Background(), "fixture", caller)
			var failure *RequestError
			if !errors.As(err, &failure) || string(failure.Outcome) != tc.outcome || failure.HTTPStatus != tc.status || fixture.server.Snapshot().Counters.Received != tc.received || fixture.server.Snapshot().Counters.Started != 0 {
				t.Fatalf("credential outcome = %v, %+v", err, fixture.server.Snapshot())
			}
			_ = deployment.Shutdown(context.Background())
			deploymentScope(document)["flow_id"] = 42
			other, err := OpenDeployment(true, writeDeployment(t, document), state, "lab")
			if other != nil || !errors.Is(err, ErrWorkspaceInUse) {
				t.Fatalf("credential failure released owner: %v, %v", other, err)
			}
		})
	}
}

func TestDeployment_OpenDeployment_PreflightsAllClaimsBeforePersisting(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	registry, err := CreateDurableWorkspaceRegistry(state)
	if err != nil {
		t.Fatal(err)
	}
	authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 15; i++ {
		config := ServerConfig{Name: "retained", URL: fmt.Sprintf("https://retained-%d.example.invalid/mcp", i), TokenFile: "/private/credential", ConnectTimeout: time.Second, DiscoveryTimeout: time.Second, CallTimeout: time.Second, MaxCatalogBytes: 4096, MaxResultBytes: 4096, MaxTools: 128, MaxPages: 32}
		_, err := registry.Bind(config, WorkspaceIdentity{WorkspaceID: fmt.Sprintf("workspace-%d", i), InstanceID: fmt.Sprintf("instance-%d", i), Generation: 1}, WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: int64(100 + i)}, authority)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(state, "bindings.json"))
	if err != nil {
		t.Fatal(err)
	}
	document := deploymentDocumentJSON("https://fresh.example.invalid/mcp", "/private/credential")
	document["servers"] = append(document["servers"].([]any), map[string]any{"name": "second", "url": "https://second.example.invalid/mcp", "token_file": "/private/credential"})
	second := map[string]any{}
	for name, value := range deploymentScope(document) {
		second[name] = value
	}
	second["server"], second["flow_id"], second["instance_id"] = "second", 42, "second-instance"
	document["workspaces"] = append(document["workspaces"].([]any), second)
	deployment, err := OpenDeployment(true, writeDeployment(t, document), state, "lab")
	if deployment != nil || !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("capacity error = %v, %v", deployment, err)
	}
	after, err := os.ReadFile(filepath.Join(state, "bindings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("failed inventory admission persisted a partial reservation")
	}
}

func TestDeployment_ReplacePolicy_RevokesCallsWithinScopeAndRetainsOwnerCleanup(t *testing.T) {
	fixture := newBoundMock(t, mcptest.Options{})
	state := filepath.Join(t.TempDir(), "state")
	registry, err := CreateDurableWorkspaceRegistry(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	deployment, err := OpenDeployment(true, writeDeployment(t, deploymentDocumentJSON(fixture.config.URL, fixture.config.TokenFile)), state, "lab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = deployment.Shutdown(context.Background()) })
	caller := fixture.caller
	caller.PolicyRevision = 1
	if err := deployment.Connect(context.Background(), "fixture", caller); err != nil {
		t.Fatal(err)
	}
	catalog, err := deployment.RefreshCatalog(context.Background(), "fixture", caller, CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	var tool CatalogTool
	for _, candidate := range catalog.Tools {
		if candidate.RawName == "fixture_metadata" {
			tool = candidate
		}
	}
	policy := AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{{ToolApproval: ToolApproval{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: tool.ContractSHA256}, Principals: []Principal{caller.Principal}}}}
	if revision, err := deployment.ReplacePolicy("fixture", 1, policy); err != nil || revision != 2 {
		t.Fatalf("reviewed replacement = %d, %v", revision, err)
	}
	before := fixture.server.Snapshot().Counters.Received
	if _, err := deployment.CallTool(context.Background(), "fixture", caller, tool.ModelName, json.RawMessage(`{}`)); !errors.Is(err, ErrNotApproved) || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("stale caller dispatched: %v", err)
	}
	caller.PolicyRevision = 2
	if result, err := deployment.CallTool(context.Background(), "fixture", caller, tool.ModelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); err != nil || result == nil || fixture.server.Snapshot().Counters.Started != 1 {
		t.Fatalf("reviewed call = %+v, %v", result, err)
	}
	for _, tc := range []struct {
		name string
		edit func(*ScopedToolApproval)
	}{
		{"foreign server", func(a *ScopedToolApproval) { a.Server = "other" }},
		{"foreign user", func(a *ScopedToolApproval) {
			a.Principals = []Principal{{TenantID: "lab", UserID: 8, AgentRole: "pentester"}}
		}},
		{"foreign tenant", func(a *ScopedToolApproval) {
			a.Principals = []Principal{{TenantID: "other", UserID: 7, AgentRole: "pentester"}}
		}},
		{"unconfigured role", func(a *ScopedToolApproval) {
			a.Principals = []Principal{{TenantID: "lab", UserID: 7, AgentRole: "coder"}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			approval := policy.Approvals[0]
			tc.edit(&approval)
			if revision, err := deployment.ReplacePolicy("fixture", 2, AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{approval}}); revision != 0 || !errors.Is(err, ErrInvalidAuthorizationPolicy) {
				t.Fatalf("scope ceiling widened: %d, %v", revision, err)
			}
		})
	}
	if revision, err := deployment.ReplacePolicy("fixture", 2, AuthorizationPolicy{}); revision != 3 || err != nil {
		t.Fatalf("revocation = %d, %v", revision, err)
	}
	before = fixture.server.Snapshot().Counters.Received
	caller.PolicyRevision = 3
	if _, err := deployment.CallTool(context.Background(), "fixture", caller, tool.ModelName, json.RawMessage(`{}`)); !errors.Is(err, ErrNotApproved) || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("disabled policy dispatched: %v", err)
	}
	other := caller
	other.FlowID = 42
	if err := deployment.Close(context.Background(), "fixture", other); !errors.Is(err, ErrWorkspaceDenied) {
		t.Fatalf("foreign owner closed workspace: %v", err)
	}
	caller.PolicyRevision = 2
	if err := deployment.Close(context.Background(), "fixture", caller); err != nil {
		t.Fatalf("revoked owner could not seal cleanup: %v", err)
	}
	if status, err := deployment.RecoveryStatus("fixture", caller); err != nil || !status.Closed || !status.CleanupRequired {
		t.Fatalf("revoked owner lost cleanup status: %+v, %v", status, err)
	}
	if err := deployment.Recover(context.Background(), "fixture", caller, RecoveryRelease, ServerConfig{}, recoveryVerifierFunc(verifiedRecovery)); err != nil {
		t.Fatalf("revoked owner could not verify release: %v", err)
	}
	if fixture.server.Snapshot().Counters.SessionDeletes != 1 {
		t.Fatal("cleanup was replayed")
	}
}

func TestDeployment_Recover_RejectsReplacementCredentialsUnderProtectedRoots(t *testing.T) {
	fixture := newBoundMock(t, mcptest.Options{})
	state := filepath.Join(t.TempDir(), "state")
	registry, err := CreateDurableWorkspaceRegistry(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	protected := filepath.Join(t.TempDir(), "agent-data")
	deployment, err := OpenDeployment(true, writeDeployment(t, deploymentDocumentJSON(fixture.config.URL, fixture.config.TokenFile)), state, "lab", protected)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = deployment.Shutdown(context.Background()) })
	caller := fixture.caller
	caller.PolicyRevision = 1
	if err := deployment.Close(context.Background(), "fixture", caller); err != nil {
		t.Fatal(err)
	}
	replacement := fixture.config
	replacement.TokenFile = filepath.Join(protected, "resources", "credential")
	called := false
	verifier := recoveryVerifierFunc(func(ctx context.Context, request RecoveryRequest) (RecoveryProof, error) {
		called = true
		return verifiedRecovery(ctx, request)
	})
	err = deployment.Recover(context.Background(), "fixture", caller, RecoveryResume, replacement, verifier)
	if !errors.Is(err, ErrInvalidDeployment) || called {
		t.Fatalf("unsafe replacement reached verification/publication: %v, verified=%t", err, called)
	}
	if status, err := deployment.RecoveryStatus("fixture", caller); err != nil || status.Identity.Generation != 1 || !status.Closed {
		t.Fatalf("unsafe replacement changed owner: %+v, %v", status, err)
	}
	if fixture.server.Snapshot().Counters.Received != 0 {
		t.Fatal("unsafe replacement performed network I/O")
	}
}

func TestDeployment_OpenDeployment_AdmitsExplicitRealLabWithoutConnecting(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	registry, err := CreateDurableWorkspaceRegistry(state)
	if err != nil {
		t.Fatal(err)
	}
	if err = registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	document := deploymentDocumentJSON("http://127.0.0.1:19094/", "/private/lab-token")
	deploymentScope(document)["disclosure"] = "rea_lab"
	deployment, err := OpenDeployment(true, writeDeployment(t, document), state, "lab")
	if err != nil {
		t.Fatal(err)
	}
	defer deployment.Shutdown(context.Background())
	result, err := deployment.OperatorState(WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: 41})
	if err != nil || result.Disclosure != "rea_lab" || result.Readiness != "not_prepared" || result.NativeReadiness != "unverified" {
		t.Fatalf("startup activated or rejected real lab: %+v %v", result, err)
	}
}
