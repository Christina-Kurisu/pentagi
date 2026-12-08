package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"pentagi/internal/mcptest"
	"strings"
	"testing"
	"time"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestClient_NewClient_ValidatesWithoutReadingCredentials(t *testing.T) {
	fixture := newWireFixture(t, nil)
	client := newTestClient(t, fixture.server.URL, func(config *ServerConfig) {
		config.TokenFile = filepath.Join(t.TempDir(), "missing-secret")
	})
	if _, ok := client.Info(); ok || len(fixture.snapshot()) != 0 {
		t.Fatal("construction performed initialization")
	}
	err := client.Connect(context.Background())
	var requestError *RequestError
	if !errors.As(err, &requestError) || requestError.Kind != "credential_unavailable" || requestError.Outcome != NotDispatched {
		t.Fatalf("credential failure = %v", err)
	}
	if len(fixture.snapshot()) != 0 || strings.Contains(err.Error(), "missing-secret") {
		t.Fatal("credential rejection leaked a path or sent a request")
	}
	for _, change := range []func(*ServerConfig){
		func(c *ServerConfig) { c.URL = "http://example.com/mcp" },
		func(c *ServerConfig) { c.Name = "invalid name" },
		func(c *ServerConfig) { c.TokenFile = "relative" },
		func(c *ServerConfig) { c.CallTimeout = 0 },
		func(c *ServerConfig) { c.ConnectTimeout = 2 * time.Hour },
		func(c *ServerConfig) { c.MaxResultBytes = 0 },
		func(c *ServerConfig) { c.MaxPages = 1025 },
	} {
		config := client.config
		change(&config)
		if invalid, err := NewClient(config); err == nil || invalid != nil {
			t.Fatal("invalid metadata accepted")
		}
	}
}

func TestClient_Connect_AuthenticatesAndPinsProtocol(t *testing.T) {
	fixture := newWireFixture(t, nil)
	client := newTestClient(t, fixture.server.URL, nil)
	connectTestClient(t, client)
	info, ok := client.Info()
	if !ok || info != (ServerInfo{Name: "fixture", Version: "1", ProtocolVersion: "2025-11-25"}) {
		t.Fatalf("initialization metadata = %+v, %v", info, ok)
	}
	requests := fixture.snapshot()
	if len(requests) != 2 || requests[0].Method != "initialize" || requests[1].Method != "notifications/initialized" {
		t.Fatalf("handshake = %+v", requests)
	}
	var params struct {
		ProtocolVersion string                     `json:"protocolVersion"`
		Capabilities    map[string]json.RawMessage `json:"capabilities"`
	}
	if err := json.Unmarshal(requests[0].Params, &params); err != nil {
		t.Fatal(err)
	}
	if params.ProtocolVersion != "2025-11-25" || len(params.Capabilities) != 0 {
		t.Fatalf("unexpected negotiation/features: %s", requests[0].Params)
	}
	for _, request := range requests {
		if request.Auth != "Bearer fixture-secret-token" {
			t.Fatal("missing bearer authentication")
		}
	}
	if requests[1].Version != "2025-11-25" {
		t.Fatalf("negotiated header = %q", requests[1].Version)
	}
	if err := client.Connect(context.Background()); err == nil || len(fixture.snapshot()) != 2 {
		t.Fatal("duplicate connection was dispatched")
	}
}

func TestClient_Connect_RejectsUnsupportedNegotiation(t *testing.T) {
	for _, result := range []string{
		`{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"fixture","version":"1"}}`,
		`{"protocolVersion":"2025-11-25","capabilities":{},"serverInfo":{"name":"fixture","version":"1"}}`,
	} {
		t.Run(result, func(t *testing.T) {
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, message wireRequest) bool {
				if message.Method != "initialize" {
					return false
				}
				writeWireResult(w, message, result)
				return true
			})
			client := newTestClient(t, fixture.server.URL, nil)
			err := client.Connect(context.Background())
			if !errors.Is(err, ErrUnsupportedProtocol) {
				t.Fatalf("negotiation failure = %v", err)
			}
			if _, ok := client.Info(); ok {
				t.Fatal("rejected peer is ready")
			}
			_, err = client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
			if !errors.Is(err, ErrUnusable) {
				t.Fatalf("rejected connection accepted work: %v", err)
			}
		})
	}
}

