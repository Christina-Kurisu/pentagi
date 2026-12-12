package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"urca/internal/domain"
	"urca/internal/ports"
)

func TestIngress_ServeHTTP_OriginalWireAuthorityAndCommittedCatalog(t *testing.T) {
	f := setup(t)
	var g *Ingress
	var calls atomic.Int64
	mode := "normal"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		request, e := domain.Decode(raw)
		if e != nil {
			t.Error(e)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+f.token(t, f.Claims) {
			t.Error("origin token changed")
		}
		result := domain.Object{}
		switch domain.Text(request, "method") {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "synthetic-session")
			result = domain.Object{"protocolVersion": "2025-11-25", "capabilities": domain.Object{"roots": domain.Object{}, "tools": domain.Object{}}}
		case "tools/list":
			rows := []any{}
			for _, name := range []string{"runtime_status_observe", "runtime_modules_observe", "evidence_read", "operation_get", "operation_cancel"} {
				row := domain.Copy(g.tools[name])
				delete(row, "_meta")
				rows = append(rows, row)
			}
			if mode == "schema" {
				rows[0].(domain.Object)["inputSchema"] = domain.Object{"type": "object"}
			}
			if mode == "alias" {
				rows[0].(domain.Object)["name"] = "raw_provider"
			}
			if mode == "duplicate" {
				rows = append(rows, rows[0])
			}
			result = domain.Object{"tools": rows, "ttlMs": 999, "cacheScope": "public"}
		case "ping":
			if mode == "revoke" {
				_, e := f.A.Manage(r.Context(), domain.Object{"protocol": "urca-management-v1", "request_ref": "late-revoke", "command": domain.Object{"action": "revoke_public_key", "kid": "key-a", "expected_revision": "1"}})
				if e != nil {
					t.Error(e)
				}
			}
		}
		if mode == "huge" {
			_, _ = w.Write(domain.JSON(domain.Object{"jsonrpc": "2.0", "id": request["id"], "result": domain.Object{"padding": strings.Repeat("x", 65537)}}))
			return
		}
		if mode == "stream" {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", domain.JSON(domain.Object{"jsonrpc": "2.0", "id": request["id"], "result": result}))
			return
		}
		if mode == "empty" {
			return
		}
		_, _ = w.Write(domain.JSON(domain.Object{"jsonrpc": "2.0", "id": request["id"], "result": result}))
	}))
	defer upstream.Close()
	var e error
	g, e = New(f.A, upstream.URL+"/mcp")
	if e != nil {
		t.Fatal(e)
	}
	token := f.token(t, f.Claims)
	rpc := func(method string) []byte {
		return domain.JSON(domain.Object{"jsonrpc": "2.0", "id": 1, "method": method, "params": domain.Object{}})
	}
	invoke := func(raw []byte, sid, credential string, headers map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/mcp", bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+credential)
		if sid != "" {
			r.Header.Set("Mcp-Session-Id", sid)
			r.Header.Set("Mcp-Protocol-Version", "2025-11-25")
		}
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	initialize := domain.JSON(domain.Object{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": domain.Object{"protocolVersion": "2025-11-25", "capabilities": domain.Object{}}})
	w := invoke(initialize, "", token, nil)
	if w.Code != 200 || w.Header().Get("Mcp-Session-Id") != "synthetic-session" {
		t.Fatal(w.Code, w.Body)
	}
	var reply domain.Object
	json.Unmarshal(w.Body.Bytes(), &reply)
	if !domain.Equal(domain.Map(domain.Map(reply, "result"), "capabilities"), domain.Object{"tools": domain.Object{}}) {
		t.Fatal(reply)
	}
	sid := "synthetic-session"
	for name, raw := range map[string][]byte{"duplicate": []byte(`{"jsonrpc":"2.0","id":1,"method":"ping","method":"tools/list"}`), "fraction": []byte(`{"jsonrpc":"2.0","id":1.0,"method":"ping"}`), "unicode": []byte(`{"jsonrpc":"2.0","id":1,"method":"ping","params":{"x":"\ud800"}}`), "unknown": rpc("resources/list"), "oversized": append(rpc("ping"), bytes.Repeat([]byte{' '}, 16385)...)} {
		t.Run(name, func(t *testing.T) {
			before := calls.Load()
			w := invoke(raw, sid, token, nil)
			if w.Code < 400 || calls.Load() != before {
				t.Fatal(w.Code, calls.Load(), before)
			}
		})
	}
	for _, n := range []int{16383, 16384, 16385} {
		raw := rpc("ping")
		raw = append(raw, bytes.Repeat([]byte{' '}, n-len(raw))...)
		before := calls.Load()
		w := invoke(raw, sid, token, nil)
		if n <= 16384 && w.Code != 200 || n > 16384 && (w.Code != 413 || calls.Load() != before) {
			t.Fatal(n, w.Code)
		}
	}
	before := calls.Load()
	w = invoke(rpc("ping"), sid, token, map[string]string{"Content-Encoding": "gzip"})
	if w.Code != 400 || calls.Load() != before {
		t.Fatal("compressed", w.Code)
	}
	narrower := domain.Copy(f.Claims)
	domain.Map(domain.Map(narrower, "scope"), "rights")["observe_runtime_modules"] = false
	w = invoke(rpc("ping"), sid, f.token(t, narrower), nil)
	if w.Code != 409 {
		t.Fatal("session narrowing", w.Code)
	}
	w = invoke(rpc("tools/list"), sid, token, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	parsed, _ := domain.Strict(w.Body.Bytes(), 65536)
	reply = parsed.(domain.Object)
	result := domain.Map(reply, "result")
	for _, row := range result["tools"].([]any) {
		meta := domain.Map(domain.Map(row.(domain.Object), "_meta"), "urca")
		if meta["profile_id"] != "urca-u2-first-representation-v1" {
			t.Fatal("missing approved identity", row)
		}
	}
	if result["cacheScope"] != "private" || domain.Number(result, "ttlMs", -1) != 0 || len(result["tools"].([]any)) != 5 {
		t.Fatal(result)
	}
	target := domain.Copy(domain.Map(domain.Map(domain.Map(load(t, "fixtures/context-registry.json"), "baseline"), "registry"), "targets")["target-a"].(domain.Object))
	target["enabled"] = false
	target["target_revision"] = "5"
	f.manage(t, "put_target", "4", target)
	w = invoke(rpc("tools/list"), sid, token, nil)
	parsed, _ = domain.Strict(w.Body.Bytes(), 65536)
	if w.Code != 200 || len(domain.Map(parsed.(domain.Object), "result")["tools"].([]any)) != 3 {
		t.Fatal("warm applicability", w.Code, w.Body)
	}
	for _, m := range []string{"schema", "alias", "duplicate", "huge", "empty"} {
		mode = m
		method := "tools/list"
		if m == "huge" {
			method = "ping"
		}
		w = invoke(rpc(method), sid, token, nil)
		if w.Code != 503 {
			t.Fatal(m, w.Code, w.Body)
		}
	}
	mode = "stream"
	w = invoke(rpc("ping"), sid, token, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"result":{}`) {
		t.Fatal(w.Code, w.Body)
	}
	mode = "normal"
	g.mu.Lock()
	key := domain.Digest([]byte(sid))
	v := g.sessions[key]
	v.until = time.Now().Add(-time.Second)
	g.sessions[key] = v
	g.mu.Unlock()
	w = invoke(rpc("ping"), sid, token, nil)
	if w.Code != 409 {
		t.Fatal("expired session", w.Code)
	}
	w = invoke(initialize, "", token, nil)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	mode = "revoke"
	w = invoke(rpc("ping"), sid, token, nil)
	if w.Code != 401 {
		t.Fatal("revoked before delivery", w.Code)
	}
	before = calls.Load()
	w = invoke(rpc("ping"), sid, token, nil)
	if w.Code != 401 || calls.Load() != before {
		t.Fatal("revoked ingress", w.Code)
	}
	if _, e = New(f.A, "http://example.org/mcp"); e == nil || e.Error() != "gateway_endpoint_invalid" {
		t.Fatal(e)
	}
}

func TestIngress_ServeHTTP_SessionCapacityAndUnsupportedRequests(t *testing.T) {
	f := setup(t)
	g, e := New(f.A, "http://127.0.0.1:1/mcp")
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 256; i++ {
		if !g.session(fmt.Sprint(i), "owner", true) {
			t.Fatal(i)
		}
	}
	if g.session("overflow", "owner", true) || g.session("0", "other", false) {
		t.Fatal("unbounded or cross-owner session")
	}
	for _, method := range []string{"GET", "PUT"} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(method, "/mcp", nil))
		if w.Code != 405 {
			t.Fatal(w.Code)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e = f.Store.Update(ctx, func(ports.Tx) error { return nil }); e == nil {
		t.Fatal("cancelled store accepted")
	}
}

func TestIngress_ServeHTTP_ActualGatewayContinuity(t *testing.T) {
	for _, mode := range []string{"dropped receipt", "gateway timeout", "gateway interrupted", "unknown completion", "provider timeout", "pending cancellation", "fenced cancellation"} {
		t.Run(mode, func(t *testing.T) {
			f := setup(t)
			timeout := "10s"
			if mode == "gateway timeout" {
				timeout = "50ms"
			}
			f.One.Delay = 250 * time.Millisecond
			if mode == "unknown completion" {
				f.One.Fault = "unknown"
			}
			effect := make(chan struct{}, 1)
			f.One.OnEffect = func(ports.Observation) { effect <- struct{}{} }
			release := make(chan struct{})
			var releaseOnce atomic.Bool
			unblock := func() {
				if releaseOnce.CompareAndSwap(false, true) {
					close(release)
				}
			}
			defer unblock()
			if mode == "pending cancellation" {
				f.A.BeforeFence = func(ctx context.Context, _ string) {
					select {
					case <-release:
					case <-ctx.Done():
					}
				}
			}
			endpoint, stop, start := realGateway(t, f, timeout)
			token := f.token(t, f.Claims)
			sid := gatewayConnect(t, endpoint, token)
			request := f.request(t, "runtime_status_observe", "continuity-key")
			request["delivery"] = domain.Object{"wait_ms": 5000}
			if mode == "provider timeout" {
				request["bounds"] = domain.Object{"operation_timeout_ms": 50}
			}
			ref := ""
			if mode == "dropped receipt" || mode == "gateway timeout" || mode == "gateway interrupted" {
				type receipt struct {
					code int
					err  error
				}
				done := make(chan receipt, 1)
				go func() {
					duration := time.Second
					if mode == "dropped receipt" {
						duration = 30 * time.Millisecond
					}
					code, _, _, err := gatewayRPC(t, endpoint, token, sid, "tools/call", domain.Object{"name": "runtime_status_observe", "arguments": request}, duration)
					done <- receipt{code, err}
				}()
				select {
				case <-effect:
				case <-time.After(5 * time.Second):
					t.Fatal("provider effect boundary missing")
				}
				if mode == "gateway interrupted" {
					stop()
				}
				select {
				case result := <-done:
					if mode == "dropped receipt" && (result.err == nil || !strings.Contains(result.err.Error(), "deadline exceeded")) {
						t.Fatal("missing client timeout", result)
					}
					if mode == "gateway timeout" && (result.err != nil || result.code != 503) {
						t.Fatal("missing gateway timeout", result)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("transport did not finish")
				}
				var op domain.Object
				deadline := time.NewTimer(5 * time.Second)
				defer deadline.Stop()
				for {
					var e error
					op, e = f.A.Get(context.Background(), f.P, domain.Object{"context": domain.Object{"project_ref": "project-a"}, "selector": domain.Object{"client_operation_key": "continuity-key"}}, false)
					if e == nil && op["phase"] == "terminal" {
						break
					}
					select {
					case <-deadline.C:
						t.Fatal("known outcome not retained")
					case <-time.After(time.Millisecond):
					}
				}
				ref = domain.Text(op, "operation_ref")
				if domain.Map(op, "outcomes")["execution"] != "completed" || f.One.Calls.Load() != 1 {
					t.Fatal(op)
				}
				if mode == "gateway interrupted" {
					start()
				}
				sid = gatewayConnect(t, endpoint, token)
			} else {
				request["delivery"] = domain.Object{"wait_ms": 0}
				op, failed := gatewayCall(t, endpoint, token, sid, "runtime_status_observe", request)
				if failed {
					t.Fatal(op)
				}
				ref = domain.Text(op, "operation_ref")
				if mode == "fenced cancellation" {
					select {
					case <-effect:
					case <-time.After(5 * time.Second):
						t.Fatal("fence missing")
					}
				}
				if mode == "pending cancellation" || mode == "fenced cancellation" {
					op, failed = gatewayCall(t, endpoint, token, sid, "operation_cancel", domain.Object{"context": domain.Object{"project_ref": "project-a"}, "operation_ref": ref})
					if failed || op["cancel_requested"] != true {
						t.Fatal(op)
					}
					unblock()
				}
				op = f.terminal(t, ref)
				expected := "completed"
				effects := int64(1)
				if mode == "pending cancellation" {
					expected = "not_started"
					effects = 0
				}
				if mode == "unknown completion" || mode == "provider timeout" {
					expected = "unknown"
				}
				if domain.Map(op, "outcomes")["execution"] != expected || f.One.Calls.Load() != effects {
					t.Fatal(op, f.One.Calls.Load())
				}
				if mode == "unknown completion" || mode == "provider timeout" {
					fresh := domain.Copy(request)
					fresh["client_operation_key"] = "fresh-after-unknown"
					denied, failed := gatewayCall(t, endpoint, token, sid, "runtime_status_observe", fresh)
					if !failed || denied["code"] != "resource_quarantined" || f.One.Calls.Load() != 1 {
						t.Fatal(denied)
					}
				}
			}
			saved, failed := gatewayCall(t, endpoint, token, sid, "runtime_status_observe", request)
			if failed || saved["operation_ref"] != ref {
				t.Fatal("same key replay", saved)
			}
			expected := int64(1)
			if mode == "pending cancellation" {
				expected = 0
			}
			if f.One.Calls.Load() != expected {
				t.Fatal("duplicate effect", f.One.Calls.Load())
			}
		})
	}
}
