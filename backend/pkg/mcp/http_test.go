package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
	"pentagi/internal/mcptest"
)

func TestHTTP_CallTool_ContainsTransportFailuresWithoutReplay(t *testing.T) {
	for _, test := range []struct {
		name, kind string
		status     int
		reply      func(http.ResponseWriter, *http.Request, wireRequest)
	}{
		{"unauthorized", "http_error", 401, nil},
		{"forbidden", "http_error", 403, nil},
		{"expired session", "http_error", 404, nil},
		{"unavailable", "http_error", 503, nil},
		{"malformed", "protocol_or_transport", 0, func(w http.ResponseWriter, r *http.Request, m wireRequest) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"jsonrpc":`)
		}},
		{"disconnect", "protocol_or_transport", 0, func(w http.ResponseWriter, r *http.Request, m wireRequest) {
			connection, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				connection.Close()
			}
		}},
		{"missing content", "protocol_or_transport", 0, func(w http.ResponseWriter, r *http.Request, m wireRequest) {
			writeWireResult(w, m, `{}`)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, message wireRequest) bool {
				if message.Method != "tools/call" {
					return false
				}
				if test.reply != nil {
					test.reply(w, r, message)
				} else {
					w.WriteHeader(test.status)
					fmt.Fprint(w, "fixture-secret-token raw error body")
				}
				return true
			})
			client := newTestClient(t, fixture.server.URL, nil)
			connectTestClient(t, client)
			_, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
			var failure *RequestError
			if !errors.As(err, &failure) || failure.Kind != test.kind || failure.Outcome != Unknown || failure.HTTPStatus != test.status {
				t.Fatalf("transport failure = %v (%+v)", err, failure)
			}
			if strings.Contains(err.Error(), "fixture-secret-token") || strings.Contains(err.Error(), fixture.server.URL) {
				t.Fatal("transport error exposed remote data")
			}
			if _, ready := client.Info(); ready {
				t.Fatal("uncertain connection remained ready")
			}
			_, err = client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
			if !errors.Is(err, ErrUnusable) {
				t.Fatalf("uncertain connection accepted work: %v", err)
			}
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = client.Close(cleanup)
			methods := map[string]int{}
			for _, request := range fixture.snapshot() {
				if request.Verb == http.MethodDelete || request.Method == "notifications/cancelled" {
					continue
				}
				methods[request.Method]++
			}
			if len(methods) != 3 || methods["initialize"] != 1 || methods["notifications/initialized"] != 1 || methods["tools/call"] != 1 {
				t.Fatalf("connection reused or operation replayed: methods = %v", methods)
			}
		})
	}
}

func TestHTTP_Connect_RejectsMalformedInitialization(t *testing.T) {
	for _, test := range []struct{ name, identity string }{
		{"missing name", `{"version":"1"}`},
		{"missing version", `{"name":"fixture"}`},
		{"null name", `{"name":null,"version":"1"}`},
		{"null version", `{"name":"fixture","version":null}`},
		{"empty name", `{"name":"","version":"1"}`},
		{"empty version", `{"name":"fixture","version":""}`},
		{"case aliased name", `{"name":"fixture","Name":"different","version":"1"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				if m.Method != "initialize" {
					return false
				}
				writeWireResult(w, m, `{"protocolVersion":"2025-11-25","capabilities":{"tools":{}},"serverInfo":`+test.identity+`}`)
				return true
			})
			client := newTestClient(t, fixture.server.URL, nil)
			err := client.Connect(context.Background())
			var failure *RequestError
			if !errors.As(err, &failure) || failure.Kind != "protocol_or_transport" || failure.Outcome != Unknown {
				t.Fatalf("malformed identity accepted: %v", err)
			}
			if _, ready := client.Info(); ready {
				t.Fatal("malformed initialization became ready")
			}
			if _, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`)); !errors.Is(err, ErrUnusable) {
				t.Fatalf("malformed initialization accepted work: %v", err)
			}
			requests := fixture.snapshot()
			if len(requests) != 1 || requests[0].Method != "initialize" {
				t.Fatalf("malformed initialize dispatched more work: %+v", requests)
			}
		})
	}
}

func TestHTTP_Connect_DoesNotFollowRedirectsOrRetryAuthentication(t *testing.T) {
	var receiverHits atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { receiverHits.Add(1) }))
	t.Cleanup(receiver.Close)
	for _, status := range []int{301, 307, 401} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				w.Header().Set("Location", receiver.URL)
				w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="https://example.invalid/oauth"`)
				w.WriteHeader(status)
				return true
			})
			client := newTestClient(t, fixture.server.URL, nil)
			err := client.Connect(context.Background())
			var failure *RequestError
			if !errors.As(err, &failure) || failure.HTTPStatus != status || len(fixture.snapshot()) != 1 || receiverHits.Load() != 0 {
				t.Fatalf("redirect/auth recovery occurred: %v, requests = %d, receiver = %d", err, len(fixture.snapshot()), receiverHits.Load())
			}
		})
	}
}

