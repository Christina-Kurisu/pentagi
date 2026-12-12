package localmodel

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestProbe_Probe_UsesActualToolValueAndPreservesProtocolReasoning(t *testing.T) {
	f := newModelFixture(t, "")
	c, err := Open(context.Background(), fixtureConfig(f))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	report, err := c.Probe(context.Background())
	if err != nil || report.Status != "qualified" || !report.FinalAnswerVerified || report.ModelCalls != 2 || report.FixtureCalls != 1 || report.MCPDispatched || !report.ReasoningObserved || report.Connection.ToolProtocol != "qualified" {
		t.Fatalf("report=%+v err=%v", report, err)
	}
	requests := f.snapshot()
	if len(requests) != 2 {
		t.Fatalf("model requests=%d", len(requests))
	}
	messages := requests[1]["messages"].([]any)
	if len(messages) != 4 {
		t.Fatalf("messages=%d", len(messages))
	}
	assistant := messages[2].(map[string]any)
	tool := messages[3].(map[string]any)
	if assistant["reasoning_content"] != "fixture reasoning" || tool["tool_call_id"] != "call_fixture" || tool["role"] != "tool" || !strings.HasPrefix(tool["content"].(string), "LOCAL_MODEL_PROBE_") {
		t.Fatalf("tool round trip invalid: assistant=%+v tool=%+v", assistant, tool)
	}
	initialRequest, _ := json.Marshal(requests[0])
	if strings.Contains(string(initialRequest), tool["content"].(string)) {
		t.Fatal("model could guess fixture value from initial prompt")
	}

	for _, request := range requests {
		bounded := false
		for _, key := range []string{"max_tokens", "max_completion_tokens"} {
			if value, present := request[key]; present {
				bounded = true
				if value != float64(512) {
					t.Fatalf("unexpected output budget %s=%v", key, value)
				}
			}
		}
		if !bounded {
			t.Fatal("model request has no output budget")
		}
	}
	if requests[0]["model"] != "requested-alias" || requests[1]["model"] != "requested-alias" {
		t.Fatal("requested model changed between rounds")
	}
}

func TestProbe_Probe_RejectsInvalidToolAndIncompleteAnswer(t *testing.T) {
	for _, mode := range []string{"unknown tool", "wrong arguments", "duplicate arguments", "missing id", "multiple calls", "truncated selection", "wrong final", "truncated final", "repeat tool"} {
		t.Run(mode, func(t *testing.T) {
			f := newModelFixture(t, mode)
			c, err := Open(context.Background(), fixtureConfig(f))
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			report, err := c.Probe(context.Background())
			if !errors.Is(err, ErrProtocol) || report.FinalAnswerVerified || report.MCPDispatched || report.Connection.ToolProtocol != "not_qualified" {
				t.Fatalf("report=%+v err=%v", report, err)
			}
			if (mode == "unknown tool" || mode == "wrong arguments" || mode == "duplicate arguments" || mode == "missing id" || mode == "multiple calls" || mode == "truncated selection") && len(f.snapshot()) != 1 {
				t.Fatal("invalid selection produced a tool reply")
			}
		})
	}
}

func TestProbe_Probe_HonorsCancellationAndClosure(t *testing.T) {
	f := newModelFixture(t, "cancel")
	c, err := Open(context.Background(), fixtureConfig(f))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	report, err := c.Probe(ctx)
	if !errors.Is(err, context.DeadlineExceeded) || report.FinalAnswerVerified {
		t.Fatalf("report=%+v err=%v", report, err)
	}
	c.Close()
	if _, err := c.Probe(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("err=%v", err)
	}
	if c.Descriptor().Status != "closed" {
		t.Fatal("closed connection reported available")
	}
}

func TestProbe_Probe_ReportsBusyAndReadableStatusDuringAnActiveCall(t *testing.T) {
	f := newModelFixture(t, "cancel")
	c, err := Open(context.Background(), fixtureConfig(f))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := c.Probe(ctx); done <- err }()
	select {
	case <-f.started:
	case <-time.After(5 * time.Second):
		t.Fatal("model request did not begin")
	}
	state := make(chan Descriptor, 1)
	go func() { state <- c.Descriptor() }()
	select {
	case d := <-state:
		if d.ToolProtocol != "probing" {
			t.Fatalf("descriptor=%+v", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("status blocked behind the model call")
	}
	if _, err := c.Probe(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("err=%v", err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled model call did not finish")
	}
}

func TestProbe_Probe_FailedRecheckClearsPreviousQualification(t *testing.T) {
	f := newModelFixture(t, "")
	c, err := Open(context.Background(), fixtureConfig(f))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Probe(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.mode = "wrong final"
	f.mu.Unlock()
	report, err := c.Probe(context.Background())
	if !errors.Is(err, ErrProtocol) || report.Connection.ToolProtocol != "not_qualified" || c.Descriptor().ToolProtocol != "not_qualified" || report.FinalAnswerVerified {
		t.Fatalf("report=%+v err=%v", report, err)
	}
}
