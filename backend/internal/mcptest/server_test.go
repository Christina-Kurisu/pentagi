package mcptest

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
	client "pentagi/pkg/mcp"
)

func TestServer_Start_RestrictsOptionsAndLoopbackBinding(t *testing.T) {
	for _, options := range []Options{
		{}, {Token: "two tokens"}, {Token: "secret\nvalue"}, {Token: strings.Repeat("a", 8193)},
		{Token: "token", Framing: "legacy-sse"}, {Token: "token", Catalog: "unknown"},
		{Token: "token", Result: "status-paused"}, {Token: "token", Fault: "unknown"}, {Token: "token", Protocol: "unknown"},
	} {
		server, err := Start(options)
		if server != nil {
			_ = server.Close(context.Background())
		}
		if !errors.Is(err, ErrOptions) || server != nil {
			t.Fatalf("invalid options = %v", err)
		}
	}
	server := startMock(t, Options{})
	endpoint, err := url.Parse(server.URL())
	if err != nil {
		t.Fatal(err)
	}
	if endpoint.Scheme != "http" || endpoint.Path != "/mcp" || endpoint.Port() == "0" || !net.ParseIP(endpoint.Hostname()).IsLoopback() {
		t.Fatalf("mock is not isolated loopback: %s", server.URL())
	}
}

func TestServer_Handle_RoundTripsIndependentKnownAnswer(t *testing.T) {
	for _, framing := range []string{"json", "sse"} {
		t.Run(framing, func(t *testing.T) {
			server := startMock(t, Options{Framing: framing})
			c := mockClient(t, server)
			info, ready := c.Info()
			if !ready || info.Name != "pentagi-mcp-mock" || info.Version != "1.0.0" || info.ProtocolVersion != "2025-11-25" {
				t.Fatalf("identity = %+v", info)
			}
			result, err := c.CallTool(context.Background(), "fixture_metadata", fixtureArguments())
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Content) != 1 || result.Content[0].(*protocol.TextContent).Text != "Synthetic fixture metadata; no native target was inspected." {
				t.Fatalf("content = %+v", result.Content)
			}
			data := result.StructuredContent.(map[string]any)
			fixture := data["fixture"].(map[string]any)
			if data["origin"] != "pentagi-mcp-mock" || data["synthetic"] != true || data["workspace"] != "mock-workspace-001" || data["instance"] != "mock-instance-001" ||
				fixture["id"] != "synthetic-x64-001" || fixture["bytes"] != json.Number("61") || fixture["sha256"] != "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" || fixture["executable"] != false {
				t.Fatalf("known answer = %#v", data)
			}
			state := waitState(t, server, func(s Snapshot) bool { return s.Counters.CleanupSettled == 1 && s.Active == 0 })
			if state.Counters != (Counters{Received: 3, Started: 1, Produced: 1, Written: 1, CleanupStarted: 1, CleanupSettled: 1}) {
				t.Fatalf("lifecycle = %+v", state.Counters)
			}
			var phases []string
			for _, event := range state.Events {
				if event.Request == 3 {
					phases = append(phases, event.Phase)
				}
			}
			if !reflect.DeepEqual(phases, []string{"received", "started", "produced", "written", "cleanup_started", "cleanup_settled", "request_settled"}) {
				t.Fatalf("ordered lifecycle = %v", phases)
			}
			state.Events[0].Phase = "tampered"
			if server.Snapshot().Events[0].Phase != "received" {
				t.Fatal("snapshot aliases live events")
			}
		})
	}
}

func TestServer_Handle_DeniesUnapprovedToolsAndWrongFixtureBeforeStart(t *testing.T) {
	server := startMock(t, Options{})
	c := mockClient(t, server)
	for _, test := range []struct {
		name, args string
		code       int64
	}{
		{"unapproved_read", `{}`, -32601}, {"unapproved_command", `{}`, -32601}, {"GetDebugState", `{}`, -32601},
		{"fixture_metadata", `{"fixture_id":"wrong"}`, -32602}, {"fixture_metadata", `{"fixture_id":"synthetic-x64-001","command":"run"}`, -32602},
	} {
		_, err := c.CallTool(context.Background(), test.name, json.RawMessage(test.args))
		var failure *client.RequestError
		if !errors.As(err, &failure) || failure.Kind != "rpc_error" || failure.Outcome != client.ReplyReceived || failure.RPCCode != test.code {
			t.Fatalf("denial = %v", err)
		}
	}
	state := waitState(t, server, func(s Snapshot) bool { return s.Active == 0 && s.Counters.Received == 7 })
	if state.Counters.Rejected != 5 || state.Counters.Started != 0 || state.Counters.Produced != 0 || state.Counters.CleanupStarted != 0 {
		t.Fatalf("denied operation dispatched: %+v", state.Counters)
	}
}

