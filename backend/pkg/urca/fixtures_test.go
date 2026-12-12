package urca

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/vxcontrol/langchaingo/llms"
)

type modelFixture struct {
	mu        sync.Mutex
	calls     int
	run       func(context.Context, []Message, int) (Reply, error)
	fileTools bool
}

func (m *modelFixture) Next(ctx context.Context, messages []Message, tools []llms.Tool) (Reply, error) {
	m.mu.Lock()
	m.calls++
	n := m.calls
	m.mu.Unlock()
	if !m.fileTools && len(tools) != 2 {
		return Reply{}, ErrDenied
	}
	if m.fileTools && ((n == 1 && (len(tools) != 1 || tools[0].Function.Name != "artifact_inspect")) || (n > 1 && len(tools) != 0)) {
		return Reply{}, ErrDenied
	}
	return m.run(ctx, messages, n)
}

type gatewayFixture struct {
	discover func(context.Context) error
	mu       sync.Mutex
	calls    int
	lookups  int
	run      func(context.Context, Step) (Object, error)
}

func (g *gatewayFixture) Observe(ctx context.Context, s Step) (Object, error) {
	g.mu.Lock()
	g.calls++
	g.mu.Unlock()
	return g.run(ctx, s)
}
func (g *gatewayFixture) Lookup(ctx context.Context, s Step) (Object, error) {
	g.mu.Lock()
	g.lookups++
	g.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	return known(s), nil
}
func known(s Step) Object {
	return Object{"operation_ref": "operation-42", "evidence_ref": "evidence-42", "client_operation_key": s.Key, "phase": "terminal", "outcomes": Object{"execution": "completed", "retention": "retained", "completeness": "partial"}, "result": Object{"state": "paused", "native_identity": Object{"verification": "unverified", "process_id": "8480"}}}
}
func runtimeFixture(t *testing.T) (*Runtime, *modelFixture, *gatewayFixture, Conversation) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "private")
	store, e := OpenStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "binding")
	os.WriteFile(file, []byte("bound"), 0600)
	b := &Binding{Config: Config{Owner: Owner{Tenant: "test", User: 7, Flow: 41}, Claims: Object{"scope": Object{"live": Object{"context": Object{"project_ref": "project-a"}}}}}, Revision: "binding-1", ModelRevision: "model-1", ModelName: "local-model", snapshots: map[string]string{file: digest([]byte("bound"))}}
	model := &modelFixture{run: func(ctx context.Context, m []Message, n int) (Reply, error) {
		if e := ctx.Err(); e != nil {
			return Reply{}, e
		}
		if n == 1 {
			return Reply{Calls: []ToolCall{{ID: "call-1", Name: "runtime_status_observe", Arguments: "{}"}}}, nil
		}
		return Reply{Text: "Paused PID 8480; identity unverified. operation-42 evidence-42"}, nil
	}}
	gateway := &gatewayFixture{run: func(ctx context.Context, s Step) (Object, error) {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		return known(s), nil
	}}
	r := NewRuntime(store, b, gateway, func(context.Context) (Model, string, string, error) { return model, "model-1", "local-model", nil }, func(ctx context.Context, o Owner) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if o != b.Config.Owner {
			return ErrDenied
		}
		return nil
	})
	t.Cleanup(func() { r.Close(); store.Close() })
	c, e := r.Create(context.Background(), b.Config.Owner)
	if e != nil {
		t.Fatal(e)
	}
	return r, model, gateway, c
}
func waitTurn(t *testing.T, r *Runtime, c Conversation) Conversation {
	t.Helper()
	deadline := time.After(4 * time.Second)
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		value, e := r.Read(context.Background(), c.Owner, c.ID)
		if e != nil {
			t.Fatal(e)
		}
		if len(value.Turns) > 0 && value.Turns[len(value.Turns)-1].FinishedAt != nil {
			return value
		}
		select {
		case <-deadline:
			t.Fatal("turn did not finish within fixture deadline")
		case <-ticker.C:
		}
	}
}
func submitFixture(t *testing.T, r *Runtime, c Conversation) Conversation {
	t.Helper()
	v, e := r.Submit(context.Background(), c.Owner, c.ID, Submit{Key: "turn-key-1", ExpectedRevision: c.Revision, Message: "Observe status and explain"})
	if e != nil {
		t.Fatal(e)
	}
	return v
}

var errLostReply = errors.New("reply lost after completion")

func (g *gatewayFixture) Discover(ctx context.Context) error {
	if g.discover != nil {
		return g.discover(ctx)
	}
	return ctx.Err()
}