func TestHTTP_RoundTrip_RejectsUnownedAndOffEndpointRequests(t *testing.T) {
	fixture := newWireFixture(t, nil)
	client := newTestClient(t, fixture.server.URL, nil)
	transport := newHTTPTransport(client.config, "fixture-secret-token", context.Background())
	t.Cleanup(transport.base.CloseIdleConnections)
	for _, test := range []struct {
		method, suffix string
		owned          bool
	}{
		{"GET", "", true},
		{"POST", "", false},
		{"POST", "/other", true},
		{"DELETE", "/other", false},
	} {
		ctx := context.Background()
		if test.owned {
			ctx = context.WithValue(ctx, requestScopeKey{}, &requestScope{operation: "test", budget: 4096, owner: ctx})
		}
		request, err := http.NewRequestWithContext(ctx, test.method, fixture.server.URL+test.suffix, strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/test"}`))
		if err != nil {
			t.Fatal(err)
		}
		response, err := transport.RoundTrip(request)
		if response != nil {
			response.Body.Close()
		}
		var failure *RequestError
		if response != nil || !errors.As(err, &failure) || failure.Kind != "unsupported_transport_request" || failure.Outcome != NotDispatched {
			t.Fatalf("transport admission for %s %s owned=%v = %v", test.method, test.suffix, test.owned, err)
		}
	}
	if len(fixture.snapshot()) != 0 {
		t.Fatal("unowned, off-endpoint or GET request reached the endpoint")
	}
}

func TestHTTP_RoundTrip_EnforcesResponseBudgetAtEveryOperation(t *testing.T) {
	for _, method := range []string{"initialize", "tools/list", "tools/call"} {
		for _, framing := range []string{"declared length", "chunked", "sse"} {
			t.Run(method+" "+framing, func(t *testing.T) {
				fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
					if m.Method != method {
						return false
					}
					result := `{"content":[{"type":"text","text":"` + strings.Repeat("x", 5000) + `"}]}`
					if method == "initialize" {
						result = `{"protocolVersion":"2025-11-25","capabilities":{"tools":{}},"serverInfo":{"name":"` + strings.Repeat("x", 5000) + `","version":"1"}}`
					} else if method == "tools/list" {
						result = `{"tools":[{"name":"inspect","description":"` + strings.Repeat("x", 5000) + `","inputSchema":{"type":"object"}}]}`
					}
					body := `{"jsonrpc":"2.0","id":` + string(m.ID) + `,"result":` + result + `}`
					if framing == "sse" {
						w.Header().Set("Content-Type", "text/event-stream")
						w.(http.Flusher).Flush()
						fmt.Fprint(w, "data: "+body+"\n\n")
					} else {
						w.Header().Set("Content-Type", "application/json")
						if framing == "declared length" {
							w.Header().Set("Content-Length", strconv.Itoa(len(body)))
						} else {
							w.(http.Flusher).Flush()
						}
						fmt.Fprint(w, body)
					}
					return true
				})
				client := newTestClient(t, fixture.server.URL, nil)
				var err error
				if method == "initialize" {
					err = client.Connect(context.Background())
				} else {
					connectTestClient(t, client)
					if method == "tools/list" {
						_, err = client.ListToolsPage(context.Background(), "")
					} else {
						_, err = client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
					}
				}
				var failure *RequestError
				if !errors.Is(err, ErrBudgetExceeded) || !errors.As(err, &failure) || failure.Kind != "response_budget_exceeded" || failure.Outcome != Unknown {
					t.Fatalf("response budget failure = %v", err)
				}
			})
		}
	}
}

