package mcpadapter

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"urca/internal/domain"
)

type bearer struct{ token string }

func (b bearer) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header = request.Header.Clone()
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(clone)
}

type lostReply struct {
	token     string
	armed     atomic.Bool
	completed atomic.Bool
}

func (d *lostReply) RoundTrip(request *http.Request) (*http.Response, error) {
	raw := []byte{}
	if request.Body != nil {
		var e error
		raw, e = io.ReadAll(request.Body)
		request.Body.Close()
		if e != nil {
			return nil, e
		}
	}
	clone := request.Clone(request.Context())
	clone.Header = request.Header.Clone()
	clone.Header.Set("Authorization", "Bearer "+d.token)
	clone.Body = io.NopCloser(bytes.NewReader(raw))
	response, e := http.DefaultTransport.RoundTrip(clone)
	if e != nil {
		return nil, e
	}
	if bytes.Contains(raw, []byte(`"name":"runtime_status_observe"`)) && d.armed.CompareAndSwap(true, false) {
		body, e := io.ReadAll(response.Body)
		response.Body.Close()
		if e != nil {
			return nil, e
		}
		d.completed.Store(bytes.Contains(body, []byte(`"execution":"completed"`)))
		return nil, fmt.Errorf("synthetic_lost_reply")
	}
	return response, nil
}

