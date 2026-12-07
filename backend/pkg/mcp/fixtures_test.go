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
	client, err := NewClient(config)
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