func TestServer_Handle_ServesCatalogScenariosWithoutAutomaticAdmission(t *testing.T) {
	for _, mode := range []string{"single", "paged", "cycle", "duplicate", "invalid-schema"} {
		t.Run(mode, func(t *testing.T) {
			server := startMock(t, Options{Catalog: mode})
			c := mockClient(t, server)
			status, body := rawRequest(t, server, "POST", "synthetic-test-token", "mock-session-001", `{"jsonrpc":"2.0","id":90,"method":"tools/list","params":{}}`)
			if status != 200 {
				t.Fatalf("catalog status=%d", status)
			}
			var reply struct {
				Result struct {
					Tools []struct {
						Name        string          `json:"name"`
						InputSchema json.RawMessage `json:"inputSchema"`
					} `json:"tools"`
					Cursor string `json:"nextCursor"`
				} `json:"result"`
			}
			if err := json.Unmarshal(body, &reply); err != nil {
				t.Fatal(err)
			}
			if mode == "single" && (len(reply.Result.Tools) != 3 || reply.Result.Tools[0].Name != "fixture_metadata" || reply.Result.Tools[1].Name != "unapproved_read" || reply.Result.Tools[2].Name != "unapproved_command") {
				t.Fatalf("normal catalog=%s", body)
			}
			if mode == "duplicate" && (len(reply.Result.Tools) != 2 || reply.Result.Tools[0].Name != "fixture_metadata" || reply.Result.Tools[1].Name != "fixture_metadata") {
				t.Fatalf("duplicate fixture=%s", body)
			}
			if mode == "invalid-schema" && (len(reply.Result.Tools) != 1 || !strings.Contains(string(reply.Result.Tools[0].InputSchema), `unsupported-type`)) {
				t.Fatalf("schema fixture=%s", body)
			}
			if mode == "paged" || mode == "cycle" {
				if len(reply.Result.Tools) != 1 || reply.Result.Cursor != "page-two" {
					t.Fatalf("first page=%s", body)
				}
				page, err := c.ListToolsPage(context.Background(), "page-two")
				if err != nil {
					t.Fatal(err)
				}
				if mode == "paged" && (len(page.Tools) != 2 || page.NextCursor != "" || page.Tools[0].Name != "unapproved_read") {
					t.Fatalf("last page=%+v", page)
				}
				if mode == "cycle" && (len(page.Tools) != 1 || page.NextCursor != "page-two") {
					t.Fatalf("cycle=%+v", page)
				}
			}
			if server.Snapshot().Counters.Started != 0 {
				t.Fatal("listing dispatched an operation")
			}
		})
	}
}

func TestServer_Handle_ExposesDeterministicRepliesAndFaults(t *testing.T) {
	for _, test := range []struct {
		name, result, fault, kind string
		outcome                   client.Outcome
		written                   int
	}{
		{"summary", "summary", "", "", client.ReplyReceived, 1},
		{"tool error", "tool-error", "", "tool_error", client.ReplyReceived, 1},
		{"rpc error", "", "rpc-error", "rpc_error", client.ReplyReceived, 1},
		{"malformed json", "", "malformed-json", "protocol_or_transport", client.Unknown, 1},
		{"missing content", "", "missing-content", "protocol_or_transport", client.Unknown, 1},
		{"disconnect", "", "disconnect", "protocol_or_transport", client.Unknown, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := startMock(t, Options{Result: test.result, Fault: test.fault})
			c := mockClient(t, server)
			result, err := c.CallTool(context.Background(), "fixture_metadata", fixtureArguments())
			if test.kind == "" {
				if err != nil || result == nil || result.StructuredContent.(map[string]any)["summary"] != true {
					t.Fatalf("summary=%+v,%v", result, err)
				}
			} else {
				var failure *client.RequestError
				if !errors.As(err, &failure) || failure.Kind != test.kind || failure.Outcome != test.outcome {
					t.Fatalf("fault=%v", err)
				}
				if test.kind == "tool_error" && (result == nil || !result.IsError || result.Content[0].(*protocol.TextContent).Text != "Synthetic capability unavailable.") {
					t.Fatalf("lost failure content=%+v", result)
				}
			}
			state := waitState(t, server, func(s Snapshot) bool { return s.Active == 0 && s.Counters.CleanupSettled == 1 })
			if state.Counters.Received != 3 || state.Counters.Started != 1 || state.Counters.Produced != 1 || state.Counters.Written != test.written {
				t.Fatalf("fault lifecycle=%+v", state.Counters)
			}
		})
	}
}

