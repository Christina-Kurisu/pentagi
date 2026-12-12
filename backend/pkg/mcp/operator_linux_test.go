package mcp

import (
	"context"
	"errors"
	"pentagi/internal/mcptest"
	"testing"
)

func TestOperator_OperatorState_ExposesUnboundMetadataWithoutControlAuthority(t *testing.T) {
	fixture, deployment, request, _ := newInvocationRig(t, mcptest.Options{})
	owner := fixture.owner
	owner.FlowID = 42
	state, err := deployment.OperatorState(owner)
	if err != nil || !state.Enabled || state.Bound || state.Readiness != "unbound" || state.Server != "" || len(state.Invocations) != 0 {
		t.Fatalf("unbound state=%+v, %v", state, err)
	}
	if err := deployment.HaltOwner(context.Background(), owner, 1); !errors.Is(err, ErrWorkspaceDenied) {
		t.Fatalf("unbound halt=%v", err)
	}
	if _, err := deployment.ReadOperatorResult(context.Background(), owner, request.CallID, 1); !errors.Is(err, ErrWorkspaceDenied) {
		t.Fatalf("unbound result=%v", err)
	}
	if fixture.server.Snapshot().Counters.Started != 0 {
		t.Fatal("unbound status dispatched")
	}
}

func TestOperator_PrepareQualification_RequiresPinnedSchemasAndCompatibleReceiveLimit(t *testing.T) {
	for _, fault := range []string{"normal", "schema", "identity", "budget"} {
		t.Run(fault, func(t *testing.T) {
			d, owner, caller, peer, _, _ := newREAQualificationRig(t, fault)
			state, err := d.OperatorState(owner)
			if err != nil {
				t.Fatal(err)
			}
			if fault == "normal" {
				if state.Readiness != "rea_mock_ready" {
					t.Fatalf("valid readiness: %+v", state)
				}
			} else if state.Readiness == "rea_mock_ready" {
				t.Fatalf("invalid profile advertised readiness: %s", fault)
			}
			err = d.PrepareQualification(context.Background(), owner, caller.InstanceGeneration, caller.PolicyRevision)
			if fault == "normal" {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, ErrNotApproved) {
				t.Fatalf("invalid preparation %s: %v", fault, err)
			}
			for _, request := range peer.snapshot() {
				if request.Method == "tools/call" {
					t.Fatal("preparation dispatched a tool")
				}
			}
		})
	}
}

func TestOperator_PrepareQualification_AdmitsOnlyExplicitRealLabSchemas(t *testing.T) {
	for _, fault := range []string{"normal", "schema", "identity", "budget"} {
		t.Run(fault, func(t *testing.T) {
			d, owner, caller, peer, _, _ := newREAQualificationRig(t, fault)
			d.entries["fixture"].binding.mu.Lock()
			d.entries["fixture"].binding.disclosure = REALabProfile
			d.entries["fixture"].binding.mu.Unlock()
			state, err := d.OperatorState(owner)
			if err != nil {
				t.Fatal(err)
			}
			if fault == "normal" {
				if state.Readiness != "rea_lab_ready" || state.NativeReadiness != "unverified" {
					t.Fatalf("lab readiness: %+v", state)
				}
			} else if state.Readiness == "rea_lab_ready" {
				t.Fatalf("invalid lab readiness: %s", fault)
			}
			err = d.PrepareQualification(context.Background(), owner, caller.InstanceGeneration, caller.PolicyRevision)
			if fault == "normal" {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, ErrNotApproved) {
				t.Fatalf("invalid preparation: %v", err)
			}
			for _, request := range peer.snapshot() {
				if request.Method == "tools/call" {
					t.Fatal("preparation dispatched native work")
				}
			}
		})
	}
}
