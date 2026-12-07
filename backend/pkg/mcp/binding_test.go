package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pentagi/internal/mcptest"
)

func TestBinding_Bind_ValidatesBeforeReservationOrIO(t *testing.T) {
	config := testServerConfig(t, "http://127.0.0.1:1/mcp", nil)
	config.TokenFile = filepath.Join(t.TempDir(), "missing-token")
	identity := WorkspaceIdentity{WorkspaceID: "workspace-1", InstanceID: "instance-1", Generation: 1}
	owner := WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: 41}
	authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		edit func(*ServerConfig, *WorkspaceIdentity, *WorkspaceOwner, **PolicyAuthority)
	}{
		{"missing user", func(_ *ServerConfig, _ *WorkspaceIdentity, o *WorkspaceOwner, _ **PolicyAuthority) { o.UserID = 0 }},
		{"missing flow", func(_ *ServerConfig, _ *WorkspaceIdentity, o *WorkspaceOwner, _ **PolicyAuthority) { o.FlowID = 0 }},
		{"invalid tenant", func(_ *ServerConfig, _ *WorkspaceIdentity, o *WorkspaceOwner, _ **PolicyAuthority) {
			o.TenantID = "Lab"
		}},
		{"missing workspace", func(_ *ServerConfig, i *WorkspaceIdentity, _ *WorkspaceOwner, _ **PolicyAuthority) {
			i.WorkspaceID = ""
		}},
		{"invalid instance", func(_ *ServerConfig, i *WorkspaceIdentity, _ *WorkspaceOwner, _ **PolicyAuthority) {
			i.InstanceID = "../instance"
		}},
		{"long instance", func(_ *ServerConfig, i *WorkspaceIdentity, _ *WorkspaceOwner, _ **PolicyAuthority) {
			i.InstanceID = strings.Repeat("a", 129)
		}},
		{"missing generation", func(_ *ServerConfig, i *WorkspaceIdentity, _ *WorkspaceOwner, _ **PolicyAuthority) { i.Generation = 0 }},
		{"missing authority", func(_ *ServerConfig, _ *WorkspaceIdentity, _ *WorkspaceOwner, a **PolicyAuthority) { *a = nil }},
		{"zero authority", func(_ *ServerConfig, _ *WorkspaceIdentity, _ *WorkspaceOwner, a **PolicyAuthority) {
			*a = new(PolicyAuthority)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg, id, user, policy := config, identity, owner, authority
			test.edit(&cfg, &id, &user, &policy)
			registry := NewWorkspaceRegistry()
			if binding, err := registry.Bind(cfg, id, user, policy); binding != nil || !errors.Is(err, ErrInvalidWorkspace) {
				t.Fatalf("invalid reservation = %+v, %v", binding, err)
			}
			if binding, err := registry.Bind(config, identity, owner, authority); binding == nil || err != nil {
				t.Fatalf("failed claim consumed reservation: %+v, %v", binding, err)
			}
		})
	}
	for _, registry := range []*WorkspaceRegistry{nil, new(WorkspaceRegistry)} {
		if binding, err := registry.Bind(config, identity, owner, authority); binding != nil || !errors.Is(err, ErrInvalidWorkspace) {
			t.Fatalf("uninitialized registry accepted claim: %+v, %v", binding, err)
		}
	}
	registry := NewWorkspaceRegistry()
	bad := config
	bad.URL = "http://example.invalid/mcp"
	var invalidConfig *RequestError
	if binding, err := registry.Bind(bad, identity, owner, authority); binding != nil || !errors.As(err, &invalidConfig) || invalidConfig.Kind != "invalid_configuration" {
		t.Fatalf("invalid client config accepted: %+v, %v", binding, err)
	}
	first, err := registry.Bind(config, identity, owner, authority)
	if first == nil || err != nil {
		t.Fatalf("metadata-only bind accessed missing credential/endpoint: %+v, %v", first, err)
	}
	if second, err := registry.Bind(config, identity, owner, authority); err != nil || second != first {
		t.Fatalf("identical claim replaced live handle: %+v, %v", second, err)
	}
	disabled, err := NewPolicyAuthority(AuthorizationPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	binding, err := NewWorkspaceRegistry().Bind(config, identity, owner, disabled)
	if err != nil {
		t.Fatal(err)
	}
	caller := WorkspaceCaller{AuthorizationContext: AuthorizationContext{Principal: Principal{TenantID: "lab", UserID: 7, AgentRole: "pentester"}, PolicyRevision: 1}, FlowID: 41, InstanceGeneration: 1}
	var denied *RequestError
	if err := binding.Connect(context.Background(), caller); !errors.Is(err, ErrNotApproved) || !errors.As(err, &denied) || denied.Kind != "approval_policy_disabled" {
		t.Fatalf("disabled binding accessed missing credentials: %v", err)
	}
}