func TestServer_Handle_ObservesCancellationAtControlledPhases(t *testing.T) {
	for _, phase := range []string{"before start", "before result", "before write"} {
		t.Run(phase, func(t *testing.T) {
			gate, cleanup := NewGate(), NewGate()
			options := Options{BeforeCleanup: cleanup}
			switch phase {
			case "before start":
				options.BeforeStart = gate
			case "before result":
				options.BeforeResult = gate
			case "before write":
				options.BeforeWrite = gate
			}
			server := startMock(t, options)
			c := mockClient(t, server)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := c.CallTool(ctx, "fixture_metadata", fixtureArguments()); done <- err }()
			waitGate(t, gate)
			cancel()
			err := awaitCall(t, done)
			var failure *client.RequestError
			if !errors.Is(err, context.Canceled) || !errors.As(err, &failure) || failure.Outcome != client.Unknown {
				t.Fatalf("cancelled client=%v", err)
			}
			waitGate(t, cleanup)
			state := server.Snapshot()
			started, produced := 1, 0
			if phase == "before start" {
				started = 0
			}
			if phase == "before write" {
				produced = 1
			}
			if state.Counters.Received != 3 || state.Counters.Started != started || state.Counters.Produced != produced || state.Counters.Written != 0 || state.Counters.Cancelled != 1 || state.Counters.CancellationNotifications != 0 || state.Counters.CleanupStarted != 1 || state.Counters.CleanupSettled != 0 {
				t.Fatalf("partial lifecycle=%+v", state.Counters)
			}
			cleanup.Release()
			waitState(t, server, func(s Snapshot) bool { return s.Active == 0 && s.Counters.CleanupSettled == 1 })
		})
	}
}

func TestServer_Handle_AuthenticatesEveryRouteAndRefusesSessionReplacement(t *testing.T) {
	server := startMock(t, Options{})
	c := mockClient(t, server)
	_ = c
	for _, method := range []string{"POST", "GET", "DELETE", "OPTIONS"} {
		for _, token := range []string{"", "wrong-token"} {
			status, _ := rawRequest(t, server, method, token, "mock-session-001", `{"jsonrpc":"2.0","id":10,"method":"tools/list","params":{}}`)
			if status != 401 {
				t.Fatalf("%s auth status=%d", method, status)
			}
		}
	}
	status, _ := rawRequest(t, server, "POST", "synthetic-test-token", "", `{"jsonrpc":"2.0","id":10,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`)
	if status != 409 {
		t.Fatalf("session replacement=%d", status)
	}
	status, _ = rawRequest(t, server, "POST", "synthetic-test-token", "wrong-session", `{"jsonrpc":"2.0","id":11,"method":"tools/list","params":{}}`)
	if status != 404 {
		t.Fatalf("wrong session=%d", status)
	}
	status, _ = rawRequest(t, server, "GET", "synthetic-test-token", "mock-session-001", "")
	if status != 405 {
		t.Fatalf("standalone stream accepted=%d", status)
	}
	if server.Snapshot().Counters.Started != 0 {
		t.Fatal("unauthorized request started work")
	}
}