func TestClient_Connect_RejectsInvalidTokensBeforeDispatch(t *testing.T) {
	for _, token := range []string{"", "two tokens", "line\nbreak", "\x01secret", "nonascii-雪", strings.Repeat("x", 8193)} {
		t.Run(fmt.Sprintf("length %d", len(token)), func(t *testing.T) {
			fixture := newWireFixture(t, nil)
			client := newTestClient(t, fixture.server.URL, func(config *ServerConfig) {
				if err := os.WriteFile(config.TokenFile, []byte(token), 0600); err != nil {
					t.Fatal(err)
				}
			})
			err := client.Connect(context.Background())
			var failure *RequestError
			if !errors.As(err, &failure) || failure.Kind != "credential_unavailable" || len(fixture.snapshot()) != 0 {
				t.Fatalf("token rejection = %v", err)
			}
		})
	}
}

func TestClient_CallTool_PreservesResultsAndTypedFailures(t *testing.T) {
	for _, test := range []struct {
		name, reply, kind string
		rpcCode           int64
	}{
		{"success", `{"content":[{"type":"text","text":"observed"}],"structuredContent":{"address":18446744073709551615}}`, "", 0},
		{"tool failure", `{"content":[{"type":"text","text":"target unavailable"}],"isError":true}`, "tool_error", 0},
		{"rpc failure", "", "rpc_error", -32602},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, message wireRequest) bool {
				if message.Method != "tools/call" {
					return false
				}
				if test.rpcCode != 0 {
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32602,"message":"fixture-secret-token raw remote detail"}}`, message.ID)
				} else {
					writeWireResult(w, message, test.reply)
				}
				return true
			})
			client := newTestClient(t, fixture.server.URL, nil)
			connectTestClient(t, client)
			result, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{"pid":42}`))
			if test.kind == "" {
				if err != nil || result == nil || len(result.Content) != 1 || result.Content[0].(*protocol.TextContent).Text != "observed" {
					t.Fatalf("result = %+v, %v", result, err)
				}
				if got := result.StructuredContent.(map[string]any)["address"]; got != json.Number("18446744073709551615") {
					t.Fatalf("structured integer lost precision: %#v", got)
				}
			} else {
				var failure *RequestError
				if !errors.As(err, &failure) || failure.Kind != test.kind || failure.Outcome != ReplyReceived || failure.RPCCode != test.rpcCode {
					t.Fatalf("failure = %v", err)
				}
				if strings.Contains(err.Error(), "fixture-secret-token") || strings.Contains(err.Error(), "raw remote detail") {
					t.Fatal("remote data leaked in error")
				}
				if test.kind == "tool_error" && (result == nil || !result.IsError || result.Content[0].(*protocol.TextContent).Text != "target unavailable") {
					t.Fatalf("lost tool failure content: %+v", result)
				}
			}
			requests := fixture.snapshot()
			if len(requests) != 3 || requests[2].Method != "tools/call" || requests[2].Auth != "Bearer fixture-secret-token" {
				t.Fatalf("dispatch = %+v", requests)
			}
			var params struct {
				Name      string `json:"name"`
				Arguments struct {
					PID int `json:"pid"`
				} `json:"arguments"`
			}
			if err := json.Unmarshal(requests[2].Params, &params); err != nil || params.Name != "inspect" || params.Arguments.PID != 42 {
				t.Fatalf("arguments changed: %s", requests[2].Params)
			}
			if _, ok := client.Info(); !ok {
				t.Fatal("valid protocol reply invalidated connection")
			}
		})
	}
}

