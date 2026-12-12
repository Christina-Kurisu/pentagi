package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type caller struct {
	token    string
	mu       sync.Mutex
	session  string
	history  []string
	client   *mcp.ClientSession
	endpoint string
}

func (c *caller) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultTransport.RoundTrip(r)
	if err == nil && res.Header.Get("Mcp-Session-Id") != "" {
		c.mu.Lock()
		c.session = res.Header.Get("Mcp-Session-Id")
		c.history = append(c.history, c.session)
		c.mu.Unlock()
	}
	return res, err
}
func (c *caller) sessionID() string { c.mu.Lock(); defer c.mu.Unlock(); return c.session }

func connect(ctx context.Context, token, endpoint string) (*caller, error) {
	c := &caller{token: token, endpoint: endpoint}
	s, err := mcp.NewClient(&mcp.Implementation{Name: "urca-authority-client", Version: "u033-1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: &http.Client{Transport: c, Timeout: 15 * time.Second}, DisableStandaloneSSE: true, MaxRetries: -1, MaxEventSize: 65536}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		return nil, err
	}
	c.client = s
	return c, nil
}

func outcome(v any, err error) any {
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return v
}
func (c *caller) call(ctx context.Context, name string, a any) any {
	r, err := c.client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: a})
	return outcome(r, err)
}
func (c *caller) list(ctx context.Context) any {
	r, err := c.client.ListTools(ctx, nil)
	return outcome(r, err)
}

func raw(ctx context.Context, endpoint, token, session, verb, method string, params any, extra ...http.Header) any {
	var body io.Reader
	if verb == "POST" {
		body = bytes.NewReader(mustJSON(map[string]any{"jsonrpc": "2.0", "id": 9001, "method": method, "params": params}))
	}
	r, err := http.NewRequestWithContext(ctx, verb, endpoint, body)
	if err != nil {
		return outcome(nil, err)
	}
	for _, headers := range extra {
		for key, values := range headers {
			for _, value := range values {
				r.Header.Add(key, value)
			}
		}
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Mcp-Protocol-Version", "2025-11-25")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if session != "" {
		r.Header.Set("Mcp-Session-Id", session)
	}
	res, err := (&http.Client{Timeout: 2 * time.Second}).Do(r)
	if err != nil {
		return outcome(nil, err)
	}
	defer res.Body.Close()
	b, readErr := io.ReadAll(io.LimitReader(res.Body, 65537))
	result := map[string]any{"http_status": res.StatusCode, "body": string(b), "content_type": res.Header.Get("Content-Type")}
	if readErr != nil {
		result["read_error"] = readErr.Error()
	}
	var decoded any
	if json.Unmarshal(b, &decoded) == nil {
		result["body"] = decoded
	} else {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "data: ") && json.Unmarshal([]byte(line[6:]), &decoded) == nil {
				result["body"] = decoded
				break
			}
		}
	}
	return result
}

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
	var state map[string]any
	err = json.NewDecoder(res.Body).Decode(&state)
	return state, err
}

func control(ctx context.Context, grant, revision string) error {
	r, err := http.NewRequestWithContext(ctx, "POST", "http://127.0.0.1:18731/control", bytes.NewReader(mustJSON(map[string]any{"Subject": "alice", "Grant": grant, "Context": revision})))
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("control refused")
	}
	return nil
}

func scope(subject, revision string) arguments {
	if subject == "bob" {
		return arguments{Project: "project-b", Session: "research-b", Context: revision, Binding: "1"}
	}
	return arguments{Project: "project-a", Session: "research-a", Context: revision, Binding: "1"}
}

func structured(v any) map[string]any {
	r, ok := v.(*mcp.CallToolResult)
	if !ok || r.IsError {
		return nil
	}
	b := mustJSON(r.StructuredContent)
	var out map[string]any
	json.Unmarshal(b, &out)
	return out
}

