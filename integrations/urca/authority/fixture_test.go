package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestFixture_Handle_RejectsAuthorityAndContext(t *testing.T) {
	m, _, err := generateMaterial()
	if err != nil {
		t.Fatal(err)
	}
	f, err := newFixture(m, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(f.handler())
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	open := func(alias string) *caller {
		c, err := connect(ctx, m.Tokens[alias], s.URL+"/mcp")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.client.Close() })
		return c
	}
	a, b, readOnly := open("alice"), open("bob"), open("read-only")
	state := func() map[string]any {
		res, err := http.Get(s.URL + "/state")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var v map[string]any
		if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	valid := a.call(ctx, "status.observe", scope("alice", "1"))
	receipt := structured(valid)
	if receipt == nil || receipt["principal"] != "alice" || receipt["project_ref"] != "project-a" || receipt["evidence_ref"] != "evidence-alice-1" {
		t.Fatalf("authorized receipt: %v", valid)
	}
	getArgs := scope("alice", "1")
	getArgs.Operation = "op-alice-1"
	got := structured(a.call(ctx, "operation.get", getArgs))
	if got == nil || got["execution"] != "completed" || got["principal"] != "alice" || got["operation_ref"] != "op-alice-1" {
		t.Fatalf("operation read: %v", got)
	}
	for _, alias := range []string{"wrong-audience", "wrong-issuer", "expired", "future", "missing-exp", "forged-signature", "wrong-project"} {
		t.Run(alias, func(t *testing.T) {
			v := raw(ctx, s.URL+"/mcp", m.Tokens[alias], a.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("alice", "1")}).(map[string]any)
			if v["http_status"] != 401 {
				t.Fatalf("invalid token status: %v", v)
			}
		})
	}
	wrongSession, wrongBinding := scope("bob", "1"), scope("bob", "1")
	wrongSession.Session = "research-a"
	wrongBinding.Binding = "0"
	forged := map[string]any{}
	json.Unmarshal(mustJSON(scope("alice", "1")), &forged)
	forged["verified_fixture_context"] = map[string]any{"principal": "bob"}
	for _, tc := range []struct {
		name string
		c    *caller
		tool string
		args any
		code string
	}{
		{"cross project", b, "status.observe", scope("alice", "1"), "context_or_authority_mismatch"},
		{"cross research session", b, "status.observe", wrongSession, "context_or_authority_mismatch"},
		{"stale binding", b, "status.observe", wrongBinding, "context_or_authority_mismatch"},
		{"stale context", b, "status.observe", scope("bob", "0"), "context_or_authority_mismatch"},
		{"forged body", a, "status.observe", forged, "arguments_invalid"},
		{"cross evidence", b, "evidence.read", arguments{Project: "project-b", Session: "research-b", Context: "1", Binding: "1", Evidence: "evidence-alice-1"}, "record_not_accessible"},
		{"cross operation", b, "operation.get", arguments{Project: "project-b", Session: "research-b", Context: "1", Binding: "1", Operation: "op-alice-1"}, "record_not_accessible"},
		{"narrow effect", readOnly, "status.observe", scope("alice", "1"), "effect_not_granted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := tc.c.call(ctx, tc.tool, tc.args)
			r, ok := v.(*mcp.CallToolResult)
			if !ok || !r.IsError || r.Content[0].(*mcp.TextContent).Text != tc.code {
				t.Fatalf("denial: %v", v)
			}
			if state()["observations"] != float64(1) {
				t.Fatal("denied request observed target")
			}
		})
	}
	hijack := raw(ctx, s.URL+"/mcp", m.Tokens["bob"], a.sessionID(), "POST", "tools/call", map[string]any{"name": "status.observe", "arguments": scope("bob", "1")}).(map[string]any)
	if hijack["http_status"] != 403 || !strings.Contains(hijack["body"].(string), "session user mismatch") {
		t.Fatalf("session binding: %v", hijack)
	}
	change := func(grant, revision string) {
		res, err := http.Post(s.URL+"/control", "application/json", bytes.NewReader(mustJSON(map[string]any{"Subject": "alice", "Grant": grant, "Context": revision})))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal("policy change failed")
		}
	}
	change("2", "")
	for _, tool := range []string{"status.observe", "evidence.read", "operation.get"} {
		v := raw(ctx, s.URL+"/mcp", m.Tokens["alice"], a.sessionID(), "POST", "tools/call", map[string]any{"name": tool, "arguments": scope("alice", "1")}).(map[string]any)
		if v["http_status"] != 401 || !strings.Contains(v["body"].(string), "current_authority_mismatch") {
			t.Fatalf("revoked %s: %v", tool, v)
		}
	}
	a2 := open("alice-grant2")
	args := scope("alice", "1")
	args.Evidence = "evidence-alice-1"
	read := structured(a2.call(ctx, "evidence.read", args))
	if read == nil || read["data_base64"] != "c3ludGhldGljOmFsaWNlOjE6MQ==" {
		t.Fatalf("historical evidence: %v", read)
	}
	change("", "2")
	a3 := open("alice-context2")
	args.Context = "2"
	r, ok := a3.call(ctx, "evidence.read", args).(*mcp.CallToolResult)
	if !ok || !r.IsError || r.Content[0].(*mcp.TextContent).Text != "record_not_accessible" {
		t.Fatalf("old context evidence: %v", r)
	}
	final := state()
	if final["observations"] != float64(1) || final["record_keys"] != float64(2) || final["provisioned_research_contexts"] != float64(2) {
		t.Fatalf("final state: %v", final)
	}
}