func TestHTTP_RoundTrip_RejectsOversizeRequestBeforeDispatch(t *testing.T) {
	fixture := newWireFixture(t, nil)
	client := newTestClient(t, fixture.server.URL, func(c *ServerConfig) { c.MaxResultBytes = 64 })
	connectTestClient(t, client)
	_, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
	var failure *RequestError
	if !errors.Is(err, ErrBudgetExceeded) || !errors.As(err, &failure) || failure.Outcome != NotDispatched || len(fixture.snapshot()) != 2 {
		t.Fatalf("outgoing budget failure = %v, requests = %d", err, len(fixture.snapshot()))
	}
}

func TestHTTP_CallTool_ReadsBoundedRepliesWithoutStandaloneStream(t *testing.T) {
	for _, ending := range []string{"json", "\n", "\r\n"} {
		for _, test := range []struct{ name, reply, kind string }{
			{"empty content", `"result":{"content":[]}`, ""},
			{"missing content", `"result":{}`, "protocol_or_transport"},
			{"rpc error", `"error":{"code":-32602,"message":"remote detail"}`, "rpc_error"},
			{"duplicate error flag", `"result":{"content":[],"isError":true,"isError":false}`, "protocol_or_transport"},
			{"null error flag", `"result":{"content":[],"isError":null}`, "protocol_or_transport"},
			{"case aliased error flag", `"result":{"content":[],"isError":true,"IsError":false}`, "protocol_or_transport"},
			{"duplicate nested observation", `"result":{"content":[],"structuredContent":{"state":"RUNNING","state":"PAUSED"}}`, "protocol_or_transport"},
			{"null structured result", `"result":{"content":[],"structuredContent":null}`, "protocol_or_transport"},
			{"array structured result", `"result":{"content":[],"structuredContent":[]}`, "protocol_or_transport"},
			{"primitive structured result", `"result":{"content":[],"structuredContent":42}`, "protocol_or_transport"},
			{"unnegotiated input request", `"result":{"content":[],"resultType":"input_required","inputRequests":{}}`, "protocol_or_transport"},
			{"standalone input requests", `"result":{"content":[],"inputRequests":{}}`, "protocol_or_transport"},
			{"standalone continuation state", `"result":{"content":[],"requestState":"opaque"}`, "protocol_or_transport"},
			{"unknown result type", `"result":{"content":[],"resultType":"unexpected"}`, "protocol_or_transport"},
			{"unicode observation", `"result":{"content":[{"type":"text","text":"雪 �"}],"structuredContent":{"state":"PAUSED"},"isError":false}`, ""},
		} {
			t.Run(fmt.Sprintf("%q %s", ending, test.name), func(t *testing.T) {
				fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
					if m.Method != "tools/call" {
						return false
					}
					if ending == "json" {
						w.Header().Set("Content-Type", "application/json")
						fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,%s}`, m.ID, test.reply)
						return true
					}
					w.Header().Set("Content-Type", "text/event-stream")
					w.(http.Flusher).Flush()
					fmt.Fprint(w, strings.ReplaceAll(": keepalive\n\n", "\n", ending))
					frame := fmt.Sprintf("\xef\xbb\xbfevent: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%s,%s}\n\n", m.ID, test.reply)
					for _, ch := range []byte(strings.ReplaceAll(frame, "\n", ending)) {
						_, _ = w.Write([]byte{ch})
						w.(http.Flusher).Flush()
					}
					return true
				})
				client := newTestClient(t, fixture.server.URL, nil)
				connectTestClient(t, client)
				result, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
				if test.kind == "" {
					if err != nil || result == nil || result.Content == nil {
						t.Fatalf("SSE reply = %+v, %v", result, err)
					}
					if test.name == "unicode observation" {
						if len(result.Content) != 1 || result.Content[0].(*protocol.TextContent).Text != "雪 �" || result.StructuredContent.(map[string]any)["state"] != "PAUSED" || result.IsError {
							t.Fatalf("valid observation changed: %+v", result)
						}
					} else if len(result.Content) != 0 {
						t.Fatalf("empty content changed: %+v", result.Content)
					}
				} else {
					var failure *RequestError
					if !errors.As(err, &failure) || failure.Kind != test.kind {
						t.Fatalf("SSE failure = %v", err)
					}
					if test.kind == "rpc_error" && (failure.Outcome != ReplyReceived || failure.RPCCode != -32602) {
						t.Fatalf("lost RPC reply classification: %+v", failure)
					}
				}
				if test.kind == "protocol_or_transport" {
					var failure *RequestError
					if result != nil || !errors.As(err, &failure) || failure.Outcome != Unknown {
						t.Fatalf("malformed result outcome = %+v, %v", result, err)
					}
					if _, ready := client.Info(); ready {
						t.Fatal("malformed reply left the client ready")
					}
					if _, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`)); !errors.Is(err, ErrUnusable) {
						t.Fatalf("malformed reply allowed dependent work: %v", err)
					}
				}
				requests := fixture.snapshot()
				var methods []string
				deletes := 0
				for _, request := range requests {
					if request.Verb == "DELETE" {
						deletes++
						continue
					}
					if request.Verb != "POST" {
						t.Fatalf("unexpected standalone request: %+v", request)
					}
					methods = append(methods, request.Method)
				}
				if len(methods) != 3 || methods[0] != "initialize" || methods[1] != "notifications/initialized" || methods[2] != "tools/call" || deletes > 1 {
					t.Fatalf("unexpected recovery/replay request: %+v", requests)
				}
			})
		}
	}
}

