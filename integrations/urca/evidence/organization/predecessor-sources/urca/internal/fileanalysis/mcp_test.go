package fileanalysis

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"urca/internal/domain"
)

type credentialTransport struct{ token string }

func (t credentialTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(r)
}

func TestMCP_Handler_ExposesOnlyCanonicalFileToolsAndRetainedAnswers(t *testing.T) {
	p := &providerFixture{reply: Reply{Execution: "completed", Cleanup: "confirmed", Facts: domain.Object{"pseudocode": "return a1 ^ 0x51A1u;"}, Source: []byte(`{"provider":"actual-style-fixture"}`)}}
	s, _ := serviceFixture(t, p)
	token := strings.Repeat("s", 40)
	handler, e := Handler(s, token)
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "generic-file-client", Version: "1"}, nil)
	session, e := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: &http.Client{Transport: credentialTransport{token}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer session.Close()
	tools, e := session.ListTools(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	if len(names) != 3 || !names["artifact_inspect"] || !names["operation_get"] || !names["evidence_read"] {
		t.Fatal(names)
	}
	r := requestFixture("mcp-a")
	r["delivery"] = domain.Object{"wait_ms": 20000}
	result, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "artifact_inspect", Arguments: r})
	if e != nil || result.IsError {
		t.Fatal(result, e)
	}
	op := document(domain.JSON(result.StructuredContent))
	ref := domain.Text(op, "operation_ref")
	if op["phase"] != "terminal" || domain.Map(op, "outcomes")["semantic"] != "succeeded" || domain.Map(op, "result")["pseudocode"] != "return a1 ^ 0x51A1u;" {
		t.Fatal(op)
	}
	for _, alias := range []string{"artifact_inspect", "operation_get"} {
		args := r
		if alias == "operation_get" {
			args = domain.Object{"context": r["context"], "selector": domain.Object{"client_operation_key": "mcp-a"}}
		}
		result, e = session.CallTool(ctx, &mcp.CallToolParams{Name: alias, Arguments: args})
		if e != nil || result.IsError || document(domain.JSON(result.StructuredContent))["operation_ref"] != ref {
			t.Fatal(result, e)
		}
	}
	evidence := domain.Text(op, "evidence_ref")
	result, e = session.CallTool(ctx, &mcp.CallToolParams{Name: "evidence_read", Arguments: domain.Object{"context": r["context"], "evidence_ref": evidence, "offset": 0, "limit": 16384, "expected_sha256": strings.TrimPrefix(evidence, "fe-")}})
	if e != nil || result.IsError || document(domain.JSON(result.StructuredContent))["next_offset"] != nil {
		t.Fatal(result, e)
	}
	if p.calls.Load() != 1 {
		t.Fatal("retained calls replayed provider", p.calls.Load())
	}
	unauthorized, _ := http.NewRequestWithContext(ctx, "POST", server.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"unauthorized","version":"1"}}}`))
	unauthorized.Header.Set("Content-Type", "application/json")
	unauthorized.Header.Set("Accept", "application/json, text/event-stream")
	response, e := http.DefaultClient.Do(unauthorized)
	if e != nil {
		t.Fatal(e)
	}
	response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatal(response.StatusCode)
	}
	wrongToken, e := http.NewRequestWithContext(ctx, "POST", server.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"wrong-credential","version":"1"}}}`))
	if e != nil {
		t.Fatal(e)
	}
	wrongToken.Header.Set("Content-Type", "application/json")
	wrongToken.Header.Set("Accept", "application/json, text/event-stream")
	wrongToken.Header.Set("Authorization", "Bearer "+strings.Repeat("w", 40))
	response, e = http.DefaultClient.Do(wrongToken)
	if e != nil {
		t.Fatal(e)
	}
	response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatal("wrong credential accepted", response.StatusCode)
	}
	wrong := domain.Copy(r)
	domain.Map(wrong, "context")["project_ref"] = "another-project"
	result, e = session.CallTool(ctx, &mcp.CallToolParams{Name: "artifact_inspect", Arguments: wrong})
	if e != nil || !result.IsError {
		t.Fatal(result, e)
	}
	var failure domain.Object
	if json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &failure) != nil || failure["code"] != "stale_context" {
		t.Fatal(result)
	}
}

func TestMCP_Handler_ReturnsPendingWhileOperationContinuesAfterDelivery(t *testing.T) {
	p := &providerFixture{entered: make(chan struct{}, 1), release: make(chan struct{}), reply: Reply{Execution: "completed", Cleanup: "confirmed"}}
	s, _ := serviceFixture(t, p)
	token := strings.Repeat("t", 40)
	handler, e := Handler(s, token)
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	session, e := mcp.NewClient(&mcp.Implementation{Name: "generic-file-client", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: &http.Client{Transport: credentialTransport{token}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer session.Close()
	result, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "artifact_inspect", Arguments: requestFixture("pending")})
	if e != nil || result.IsError {
		t.Fatal(result, e)
	}
	op := document(domain.JSON(result.StructuredContent))
	if op["phase"] != "pending" && op["phase"] != "fenced" {
		t.Fatal(op)
	}
	close(p.release)
	op = terminal(t, s, domain.Text(op, "operation_ref"))
	if domain.Map(op, "outcomes")["execution"] != "completed" || p.calls.Load() != 1 {
		t.Fatal(op, p.calls.Load())
	}
}