func TestBinding_Bind_RejectsConflictingOwnersAndIdentityAliases(t *testing.T) {
	fixture := newBoundMock(t, mcptest.Options{})
	for _, test := range []struct {
		name string
		edit func(*ServerConfig, *WorkspaceIdentity, *WorkspaceOwner)
	}{
		{"other flow", func(_ *ServerConfig, _ *WorkspaceIdentity, o *WorkspaceOwner) { o.FlowID = 42 }},
		{"other user", func(_ *ServerConfig, _ *WorkspaceIdentity, o *WorkspaceOwner) { o.UserID = 8 }},
		{"other tenant", func(_ *ServerConfig, _ *WorkspaceIdentity, o *WorkspaceOwner) { o.TenantID = "other" }},
		{"other workspace", func(_ *ServerConfig, i *WorkspaceIdentity, _ *WorkspaceOwner) { i.WorkspaceID = "other-workspace" }},
		{"other generation", func(_ *ServerConfig, i *WorkspaceIdentity, _ *WorkspaceOwner) { i.Generation = 2 }},
		{"server alias", func(c *ServerConfig, _ *WorkspaceIdentity, _ *WorkspaceOwner) { c.Name = "alias" }},
		{"endpoint alias", func(c *ServerConfig, _ *WorkspaceIdentity, o *WorkspaceOwner) { c.URL += "/alias"; o.FlowID = 42 }},
		{"instance alias", func(_ *ServerConfig, i *WorkspaceIdentity, o *WorkspaceOwner) {
			i.InstanceID = "other-instance"
			o.FlowID = 42
		}},
		{"flow rebind", func(c *ServerConfig, i *WorkspaceIdentity, _ *WorkspaceOwner) {
			c.URL += "/other"
			i.InstanceID = "other-instance"
		}},
		{"credential replacement", func(c *ServerConfig, _ *WorkspaceIdentity, _ *WorkspaceOwner) { c.TokenFile += ".other" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			config, identity, owner := fixture.config, fixture.identity, fixture.owner
			test.edit(&config, &identity, &owner)
			binding, err := fixture.registry.Bind(config, identity, owner, fixture.authority)
			var failure *RequestError
			if binding != nil || !errors.Is(err, ErrWorkspaceInUse) || !errors.As(err, &failure) || failure.Outcome != "not_dispatched" {
				t.Fatalf("conflicting reservation = %+v, %v", binding, err)
			}
		})
	}
	if fixture.server.Snapshot().Counters.Received != 0 {
		t.Fatal("reservation conflict accessed endpoint")
	}
	alternate, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if binding, err := fixture.registry.Bind(fixture.config, fixture.identity, fixture.owner, alternate); binding != nil || !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("claim changed policy authority: %+v, %v", binding, err)
	}
	prepareBoundMock(t, &fixture)
	if result, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); err != nil || result == nil {
		t.Fatalf("conflict replaced the original owner: %+v, %v", result, err)
	}
}

func TestBinding_Bind_BoundsRetainedReservations(t *testing.T) {
	fixture := newBoundMock(t, mcptest.Options{})
	registry := NewWorkspaceRegistry()
	for index := 1; index <= 17; index++ {
		config, identity, owner := fixture.config, fixture.identity, fixture.owner
		config.URL = fmt.Sprintf("http://127.0.0.1:%d/mcp", 10000+index)
		identity.InstanceID, owner.FlowID = fmt.Sprintf("instance-%d", index), int64(index)
		binding, err := registry.Bind(config, identity, owner, fixture.authority)
		if index <= 16 {
			if err != nil || binding == nil {
				t.Fatalf("bounded reservation %d rejected: %v", index, err)
			}
		} else {
			var failure *RequestError
			if binding != nil || !errors.Is(err, ErrWorkspaceInUse) || !errors.As(err, &failure) || failure.Kind != "workspace_limit" {
				t.Fatalf("reservation limit bypassed: %+v, %v", binding, err)
			}
		}
	}
	if fixture.server.Snapshot().Counters.Received != 0 {
		t.Fatal("metadata reservations dispatched work")
	}
}