func TestClient_CallTool_RejectsLocalWorkBeforeDispatch(t *testing.T) {
	fixture := newWireFixture(t, nil)
	client := newTestClient(t, fixture.server.URL, nil)
	if _, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`)); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("disconnected call = %v", err)
	}
	connectTestClient(t, client)
	for _, arguments := range []string{"null", "[]", "true", "{", strings.Repeat("x", 4097)} {
		if _, err := client.CallTool(context.Background(), "inspect", json.RawMessage(arguments)); err == nil {
			t.Fatalf("invalid arguments accepted: length %d", len(arguments))
		}
	}
	if _, err := client.CallTool(context.Background(), "", json.RawMessage(`{}`)); err == nil {
		t.Fatal("empty tool accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := client.CallTool(ctx, "inspect", json.RawMessage(`{}`))
	var failure *RequestError
	if !errors.Is(err, context.Canceled) || !errors.As(err, &failure) || failure.Outcome != NotDispatched || len(fixture.snapshot()) != 2 {
		t.Fatalf("local cancellation = %v, requests = %d", err, len(fixture.snapshot()))
	}
}

func TestClient_ListToolsPage_PreservesCursorWithoutAdmittingCatalog(t *testing.T) {
	fixture := newWireFixture(t, nil)
	client := newTestClient(t, fixture.server.URL, nil)
	if _, err := client.ListToolsPage(context.Background(), ""); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("disconnected discovery = %v", err)
	}
	connectTestClient(t, client)
	page, err := client.ListToolsPage(context.Background(), "page-one")
	if err != nil || page.NextCursor != "page-two" || len(page.Tools) != 1 || page.Tools[0].Name != "inspect" {
		t.Fatalf("page = %+v, %v", page, err)
	}
	requests := fixture.snapshot()
	if len(requests) != 3 || !strings.Contains(string(requests[2].Params), `"cursor":"page-one"`) {
		t.Fatalf("cursor changed or pagination started automatically: %+v", requests)
	}
}

func TestClient_CallTool_InteroperatesWithPinnedSDKServer(t *testing.T) {
	server := protocol.NewServer(&protocol.Implementation{Name: "sdk-fixture", Version: "1"}, nil)
	server.AddTool(&protocol.Tool{Name: "inspect", InputSchema: map[string]any{"type": "object"}}, func(ctx context.Context, request *protocol.CallToolRequest) (*protocol.CallToolResult, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return &protocol.CallToolResult{Content: []protocol.Content{&protocol.TextContent{Text: "SDK round trip"}}}, nil
	})
	handler := protocol.NewStreamableHTTPHandler(func(*http.Request) *protocol.Server { return server }, &protocol.StreamableHTTPOptions{JSONResponse: true})
	endpoint := httptest.NewServer(handler)
	t.Cleanup(endpoint.Close)
	client := newTestClient(t, endpoint.URL, nil)
	connectTestClient(t, client)
	result, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
	if err != nil || result.Content[0].(*protocol.TextContent).Text != "SDK round trip" {
		t.Fatalf("SDK result = %+v, %v", result, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Close(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestClient_Close_CancelsActiveWorkAndSealsAdmission(t *testing.T) {
	started, cancelled := make(chan struct{}), make(chan struct{})
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "tools/call" {
			return false
		}
		close(started)
		select {
		case <-r.Context().Done():
			close(cancelled)
		case <-time.After(5 * time.Second):
			t.Error("close failed to cancel the active HTTP request")
		}
		return true
	})
	client := newTestClient(t, fixture.server.URL, func(c *ServerConfig) { c.CallTimeout = 10 * time.Second })
	connectTestClient(t, client)
	callDone := make(chan error, 1)
	go func() {
		_, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
		callDone <- err
	}()
	awaitSignal(t, started, "call dispatch")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := client.ListToolsPage(ctx, "")
	var failure *RequestError
	if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &failure) || failure.Outcome != NotDispatched || len(fixture.snapshot()) != 3 {
		t.Fatalf("cancelled queued operation = %v", err)
	}
	closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer closeCancel()
	if err := client.Close(closeCtx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-callDone:
		if !errors.Is(err, context.Canceled) || !errors.As(err, &failure) || failure.Outcome != Unknown {
			t.Fatalf("active operation after close = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("close left active operation blocked")
	}
	awaitSignal(t, cancelled, "cancelled server request")
	if err := client.Close(closeCtx); err != nil {
		t.Fatalf("repeated close = %v", err)
	}
	if _, ready := client.Info(); ready {
		t.Fatal("closed client remained ready")
	}
	_, err = client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`))
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("closed client admission = %v", err)
	}
	requests := fixture.snapshot()
	if len(requests) != 4 || requests[3].Verb != "DELETE" || requests[3].Auth != "Bearer fixture-secret-token" || requests[3].Version != "2025-11-25" {
		t.Fatalf("owned teardown = %+v", requests)
	}
}