func TestHTTP_CallTool_RejectsSSEResumeAfterPartialResponse(t *testing.T) {
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "tools/call" {
			return false
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "retry: 0\nid: partial-1\nevent: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{\"progressToken\":\"p\",\"progress\":1}}\n\n")
		return true
	})
	client := newTestClient(t, fixture.server.URL, func(c *ServerConfig) { c.CallTimeout = 5 * time.Second })
	connectTestClient(t, client)
	_, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
	var failure *RequestError
	if !errors.As(err, &failure) || failure.Outcome != Unknown || len(fixture.snapshot()) != 3 {
		t.Fatalf("stream recovery was dispatched: %v, requests = %+v", err, fixture.snapshot())
	}
}

func TestHTTP_RoundTrip_EnforcesConfiguredDeadlines(t *testing.T) {
	for _, method := range []string{"initialize", "tools/list", "tools/call"} {
		t.Run(method, func(t *testing.T) {
			cancelled := make(chan struct{})
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				if m.Method != method {
					return false
				}
				select {
				case <-r.Context().Done():
					close(cancelled)
				case <-time.After(5 * time.Second):
					t.Error("deadline failed to cancel HTTP request")
				}
				return true
			})
			client := newTestClient(t, fixture.server.URL, func(c *ServerConfig) {
				c.ConnectTimeout, c.DiscoveryTimeout, c.CallTimeout = time.Second, time.Second, time.Second
			})
			var err error
			if method == "initialize" {
				err = client.Connect(context.Background())
			} else {
				connectTestClient(t, client)
				if method == "tools/list" {
					_, err = client.ListToolsPage(context.Background(), "")
				} else {
					_, err = client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
				}
			}
			var failure *RequestError
			if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &failure) || failure.Outcome != Unknown {
				t.Fatalf("configured timeout = %v", err)
			}
			awaitSignal(t, cancelled, "HTTP cancellation")
		})
	}
}