func TestServer_Close_SettlesOwnedRequestsAndReportsInterruptedCleanup(t *testing.T) {
	cleanup := NewGate()
	server := startMock(t, Options{BeforeCleanup: cleanup})
	c := mockClient(t, server)
	if _, err := c.CallTool(context.Background(), "fixture_metadata", fixtureArguments()); err != nil {
		t.Fatal(err)
	}
	waitGate(t, cleanup)
	if state := server.Snapshot(); state.Counters.CleanupInterrupted != 0 || state.Counters.CleanupSettled != 0 || state.Active != 1 {
		t.Fatalf("cleanup was not pending=%+v", state)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := server.Close(ctx); err != nil {
		t.Fatal(err)
	}
	state := server.Snapshot()
	if !state.Closing || !state.Closed || state.Active != 0 || state.Counters.CleanupInterrupted != 1 || state.Counters.CleanupSettled != 0 || state.Counters.Written != 1 {
		t.Fatalf("owned close=%+v", state)
	}
	if err := server.Close(ctx); err != nil {
		t.Fatalf("repeated close=%v", err)
	}
	clientHTTP := &http.Client{Timeout: time.Second}
	response, err := clientHTTP.Get(server.URL())
	if response != nil {
		response.Body.Close()
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("closed listener dial = %v", err)
	}
}

func TestServer_Handle_RejectsUnavailableCapabilitiesAndProtocols(t *testing.T) {
	for _, options := range []Options{{WithoutTools: true}, {Protocol: "2024-11-05"}} {
		server := startMock(t, options)
		c := newMockClient(t, server)
		if err := c.Connect(context.Background()); !errors.Is(err, client.ErrUnsupportedProtocol) {
			t.Fatalf("unsupported peer=%v", err)
		}
		if _, ready := c.Info(); ready {
			t.Fatal("unavailable peer is ready")
		}
		if server.Snapshot().Counters.Started != 0 {
			t.Fatal("negotiation dispatched a tool")
		}
	}
}

func TestServer_Handle_SeparatesExplicitCancellationFromSocketCancellation(t *testing.T) {
	gate := NewGate()
	server := startMock(t, Options{BeforeResult: gate})
	c := mockClient(t, server)
	done := make(chan error, 1)
	go func() {
		_, err := c.CallTool(context.Background(), "fixture_metadata", fixtureArguments())
		done <- err
	}()
	waitGate(t, gate)
	status, _ := rawRequest(t, server, "POST", "synthetic-test-token", "mock-session-001", `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":2}}`)
	if status != 202 {
		t.Fatalf("cancellation notification status=%d", status)
	}
	err := awaitCall(t, done)
	var failure *client.RequestError
	if !errors.As(err, &failure) || failure.Kind != "protocol_or_transport" || failure.Outcome != client.Unknown {
		t.Fatalf("explicitly cancelled operation = %v", err)
	}
	state := waitState(t, server, func(s Snapshot) bool { return s.Active == 0 && s.Counters.CleanupSettled == 1 })
	if state.Counters.CancellationNotifications != 1 || state.Counters.Cancelled != 1 || state.Counters.Produced != 0 || state.Counters.Written != 0 || state.Counters.Started != 1 {
		t.Fatalf("cancellation attribution=%+v", state.Counters)
	}
}

func TestServer_Handle_RejectsMalformedAndOversizeRequests(t *testing.T) {
	server := startMock(t, Options{})
	_ = mockClient(t, server)
	for _, body := range []string{
		`{`, `[]`, `{"jsonrpc":"1.0","id":10,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":null,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":[],"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":0.5,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":9223372036854775808,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":"` + strings.Repeat("x", 65) + `","method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/list","params":{}}` + strings.Repeat(" ", 16385),
	} {
		status, _ := rawRequest(t, server, "POST", "synthetic-test-token", "mock-session-001", body)
		if status != 400 {
			t.Fatalf("malformed request accepted: length=%d status=%d", len(body), status)
		}
	}
	if server.Snapshot().Counters.Started != 0 {
		t.Fatal("invalid request dispatched a tool")
	}
}

func TestServer_Handle_PreservesLateWorkButRefusesCancelledResponseWrite(t *testing.T) {
	server := startMock(t, Options{Fault: "late-completion"})
	_ = mockClient(t, server)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, "POST", server.URL(), strings.NewReader(`{"jsonrpc":"2.0","id":90,"method":"tools/call","params":{"name":"fixture_metadata","arguments":{"fixture_id":"synthetic-x64-001"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer synthetic-test-token")
	request.Header.Set("Mcp-Session-Id", "mock-session-001")
	request.Header.Set("MCP-Protocol-Version", "2025-11-25")
	recorder := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { defer close(done); server.http.Handler.ServeHTTP(recorder, request) }()
	waitState(t, server, func(s Snapshot) bool { return s.Counters.Started == 1 })
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("late handler did not settle")
	}
	state := server.Snapshot()
	if recorder.Body.Len() != 0 || state.Counters.Received != 3 || state.Counters.Started != 1 || state.Counters.RequestCancelled != 1 || state.Counters.Produced != 1 || state.Counters.Written != 0 || state.Counters.Cancelled != 1 || state.Counters.CleanupSettled != 1 || state.Active != 0 {
		t.Fatalf("cancelled write became successful=%+v body=%d", state.Counters, recorder.Body.Len())
	}
}
