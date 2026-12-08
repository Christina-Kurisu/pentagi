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