func TestHTTP_RoundTrip_RejectsLostOrAmbiguousCatalogWireData(t *testing.T) {
	for _, test := range []struct{ reply, kind string }{
		{`{"tools":[{"name":"inspect","inputSchema":{"type":"object"}},{"name":"hidden","inputSchema":{"type":"object","properties":{"token":{"type":"string","x-mcp-header":""}}}}]}`, "sdk_filtered_catalog"},
		{`{"tools":[null]}`, "sdk_filtered_catalog"},
		{`{"tools":[],"tools":[{"name":"inspect","inputSchema":{"type":"object"}}]}`, "malformed_catalog"},
		{`{"tools":[{"name":"a","name":"b","inputSchema":{"type":"object"}}]}`, "malformed_catalog"},
		{`{"tools":null}`, "malformed_catalog"},
		{`null`, "malformed_catalog"},
		{`[]`, "malformed_catalog"},
		{`{}`, "malformed_catalog"},
		{`{"tools":[],"nextCursor":null}`, "invalid_cursor"},
		{`{"tools":[],"nextCursor":42}`, "protocol_or_transport"},
		{`{"tools":[{"name":"invalid name","inputSchema":{"type":"object"}}]}`, "invalid_tool_name"},
		{`{"tools":[{"name":"inspect","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":"yes"}}]}`, "protocol_or_transport"},
		{`{"tools":[{"name":"inspect","inputSchema":{"type":"object"},"outputSchema":{"type":"object","$ref":"https://example.invalid/output"}}]}`, "unsupported_output_schema"},
	} {
		t.Run(test.kind, func(t *testing.T) {
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				if m.Method != "tools/list" {
					return false
				}
				writeWireResult(w, m, test.reply)
				return true
			})
			client := newTestClient(t, fixture.server.URL, nil)
			connectTestClient(t, client)
			snapshot, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			var failure *RequestError
			if snapshot != nil || !errors.As(err, &failure) || failure.Kind != test.kind {
				t.Fatalf("wire rejection=%+v,%v", snapshot, err)
			}
			if stored, current := client.Catalog(); stored != nil || current {
				t.Fatal("filtered/malformed wire data became a current catalog")
			}
		})
	}
}

func TestHTTP_RoundTrip_BoundsCatalogJSONComplexityAndCursors(t *testing.T) {
	for _, test := range []struct{ metadata, cursor, kind string }{
		{strings.Repeat("[", 33) + "0" + strings.Repeat("]", 33), "", "malformed_catalog"},
		{"[" + strings.Repeat("0,", 65536) + "0]", "", "malformed_catalog"},
		{"null", strings.Repeat("x", 4097), "invalid_cursor"},
	} {
		t.Run(test.kind, func(t *testing.T) {
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				if m.Method != "tools/list" {
					return false
				}
				result := `{"tools":[{"name":"inspect","inputSchema":{"type":"object"},"_meta":{"sample":` + test.metadata + `}}]}`
				if test.cursor != "" {
					result = fmt.Sprintf(`{"tools":[],"nextCursor":%q}`, test.cursor)
				}
				writeWireResult(w, m, result)
				return true
			})
			c := newTestClient(t, fixture.server.URL, func(c *ServerConfig) { c.MaxCatalogBytes = 1048576 })
			connectTestClient(t, c)
			snapshot, err := c.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			var failure *RequestError
			if snapshot != nil || !errors.As(err, &failure) || failure.Kind != test.kind {
				t.Fatalf("complex catalog=%v", err)
			}
		})
	}
}

