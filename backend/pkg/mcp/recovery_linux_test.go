package mcp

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
)

func TestRecovery_Recover_RequiresCompleteCurrentVerification(t *testing.T) {
	for _, test := range []struct {
		name    string
		edit    func(*RecoveryProof)
		failure error
		cancel  bool
	}{
		{name: "wrong action", edit: func(p *RecoveryProof) { p.Action = RecoveryResume }},
		{name: "wrong replacement", edit: func(p *RecoveryProof) { p.ReplacementConfig.URL = "https://other.example.invalid/mcp" }},
		{name: "record id", edit: func(p *RecoveryProof) { p.RecordID++ }}, {name: "record revision", edit: func(p *RecoveryProof) { p.RecordVersion++ }},
		{name: "owner", edit: func(p *RecoveryProof) { p.Owner.FlowID = 42 }}, {name: "instance", edit: func(p *RecoveryProof) { p.PreviousIdentity.InstanceID = "other" }},
		{name: "old generation", edit: func(p *RecoveryProof) { p.NextGeneration = p.PreviousIdentity.Generation }},
		{name: "unknown work", edit: func(p *RecoveryProof) { p.WorkResolved = false }}, {name: "cleanup", edit: func(p *RecoveryProof) { p.CleanupConfirmed = false }},
		{name: "evidence", edit: func(p *RecoveryProof) { p.EvidenceResolved = false }}, {name: "missing reference", edit: func(p *RecoveryProof) { p.EvidenceReference = "" }},
		{name: "long reference", edit: func(p *RecoveryProof) { p.EvidenceReference = strings.Repeat("x", 257) }},
		{name: "unsafe reference", edit: func(p *RecoveryProof) { p.EvidenceReference = "secret\nvalue" }},
		{name: "verifier error", failure: errors.New("verification failed after reading state")}, {name: "cancelled verification", cancel: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture, _ := newDurableBoundMock(t, mcptest.Options{})
			prepareBoundMock(t, &fixture)
			if err := fixture.binding.Close(context.Background(), fixture.caller); err != nil {
				t.Fatal(err)
			}
			before := fixture.server.Snapshot().Counters.Received
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			verifier := recoveryVerifierFunc(func(ctx context.Context, request RecoveryRequest) (RecoveryProof, error) {
				proof, err := verifiedRecovery(ctx, request)
				if test.edit != nil {
					test.edit(&proof)
				}
				if test.cancel {
					cancel()
				}
				return proof, errors.Join(err, test.failure)
			})
			err := fixture.registry.Recover(ctx, fixture.binding, fixture.caller, RecoveryRelease, ServerConfig{}, verifier)
			if !errors.Is(err, ErrRecoveryRequired) {
				t.Fatalf("incomplete verification accepted: %v", err)
			}
			other := fixture.owner
			other.FlowID = 42
			if binding, err := fixture.registry.Bind(fixture.config, fixture.identity, other, fixture.authority); binding != nil || !errors.Is(err, ErrWorkspaceInUse) || fixture.server.Snapshot().Counters.Received != before {
				t.Fatalf("invalid verification released scope: %+v, %v", binding, err)
			}
		})
	}
}

