package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
	"pentagi/internal/mcptest"
)

type wireRequest struct {
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Verb    string          `json:"-"`
	Auth    string          `json:"-"`
	Version string          `json:"-"`
}

type wireFixture struct {
	mu       sync.Mutex
	requests []wireRequest
	server   *httptest.Server
}

func newWireFixture(t *testing.T, override func(http.ResponseWriter, *http.Request, wireRequest) bool) *wireFixture {
	t.Helper()
	f := &wireFixture{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message wireRequest
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
				t.Errorf("decode request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		message.Verb, message.Auth, message.Version = r.Method, r.Header.Get("Authorization"), r.Header.Get("MCP-Protocol-Version")
		f.mu.Lock()
		f.requests = append(f.requests, message)
		f.mu.Unlock()
		if override != nil && override(w, r, message) {
			return
		}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		switch message.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "fixture-session")
			writeWireResult(w, message, `{"protocolVersion":"2025-11-25","capabilities":{"tools":{}},"serverInfo":{"name":"fixture","version":"1"},"instructions":"untrusted remote instructions"}`)
		case "tools/list":
			writeWireResult(w, message, `{"tools":[{"name":"inspect","inputSchema":{"type":"object"}}],"nextCursor":"page-two"}`)
		case "tools/call":
			writeWireResult(w, message, `{"content":[{"type":"text","text":"observed"}],"structuredContent":{"address":18446744073709551615}}`)
		default:
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *wireFixture) snapshot() []wireRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]wireRequest(nil), f.requests...)
}

func writeWireResult(w http.ResponseWriter, request wireRequest, result string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(request.ID) + `,"result":` + result + `}`))
}

func newTestClient(t *testing.T, endpoint string, change func(*ServerConfig)) *Client {
	t.Helper()
	client, err := NewClient(testServerConfig(t, endpoint, change))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = client.Close(ctx)
	})
	return client
}

func testServerConfig(t *testing.T, endpoint string, change func(*ServerConfig)) ServerConfig {
	t.Helper()
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("fixture-secret-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	config := ServerConfig{Name: "fixture", URL: endpoint, TokenFile: token,
		ConnectTimeout: 2 * time.Second, DiscoveryTimeout: time.Second, CallTimeout: time.Second,
		MaxCatalogBytes: 4096, MaxResultBytes: 4096, MaxTools: 128, MaxPages: 32}
	if change != nil {
		change(&config)
	}
	return config
}

func connectTestClient(t *testing.T, client *Client) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
}

func awaitSignal(t *testing.T, signal <-chan struct{}, label string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", label)
	}
}

func newCatalogMock(t *testing.T, options mcptest.Options, change func(*ServerConfig)) (*Client, *mcptest.Server) {
	t.Helper()
	options.Token = "fixture-secret-token"
	server, err := mcptest.Start(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	client := newTestClient(t, server.URL(), change)
	connectTestClient(t, client)
	return client, server
}

type catalogRefreshResult struct {
	snapshot *CatalogSnapshot
	err      error
}

type clientCallResult struct {
	result *protocol.CallToolResult
	err    error
}

func awaitClientCall(t *testing.T, done <-chan clientCallResult) clientCallResult {
	t.Helper()
	select {
	case result := <-done:
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("client call did not settle")
		return clientCallResult{}
	}
}
func waitMockState(t *testing.T, server *mcptest.Server, predicate func(mcptest.Snapshot) bool) mcptest.Snapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	state, err := server.Wait(ctx, predicate)
	if err != nil {
		t.Fatalf("mock state did not settle: %v, %+v", err, state)
	}
	return state
}

func awaitCatalog(t *testing.T, done <-chan catalogRefreshResult) catalogRefreshResult {
	t.Helper()
	select {
	case result := <-done:
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("catalog refresh did not settle")
		return catalogRefreshResult{}
	}
}

type authorizedFixture struct {
	client    *Client
	server    *mcptest.Server
	authority *PolicyAuthority
	caller    AuthorizationContext
	modelName string
	config    AuthorizationPolicy
}

func newAuthorizedMock(t *testing.T, options mcptest.Options) authorizedFixture {
	t.Helper()
	client, server := newCatalogMock(t, options, func(c *ServerConfig) { c.CallTimeout = 5 * time.Second })
	catalog, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range catalog.Tools {
		if tool.RawName != "fixture_metadata" {
			continue
		}
		principal := Principal{TenantID: "lab", UserID: 7, AgentRole: "pentester"}
		config := AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{{
			ToolApproval: ToolApproval{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: tool.ContractSHA256},
			Principals:   []Principal{principal, {TenantID: "lab", UserID: 8, AgentRole: "coder"}},
		}}}
		authority, err := NewPolicyAuthority(config)
		if err != nil {
			t.Fatal(err)
		}
		return authorizedFixture{client: client, server: server, authority: authority,
			caller: AuthorizationContext{Principal: principal, PolicyRevision: 1}, modelName: tool.ModelName, config: config}
	}
	t.Fatal("fixture metadata tool missing")
	return authorizedFixture{}
}