func TestHTTP_RoundTrip_SettlesCatalogStreamAfterMatchingReply(t *testing.T) {
	closed := make(chan struct{})
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "tools/list" {
			return false
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":{\"tools\":[]}}\n\n", m.ID)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			close(closed)
		case <-time.After(5 * time.Second):
			t.Error("completed catalog stream retained HTTP ownership")
		}
		return true
	})
	client := newTestClient(t, fixture.server.URL, nil)
	connectTestClient(t, client)
	snapshot, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil || len(snapshot.Tools) != 0 || snapshot.Pages != 1 {
		t.Fatalf("persistent catalog stream=%+v,%v", snapshot, err)
	}
	awaitSignal(t, closed, "closed catalog response body")
	if _, ready := client.Info(); !ready {
		t.Fatal("normal stream completion retired the connection")
	}
	if len(fixture.snapshot()) != 3 {
		t.Fatal("catalog completion reconnected or replayed")
	}
}

func TestHTTP_CallTool_PreservesSyntheticDownstreamCorpusWithoutNormalization(t *testing.T) {
	corpus, err := mcptest.DefaultCorpus()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		id, tool, contains, kind string
		blocks                   int
		isError                  bool
	}{
		{"status-paused", "GetDebugState", "status: PAUSED", "", 1, false},
		{"status-running", "GetDebugState", "status: RUNNING", "", 1, false},
		{"status-locked", "GetDebugState", "status: LOCKED", "", 1, false},
		{"status-no-target", "GetDebugState", "status: NO_TARGET", "", 1, false},
		{"modules-events-state", "ListModules", "0x140000000 | 0x2000", "", 3, false},
		{"modules-partial", "ListModules", "0x140000000 | 0x2000", "", 1, false},
		{"modules-no-target", "ListModules", "No active debug session", "tool_error", 2, true},
		{"malformed-json", "GetDebugState", "", "protocol_or_transport", 0, false},
		{"malformed-content", "ListModules", "", "protocol_or_transport", 0, false},
	} {
		t.Run(test.id, func(t *testing.T) {
			payload, err := corpus.Read(test.id)
			if err != nil {
				t.Fatal(err)
			}
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				if m.Method == "initialize" {
					w.Header().Set("Mcp-Session-Id", "synthetic-downstream-session")
					writeWireResult(w, m, `{"protocolVersion":"2025-11-25","capabilities":{"tools":{}},"serverInfo":{"name":"synthetic-downstream-fixture","version":"1"}}`)
					return true
				}
				if m.Method != "tools/call" {
					return false
				}
				writeWireResult(w, m, string(payload))
				return true
			})
			client := newTestClient(t, fixture.server.URL, nil)
			connectTestClient(t, client)
			result, err := client.CallTool(context.Background(), test.tool, json.RawMessage(`{}`))
			if test.kind != "" {
				var failure *RequestError
				if !errors.As(err, &failure) || failure.Kind != test.kind {
					t.Fatalf("downstream outcome=%v", err)
				}
				if test.kind == "protocol_or_transport" && (result != nil || failure.Outcome != Unknown) {
					t.Fatalf("malformed response accepted=%+v,%v", result, err)
				}
				if test.kind == "tool_error" && failure.Outcome != ReplyReceived {
					t.Fatalf("plugin error lost=%v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if test.blocks > 0 {
				if result == nil || len(result.Content) != test.blocks || result.IsError != test.isError || result.StructuredContent != nil || !strings.Contains(result.Content[0].(*protocol.TextContent).Text, test.contains) {
					t.Fatalf("downstream content changed=%+v", result)
				}
				if test.id == "modules-events-state" && (result.Content[1].(*protocol.TextContent).Text != "[event:info] synthetic pause notification" || result.Content[2].(*protocol.TextContent).Text != "[state] PAUSED at 0x140001000 (synthetic.exe) | nop") {
					t.Fatal("appended blocks were normalized or dropped")
				}
			}
			requests := fixture.snapshot()
			if len(requests) != 3 || requests[2].Method != "tools/call" {
				t.Fatal("downstream observation triggered extra operations")
			}
			var params struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(requests[2].Params, &params); err != nil || params.Name != test.tool {
				t.Fatalf("raw downstream name changed=%s", requests[2].Params)
			}
		})
	}
}