func TestServer_New_LostKnownReplyDoesNotReplay(t *testing.T) {
	f := setup(t)
	server := httptest.NewServer(New(f.A))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	transport := &lostReply{token: f.token(t, f.Claims)}
	client, e := mcp.NewClient(&mcp.Implementation{Name: "lost-reply-client", Version: "1.0.0"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: &http.Client{Transport: transport, Timeout: 10 * time.Second}, DisableStandaloneSSE: true, MaxRetries: -1}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	request := f.request(t, "runtime_status_observe", "lost-key")
	request["delivery"] = domain.Object{"wait_ms": 5000}
	transport.armed.Store(true)
	if _, e = client.CallTool(ctx, &mcp.CallToolParams{Name: "runtime_status_observe", Arguments: request}); e == nil {
		t.Fatal("dropped reply reported received")
	}
	if !transport.completed.Load() || f.One.Calls.Load() != 1 {
		t.Fatal("reply was not lost after known completion")
	}
	result, e := client.CallTool(ctx, &mcp.CallToolParams{Name: "runtime_status_observe", Arguments: request})
	if e != nil || result.IsError || domain.Map(decodeResult(t, result), "outcomes")["execution"] != "completed" || f.One.Calls.Load() != 1 {
		t.Fatal(result, e)
	}
}

func TestServer_New_GenericMCPClientAndOriginalBodyGates(t *testing.T) {
	f := setup(t)
	server := httptest.NewServer(New(f.A))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, e := mcp.NewClient(&mcp.Implementation{Name: "independent-acceptance", Version: "1.0.0"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{f.token(t, f.Claims)}, Timeout: 10 * time.Second}, DisableStandaloneSSE: true, MaxRetries: -1, MaxEventSize: 65536}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	tools, e := client.ListTools(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if tools.TTLMs != 0 || tools.CacheScope != "private" {
		t.Fatal("catalog cache authority is not private/stale")
	}
	if len(tools.Tools) != 5 {
		t.Fatalf("expected five canonical tools, got %d", len(tools.Tools))
	}
	for _, tool := range tools.Tools {
		if strings.Contains(tool.Name, "manage") || strings.Contains(tool.Name, "provider") {
			t.Fatal("private catalog leaked")
		}
		meta, ok := tool.Meta["urca"].(map[string]any)
		if !ok || meta["contract_version"] != "0.1.0" || meta["alias"] != tool.Name || domain.Text(meta, "schema_sha256") == "" {
			t.Fatal("missing committed capability identity")
		}
		if domain.Digest(domain.JSON(tool.InputSchema)) != meta["input_projection_sha256"] {
			t.Fatal("catalog projection commitment changed")
		}
	}
	request := f.request(t, "runtime_status_observe", "mcp-key")
	request["delivery"] = domain.Object{"wait_ms": 5000}
	result, e := client.CallTool(ctx, &mcp.CallToolParams{Name: "runtime_status_observe", Arguments: request})
	if e != nil || result.IsError {
		t.Fatalf("observation failed: %v %v", result, e)
	}
	op := decodeResult(t, result)
	if domain.Map(op, "outcomes")["execution"] != "completed" || domain.Map(domain.Map(op, "result"), "native_identity")["verification"] != "unverified" || f.One.Calls.Load() != 1 {
		t.Fatal(op)
	}
	read := domain.Object{"context": domain.Object{"project_ref": "project-a"}, "evidence_ref": op["evidence_ref"], "limit_bytes": 24}
	page, e := client.CallTool(ctx, &mcp.CallToolParams{Name: "evidence_read", Arguments: read})
	if e != nil || page.IsError {
		t.Fatal(page, e)
	}
	first := decodeResult(t, page)
	if first["content_sha256"] != "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6" || first["data_base64"] != "eyJjYXB0dXJlIjoic291cmNlLWZpeHR1" {
		t.Fatal(first)
	}
	read["representation_ref"] = first["representation_ref"]
	read["expected_sha256"] = first["content_sha256"]
	read["offset_bytes"] = "24"
	page, e = client.CallTool(ctx, &mcp.CallToolParams{Name: "evidence_read", Arguments: read})
	if e != nil || page.IsError {
		t.Fatal(page, e)
	}
	second := decodeResult(t, page)
	bytes, e := base64.StdEncoding.DecodeString(domain.Text(second, "data_base64"))
	if e != nil || string(bytes) != "re-a\",\"data\":{\"state\":\"P" {
		t.Fatal(second, e)
	}
	read["expected_sha256"] = strings.Repeat("0", 64)
	page, e = client.CallTool(ctx, &mcp.CallToolParams{Name: "evidence_read", Arguments: read})
	if e != nil || !page.IsError {
		t.Fatal("digest mismatch accepted", page, e)
	}
	lookup := domain.Object{"context": domain.Object{"project_ref": "project-a"}, "selector": domain.Object{"client_operation_key": "mcp-key"}}
	found, e := client.CallTool(ctx, &mcp.CallToolParams{Name: "operation_get", Arguments: lookup})
	if e != nil || found.IsError || decodeResult(t, found)["operation_ref"] != op["operation_ref"] {
		t.Fatal(found, e)
	}
	stopped, e := client.CallTool(ctx, &mcp.CallToolParams{Name: "operation_cancel", Arguments: domain.Object{"context": domain.Object{"project_ref": "project-a"}, "operation_ref": op["operation_ref"]}})
	if e != nil || stopped.IsError || decodeResult(t, stopped)["cancel_requested"] != true {
		t.Fatal(stopped, e)
	}
	validList := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for _, body := range []string{validList + strings.Repeat(" ", 16385-len(validList)), `{"jsonrpc":"2.0","id":1,"method":"tools/list","method":"tools/call"}`, `{"jsonrpc":"2.0","id":1.0,"method":"tools/list"}`} {
		r, e := http.NewRequestWithContext(ctx, "POST", server.URL+"/mcp", strings.NewReader(body))
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("Authorization", "Bearer "+f.token(t, f.Claims))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Mcp-Protocol-Version", "2025-11-25")
		r.Header.Set("Mcp-Session-Id", client.ID())
		response, e := http.DefaultClient.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode != 400 && response.StatusCode != 413 {
			t.Fatalf("original body accepted: %d", response.StatusCode)
		}
	}
	if f.One.Calls.Load() != 1 {
		t.Fatal("reads/control/body rejection dispatched", f.One.Calls.Load())
	}
	_, e = f.A.Manage(context.Background(), domain.Object{"protocol": "urca-management-v1", "request_ref": "session-revoke", "command": domain.Object{"action": "revoke_grant", "grant_ref": "grant-a", "expected_revision": "4"}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = client.ListTools(ctx, nil); e == nil {
		t.Fatal("existing transport session preserved revoked authority")
	}
}

func decodeResult(t *testing.T, result *mcp.CallToolResult) domain.Object {
	t.Helper()
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatal("missing text result")
	}
	var value domain.Object
	decoder := json.NewDecoder(strings.NewReader(text.Text))
	decoder.UseNumber()
	if e := decoder.Decode(&value); e != nil {
		t.Fatal(e)
	}
	return value
}