func TestClient_Close_RetainsOwnershipWhenWaitIsCancelled(t *testing.T) {
	deleting, release := make(chan struct{}), make(chan struct{})
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if r.Method != http.MethodDelete {
			return false
		}
		close(deleting)
		select {
		case <-release:
			w.WriteHeader(http.StatusNoContent)
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("delete fixture was not released")
		}
		return true
	})
	client := newTestClient(t, fixture.server.URL, nil)
	connectTestClient(t, client)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- client.Close(ctx) }()
	awaitSignal(t, deleting, "session delete")
	cancel()
	select {
	case err := <-done:
		var failure *RequestError
		if !errors.Is(err, context.Canceled) || !errors.As(err, &failure) || failure.Kind != "cleanup_pending" {
			t.Fatalf("cancelled close wait = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("close ignored wait cancellation")
	}
	close(release)
	finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer finishCancel()
	if err := client.Close(finishCtx); err != nil {
		t.Fatalf("owned cleanup did not finish: %v", err)
	}
	if len(fixture.snapshot()) != 3 {
		t.Fatal("session deletion was replayed")
	}
}

func TestClient_Close_BoundsRemoteDelete(t *testing.T) {
	cancelled := make(chan struct{})
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if r.Method != http.MethodDelete {
			return false
		}
		select {
		case <-r.Context().Done():
			close(cancelled)
		case <-time.After(5 * time.Second):
			t.Error("remote delete had no effective deadline")
		}
		return true
	})
	client := newTestClient(t, fixture.server.URL, func(c *ServerConfig) { c.ConnectTimeout = time.Second })
	connectTestClient(t, client)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := client.Close(ctx)
	var failure *RequestError
	if !errors.As(err, &failure) || failure.Kind != "remote_close_unconfirmed" || failure.Outcome != Unknown {
		t.Fatalf("remote cleanup failure = %v", err)
	}
	awaitSignal(t, cancelled, "bounded delete cancellation")
}

func TestClient_CallTool_QualifiesSequentialCatalogAndResultWorkflow(t *testing.T) {
	for _, test := range []struct{ framing, result, kind string }{
		{"json", "metadata", ""}, {"sse", "metadata", ""}, {"json", "summary", ""}, {"sse", "tool-error", "tool_error"},
	} {
		t.Run(test.framing+" "+test.result, func(t *testing.T) {
			client, server := newCatalogMock(t, mcptest.Options{Framing: test.framing, Catalog: "paged", Result: test.result}, nil)
			catalog, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			if err != nil || catalog.Pages != 2 || len(catalog.Tools) != 3 {
				t.Fatalf("workflow discovery=%+v,%v", catalog, err)
			}
			result, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			if test.kind == "" {
				if err != nil || result == nil || result.IsError {
					t.Fatalf("workflow result=%+v,%v", result, err)
				}
				structured := result.StructuredContent.(map[string]any)
				if structured["origin"] != "pentagi-mcp-mock" || structured["synthetic"] != true {
					t.Fatalf("lost synthetic origin=%v", structured)
				}
				if test.result == "metadata" {
					fixture := structured["fixture"].(map[string]any)
					if fixture["bytes"] != json.Number("61") || fixture["sha256"] != "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" {
						t.Fatalf("wrong known answer=%v", fixture)
					}
				} else if structured["summary"] != true || result.Content[0].(*protocol.TextContent).Text != "Synthetic summary: fixture metadata only." {
					t.Fatal("summary was not preserved as a derivative")
				}
			} else {
				var failure *RequestError
				if !errors.As(err, &failure) || failure.Kind != "tool_error" || failure.Outcome != ReplyReceived || result == nil || !result.IsError {
					t.Fatalf("tool failure=%+v,%v", result, err)
				}
			}
			waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Active == 0 && s.Counters.CleanupSettled == 1 })
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := client.Close(ctx); err != nil {
				t.Fatal(err)
			}
			state := waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Active == 0 && s.Counters.SessionDeletes == 1 })
			if state.Counters.Received != 6 || state.Counters.Started != 1 || state.Counters.Produced != 1 || state.Counters.Written != 1 || state.Counters.Cancelled != 0 || state.Counters.CleanupInterrupted != 0 || state.Counters.DroppedEvents != 0 {
				t.Fatalf("workflow disposition=%+v", state.Counters)
			}
			if history, current := client.Catalog(); current || history.Revision != catalog.Revision {
				t.Fatal("closed workflow retained current catalog")
			}
			if _, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); !errors.Is(err, ErrClosed) {
				t.Fatalf("closed workflow admitted work=%v", err)
			}
		})
	}
}

