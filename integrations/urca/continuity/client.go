package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func fixtureState(ctx context.Context) (map[string]any, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:18731/state", nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var v map[string]any
	err = json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&v)
	return v, err
}
func control(ctx context.Context, v any) error {
	r, err := http.NewRequestWithContext(ctx, "POST", "http://127.0.0.1:18731/control", bytes.NewReader(mustJSON(v)))
	if err != nil {
		return err
	}
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("control failed: %d", res.StatusCode)
	}
	return nil
}
func scope(subject, key string) arguments {
	if subject == "bob" {
		return arguments{Project: "project-b", Session: "research-b", Context: "1", Binding: "1", Key: key, Version: "1", Payload: "literal-request", BudgetMs: 5000, Wait: true}
	}
	return arguments{Project: "project-a", Session: "research-a", Context: "1", Binding: "1", Key: key, Version: "1", Payload: "literal-request", BudgetMs: 5000, Wait: true}
}
func structured(v any) map[string]any {
	r, ok := v.(*mcp.CallToolResult)
	if !ok || r.IsError {
		return nil
	}
	var out map[string]any
	json.Unmarshal(mustJSON(r.StructuredContent), &out)
	return out
}

func probe(work, profile string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	var m material
	if err := load(filepath.Join(work, "private.json"), &m); err != nil {
		return err
	}
	endpoint := "http://127.0.0.1:18732/mcp"
	steps := []any{}
	controls := []any{}
	all := []*caller{}
	defer func() {
		sessions := []string{}
		for _, c := range all {
			c.mu.Lock()
			sessions = append(sessions, c.history...)
			c.mu.Unlock()
		}
		save(filepath.Join(work, "private-sessions.json"), sessions)
	}()
	open := func(alias string) *caller {
		c, err := connect(ctx, m.Tokens[alias], endpoint)
		if err != nil {
			panic(fmt.Errorf("connect %s: %w", alias, err))
		}
		all = append(all, c)
		return c
	}
	step := func(name string, fn func() any) any {
		before, err := fixtureState(ctx)
		if err != nil {
			panic(err)
		}
		started := time.Now()
		v := fn()
		after, err := fixtureState(ctx)
		if err != nil {
			panic(err)
		}
		steps = append(steps, map[string]any{"name": name, "before": before, "result": v, "after": after, "elapsed_ms": time.Since(started).Milliseconds()})
		return v
	}
	command := func(v map[string]any) {
		controls = append(controls, v)
		if err := control(ctx, v); err != nil {
			panic(err)
		}
	}
	plan := func(subject, key, mode string) {
		command(map[string]any{"Action": "plan", "Subject": subject, "Key": key, "Mode": mode})
	}
	release := func(subject, key string) {
		command(map[string]any{"Action": "release", "Subject": subject, "Key": key})
	}
	call := func(alias, tool string, a arguments) any {
		c := open(alias)
		defer c.client.Close()
		return c.call(ctx, tool, a)
	}
	get := func(alias, subject, key string) any { return call(alias, "operation.get", scope(subject, key)) }
	await := func(alias, subject, key, state string) any {
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			v := get(alias, subject, key)
			f := structured(v)
			if f != nil && f["state"] == state {
				return v
			}
			select {
			case <-time.After(20 * time.Millisecond):
			case <-ctx.Done():
				panic("operation wait deadline")
			}
		}
		panic("operation did not reach expected state")
	}
	effect := func(ref string) any {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			v, err := fixtureState(ctx)
			if err != nil {
				panic(err)
			}
			p := v["provider"].(map[string]any)
			if p["effects"].(map[string]any)[ref] != nil {
				return v
			}
			select {
			case <-time.After(10 * time.Millisecond):
			case <-ctx.Done():
				panic("provider effect deadline")
			}
		}
		panic("provider effect not reached")
	}
	if profile == "retry" {
		for _, tc := range []struct{ key, mode, tool string }{{"retry-pre", "wire-pre503", "operation.observe"}, {"retry-post", "wire-post503", "operation.observe"}, {"retry-unprotected", "wire-post503", "fixture.unprotected"}} {
			plan("alice", tc.key, tc.mode)
			step(tc.key+"/submit", func() any { return call("alice", tc.tool, scope("alice", tc.key)) })
			if tc.tool == "operation.observe" {
				step(tc.key+"/inspect", func() any { return get("alice", "alice", tc.key) })
			}
			step(tc.key+"/manual-replay", func() any { return call("alice", tc.tool, scope("alice", tc.key)) })
		}
	} else {
		step("normal_submit", func() any { return call("alice", "operation.observe", scope("alice", "normal")) })
		step("normal_duplicate", func() any { return call("alice", "operation.observe", scope("alice", "normal")) })
		step("conflicting_payload", func() any {
			a := scope("alice", "normal")
			a.Payload = "changed"
			return call("alice", "operation.observe", a)
		})
		step("conflicting_budget", func() any {
			a := scope("alice", "normal")
			a.BudgetMs = 4000
			return call("alice", "operation.observe", a)
		})
		step("cross_scope_inspection", func() any { a := scope("bob", ""); a.Ref = "op-0001"; return call("bob", "operation.get", a) })
		step("same_key_other_principal", func() any { return call("bob", "operation.observe", scope("bob", "normal")) })
		step("journal_failure", func() any {
			plan("alice", "journal-fail", "journal-fail")
			return call("alice", "operation.observe", scope("alice", "journal-fail"))
		})
		step("journal_failure_lookup", func() any { return get("alice", "alice", "journal-fail") })
		for _, tc := range []struct{ key, mode string }{{"pre-route", "wire-pre503"}, {"lost-reply", "wire-postdrop"}, {"post-503", "wire-post503"}, {"provider-refused", "provider-refuse"}, {"retention-failed", "retention-fail"}} {
			plan("alice", tc.key, tc.mode)
			step(tc.key+"/submit", func() any { return call("alice", "operation.observe", scope("alice", tc.key)) })
			step(tc.key+"/inspect", func() any { return get("alice", "alice", tc.key) })
			if tc.mode != "wire-pre503" {
				step(tc.key+"/duplicate", func() any { return call("alice", "operation.observe", scope("alice", tc.key)) })
			}
		}
		step("lost_reply_evidence", func() any { return call("alice", "evidence.read", scope("alice", "lost-reply")) })
		step("retention_failure_evidence", func() any { return call("alice", "evidence.read", scope("alice", "retention-failed")) })
		step("cancel_before_send", func() any {
			c := open("alice")
			defer c.client.Close()
			stopped, stop := context.WithCancel(ctx)
			stop()
			return c.call(stopped, "operation.observe", scope("alice", "cancel-unsent"))
		})
		step("cancel_before_send_lookup", func() any { return get("alice", "alice", "cancel-unsent") })
		plan("alice", "pending-cancel", "hold-before")
		pending := step("pending_submit", func() any {
			a := scope("alice", "pending-cancel")
			a.Wait = false
			return call("alice", "operation.observe", a)
		})
		step("cross_scope_cancel", func() any {
			a := scope("bob", "")
			a.Ref = structured(pending)["operation_ref"].(string)
			return call("bob", "operation.cancel", a)
		})
		step("read_only_cancel", func() any { return call("read-only", "operation.cancel", scope("alice", "pending-cancel")) })
		step("pending_cancel", func() any { return call("alice", "operation.cancel", scope("alice", "pending-cancel")) })
		step("pending_release_after_cancel", func() any {
			release("alice", "pending-cancel")
			return await("alice", "alice", "pending-cancel", "terminal")
		})
		plan("alice", "pending-deadline", "hold-before")
		step("pending_deadline_submit", func() any {
			a := scope("alice", "pending-deadline")
			a.Wait = false
			a.BudgetMs = 100
			return call("alice", "operation.observe", a)
		})
		step("pending_deadline_terminal", func() any { return await("alice", "alice", "pending-deadline", "terminal") })
		step("pending_deadline_release", func() any { release("alice", "pending-deadline"); return get("alice", "alice", "pending-deadline") })
		plan("alice", "revoked-pending", "hold-before")
		step("revoked_pending_submit", func() any {
			a := scope("alice", "revoked-pending")
			a.Wait = false
			return call("alice", "operation.observe", a)
		})
		oldAuthority := open("alice")
		defer oldAuthority.client.Close()
		step("revoke_then_release", func() any {
			command(map[string]any{"Action": "grant", "Subject": "alice", "Grant": "2"})
			release("alice", "revoked-pending")
			return await("alice-grant2", "alice", "revoked-pending", "terminal")
		})
		step("revoked_operation_replay", func() any {
			return raw(ctx, endpoint, m.Tokens["alice"], oldAuthority.sessionID(), "POST", "tools/call", map[string]any{"name": "operation.observe", "arguments": scope("alice", "normal")})
		})
		step("current_authority_historical_replay", func() any { return call("alice-grant2", "operation.observe", scope("alice", "normal")) })
		for _, tc := range []struct{ key, label string }{{"client-timeout", "client"}, {"gateway-timeout", "gateway"}} {
			plan("alice", tc.key, "hold-after")
			step(tc.key+"/delivery", func() any {
				c := open("alice-grant2")
				defer c.client.Close()
				wait := 3 * time.Second
				if tc.label == "client" {
					wait = 200 * time.Millisecond
				}
				requestCtx, stop := context.WithTimeout(ctx, wait)
				defer stop()
				return c.call(requestCtx, "operation.observe", scope("alice", tc.key))
			})
			view := step(tc.key+"/running", func() any { return get("alice-grant2", "alice", tc.key) })
			op := structured(view)
			if op == nil {
				return fmt.Errorf("timed operation missing")
			}
			effect(op["operation_ref"].(string))
			if tc.label == "client" {
				step("cancel_after_effect", func() any { return call("alice-grant2", "operation.cancel", scope("alice", tc.key)) })
			}
			step(tc.key+"/release", func() any { release("alice", tc.key); return await("alice-grant2", "alice", tc.key, "terminal") })
			step(tc.key+"/duplicate", func() any { return call("alice-grant2", "operation.observe", scope("alice", tc.key)) })
		}
		plan("alice", "concurrent-key", "hold-after")
		first := step("concurrent_submit", func() any {
			a := scope("alice", "concurrent-key")
			a.Wait = false
			return call("alice-grant2", "operation.observe", a)
		})
		ref := structured(first)["operation_ref"].(string)
		effect(ref)
		step("concurrent_duplicate", func() any { return call("alice-grant2", "operation.observe", scope("alice", "concurrent-key")) })
		step("concurrent_release", func() any {
			release("alice", "concurrent-key")
			return await("alice-grant2", "alice", "concurrent-key", "terminal")
		})
		plan("alice", "mcp-cancel", "hold-after")
		cancellationCaller := open("alice-grant2")
		defer cancellationCaller.client.Close()
		waiting := make(chan any, 1)
		view := step("mcp_cancel_running", func() any {
			go func() { waiting <- cancellationCaller.call(ctx, "operation.observe", scope("alice", "mcp-cancel")) }()
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				v := get("alice-grant2", "alice", "mcp-cancel")
				f := structured(v)
				if f != nil && f["state"] == "running" {
					effect(f["operation_ref"].(string))
					return v
				}
				select {
				case <-time.After(10 * time.Millisecond):
				case <-ctx.Done():
					panic("MCP cancellation setup deadline")
				}
			}
			panic("MCP operation did not start")
		})
		effect(structured(view)["operation_ref"].(string))
		step("mcp_cancel_notification", func() any {
			body := map[string]any{"jsonrpc": "2.0", "method": "notifications/cancelled", "params": map[string]any{"requestId": cancellationCaller.requestID("mcp-cancel"), "reason": "bounded fixture cancellation"}}
			r, _ := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(mustJSON(body)))
			r.Header.Set("Authorization", "Bearer "+m.Tokens["alice-grant2"])
			r.Header.Set("Mcp-Session-Id", cancellationCaller.sessionID())
			r.Header.Set("Mcp-Protocol-Version", "2025-11-25")
			r.Header.Set("Accept", "application/json, text/event-stream")
			r.Header.Set("Content-Type", "application/json")
			res, err := (&http.Client{Timeout: 2 * time.Second}).Do(r)
			if err != nil {
				return outcome(nil, err)
			}
			defer res.Body.Close()
			return map[string]any{"http_status": res.StatusCode, "cancelled_request_id": cancellationCaller.requestID("mcp-cancel"), "request_session_sha256": fingerprint(cancellationCaller.sessionID())}
		})
		step("mcp_cancel_inspect", func() any { return get("alice-grant2", "alice", "mcp-cancel") })
		step("mcp_cancel_release", func() any {
			release("alice", "mcp-cancel")
			return await("alice-grant2", "alice", "mcp-cancel", "terminal")
		})
		step("mcp_cancel_waiter_result", func() any {
			select {
			case v := <-waiting:
				return v
			case <-time.After(5 * time.Second):
				panic("MCP waiter did not finish")
			}
		})
		c := open("alice-grant2")
		defer c.client.Close()
		args := scope("alice", "raw-replay")
		step("unprotected_first", func() any {
			return raw(ctx, endpoint, m.Tokens["alice-grant2"], c.sessionID(), "POST", "tools/call", map[string]any{"name": "fixture.unprotected", "arguments": args})
		})
		step("unprotected_same_rpc_replay", func() any {
			return raw(ctx, endpoint, m.Tokens["alice-grant2"], c.sessionID(), "POST", "tools/call", map[string]any{"name": "fixture.unprotected", "arguments": args})
		})
		plan("bob", "provider-unknown", "provider-drop")
		step("unknown_provider_submit", func() any { return call("bob", "operation.observe", scope("bob", "provider-unknown")) })
		step("unknown_provider_inspect", func() any { return get("bob", "bob", "provider-unknown") })
		step("unknown_duplicate", func() any { return call("bob", "operation.observe", scope("bob", "provider-unknown")) })
		step("unknown_fresh_key", func() any { return call("bob", "operation.observe", scope("bob", "fresh-key")) })
		step("unknown_forged_context", func() any {
			a := scope("bob", "fresh-context")
			a.Context = "2"
			return call("bob", "operation.observe", a)
		})
		step("unknown_provider_override", func() any {
			a := map[string]any{}
			json.Unmarshal(mustJSON(scope("bob", "override")), &a)
			a["provider"] = "other"
			c := open("bob")
			defer c.client.Close()
			return c.call(ctx, "operation.observe", a)
		})
		step("other_binding_after_unknown", func() any { return call("alice-grant2", "operation.observe", scope("alice", "independent-binding")) })
		plan("alice", "provider-deadline", "hold-after")
		v := step("provider_deadline_submit", func() any {
			a := scope("alice", "provider-deadline")
			a.Wait = false
			a.BudgetMs = 2000
			return call("alice-grant2", "operation.observe", a)
		})
		effect(structured(v)["operation_ref"].(string))
		step("provider_deadline_terminal", func() any { return await("alice-grant2", "alice", "provider-deadline", "terminal") })
		step("provider_deadline_release", func() any {
			release("alice", "provider-deadline")
			return get("alice-grant2", "alice", "provider-deadline")
		})
		step("provider_deadline_fresh_key", func() any { return call("alice-grant2", "operation.observe", scope("alice", "deadline-fresh")) })
	}
	step("settled_workers", func() any {
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			v, err := fixtureState(ctx)
			if err != nil {
				panic(err)
			}
			if v["workers"] == float64(0) && v["provider"].(map[string]any)["active"] == float64(0) {
				return v
			}
			select {
			case <-time.After(20 * time.Millisecond):
			case <-ctx.Done():
				panic("settle deadline")
			}
		}
		panic("fixture workers did not settle")
	})
	ids := map[string]any{}
	for alias, token := range m.Tokens {
		ids[alias] = fingerprint(token)
	}
	for _, c := range all {
		c.client.Close()
	}
	traces := []any{}
	initializations := []any{}
	for _, c := range all {
		c.mu.Lock()
		var rows any
		json.Unmarshal(mustJSON(c.traces), &rows)
		traces = append(traces, rows)
		c.mu.Unlock()
		initializations = append(initializations, c.client.InitializeResult())
	}
	return save(filepath.Join(work, "report.json"), map[string]any{"profile": profile, "steps": steps, "controls": controls, "client_http_traces": traces, "client_initializations": initializations, "token_sha256": ids, "client_sdk": "github.com/modelcontextprotocol/go-sdk v1.9.0", "selected_protocol": "2025-11-25"})
}
