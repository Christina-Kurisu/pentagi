package mcptest

import (
	"context"
	"errors"
	"testing"
)

func TestGate_Release_UnblocksControlledOperationIdempotently(t *testing.T) {
	gate := NewGate()
	server := startMock(t, Options{BeforeResult: gate})
	c := mockClient(t, server)
	done := make(chan error, 1)
	go func() {
		_, err := c.CallTool(context.Background(), "fixture_metadata", fixtureArguments())
		done <- err
	}()
	waitGate(t, gate)
	state := server.Snapshot()
	if state.Counters.Started != 1 || state.Counters.Produced != 0 {
		t.Fatalf("gate failed to pause operation=%+v", state.Counters)
	}
	gate.Release()
	gate.Release()
	if err := awaitCall(t, done); err != nil {
		t.Fatal(err)
	}
	waitState(t, server, func(s Snapshot) bool { return s.Counters.CleanupSettled == 1 && s.Active == 0 })
}

func TestGate_WaitEntered_HonorsCancelledWait(t *testing.T) {
	gate := NewGate()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := gate.WaitEntered(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("gate wait=%v", err)
	}
}