func TestBinding_CallTool_RejectsNonownersAcrossSessionLifecycle(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*WorkspaceCaller)
	}{
		{"other flow", func(c *WorkspaceCaller) { c.FlowID = 42 }},
		{"other user with approved role", func(c *WorkspaceCaller) { c.Principal.UserID = 8; c.Principal.AgentRole = "coder" }},
		{"other tenant", func(c *WorkspaceCaller) { c.Principal.TenantID = "other" }},
		{"missing flow", func(c *WorkspaceCaller) { c.FlowID = 0 }},
		{"missing generation", func(c *WorkspaceCaller) { c.InstanceGeneration = 0 }},
		{"other generation", func(c *WorkspaceCaller) { c.InstanceGeneration = 2 }},
		{"invalid role", func(c *WorkspaceCaller) { c.Principal.AgentRole = "*" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newBoundMock(t, mcptest.Options{})
			other := fixture.caller
			test.edit(&other)
			if err := fixture.binding.Connect(context.Background(), other); !errors.Is(err, ErrWorkspaceDenied) {
				t.Fatalf("other owner initialized workspace: %v", err)
			}
			if fixture.server.Snapshot().Counters.Received != 0 {
				t.Fatal("denied initialize reached endpoint")
			}
			prepareBoundMock(t, &fixture)
			other.PolicyRevision = 2
			before := fixture.server.Snapshot().Counters.Received
			if catalog, err := fixture.binding.RefreshCatalog(context.Background(), other, CatalogOptions{Profile: PortableObjectV1}); catalog != nil || !errors.Is(err, ErrWorkspaceDenied) {
				t.Fatalf("other owner discovered catalog: %+v, %v", catalog, err)
			}
			result, err := fixture.binding.CallTool(context.Background(), other, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001","flow_id":41,"user_id":7}`))
			var failure *RequestError
			if result != nil || !errors.Is(err, ErrWorkspaceDenied) || !errors.As(err, &failure) || failure.Outcome != "not_dispatched" {
				t.Fatalf("other owner called tool: %+v, %v", result, err)
			}
			if catalog, current, err := fixture.binding.Catalog(other); catalog != nil || current || !errors.Is(err, ErrWorkspaceDenied) {
				t.Fatalf("other owner read retained history: %+v, %v", catalog, err)
			}
			if err := fixture.binding.Close(context.Background(), other); !errors.Is(err, ErrWorkspaceDenied) {
				t.Fatalf("other owner closed session: %v", err)
			}
			if state := fixture.server.Snapshot(); state.Counters.Received != before || state.Counters.Started != 0 || state.Counters.SessionDeletes != 0 {
				t.Fatalf("other owner reached workspace: %+v", state.Counters)
			}
			if result, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); err != nil || result == nil {
				t.Fatalf("denied owner damaged binding: %+v, %v", result, err)
			}
		})
	}
}