func TestClient_CallTool_BlocksDependentWorkAfterDispatchedFault(t *testing.T) {
	for _, fault := range []string{"disconnect", "malformed-json", "missing-content"} {
		t.Run(fault, func(t *testing.T) {
			client, server := newCatalogMock(t, mcptest.Options{Fault: fault}, nil)
			catalog, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			if err != nil {
				t.Fatal(err)
			}
			result, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			var failure *RequestError
			if result != nil || !errors.As(err, &failure) || failure.Outcome != Unknown || failure.Kind != "protocol_or_transport" {
				t.Fatalf("ambiguous result=%+v,%v", result, err)
			}
			for range 2 {
				if _, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); !errors.Is(err, ErrUnusable) {
					t.Fatalf("dependent call admitted=%v", err)
				}
			}
			if _, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1}); !errors.Is(err, ErrUnusable) {
				t.Fatalf("uncertain session refreshed=%v", err)
			}
			if history, current := client.Catalog(); current || history.Revision != catalog.Revision {
				t.Fatal("uncertain call left a current catalog")
			}
			closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := client.Close(closeCtx); err != nil {
				t.Fatal(err)
			}
			state := waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Active == 0 && s.Counters.CleanupSettled == 1 })
			if state.Counters.Received != 5 || state.Counters.SessionDeletes != 1 || state.Counters.Started != 1 || state.Counters.Produced != 1 {
				t.Fatalf("call replayed=%+v", state.Counters)
			}
		})
	}
}

func TestClient_CallTool_KeepsLateCompletionUnknownWithoutReplay(t *testing.T) {
	for _, callerCancel := range []bool{false, true} {
		t.Run(fmt.Sprintf("caller cancellation %v", callerCancel), func(t *testing.T) {
			gate := mcptest.NewGate()
			client, server := newCatalogMock(t, mcptest.Options{Fault: "late-completion", BeforeResult: gate}, nil)
			catalog, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan clientCallResult, 1)
			go func() {
				result, err := client.CallTool(ctx, "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
				done <- clientCallResult{result, err}
			}()
			waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Counters.Started == 1 })
			want := context.DeadlineExceeded
			if callerCancel {
				cancel()
				want = context.Canceled
			}
			result := awaitClientCall(t, done)
			var failure *RequestError
			if result.result != nil || !errors.Is(result.err, want) || !errors.As(result.err, &failure) || failure.Outcome != Unknown {
				t.Fatalf("caller outcome=%+v,%v", result.result, result.err)
			}
			pending := waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Counters.RequestCancelled == 1 })
			if pending.Counters.Produced != 0 || pending.Active != 1 {
				t.Fatalf("remote work was falsely considered stopped=%+v", pending)
			}
			if _, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); !errors.Is(err, ErrUnusable) {
				t.Fatalf("dependent work admitted=%v", err)
			}
			gate.Release()
			late := waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Active == 0 && s.Counters.CleanupSettled == 1 })
			if late.Counters.Received != 4 || late.Counters.Started != 1 || late.Counters.Produced != 1 || late.Counters.Written != 0 || late.Counters.Cancelled != 1 {
				t.Fatalf("late result delivery/replay=%+v", late.Counters)
			}
			if failure.Outcome != Unknown {
				t.Fatal("late completion rewrote the caller outcome")
			}
			if history, current := client.Catalog(); current || history.Revision != catalog.Revision {
				t.Fatal("late completion restored current readiness")
			}
		})
	}
}