func TestHTTP_RoundTrip_RejectsDetachedRequestsFromExpiredOperation(t *testing.T) {
	fixture := newWireFixture(t, nil)
	client := newTestClient(t, fixture.server.URL, nil)
	transport := newHTTPTransport(client.config, "fixture-secret-token", context.Background())
	t.Cleanup(transport.base.CloseIdleConnections)
	owner, cancel := context.WithCancel(context.Background())
	scope := &requestScope{operation: "call_tool", budget: 4096, owner: owner}
	ctx := context.WithValue(owner, requestScopeKey{}, scope)
	cancel()
	request, err := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodPost, fixture.server.URL, strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := transport.RoundTrip(request)
	if response != nil {
		response.Body.Close()
	}
	if response != nil || !errors.Is(err, context.Canceled) || len(fixture.snapshot()) != 0 {
		t.Fatalf("detached work escaped operation lifetime=%v", err)
	}
}

func TestHTTP_RoundTrip_EnforcesLiveAuthorizationAtAttemptBoundary(t *testing.T) {
	for _, test := range []struct{ name, body, kind string }{
		{"revoked before send", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"inspect","arguments":{}}}`, "stale_policy_revision"},
		{"notification", `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":2}}`, "unsupported_authorized_request"},
		{"missing id", `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"inspect","arguments":{}}}`, "unsupported_authorized_request"},
		{"different wire tool", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"unapproved_command","arguments":{}}}`, "unsupported_authorized_request"},
		{"repeated attempt", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"inspect","arguments":{}}}`, "dispatch_already_attempted"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newWireFixture(t, nil)
			client := newTestClient(t, fixture.server.URL, nil)
			transport := newHTTPTransport(client.config, "fixture-secret-token", context.Background())
			t.Cleanup(transport.base.CloseIdleConnections)
			principal := Principal{TenantID: "lab", UserID: 7, AgentRole: "pentester"}
			digest := strings.Repeat("a", 64)
			authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{{
				ToolApproval: ToolApproval{Server: "fixture", RawName: "inspect", ContractSHA256: digest}, Principals: []Principal{principal},
			}}})
			if err != nil {
				t.Fatal(err)
			}
			scope := &requestScope{operation: "call_tool", budget: 4096, owner: context.Background(), authorizedTool: "inspect"}
			scope.admit = func() *RequestError {
				return authority.admit(scope, AuthorizationContext{Principal: principal, PolicyRevision: 1}, "fixture", "inspect", digest)
			}
			ctx := context.WithValue(scope.owner, requestScopeKey{}, scope)
			send := func() (*http.Response, error) {
				request, err := http.NewRequestWithContext(ctx, http.MethodPost, fixture.server.URL, strings.NewReader(test.body))
				if err != nil {
					t.Fatal(err)
				}
				return transport.RoundTrip(request)
			}
			if test.name == "revoked before send" {
				if revision, err := authority.Replace(1, AuthorizationPolicy{Enabled: true}); err != nil || revision != 2 {
					t.Fatalf("replacement before send = %d, %v", revision, err)
				}
			}
			if test.name == "repeated attempt" {
				response, err := send()
				if err != nil || response == nil {
					t.Fatalf("first attempt = %+v, %v", response, err)
				}
				_, readErr := io.ReadAll(response.Body)
				response.Body.Close()
				if readErr != nil || !scope.dispatched.Load() || len(fixture.snapshot()) != 1 {
					t.Fatalf("first attempt not recorded: %v", readErr)
				}
			}
			before := len(fixture.snapshot())
			response, err := send()
			if response != nil {
				response.Body.Close()
			}
			var failure *RequestError
			if response != nil || !errors.Is(err, ErrNotApproved) || !errors.As(err, &failure) || failure.Kind != test.kind || len(fixture.snapshot()) != before || scope.dispatched.Load() != (test.name == "repeated attempt") {
				t.Fatalf("attempt guard failed: %+v, %v, requests %d", response, err, len(fixture.snapshot()))
			}
		})
	}
}