type boundFixture struct {
	registry  *WorkspaceRegistry
	binding   *BoundWorkspace
	server    *mcptest.Server
	authority *PolicyAuthority
	config    ServerConfig
	identity  WorkspaceIdentity
	owner     WorkspaceOwner
	caller    WorkspaceCaller
	modelName string
}

func newBoundMock(t *testing.T, options mcptest.Options) boundFixture {
	t.Helper()
	options.Token = "fixture-secret-token"
	options.Access = &mcptest.WorkspaceAccess{
		Owner: mcptest.AccessPrincipal{TenantID: "lab", UserID: 7, FlowID: 41}, WorkspaceID: "mock-workspace-001", InstanceID: "mock-instance-001", Generation: 1,
		OtherCredentials: []mcptest.AccessCredential{{Token: "other-flow-token", Principal: mcptest.AccessPrincipal{TenantID: "lab", UserID: 7, FlowID: 42}}},
	}
	server, err := mcptest.Start(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	config := testServerConfig(t, server.URL(), func(c *ServerConfig) { c.CallTimeout = 5 * time.Second })
	identity := WorkspaceIdentity{WorkspaceID: "mock-workspace-001", InstanceID: "mock-instance-001", Generation: 1}
	owner := WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: 41}
	registry := NewWorkspaceRegistry()
	binding, err := registry.Bind(config, identity, owner, authority)
	if err != nil {
		t.Fatal(err)
	}
	caller := WorkspaceCaller{AuthorizationContext: AuthorizationContext{Principal: Principal{TenantID: "lab", UserID: 7, AgentRole: "pentester"}, PolicyRevision: 1}, FlowID: 41, InstanceGeneration: 1}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = binding.Close(ctx, caller)
	})
	return boundFixture{registry: registry, binding: binding, server: server, authority: authority, config: config, identity: identity, owner: owner, caller: caller}
}

func prepareBoundMock(t *testing.T, fixture *boundFixture) {
	t.Helper()
	if err := fixture.binding.Connect(context.Background(), fixture.caller); err != nil {
		t.Fatal(err)
	}
	catalog, err := fixture.binding.RefreshCatalog(context.Background(), fixture.caller, CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range catalog.Tools {
		if tool.RawName != "fixture_metadata" {
			continue
		}
		policy := AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{{ToolApproval: ToolApproval{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: tool.ContractSHA256},
			Principals: []Principal{fixture.caller.Principal, {TenantID: "lab", UserID: 8, AgentRole: "coder"}}}}}
		if revision, err := fixture.authority.Replace(1, policy); revision != 2 || err != nil {
			t.Fatalf("bound contract review = %d, %v", revision, err)
		}
		fixture.caller.PolicyRevision, fixture.modelName = 2, tool.ModelName
		return
	}
	t.Fatal("bound fixture metadata tool missing")
}

func newDurableBoundMock(t *testing.T, options mcptest.Options) (boundFixture, string) {
	t.Helper()
	fixture := newBoundMock(t, options)
	path := filepath.Join(t.TempDir(), "journal")
	registry, err := CreateDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Bind(fixture.config, fixture.identity, fixture.owner, fixture.authority)
	if err != nil {
		t.Fatal(err)
	}
	fixture.registry, fixture.binding = registry, binding
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = registry.Shutdown(ctx)
	})
	return fixture, path
}

type recoveryVerifierFunc func(context.Context, RecoveryRequest) (RecoveryProof, error)

func (f recoveryVerifierFunc) Verify(ctx context.Context, request RecoveryRequest) (RecoveryProof, error) {
	return f(ctx, request)
}

func verifiedRecovery(ctx context.Context, request RecoveryRequest) (RecoveryProof, error) {
	if err := ctx.Err(); err != nil {
		return RecoveryProof{}, err
	}
	return RecoveryProof{Action: request.Action, ReplacementConfig: request.ReplacementConfig, RecordID: request.RecordID, RecordVersion: request.RecordVersion, Owner: request.Owner, PreviousIdentity: request.Identity, NextGeneration: request.Identity.Generation + 1,
		WorkResolved: true, CleanupConfirmed: true, EvidenceResolved: true, EvidenceReference: "synthetic:verified-recovery"}, nil
}

func deploymentDocumentJSON(url, token string) map[string]any {
	return map[string]any{"version": 1, "profile": "fixed-owner-v1", "servers": []any{map[string]any{"name": "fixture", "url": url, "token_file": token}}, "workspaces": []any{map[string]any{"server": "fixture", "tenant_id": "lab", "user_id": 7, "flow_id": 41, "workspace_id": "mock-workspace-001", "instance_id": "mock-instance-001", "generation": 1, "roles": []any{"pentester"}, "disclosure": "operator_only", "approvals": []any{}}}}
}