func TestRecovery_Recover_RejectsChangedOwnerAndPendingNativeCleanup(t *testing.T) {
	gate := mcptest.NewGate()
	fixture, _ := newDurableBoundMock(t, mcptest.Options{BeforeCleanup: gate})
	prepareBoundMock(t, &fixture)
	if _, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := gate.WaitEntered(ctx); err != nil {
		t.Fatal(err)
	}
	if err := fixture.binding.Close(ctx, fixture.caller); err != nil {
		t.Fatal(err)
	}
	called := false
	verifier := recoveryVerifierFunc(func(ctx context.Context, request RecoveryRequest) (RecoveryProof, error) {
		called = true
		if fixture.server.Snapshot().Active != 0 {
			return RecoveryProof{}, ErrRecoveryRequired
		}
		return verifiedRecovery(ctx, request)
	})
	other := fixture.caller
	other.FlowID = 42
	if err := fixture.registry.Recover(ctx, fixture.binding, other, RecoveryRelease, ServerConfig{}, verifier); !errors.Is(err, ErrWorkspaceDenied) || called {
		t.Fatalf("other owner reached recovery verifier: %v", err)
	}
	if err := fixture.registry.Recover(ctx, fixture.binding, fixture.caller, RecoveryRelease, ServerConfig{}, verifier); !errors.Is(err, ErrRecoveryRequired) || !called {
		t.Fatalf("pending native cleanup released scope: %v", err)
	}
	gate.Release()
	waitMockState(t, fixture.server, func(s mcptest.Snapshot) bool { return s.Active == 0 && s.Counters.CleanupSettled == 1 })
	changed := recoveryVerifierFunc(func(ctx context.Context, request RecoveryRequest) (RecoveryProof, error) {
		proof, err := verifiedRecovery(ctx, request)
		_ = fixture.binding.Close(ctx, fixture.caller)
		return proof, err
	})
	if err := fixture.registry.Recover(ctx, fixture.binding, fixture.caller, RecoveryRelease, ServerConfig{}, changed); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("stale verification applied: %v", err)
	}
}

func TestRecovery_Recover_RequiresSealedWorkAndEnabledResume(t *testing.T) {
	fixture, _ := newDurableBoundMock(t, mcptest.Options{})
	prepareBoundMock(t, &fixture)
	called := false
	verifier := recoveryVerifierFunc(func(ctx context.Context, request RecoveryRequest) (RecoveryProof, error) {
		called = true
		return verifiedRecovery(ctx, request)
	})
	if err := fixture.registry.Recover(context.Background(), fixture.binding, fixture.caller, RecoveryRelease, ServerConfig{}, verifier); !errors.Is(err, ErrRecoveryRequired) || called {
		t.Fatalf("live binding reached verifier: %v", err)
	}
	if err := fixture.binding.Close(context.Background(), fixture.caller); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.authority.Replace(2, AuthorizationPolicy{}); err != nil {
		t.Fatal(err)
	}
	caller := fixture.caller
	caller.PolicyRevision = 3
	before := fixture.server.Snapshot().Counters.Received
	if err := fixture.registry.Recover(context.Background(), fixture.binding, caller, RecoveryResume, fixture.config, verifier); !errors.Is(err, ErrNotApproved) || !called || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("disabled policy resumed workspace: %v", err)
	}
	other := fixture.owner
	other.FlowID = 42
	if binding, err := fixture.registry.Bind(fixture.config, fixture.identity, other, fixture.authority); binding != nil || !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("disabled resume lost reservation: %+v, %v", binding, err)
	}
}