func TestHTTP_RoundTrip_EnforcesBindingAtAttemptBoundary(t *testing.T) {
	for _, test := range []struct{ name, kind string }{
		{"missing permit", "workspace_context_required"}, {"foreign permit", "workspace_context_required"},
		{"wrong flow", "workspace_owner_mismatch"}, {"wrong generation", "workspace_generation_mismatch"},
		{"closed binding", "workspace_closed"}, {"raw tool", "workspace_tool_authorization_required"},
		{"unknown method", "unsupported_workspace_request"}, {"foreign policy", "workspace_policy_mismatch"},
		{"changed caller", "workspace_policy_mismatch"}, {"revoked context", "stale_policy_revision"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newBoundMock(t, mcptest.Options{})
			transport := newHTTPTransport(fixture.config, "fixture-secret-token", context.Background())
			transport.workspace = fixture.binding
			t.Cleanup(transport.base.CloseIdleConnections)
			scope := &requestScope{operation: "connect", budget: 4096, owner: context.Background(), workspace: &workspacePermit{binding: fixture.binding, caller: fixture.caller}}
			body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
			callback := false
			switch test.name {
			case "missing permit":
				scope.workspace = nil
			case "foreign permit":
				scope.workspace.binding = new(BoundWorkspace)
			case "wrong flow":
				scope.workspace.caller.FlowID = 42
			case "wrong generation":
				scope.workspace.caller.InstanceGeneration = 2
			case "closed binding":
				if err := fixture.binding.Close(context.Background(), fixture.caller); err != nil {
					t.Fatal(err)
				}
			case "raw tool":
				body = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"fixture_metadata","arguments":{"fixture_id":"synthetic-x64-001"}}}`
			case "unknown method":
				body = `{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"known-owner-id"}}`
			case "foreign policy", "changed caller":
				body = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"fixture_metadata","arguments":{"fixture_id":"synthetic-x64-001"}}}`
				scope.authorizedTool, scope.authority, scope.authorizationCaller = "fixture_metadata", fixture.authority, fixture.caller.AuthorizationContext
				scope.admit = func() *RequestError { callback = true; scope.dispatched.Store(true); return nil }
				if test.name == "foreign policy" {
					authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true})
					if err != nil {
						t.Fatal(err)
					}
					scope.authority = authority
				} else {
					scope.authorizationCaller.Principal.UserID = 8
				}
			case "revoked context":
				if revision, err := fixture.authority.Replace(1, AuthorizationPolicy{Enabled: true}); err != nil || revision != 2 {
					t.Fatalf("replace = %d, %v", revision, err)
				}
			}
			ctx := context.WithValue(scope.owner, requestScopeKey{}, scope)
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, fixture.config.URL, strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			response, err := transport.RoundTrip(request)
			if response != nil {
				response.Body.Close()
			}
			var failure *RequestError
			if response != nil || !errors.Is(err, ErrNotApproved) || !errors.As(err, &failure) || failure.Kind != test.kind || failure.Outcome != "not_dispatched" || scope.dispatched.Load() || callback || fixture.server.Snapshot().Counters.Received != 0 {
				t.Fatalf("workspace attempt guard failed: response %+v, error %v, requests %+v", response, err, fixture.server.Snapshot().Counters)
			}
		})
	}
}