func deploymentScope(document map[string]any) map[string]any {
	return document["workspaces"].([]any)[0].(map[string]any)
}

func writeDeployment(t *testing.T, document map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "deployment.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newInvocationRig(t *testing.T, options mcptest.Options) (boundFixture, *Deployment, InvocationRequest, string) {
	t.Helper()
	fixture, path := newDurableBoundMock(t, options)
	prepareBoundMock(t, &fixture)
	catalog, _, err := fixture.binding.Catalog(fixture.caller)
	if err != nil {
		t.Fatal(err)
	}
	request := InvocationRequest{CallID: "call-durable", ModelName: fixture.modelName, CatalogRevision: catalog.Revision, Arguments: json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)}
	for _, tool := range catalog.Tools {
		if tool.ModelName == request.ModelName {
			request.ContractSHA256 = tool.ContractSHA256
		}
	}
	deployment := &Deployment{registry: fixture.registry, entries: map[string]*deploymentEntry{"fixture": {binding: fixture.binding, owner: fixture.owner, config: fixture.config, identity: fixture.identity, authority: fixture.authority, roles: map[string]bool{"pentester": true}}}}
	return fixture, deployment, request, path
}

func newREAQualificationRig(t *testing.T, fault string) (*Deployment, WorkspaceOwner, WorkspaceCaller, *wireFixture, CatalogTool, string) {
	t.Helper()
	peer := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, request wireRequest) bool {
		for key, value := range map[string]string{"X-Pentagi-Workspace-Profile": "fixed-owner-v1", "X-Pentagi-Tenant": "lab", "X-Pentagi-User": "7", "X-Pentagi-Flow": "41", "X-Pentagi-Workspace": "mock-workspace-001", "X-Pentagi-Instance": "mock-instance-001", "X-Pentagi-Generation": "1"} {
			w.Header().Set(key, value)
		}
		if request.Method == "initialize" {
			name := "rea"
			if fault == "identity" {
				name = "different-server"
			}
			data, _ := json.Marshal(map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": name, "version": "7.0.0"}})
			writeWireResult(w, request, string(data))
			return true
		}
		if request.Method == "tools/list" {
			tools := []any{}
			for _, name := range []string{"observe_debugger_status", "observe_debugger_modules", "read_debugger_evidence"} {
				shape := map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
				if name == "read_debugger_evidence" {
					shape["properties"] = map[string]any{"evidence_id": map[string]string{"type": "string"}, "offset": map[string]string{"type": "number"}, "limit": map[string]string{"type": "number"}}
					shape["required"] = []string{"evidence_id", "offset", "limit"}
				}
				if fault == "schema" && name == "observe_debugger_status" {
					shape["properties"] = map[string]any{"extra": map[string]string{"type": "string"}}
				}
				tools = append(tools, map[string]any{"name": name, "inputSchema": shape})
			}
			data, _ := json.Marshal(map[string]any{"tools": tools})
			writeWireResult(w, request, string(data))
			return true
		}
		return false
	})
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("fixture-secret-token"), 0600); err != nil {
		t.Fatal(err)
	}
	document := deploymentDocumentJSON(peer.server.URL, token)
	deploymentScope(document)["disclosure"] = "rea_mock"
	server := document["servers"].([]any)[0].(map[string]any)
	server["max_result_bytes"] = 16777216
	if fault == "budget" {
		server["max_result_bytes"] = 4096
	}
	state := filepath.Join(t.TempDir(), "state")
	registry, err := CreateDurableWorkspaceRegistry(state)
	if err != nil {
		t.Fatal(err)
	}
	if err = registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	deployment, err := OpenDeployment(true, writeDeployment(t, document), state, "lab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = deployment.Shutdown(context.Background()) })
	owner := WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: 41}
	name, caller, err := deployment.OwnerRoute(owner)
	if err != nil {
		t.Fatal(err)
	}
	if err = deployment.Connect(context.Background(), name, caller); err != nil {
		t.Fatal(err)
	}
	catalog, err := deployment.RefreshCatalog(context.Background(), name, caller, CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	policy := AuthorizationPolicy{Enabled: true}
	var status CatalogTool
	for _, tool := range catalog.Tools {
		policy.Approvals = append(policy.Approvals, ScopedToolApproval{ToolApproval: ToolApproval{Server: name, RawName: tool.RawName, ContractSHA256: tool.ContractSHA256}, Principals: []Principal{caller.Principal}})
		if tool.RawName == "observe_debugger_status" {
			status = tool
		}
	}
	if _, err = deployment.ReplacePolicy(name, 1, policy); err != nil {
		t.Fatal(err)
	}
	caller.PolicyRevision = 2
	return deployment, owner, caller, peer, status, catalog.Revision
}