func TestRecovery_Recover_ResumesFreshGenerationWithoutReplayingCatalogOrCalls(t *testing.T) {
	fixture, path := newDurableBoundMock(t, mcptest.Options{})
	prepareBoundMock(t, &fixture)
	if _, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); err != nil {
		t.Fatal(err)
	}
	if err := fixture.registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Shutdown(context.Background()) })
	authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Restore("mock-instance-001", fixture.owner, authority)
	if err != nil {
		t.Fatal(err)
	}
	caller := fixture.caller
	caller.PolicyRevision = 1
	server := generationMock(t, 41, 2, "fixture-secret-token")
	config := fixture.config
	config.URL = server.URL()
	verifier := recoveryVerifierFunc(func(ctx context.Context, request RecoveryRequest) (RecoveryProof, error) {
		if request.Action != RecoveryResume || request.ReplacementConfig != config {
			t.Error("verifier did not receive the requested replacement configuration")
		}
		return verifiedRecovery(ctx, request)
	})
	if err := registry.Recover(context.Background(), binding, caller, RecoveryResume, config, verifier); err != nil {
		t.Fatal(err)
	}
	if server.Snapshot().Counters.Received != 0 {
		t.Fatal("recovery automatically connected or replayed work")
	}
	if err := binding.Connect(context.Background(), caller); !errors.Is(err, ErrWorkspaceDenied) {
		t.Fatalf("old generation remained usable: %v", err)
	}
	caller.InstanceGeneration = 2
	if catalog, current, err := binding.Catalog(caller); err != nil || catalog != nil || current {
		t.Fatalf("restored catalog became fresh: %+v, %v", catalog, err)
	}
	if err := binding.Connect(context.Background(), caller); err != nil {
		t.Fatal(err)
	}
	catalog, err := binding.RefreshCatalog(context.Background(), caller, CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	var tool CatalogTool
	for _, candidate := range catalog.Tools {
		if candidate.RawName == "fixture_metadata" {
			tool = candidate
		}
	}
	before := server.Snapshot().Counters.Received
	if _, err := binding.CallTool(context.Background(), caller, tool.ModelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); !errors.Is(err, ErrNotApproved) || server.Snapshot().Counters.Received != before {
		t.Fatalf("recovery inherited old contract approval: %v", err)
	}
	if _, err := authority.Replace(1, AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{{ToolApproval: ToolApproval{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: tool.ContractSHA256}, Principals: []Principal{caller.Principal}}}}); err != nil {
		t.Fatal(err)
	}
	caller.PolicyRevision = 2
	result, err := binding.CallTool(context.Background(), caller, tool.ModelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
	if err != nil || result == nil || server.Snapshot().Counters.Started != 1 {
		t.Fatalf("fresh explicit call = %+v, %v", result, err)
	}
	if result.StructuredContent.(map[string]any)["workspace"] != "mock-workspace-001" {
		t.Fatal("recovery changed workspace attribution")
	}
}

func TestRecovery_Recover_PersistsReleaseFenceAndRejectsOldHandles(t *testing.T) {
	fixture, path := newDurableBoundMock(t, mcptest.Options{})
	prepareBoundMock(t, &fixture)
	if err := fixture.binding.Close(context.Background(), fixture.caller); err != nil {
		t.Fatal(err)
	}
	if err := fixture.registry.Recover(context.Background(), fixture.binding, fixture.caller, RecoveryRelease, ServerConfig{}, recoveryVerifierFunc(verifiedRecovery)); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.binding.CallTool(context.Background(), fixture.caller, fixture.modelName, json.RawMessage(`{}`)); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("released handle revived: %v", err)
	}
	if err := fixture.registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Shutdown(context.Background()) })
	owner := fixture.owner
	owner.FlowID = 42
	if binding, err := registry.Bind(fixture.config, fixture.identity, owner, fixture.authority); binding != nil || !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("release permitted stale generation: %+v, %v", binding, err)
	}
	server := generationMock(t, 42, 2, "new-owner-token")
	config := fixture.config
	config.URL = server.URL()
	config.TokenFile = filepath.Join(t.TempDir(), "credential")
	if err := os.WriteFile(config.TokenFile, []byte("new-owner-token"), 0600); err != nil {
		t.Fatal(err)
	}
	identity := fixture.identity
	identity.Generation = 2
	authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Bind(config, identity, owner, authority)
	if err != nil {
		t.Fatal(err)
	}
	caller := fixture.caller
	caller.FlowID = 42
	caller.InstanceGeneration = 2
	caller.PolicyRevision = 1
	if err := binding.Connect(context.Background(), caller); err != nil {
		t.Fatal(err)
	}
	if catalog, err := binding.RefreshCatalog(context.Background(), caller, CatalogOptions{Profile: PortableObjectV1}); err != nil || catalog == nil {
		t.Fatalf("verified new owner failed: %+v, %v", catalog, err)
	}
	if fixture.server.Snapshot().Counters.SessionDeletes != 1 {
		t.Fatal("handover replayed old cleanup")
	}
}

func generationMock(t *testing.T, flow int64, generation uint64, token string) *mcptest.Server {
	t.Helper()
	server, err := mcptest.Start(mcptest.Options{Token: token, Access: &mcptest.WorkspaceAccess{Owner: mcptest.AccessPrincipal{TenantID: "lab", UserID: 7, FlowID: flow}, WorkspaceID: "mock-workspace-001", InstanceID: "mock-instance-001", Generation: generation}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Close(ctx)
	})
	return server
}