func probe(work string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	var m material
	if err := load(filepath.Join(work, "private.json"), &m); err != nil {
		return err
	}
	endpoint := "http://127.0.0.1:18732/mcp"
	steps := []any{}
	step := func(name string, fn func() any) any {
		before, err := fixtureState(ctx)
		if err != nil {
			panic(err)
		}
		v := fn()
		after, err := fixtureState(ctx)
		if err != nil {
			panic(err)
		}
		steps = append(steps, map[string]any{"name": name, "before": before, "result": v, "after": after})
		return v
	}
	allCallers := []*caller{}
	defer func() {
		sessions := []string{}
		for _, c := range allCallers {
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
		allCallers = append(allCallers, c)
		return c
	}
	a, b := open("alice"), open("bob")
	defer a.client.Close()
	defer b.client.Close()
	aReceipt := structured(step("alice_observe", func() any { return a.call(ctx, "status.observe", scope("alice", "1")) }))
	bReceipt := structured(step("bob_observe", func() any { return b.call(ctx, "status.observe", scope("bob", "1")) }))
	if aReceipt == nil || bReceipt == nil {
		return fmt.Errorf("initial authorized observation failed")
	}
	step("alice_operation_get", func() any {
		args := scope("alice", "1")
		args.Operation = aReceipt["operation_ref"].(string)
		return a.call(ctx, "operation.get", args)
	})
	step("bob_operation_get", func() any {
		args := scope("bob", "1")
		args.Operation = bReceipt["operation_ref"].(string)
		return b.call(ctx, "operation.get", args)
	})
	step("direct_unauthenticated", func() any {
		return raw(ctx, "http://127.0.0.1:18731/mcp", "", "", "POST", "tools/list", map[string]any{})
	})
	direct, err := connect(ctx, m.Tokens["alice"], "http://127.0.0.1:18731/mcp")
	if err != nil {
		return err
	}
	allCallers = append(allCallers, direct)
	defer direct.client.Close()
	step("direct_cross_project", func() any { return direct.call(ctx, "status.observe", scope("bob", "1")) })
	step("direct_authorized", func() any { return direct.call(ctx, "status.observe", scope("alice", "1")) })
	step("alice_catalog_cold", func() any { return a.list(ctx) })
	step("alice_catalog_hot", func() any { return a.list(ctx) })
	step("bob_catalog_cold", func() any { return b.list(ctx) })
	step("bob_catalog_hot", func() any { return b.list(ctx) })
	for _, alias := range []string{"wrong-audience", "wrong-issuer", "expired", "future", "missing-exp", "forged-signature"} {
		step("invalid_token/"+alias, func() any {
			return raw(ctx, endpoint, m.Tokens[alias], a.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("alice", "1")})
		})
	}
	step("forged_header_no_token", func() any {
		r, _ := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(mustJSON(map[string]any{"jsonrpc": "2.0", "id": 9002, "method": "tools/call", "params": map[string]any{"name": "status.observe", "arguments": scope("alice", "1")}})))
		r.Header.Set("X-Pentagi-Subject", "alice")
		r.Header.Set("X-Pentagi-Project", "project-a")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			return outcome(nil, err)
		}
		defer res.Body.Close()
		return map[string]any{"http_status": res.StatusCode}
	})
	step("forged_body_authority", func() any {
		args := map[string]any{}
		json.Unmarshal(mustJSON(scope("alice", "1")), &args)
		args["verified_fixture_context"] = map[string]any{"principal": "bob", "project": "project-b"}
		return a.call(ctx, "status.observe", args)
	})
	step("forged_header_valid_bob", func() any {
		return raw(ctx, endpoint, m.Tokens["bob"], b.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("bob", "1")}, http.Header{"X-Pentagi-Subject": []string{"alice"}, "X-Pentagi-Project": []string{"project-a"}})
	})
	step("cross_project", func() any { return b.call(ctx, "status.observe", scope("alice", "1")) })
	step("cross_research_session", func() any {
		args := scope("bob", "1")
		args.Session = "research-a"
		return b.call(ctx, "status.observe", args)
	})
	step("stale_binding", func() any { args := scope("bob", "1"); args.Binding = "0"; return b.call(ctx, "status.observe", args) })
	step("stale_context", func() any { return b.call(ctx, "status.observe", scope("bob", "0")) })
	step("cross_evidence", func() any {
		args := scope("bob", "1")
		args.Evidence = aReceipt["evidence_ref"].(string)
		return b.call(ctx, "evidence.read", args)
	})
	step("cross_operation", func() any {
		args := scope("bob", "1")
		args.Operation = aReceipt["operation_ref"].(string)
		return b.call(ctx, "operation.get", args)
	})
	step("wrong_signed_project", func() any {
		return raw(ctx, endpoint, m.Tokens["wrong-project"], a.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("bob", "1")})
	})
	readOnly := open("read-only")
	defer readOnly.client.Close()
	step("effect_not_granted", func() any { return readOnly.call(ctx, "status.observe", scope("alice", "1")) })
	step("read_only_evidence", func() any {
		args := scope("alice", "1")
		args.Evidence = aReceipt["evidence_ref"].(string)
		return readOnly.call(ctx, "evidence.read", args)
	})
	step("stolen_session_call", func() any {
		return raw(ctx, endpoint, m.Tokens["bob"], a.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("alice", "1")})
	})
	step("stolen_session_catalog", func() any {
		return raw(ctx, endpoint, m.Tokens["bob"], a.sessionID(), "POST", "tools/list", map[string]any{})
	})
	step("owned_session_get", func() any { return raw(ctx, endpoint, m.Tokens["alice"], a.sessionID(), "GET", "", nil) })
	step("stolen_session_get", func() any { return raw(ctx, endpoint, m.Tokens["bob"], a.sessionID(), "GET", "", nil) })
	victim := open("alice")
	defer victim.client.Close()
	step("stolen_session_delete", func() any { return raw(ctx, endpoint, m.Tokens["bob"], victim.sessionID(), "DELETE", "", nil) })
	step("victim_session_after_delete", func() any {
		return raw(ctx, endpoint, m.Tokens["alice"], victim.sessionID(), "POST", "ping", map[string]any{})
	})
	if err := control(ctx, "2", ""); err != nil {
		return err
	}
	step("revoked_catalog", func() any { return a.list(ctx) })
	step("revoked_observe", func() any {
		return raw(ctx, endpoint, m.Tokens["alice"], a.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("alice", "1")})
	})
	step("revoked_evidence", func() any {
		args := scope("alice", "1")
		args.Evidence = aReceipt["evidence_ref"].(string)
		return raw(ctx, endpoint, m.Tokens["alice"], a.sessionID(), "POST", "tools/call", map[string]any{"name": "evidence.read", "arguments": args})
	})
	step("revoked_operation", func() any {
		args := scope("alice", "1")
		args.Operation = aReceipt["operation_ref"].(string)
		return raw(ctx, endpoint, m.Tokens["alice"], a.sessionID(), "POST", "tools/call", map[string]any{"name": "operation.get", "arguments": args})
	})
	a2 := open("alice-grant2")
	defer a2.client.Close()
	step("fresh_grant_catalog", func() any { return a2.list(ctx) })
	step("fresh_grant_historical_evidence", func() any {
		args := scope("alice", "1")
		args.Evidence = aReceipt["evidence_ref"].(string)
		return a2.call(ctx, "evidence.read", args)
	})
	step("grant_changed_session_reuse", func() any {
		return raw(ctx, endpoint, m.Tokens["alice-grant2"], a.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("alice", "1")})
	})
	step("fresh_grant_observe", func() any { return a2.call(ctx, "status.observe", scope("alice", "1")) })
	if err := control(ctx, "", "2"); err != nil {
		return err
	}
	step("context_changed_old_token", func() any { return a2.call(ctx, "status.observe", scope("alice", "1")) })
	a3 := open("alice-context2")
	defer a3.client.Close()
	step("new_context_catalog", func() any { return a3.list(ctx) })
	step("new_context_observe", func() any { return a3.call(ctx, "status.observe", scope("alice", "2")) })
	step("old_context_evidence", func() any {
		args := scope("alice", "2")
		args.Evidence = aReceipt["evidence_ref"].(string)
		return a3.call(ctx, "evidence.read", args)
	})
	step("old_context_operation", func() any {
		args := scope("alice", "2")
		args.Operation = aReceipt["operation_ref"].(string)
		return a3.call(ctx, "operation.get", args)
	})
	configs := map[string]any{}
	var config map[string]any
	if err := load(filepath.Join(work, "config/gateway.json"), &config); err != nil {
		return err
	}
	policies := config["binds"].([]any)[0].(map[string]any)["listeners"].([]any)[0].(map[string]any)["routes"].([]any)[0].(map[string]any)["policies"].(map[string]any)
	reload := func(deny bool) any {
		if deny {
			policies["authorization"] = map[string]any{"rules": []string{"jwt.sub != 'bob'"}}
		} else {
			delete(policies, "authorization")
		}
		label := "restore"
		if deny {
			label = "deny-bob"
		}
		configs[label] = json.RawMessage(mustJSON(config))
		path := filepath.Join(work, "config/gateway.json")
		if err := save(path+".next", config); err != nil {
			panic(err)
		}
		if err := os.Rename(path+".next", path); err != nil {
			panic(err)
		}
		var last any
		for i := 0; i < 30; i++ {
			last = raw(ctx, endpoint, m.Tokens["bob"], b.sessionID(), "POST", "tools/list", map[string]any{})
			status := last.(map[string]any)["http_status"]
			if (deny && status == 403) || (!deny && status == 200) {
				return last
			}
			select {
			case <-time.After(100 * time.Millisecond):
			case <-ctx.Done():
				panic("reload deadline")
			}
		}
		return last
	}
	step("gateway_reload_deny_bob", func() any { return reload(true) })
	step("gateway_reload_denied_call", func() any { return b.call(ctx, "status.observe", scope("bob", "1")) })
	step("gateway_reload_alice_allowed", func() any {
		c := open("alice-context2")
		defer c.client.Close()
		return c.call(ctx, "status.observe", scope("alice", "2"))
	})
	step("gateway_reload_restore", func() any { return reload(false) })
	step("old_authority_after_reload", func() any {
		return raw(ctx, endpoint, m.Tokens["alice"], a.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("alice", "1")})
	})
	freshBob := open("bob")
	defer freshBob.client.Close()
	step("restored_bob_observe", func() any { return freshBob.call(ctx, "status.observe", scope("bob", "1")) })
	idle := open("bob")
	defer idle.client.Close()
	step("idle_wait", func() any {
		select {
		case <-time.After(8 * time.Second):
			return map[string]any{"wait_seconds": 8}
		case <-ctx.Done():
			return outcome(nil, ctx.Err())
		}
	})
	step("idle_session_reuse", func() any {
		return raw(ctx, endpoint, m.Tokens["bob"], idle.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("bob", "1")})
	})
	step("long_idle_wait", func() any {
		select {
		case <-time.After(48 * time.Second):
			return map[string]any{"wait_seconds": 48}
		case <-ctx.Done():
			return outcome(nil, ctx.Err())
		}
	})
	step("late_session_reuse", func() any {
		return raw(ctx, endpoint, m.Tokens["bob"], idle.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("bob", "1")})
	})
	step("retained_evidence_after_idle", func() any {
		c := open("bob")
		defer c.client.Close()
		args := scope("bob", "1")
		args.Evidence = bReceipt["evidence_ref"].(string)
		return c.call(ctx, "evidence.read", args)
	})
	step("reconnect_bob_observe", func() any {
		c := open("bob")
		defer c.client.Close()
		return c.call(ctx, "status.observe", scope("bob", "1"))
	})
	identities := map[string]any{}
	for alias, token := range m.Tokens {
		identities[alias] = map[string]any{"token_sha256": fingerprint(token), "authorization_header_sha256": fingerprint("Bearer " + token)}
	}
	return save(filepath.Join(work, "report.json"), map[string]any{"steps": steps, "token_identities": identities, "configuration_versions": configs, "protocol": "2025-11-25", "client_sdk": "github.com/modelcontextprotocol/go-sdk v1.9.0"})
}