func TestClient_Close_PreservesUnknownCleanupAfterInitializationFailure(t *testing.T) {
	for _, deleteStatus := range []int{204, 503} {
		t.Run(fmt.Sprint(deleteStatus), func(t *testing.T) {
			fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
				if m.Method == "notifications/initialized" {
					w.WriteHeader(500)
					return true
				}
				if r.Method == http.MethodDelete {
					w.WriteHeader(deleteStatus)
					return true
				}
				return false
			})
			client := newTestClient(t, fixture.server.URL, nil)
			var failure *RequestError
			if err := client.Connect(context.Background()); !errors.As(err, &failure) || failure.HTTPStatus != 500 || failure.Outcome != Unknown {
				t.Fatalf("failed initialization=%v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			for range 2 {
				err := client.Close(ctx)
				if deleteStatus == 204 {
					if err != nil {
						t.Fatal(err)
					}
				} else if !errors.As(err, &failure) || failure.Kind != "remote_close_unconfirmed" || failure.Outcome != Unknown {
					t.Fatalf("cleanup failure disappeared=%v", err)
				}
			}
			if len(fixture.snapshot()) != 3 || fixture.snapshot()[2].Verb != "DELETE" {
				t.Fatal("initialization cleanup was lost or replayed")
			}
		})
	}
}

func TestClient_Close_DoesNotSettleRemoteOperationCleanup(t *testing.T) {
	gate := mcptest.NewGate()
	client, server := newCatalogMock(t, mcptest.Options{BeforeCleanup: gate}, nil)
	if _, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); err != nil {
		t.Fatal(err)
	}
	waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Counters.CleanupStarted == 1 })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Close(ctx); err != nil {
		t.Fatal(err)
	}
	state := waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Counters.SessionDeletes == 1 })
	if state.Active != 1 || state.Counters.CleanupSettled != 0 || state.Counters.CleanupInterrupted != 0 || state.Closing {
		t.Fatalf("session close claimed remote cleanup=%+v", state)
	}
	gate.Release()
	waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Active == 0 && s.Counters.CleanupSettled == 1 })
}

func TestClient_Close_CancelsQueuedWorkflowWithoutDispatch(t *testing.T) {
	gate := mcptest.NewGate()
	client, server := newCatalogMock(t, mcptest.Options{BeforeResult: gate}, func(c *ServerConfig) { c.CallTimeout = 10 * time.Second })
	active := make(chan clientCallResult, 1)
	go func() {
		result, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
		active <- clientCallResult{result, err}
	}()
	waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Counters.Started == 1 })
	queued := make(chan clientCallResult, 1)
	go func() {
		result, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
		queued <- clientCallResult{result, err}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Close(ctx); err != nil {
		t.Fatal(err)
	}
	first, second := awaitClientCall(t, active), awaitClientCall(t, queued)
	var failed, denied *RequestError
	if first.result != nil || !errors.Is(first.err, context.Canceled) || !errors.As(first.err, &failed) || failed.Outcome != Unknown {
		t.Fatalf("active close outcome=%v", first.err)
	}
	if second.result != nil || !errors.Is(second.err, ErrClosed) || !errors.As(second.err, &denied) || denied.Outcome != NotDispatched {
		t.Fatalf("queued close outcome=%v", second.err)
	}
	state := waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Active == 0 && s.Counters.SessionDeletes == 1 })
	if state.Counters.Received != 4 || state.Counters.Started != 1 || state.Counters.Produced != 0 || state.Counters.Cancelled != 1 || state.Counters.CleanupSettled != 1 {
		t.Fatalf("queued request dispatched=%+v", state.Counters)
	}
}