func TestBinding_CallTool_ComposesScopeContractAndRevocation(t *testing.T) {
	for _, framing := range []string{"json", "sse"} {
		t.Run(framing, func(t *testing.T) {
			fixture := newBoundMock(t, mcptest.Options{Framing: framing, Catalog: "paged"})
			prepareBoundMock(t, &fixture)
			result, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			if err != nil || result == nil || result.IsError {
				t.Fatalf("bound workflow = %+v, %v", result, err)
			}
			data := result.StructuredContent.(map[string]any)
			artifact := data["fixture"].(map[string]any)
			if data["workspace"] != "mock-workspace-001" || data["instance"] != "mock-instance-001" || artifact["sha256"] != "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" {
				t.Fatalf("bound provenance changed: %+v", data)
			}
			if revision, err := fixture.authority.Replace(2, AuthorizationPolicy{}); revision != 3 || err != nil {
				t.Fatalf("disable bound authority = %d, %v", revision, err)
			}
			before := fixture.server.Snapshot().Counters.Received
			fresh := fixture.caller
			fresh.PolicyRevision = 3
			if _, err := fixture.binding.RefreshCatalog(context.Background(), fresh, CatalogOptions{Profile: PortableObjectV1}); !errors.Is(err, ErrNotApproved) {
				t.Fatalf("disabled policy allowed discovery: %v", err)
			}
			if _, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{}`)); !errors.Is(err, ErrNotApproved) {
				t.Fatalf("stale caller bypassed binding policy: %v", err)
			}
			if fixture.server.Snapshot().Counters.Received != before {
				t.Fatal("revoked metadata or tool operation reached endpoint")
			}
			if err := fixture.binding.Close(context.Background(), fixture.caller); err != nil {
				t.Fatalf("revocation prevented owner cleanup: %v", err)
			}
			if err := fixture.binding.Close(context.Background(), fixture.caller); err != nil || fixture.server.Snapshot().Counters.SessionDeletes != 1 {
				t.Fatalf("repeated close replayed cleanup: %v", err)
			}
			other := fixture.owner
			other.FlowID = 42
			if next, err := fixture.registry.Bind(fixture.config, fixture.identity, other, fixture.authority); next != nil || !errors.Is(err, ErrWorkspaceInUse) {
				t.Fatalf("closed socket released workspace: %+v, %v", next, err)
			}
			if next, err := fixture.registry.Bind(fixture.config, fixture.identity, fixture.owner, fixture.authority); next != nil || !errors.Is(err, ErrWorkspaceInUse) {
				t.Fatalf("closed handle became a fresh binding: %+v, %v", next, err)
			}
		})
	}
}

func TestBinding_Close_RetainsHistoryAndUnsettledCleanupOwnership(t *testing.T) {
	gate := mcptest.NewGate()
	fixture := newBoundMock(t, mcptest.Options{BeforeCleanup: gate})
	prepareBoundMock(t, &fixture)
	if result, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); err != nil || result == nil {
		t.Fatalf("bound observation = %+v, %v", result, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := gate.WaitEntered(ctx); err != nil {
		t.Fatal(err)
	}
	if err := fixture.binding.Close(ctx, fixture.caller); err != nil {
		t.Fatal(err)
	}
	if state := fixture.server.Snapshot(); state.Counters.SessionDeletes != 1 || state.Counters.CleanupSettled != 0 {
		t.Fatalf("session close falsely settled native cleanup: %+v", state.Counters)
	}
	if catalog, current, err := fixture.binding.Catalog(fixture.caller); err != nil || catalog == nil || current {
		t.Fatalf("owner lost historical catalog: %+v, %v", catalog, err)
	}
	other := fixture.owner
	other.FlowID = 42
	if binding, err := fixture.registry.Bind(fixture.config, fixture.identity, other, fixture.authority); binding != nil || !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("pending cleanup released reservation: %+v, %v", binding, err)
	}
	gate.Release()
	waitMockState(t, fixture.server, func(s mcptest.Snapshot) bool { return s.Counters.CleanupSettled == 1 && s.Active == 0 })
	if binding, err := fixture.registry.Bind(fixture.config, fixture.identity, other, fixture.authority); binding != nil || !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("cleanup counter silently authorized rebind: %+v, %v", binding, err)
	}
}

func TestBinding_CallTool_RetainsReservationAfterUnknownOutcome(t *testing.T) {
	fixture := newBoundMock(t, mcptest.Options{Fault: "disconnect"})
	prepareBoundMock(t, &fixture)
	result, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
	var failure *RequestError
	if result != nil || !errors.As(err, &failure) || failure.Outcome != "unknown" {
		t.Fatalf("unknown bound outcome = %+v, %v", result, err)
	}
	before := fixture.server.Snapshot().Counters.Received
	if _, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); !errors.Is(err, ErrUnusable) {
		t.Fatalf("uncertain bound call was replayed: %v", err)
	}
	other := fixture.owner
	other.FlowID = 42
	if binding, err := fixture.registry.Bind(fixture.config, fixture.identity, other, fixture.authority); binding != nil || !errors.Is(err, ErrWorkspaceInUse) || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("uncertain ownership was replaced: %+v, %v", binding, err)
	}
}

func TestBinding_Bind_SerializesConcurrentFlowClaims(t *testing.T) {
	fixture := newBoundMock(t, mcptest.Options{})
	registry := NewWorkspaceRegistry()
	start := make(chan struct{})
	type claim struct {
		binding *BoundWorkspace
		err     error
	}
	done := make(chan claim, 2)
	for _, flow := range []int64{41, 42} {
		go func() {
			select {
			case <-start:
			case <-time.After(5 * time.Second):
				done <- claim{err: errors.New("claim start timed out")}
				return
			}
			owner := fixture.owner
			owner.FlowID = flow
			binding, err := registry.Bind(fixture.config, fixture.identity, owner, fixture.authority)
			done <- claim{binding: binding, err: err}
		}()
	}
	close(start)
	winners, denied := 0, 0
	for index := 0; index < 2; index++ {
		select {
		case result := <-done:
			if result.binding != nil && result.err == nil {
				winners++
			} else if result.binding == nil && errors.Is(result.err, ErrWorkspaceInUse) {
				denied++
			} else {
				t.Fatalf("flow claim = %+v", result)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("flow claims did not settle")
		}
	}
	if winners != 1 || denied != 1 || fixture.server.Snapshot().Counters.Received != 0 {
		t.Fatalf("exclusive claims = winners %d denied %d", winners, denied)
	}
}

func TestBinding_Connect_RequiresOwnedContextAndVerifiedProfile(t *testing.T) {
	fixture := newBoundMock(t, mcptest.Options{})
	if err := fixture.binding.client.Connect(context.Background()); !errors.Is(err, ErrWorkspaceDenied) || fixture.server.Snapshot().Counters.Received != 0 {
		t.Fatalf("raw client bypassed binding context: %v", err)
	}
	if err := fixture.binding.Connect(context.Background(), fixture.caller); err != nil {
		t.Fatal(err)
	}
	ownedContext, err := fixture.binding.context(context.Background(), fixture.caller)
	if err != nil {
		t.Fatal(err)
	}
	before := fixture.server.Snapshot().Counters.Received
	if _, err := fixture.binding.client.CallTool(ownedContext, "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); !errors.Is(err, ErrWorkspaceDenied) || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("raw call bypassed bound live authority: %v", err)
	}
	for _, corrupt := range []string{"missing profile", "generation", "flow", "workspace", "instance", "user", "tenant"} {
		t.Run(corrupt, func(t *testing.T) {
			wire := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				for name, value := range map[string]string{"X-Pentagi-Workspace-Profile": "fixed-owner-v1", "X-Pentagi-Tenant": "lab", "X-Pentagi-User": "7", "X-Pentagi-Flow": "41", "X-Pentagi-Workspace": "mock-workspace-001", "X-Pentagi-Instance": "mock-instance-001", "X-Pentagi-Generation": "1"} {
					w.Header().Set(name, value)
				}
				if corrupt == "missing profile" {
					w.Header().Del("X-Pentagi-Workspace-Profile")
				} else {
					w.Header().Set("X-Pentagi-"+corrupt, "wrong")
				}
				return false
			})
			registry := NewWorkspaceRegistry()
			config := testServerConfig(t, wire.server.URL, nil)
			binding, err := registry.Bind(config, fixture.identity, fixture.owner, fixture.authority)
			if err != nil {
				t.Fatal(err)
			}
			err = binding.Connect(context.Background(), fixture.caller)
			var failure *RequestError
			if !errors.Is(err, ErrWorkspaceDenied) || !errors.As(err, &failure) || failure.Kind != "workspace_profile_unverified" || failure.Outcome != "unknown" || len(wire.snapshot()) != 1 {
				t.Fatalf("unverified profile accepted: %v, requests %d", err, len(wire.snapshot()))
			}
			if _, current, err := binding.Catalog(fixture.caller); err != nil || current {
				t.Fatalf("unverified connection became current: %v", err)
			}
			other := fixture.owner
			other.FlowID = 42
			if next, err := registry.Bind(config, fixture.identity, other, fixture.authority); next != nil || !errors.Is(err, ErrWorkspaceInUse) {
				t.Fatalf("unverified outcome released ownership: %+v, %v", next, err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = binding.Close(ctx, fixture.caller)
		})
	}
}
