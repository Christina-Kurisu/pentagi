package localmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type modelFixture struct {
	server   *httptest.Server
	mu       sync.Mutex
	requests []map[string]any
	mode     string
	started  chan struct{}
	signal   sync.Once
}

func newModelFixture(t *testing.T, mode string) *modelFixture {
	t.Helper()
	fixture := &modelFixture{mode: mode, started: make(chan struct{})}
	fixture.server = httptest.NewServer(http.HandlerFunc(fixture.handle))
	t.Cleanup(fixture.server.Close)
	return fixture
}

func (f *modelFixture) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "Bearer fixture-private-key" {
		w.WriteHeader(401)
		return
	}
	if r.URL.Path == "/v1/models" {
		switch f.mode {
		case "unauthorized":
			w.WriteHeader(401)
			return
		case "invalid catalogue":
			fmt.Fprint(w, `{"data":[]}`)
			return
		case "oversized catalogue":
			fmt.Fprintf(w, `{"data":[{"id":"fixture-reasoning"}],"padding":"%s"}`, strings.Repeat("x", 1048577))
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"fixture-reasoning"}]}`)
		return
	}
	if r.URL.Path != "/v1/chat/completions" {
		w.WriteHeader(404)
		return
	}
	var body map[string]any
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		w.WriteHeader(400)
		return
	}
	f.mu.Lock()
	f.requests = append(f.requests, body)
	round := len(f.requests)
	mode := f.mode
	f.mu.Unlock()
	if mode == "cancel" {
		f.signal.Do(func() { close(f.started) })
		select {
		case <-r.Context().Done():
			return
		case <-time.After(5 * time.Second):
			w.WriteHeader(504)
			return
		}
	}
	var message map[string]any
	finish := "tool_calls"
	if round%2 == 1 {
		name := "probe_read_value"
		arguments := `{"key":"sample"}`
		id := "call_fixture"
		if mode == "unknown tool" {
			name = "terminal"
		}
		if mode == "wrong arguments" {
			arguments = `{"key":"other"}`
		}
		if mode == "duplicate arguments" {
			arguments = `{"key":"sample","key":"other"}`
		}
		if mode == "missing id" {
			id = ""
		}
		message = map[string]any{"role": "assistant", "content": "", "reasoning_content": "fixture reasoning", "tool_calls": []any{map[string]any{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": arguments}}}}
		if mode == "multiple calls" {
			message["tool_calls"] = []any{map[string]any{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": arguments}}, map[string]any{"id": "second", "type": "function", "function": map[string]any{"name": name, "arguments": arguments}}}
		}
		if mode == "truncated selection" {
			finish = "length"
		}
	} else {
		messages, ok := body["messages"].([]any)
		value := "missing tool result"
		if ok && len(messages) == 4 {
			tool, _ := messages[3].(map[string]any)
			value, _ = tool["content"].(string)
		}
		if mode == "wrong final" {
			value = "invented answer"
		}
		message = map[string]any{"role": "assistant", "content": value, "reasoning_content": "fixture final reasoning"}
		finish = "stop"
		if mode == "truncated final" {
			finish = "length"
		}
		if mode == "repeat tool" {
			message["tool_calls"] = []any{map[string]any{"id": "repeated", "type": "function", "function": map[string]any{"name": "probe_read_value", "arguments": `{"key":"sample"}`}}}
			finish = "tool_calls"
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"id": "fixture-completion", "object": "chat.completion", "model": "fixture-reasoning", "choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": finish}}, "usage": map[string]any{"prompt_tokens": 20, "completion_tokens": 10, "total_tokens": 30}})
}

func (f *modelFixture) snapshot() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any{}, f.requests...)
}
func fixtureConfig(f *modelFixture) Config {
	return Config{Endpoint: f.server.URL + "/v1", Model: "requested-alias", Credential: "fixture-private-key", CredentialReference: "fixture-reference", PreserveReasoning: true, Timeout: 5 * time.Second, MaxTokens: 512}
}

func bindingFixture(t *testing.T) (string, BindingConfig, *modelFixture) {
	t.Helper()
	f := newModelFixture(t, "")
	dir := t.TempDir()
	token := filepath.Join(dir, "token")
	proof := filepath.Join(dir, "qualified.json")
	path := filepath.Join(dir, "binding.json")
	if err := os.WriteFile(token, []byte("fixture-private-key\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := fixtureConfig(f)
	cfg.CredentialReference = token
	connection, err := Open(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	report, err := connection.Probe(context.Background())
	connection.Close()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(report)
	if err := os.WriteFile(proof, raw, 0600); err != nil {
		t.Fatal(err)
	}
	spec := BindingConfig{Version: 1, Owner: BindingScope{TenantID: "lab", UserID: 7, FlowID: 41, Provider: "custom"}, Endpoint: cfg.Endpoint, Model: cfg.Model, CredentialFile: token, QualificationFile: proof, PreserveReasoning: true, TimeoutSeconds: 5, MaxOutputTokens: 512}
	raw, _ = json.Marshal(spec)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path, spec, f
}