func TestClient_CallTool_RequiresExplicitReplacementAfterEndpointLoss(t *testing.T) {
	gate := mcptest.NewGate()
	client, server := newCatalogMock(t, mcptest.Options{BeforeResult: gate}, nil)
	old, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan clientCallResult, 1)
	go func() {
		result, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
		done <- clientCallResult{result, err}
	}()
	waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Counters.Started == 1 })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Close(ctx); err != nil {
		t.Fatal(err)
	}
	result := awaitClientCall(t, done)
	var failure *RequestError
	if result.result != nil || !errors.As(result.err, &failure) || failure.Kind != "protocol_or_transport" || failure.Outcome != Unknown {
		t.Fatalf("lost endpoint=%v", result.err)
	}
	if _, err := client.CallTool(context.Background(), "fixture_metadata", json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); !errors.Is(err, ErrUnusable) {
		t.Fatalf("old endpoint reused=%v", err)
	}
	if err := client.Close(ctx); !errors.As(err, &failure) || failure.Kind != "remote_close_unconfirmed" {
		t.Fatalf("lost endpoint cleanup=%v", err)
	}
	replacement, replacementServer := newCatalogMock(t, mcptest.Options{}, nil)
	fresh, err := replacement.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil || fresh.Revision == old.Revision || fresh.Tools[0].ContractSHA256 == old.Tools[0].ContractSHA256 {
		t.Fatalf("replacement inherited stale identity=%v", err)
	}
	if replacementServer.Snapshot().Counters.Started != 0 || server.Snapshot().Counters.Started != 1 {
		t.Fatal("endpoint replacement replayed an operation")
	}
}

func TestClient_Connect_KeepsLateInitializationUnknownAfterLocalClose(t *testing.T) {
	started, release, late := make(chan struct{}), make(chan struct{}), make(chan struct{})
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "initialize" {
			return false
		}
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("initialization HTTP request was not cancelled")
			return true
		}
		select {
		case <-release:
		case <-time.After(5 * time.Second):
			t.Error("late initialization owner was not released")
			return true
		}
		close(late)
		if r.Context().Err() != nil {
			return true
		}
		writeWireResult(w, m, `{"protocolVersion":"2025-11-25","capabilities":{"tools":{}},"serverInfo":{"name":"synthetic-late-init","version":"1"}}`)
		return true
	})
	client := newTestClient(t, fixture.server.URL, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- client.Connect(ctx) }()
	awaitSignal(t, started, "initialization dispatch")
	cancel()
	var connectErr error
	select {
	case connectErr = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled initialization did not settle")
	}
	var failure *RequestError
	if !errors.Is(connectErr, context.Canceled) || !errors.As(connectErr, &failure) || failure.Outcome != Unknown {
		t.Fatalf("initialization outcome=%v", connectErr)
	}
	closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer closeCancel()
	if err := client.Close(closeCtx); err != nil {
		t.Fatal(err)
	}
	close(release)
	awaitSignal(t, late, "late initialization completion")
	if _, ready := client.Info(); ready {
		t.Fatal("late initialization restored readiness")
	}
	if err := client.Connect(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed initializer reconnected=%v", err)
	}
	if failure.Outcome != Unknown || len(fixture.snapshot()) != 1 {
		t.Fatal("late initialization became success or replayed")
	}
}

func TestClient_Close_SharesOneTeardownAcrossConcurrentWaiters(t *testing.T) {
	deleting, release := make(chan struct{}), make(chan struct{})
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if r.Method != http.MethodDelete {
			return false
		}
		close(deleting)
		select {
		case <-release:
			w.WriteHeader(http.StatusNoContent)
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("teardown fixture not released")
		}
		return true
	})
	client := newTestClient(t, fixture.server.URL, nil)
	liveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	connectTestClient(t, client)
	live := make(chan error, 8)
	go func() { live <- client.Close(liveCtx) }()
	awaitSignal(t, deleting, "shared session teardown")
	for range 7 {
		go func() { live <- client.Close(liveCtx) }()
	}
	for range 4 {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := client.Close(ctx)
		var failure *RequestError
		if !errors.Is(err, context.Canceled) || !errors.As(err, &failure) || failure.Kind != "cleanup_pending" {
			t.Fatalf("cancelled close waiter=%v", err)
		}
	}
	if _, err := client.CallTool(context.Background(), "inspect", json.RawMessage(`{}`)); !errors.Is(err, ErrClosed) {
		t.Fatalf("teardown admitted new work=%v", err)
	}
	close(release)
	for range 8 {
		select {
		case err := <-live:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent close waiter did not settle")
		}
	}
	if len(fixture.snapshot()) != 3 {
		t.Fatal("concurrent waiters replayed session DELETE")
	}
}
