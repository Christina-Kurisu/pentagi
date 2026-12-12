package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fixtureTest struct {
	t         *testing.T
	ctx       context.Context
	url, work string
	m         material
	clients   []*caller
	fixture   *fixture
}

func startFixtureTest(t *testing.T) *fixtureTest {
	t.Helper()
	work := t.TempDir()
	for _, name := range []string{"journal.jsonl", "evidence.bin"} {
		if err := os.MkdirAll(filepath.Join(work, "denied", name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(work, "denied"), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(filepath.Join(work, "denied"), 0700); err != nil {
			t.Error(err)
		}
	})
	m, _, err := generateMaterial()
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(work, "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	audit := &eventLog{writer: log}
	p := newProvider(work, "private-test-provider", audit)
	native := httptest.NewServer(http.HandlerFunc(p.handler))
	p.url = native.URL
	f, err := newFixture(work, m, p, audit)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(f.handler())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	h := &fixtureTest{t: t, ctx: ctx, url: s.URL, work: work, m: m, fixture: f}
	t.Cleanup(func() {
		f.mu.Lock()
		for _, op := range f.operations {
			if !op.released {
				op.released = true
				close(op.gate)
			}
			p.release(op.Ref)
		}
		f.mu.Unlock()
		for _, c := range h.clients {
			c.client.Close()
		}
		s.Close()
		native.Close()
		log.Close()
		cancel()
	})
	return h
}
func (h *fixtureTest) open(alias string) *caller {
	h.t.Helper()
	c, err := connect(h.ctx, h.m.Tokens[alias], h.url+"/mcp")
	if err != nil {
		h.t.Fatal(err)
	}
	h.clients = append(h.clients, c)
	return c
}
func (h *fixtureTest) call(alias, tool string, a arguments) any {
	h.t.Helper()
	return h.open(alias).call(h.ctx, tool, a)
}
func (h *fixtureTest) state() map[string]any {
	h.t.Helper()
	res, err := (&http.Client{Timeout: 3 * time.Second}).Get(h.url + "/state")
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	var v map[string]any
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
		h.t.Fatal(err)
	}
	return v
}
func (h *fixtureTest) control(v any) {
	h.t.Helper()
	res, err := (&http.Client{Timeout: 3 * time.Second}).Post(h.url+"/control", "application/json", bytes.NewReader(mustJSON(v)))
	if err != nil {
		h.t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		h.t.Fatalf("control status %d", res.StatusCode)
	}
}
func (h *fixtureTest) plan(subject, key, mode string) {
	h.control(map[string]any{"Action": "plan", "Subject": subject, "Key": key, "Mode": mode})
}
func (h *fixtureTest) release(subject, key string) {
	h.control(map[string]any{"Action": "release", "Subject": subject, "Key": key})
}
func (h *fixtureTest) effects(want float64) {
	h.t.Helper()
	if got := h.state()["provider"].(map[string]any)["total_effects"]; got != want {
		h.t.Fatalf("provider effects: got %v, want %v", got, want)
	}
}
func (h *fixtureTest) await(alias, subject, key string, predicate func(map[string]any) bool) map[string]any {
	h.t.Helper()
	deadline := time.After(8 * time.Second)
	for {
		v := h.call(alias, "operation.get", scope(subject, key))
		f := structured(v)
		if f != nil && predicate(f) {
			return f
		}
		select {
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			h.t.Fatalf("operation %s did not reach required state: %v", key, v)
		case <-h.ctx.Done():
			h.t.Fatal("test context expired")
		}
	}
}
func requireOutcome(t *testing.T, v any, execution, effects, retention string) map[string]any {
	t.Helper()
	f := structured(v)
	if f == nil || f["execution"] != execution || f["effects"] != effects || f["retention"] != retention {
		t.Fatalf("operation outcome: %v", v)
	}
	return f
}
func requireCode(t *testing.T, v any, code string) {
	t.Helper()
	r, ok := v.(*mcp.CallToolResult)
	if !ok || !r.IsError || r.Content[0].(*mcp.TextContent).Text != code {
		t.Fatalf("expected %s: %v", code, v)
	}
}

func TestFixture_Handle_PreservesOperationContinuity(t *testing.T) {
	h := startFixtureTest(t)
	normal := requireOutcome(t, h.call("alice", "operation.observe", scope("alice", "normal")), "completed", "confirmed", "retained")
	if normal["operation_ref"] != "op-0001" || normal["attempt_ref"] != "op-0001-attempt-1" || normal["duplicate"] != false {
		t.Fatalf("operation identity: %v", normal)
	}
	h.effects(1)
	duplicate := requireOutcome(t, h.call("alice", "operation.observe", scope("alice", "normal")), "completed", "confirmed", "retained")
	if duplicate["duplicate"] != true || duplicate["operation_ref"] != "op-0001" {
		t.Fatalf("duplicate identity: %v", duplicate)
	}
	h.effects(1)
	for _, tc := range []struct {
		name   string
		change func(*arguments)
	}{{"payload", func(a *arguments) { a.Payload = "changed" }}, {"budget", func(a *arguments) { a.BudgetMs = 4000 }}} {
		t.Run(tc.name, func(t *testing.T) {
			a := scope("alice", "normal")
			tc.change(&a)
			requireCode(t, h.call("alice", "operation.observe", a), "intent_conflict")
			h.effects(1)
		})
	}
	a := scope("bob", "")
	a.Ref = "op-0001"
	requireCode(t, h.call("bob", "operation.get", a), "operation_not_accessible")
	h.effects(1)
	other := requireOutcome(t, h.call("bob", "operation.observe", scope("bob", "normal")), "completed", "confirmed", "retained")
	if other["operation_ref"] != "op-0002" || other["principal"] != "bob" {
		t.Fatalf("scoped client key: %v", other)
	}
	h.effects(2)
	b, err := os.ReadFile(filepath.Join(h.work, "operations.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	accepted := 0
	for _, line := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		var row struct{ Event string }
		if json.Unmarshal(line, &row) != nil {
			t.Fatal("invalid journal row")
		}
		if row.Event == "accepted" {
			accepted++
		}
	}
	if accepted != 2 {
		t.Fatalf("committed intents: %d", accepted)
	}
	h.plan("alice", "journal-fail", "journal-fail")
	requireCode(t, h.call("alice", "operation.observe", scope("alice", "journal-fail")), "intent_journal_unavailable")
	h.effects(2)
	requireCode(t, h.call("alice", "operation.get", scope("alice", "journal-fail")), "operation_not_accessible")
	h.plan("alice", "lost", "wire-postdrop")
	lost := h.call("alice", "operation.observe", scope("alice", "lost"))
	message, ok := lost.(map[string]any)
	if !ok || !strings.Contains(strings.ToLower(fmt.Sprint(message["error"])), "eof") {
		t.Fatalf("lost delivery: %v", lost)
	}
	h.effects(3)
	known := requireOutcome(t, h.call("alice", "operation.get", scope("alice", "lost")), "completed", "confirmed", "retained")
	if known["provider_counter"] != "3" {
		t.Fatalf("retained provider fact: %v", known)
	}
	dupe := requireOutcome(t, h.call("alice", "operation.observe", scope("alice", "lost")), "completed", "confirmed", "retained")
	if dupe["duplicate"] != true {
		t.Fatal("replay did not locate original operation")
	}
	h.effects(3)
	evidence := structured(h.call("alice", "evidence.read", scope("alice", "lost")))
	raw, err := base64.StdEncoding.DecodeString(fmt.Sprint(evidence["data_base64"]))
	if err != nil || string(raw) != "synthetic-provider:alice:lost:3" {
		t.Fatalf("retained bytes: %q, %v", raw, err)
	}
	h.effects(3)
	h.plan("alice", "retention-fail", "retention-fail")
	failed := requireOutcome(t, h.call("alice", "operation.observe", scope("alice", "retention-fail")), "completed", "confirmed", "failed")
	if failed["evidence_ref"] != nil || failed["code"] != "evidence_retention_failed" {
		t.Fatalf("failed retention fabricated evidence: %v", failed)
	}
	h.effects(4)
	requireOutcome(t, h.call("alice", "operation.observe", scope("alice", "retention-fail")), "completed", "confirmed", "failed")
	h.effects(4)
	h.plan("bob", "unknown", "provider-drop")
	unknown := requireOutcome(t, h.call("bob", "operation.observe", scope("bob", "unknown")), "unknown", "unknown", "unknown")
	if unknown["evidence_ref"] != nil || unknown["provider_counter"] != nil {
		t.Fatalf("unknown execution fabricated a reply: %v", unknown)
	}
	h.effects(5)
	requireOutcome(t, h.call("bob", "operation.observe", scope("bob", "unknown")), "unknown", "unknown", "unknown")
	h.effects(5)
	requireCode(t, h.call("bob", "operation.observe", scope("bob", "fresh")), "binding_reconciliation_required")
	h.effects(5)
	requireOutcome(t, h.call("alice", "operation.observe", scope("alice", "independent")), "completed", "confirmed", "retained")
	h.effects(6)
}

func TestFixture_Handle_PreservesPendingAndCancellationOutcomes(t *testing.T) {
	h := startFixtureTest(t)
	h.plan("alice", "pending", "hold-before")
	a := scope("alice", "pending")
	a.Wait = false
	pending := requireOutcome(t, h.call("alice", "operation.observe", a), "not_started", "none", "not_applicable")
	h.effects(0)
	wrong := scope("bob", "")
	wrong.Ref = pending["operation_ref"].(string)
	requireCode(t, h.call("bob", "operation.cancel", wrong), "operation_not_accessible")
	requireCode(t, h.call("read-only", "operation.cancel", scope("alice", "pending")), "effect_not_granted")
	h.effects(0)
	cancelled := requireOutcome(t, h.call("alice", "operation.cancel", scope("alice", "pending")), "cancelled", "none", "not_applicable")
	if cancelled["cancellation_requested"] != true {
		t.Fatal("cancellation request not recorded")
	}
	h.release("alice", "pending")
	requireOutcome(t, h.call("alice", "operation.get", scope("alice", "pending")), "cancelled", "none", "not_applicable")
	h.effects(0)
	h.plan("alice", "pending-deadline", "hold-before")
	a = scope("alice", "pending-deadline")
	a.Wait = false
	a.BudgetMs = 100
	h.call("alice", "operation.observe", a)
	expired := h.await("alice", "alice", "pending-deadline", func(v map[string]any) bool { return v["state"] == "terminal" })
	if expired["execution"] != "not_started" || expired["code"] != "deadline_before_dispatch" {
		t.Fatalf("pending deadline: %v", expired)
	}
	h.release("alice", "pending-deadline")
	h.effects(0)
	h.plan("alice", "grant-race", "hold-before")
	a = scope("alice", "grant-race")
	a.Wait = false
	h.call("alice", "operation.observe", a)
	h.control(map[string]any{"Action": "grant", "Subject": "alice", "Grant": "2"})
	h.release("alice", "grant-race")
	denied := h.await("alice-grant2", "alice", "grant-race", func(v map[string]any) bool { return v["state"] == "terminal" })
	if denied["execution"] != "not_started" || denied["code"] != "authority_changed_before_dispatch" {
		t.Fatalf("authority before dispatch: %v", denied)
	}
	h.effects(0)
	h.plan("alice", "running", "hold-after")
	a = scope("alice", "running")
	a.Wait = false
	h.call("alice-grant2", "operation.observe", a)
	h.await("alice-grant2", "alice", "running", func(v map[string]any) bool { return v["state"] == "running" })
	deadline := time.After(5 * time.Second)
	for {
		if h.state()["provider"].(map[string]any)["total_effects"] == float64(1) {
			break
		}
		select {
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("provider effect not reached")
		}
	}
	running := requireOutcome(t, h.call("alice-grant2", "operation.cancel", scope("alice", "running")), "running", "unknown", "not_applicable")
	if running["cancellation_requested"] != true || running["native_stop"] != "unverified" {
		t.Fatalf("post-dispatch cancellation: %v", running)
	}
	h.effects(1)
	h.release("alice", "running")
	finished := h.await("alice-grant2", "alice", "running", func(v map[string]any) bool { return v["state"] == "terminal" })
	if finished["execution"] != "completed" || finished["cancellation_requested"] != true {
		t.Fatalf("completion after cancellation request: %v", finished)
	}
	h.effects(1)
	h.plan("alice", "native-deadline", "hold-after")
	a = scope("alice", "native-deadline")
	a.Wait = false
	a.BudgetMs = 1000
	h.call("alice-grant2", "operation.observe", a)
	uncertain := h.await("alice-grant2", "alice", "native-deadline", func(v map[string]any) bool { return v["state"] == "terminal" })
	if uncertain["execution"] != "unknown" || uncertain["effects"] != "unknown" || uncertain["evidence_ref"] != nil {
		t.Fatalf("provider deadline: %v", uncertain)
	}
	h.effects(2)
	h.release("alice", "native-deadline")
	requireCode(t, h.call("alice-grant2", "operation.observe", scope("alice", "after-deadline")), "binding_reconciliation_required")
	h.effects(2)
}
