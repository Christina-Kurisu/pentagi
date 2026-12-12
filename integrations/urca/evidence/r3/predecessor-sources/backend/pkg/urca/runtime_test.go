package urca

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRuntime_Submit_ContinuesFromKnownResultAndDeduplicates(t *testing.T) {
	r, m, g, c := runtimeFixture(t)
	m.run = func(ctx context.Context, messages []Message, n int) (Reply, error) {
		if e := ctx.Err(); e != nil {
			return Reply{}, e
		}
		if n == 1 {
			return Reply{Calls: []ToolCall{{ID: "call-1", Name: "runtime_status_observe", Arguments: "{}"}}}, nil
		}
		delivered := false
		for _, message := range messages {
			if message.Role == "tool" && strings.Contains(message.Text, `"untrusted":true`) && strings.Contains(message.Text, "evidence-42") {
				delivered = true
			}
		}
		if !delivered {
			t.Error("retained result did not reach subsequent model reasoning")
		}
		return Reply{Text: "Paused, identity unverified; evidence-42"}, nil
	}
	submitFixture(t, r, c)
	done := waitTurn(t, r, c)
	if done.Turns[0].State != "completed" || done.Turns[0].Answer != "Paused, identity unverified; evidence-42" || done.Turns[0].Steps[0].State != "known" {
		t.Fatalf("wrong completed turn: %+v", done.Turns[0])
	}
	v, e := r.Submit(context.Background(), c.Owner, c.ID, Submit{Key: "turn-key-1", ExpectedRevision: "1", Message: "Observe status and explain"})
	if e != nil || len(v.Turns) != 1 {
		t.Fatalf("duplicate failed: %v", e)
	}
	if _, e = r.Submit(context.Background(), c.Owner, c.ID, Submit{Key: "turn-key-1", ExpectedRevision: done.Revision, Message: "different"}); !errors.Is(e, ErrConflict) {
		t.Fatalf("changed intent accepted: %v", e)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.calls != 1 {
		t.Fatalf("observation replayed: %d", g.calls)
	}
	if Public(done).Turns[0].Messages != nil {
		t.Fatal("private reasoning exposed")
	}
}
func TestRuntime_Submit_DeniesOwnerRevisionAndBindingChanges(t *testing.T) {
	for _, mode := range []string{"owner", "revision", "binding", "current model", "file"} {
		t.Run(mode, func(t *testing.T) {
			r, _, g, c := runtimeFixture(t)
			o := c.Owner
			revision := c.Revision
			switch mode {
			case "owner":
				o.User++
			case "revision":
				revision = "900"
			case "binding":
				r.Binding.Revision = "changed"
			case "current model":
				r.Current = func(context.Context, Owner) error { return ErrDenied }
			case "file":
				for file := range r.Binding.snapshots {
					os.WriteFile(file, []byte("changed"), 0600)
				}
			}
			_, e := r.Submit(context.Background(), o, c.ID, Submit{Key: "turn-key-1", ExpectedRevision: revision, Message: "Observe"})
			want := ErrDenied
			if mode == "revision" {
				want = ErrConflict
			}
			if !errors.Is(e, want) {
				t.Fatalf("wrong denial: %v", e)
			}
			if g.calls != 0 {
				t.Fatal("denial dispatched")
			}
		})
	}
}
func TestRuntime_Submit_KeepsUncertainKeyAndRecoversWithoutReplay(t *testing.T) {
	r, _, g, c := runtimeFixture(t)
	g.run = func(ctx context.Context, s Step) (Object, error) {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		return nil, errLostReply
	}
	submitFixture(t, r, c)
	done := waitTurn(t, r, c)
	step := done.Turns[0].Steps[0]
	if done.Turns[0].State != "failed" || step.State != "uncertain" || step.Key == "" {
		t.Fatalf("uncertainty lost: %+v", done)
	}
	recovered, e := r.Recover(context.Background(), c.Owner, c.ID)
	if e != nil || recovered.Turns[0].Steps[0].State != "known" || recovered.Turns[0].Steps[0].Key != step.Key {
		t.Fatalf("lookup failed: %v", e)
	}
	if g.calls != 1 || g.lookups != 1 {
		t.Fatalf("replayed: calls=%d lookups=%d", g.calls, g.lookups)
	}
}
func TestRuntime_Submit_RetainsCompletionWhenModelFails(t *testing.T) {
	r, m, g, c := runtimeFixture(t)
	m.run = func(ctx context.Context, m []Message, n int) (Reply, error) {
		if e := ctx.Err(); e != nil {
			return Reply{}, e
		}
		if n == 1 {
			return Reply{Calls: []ToolCall{{ID: "call-1", Name: "runtime_status_observe", Arguments: "{}"}}}, nil
		}
		return Reply{}, ErrUnavailable
	}
	submitFixture(t, r, c)
	done := waitTurn(t, r, c)
	if done.Turns[0].State != "failed" || done.Turns[0].Steps[0].Operation["evidence_ref"] != "evidence-42" || g.calls != 1 {
		t.Fatalf("known completion lost: %+v", done)
	}
}
func TestRuntime_Cancel_RetainsKnownResultAndDoesNotClaimNativeStop(t *testing.T) {
	r, m, _, c := runtimeFixture(t)
	entered := make(chan struct{})
	m.run = func(ctx context.Context, m []Message, n int) (Reply, error) {
		if n == 1 {
			return Reply{Calls: []ToolCall{{ID: "call-1", Name: "runtime_status_observe", Arguments: "{}"}}}, nil
		}
		close(entered)
		<-ctx.Done()
		return Reply{}, ctx.Err()
	}
	started := submitFixture(t, r, c)
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("model continuation never started")
	}
	if _, e := r.Cancel(context.Background(), c.Owner, c.ID, started.Turns[0].ID); e != nil {
		t.Fatal(e)
	}
	done := waitTurn(t, r, c)
	if done.Turns[0].State != "cancelled" || !strings.Contains(done.Turns[0].Error, "stop was not attempted") || done.Turns[0].Steps[0].Operation["evidence_ref"] != "evidence-42" {
		t.Fatalf("cancel semantics lost: %+v", done)
	}
}
func TestRuntime_Submit_RejectsUnapprovedCallsAndTruncatedAnswers(t *testing.T) {
	for _, mode := range []string{"tool", "arguments", "truncated", "duplicate call"} {
		t.Run(mode, func(t *testing.T) {
			r, m, g, c := runtimeFixture(t)
			m.run = func(context.Context, []Message, int) (Reply, error) {
				reply := Reply{Calls: []ToolCall{{ID: "call-1", Name: "runtime_status_observe", Arguments: "{}"}}}
				switch mode {
				case "tool":
					reply.Calls[0].Name = "run"
				case "arguments":
					reply.Calls[0].Arguments = `{"context":"forged"}`
				case "truncated":
					reply.Truncated = true
					reply.Text = "Incomplete"
				case "duplicate call":
					reply.Calls = append(reply.Calls, reply.Calls[0])
				}
				return reply, nil
			}
			submitFixture(t, r, c)
			done := waitTurn(t, r, c)
			if done.Turns[0].State != "failed" || g.calls != 0 {
				t.Fatalf("invalid model output dispatched: %+v", done)
			}
		})
	}
}

func TestRuntime_Submit_RechecksDiscoveryBeforeModelResultDelivery(t *testing.T) {
	r, m, g, c := runtimeFixture(t)
	checks := 0
	g.discover = func(ctx context.Context) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		checks++
		if checks > 1 {
			return ErrDenied
		}
		return nil
	}
	submitFixture(t, r, c)
	done := waitTurn(t, r, c)
	if done.Turns[0].State != "blocked" || len(done.Turns[0].Steps) != 1 || done.Turns[0].Steps[0].Operation["evidence_ref"] != "evidence-42" || m.calls != 1 || g.calls != 1 {
		t.Fatalf("changed authority disclosed or replayed: %+v calls=%d", done, m.calls)
	}
}
