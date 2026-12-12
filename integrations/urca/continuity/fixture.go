package main

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type arguments struct {
	Project  string `json:"project_ref"`
	Session  string `json:"research_session_ref"`
	Context  string `json:"context_revision"`
	Binding  string `json:"binding_revision"`
	Key      string `json:"client_key,omitempty"`
	Ref      string `json:"operation_ref,omitempty"`
	Version  string `json:"version,omitempty"`
	Payload  string `json:"payload,omitempty"`
	BudgetMs int    `json:"budget_ms,omitempty"`
	Wait     bool   `json:"wait,omitempty"`
}
type policy struct{ Project, Session, Context, Grant string }
type operation struct {
	Ref             string    `json:"operation_ref"`
	Attempt         string    `json:"attempt_ref"`
	Key             string    `json:"client_key"`
	Subject         string    `json:"principal"`
	Project         string    `json:"project_ref"`
	Session         string    `json:"research_session_ref"`
	Context         string    `json:"context_revision"`
	Grant           string    `json:"admitted_grant_revision"`
	Intent          string    `json:"intent_sha256"`
	State           string    `json:"state"`
	Execution       string    `json:"execution"`
	Semantic        string    `json:"semantic"`
	Effects         string    `json:"effects"`
	Retention       string    `json:"retention"`
	Code            string    `json:"code,omitempty"`
	CancelRequested bool      `json:"cancellation_requested"`
	Evidence        string    `json:"evidence_ref,omitempty"`
	EvidenceSHA     string    `json:"evidence_sha256,omitempty"`
	Counter         string    `json:"provider_counter,omitempty"`
	Deadline        time.Time `json:"deadline_utc"`
	gate            chan struct{}
	done            chan struct{}
	released        bool
	closed          bool
	mode            string
}
type fixture struct {
	mu            sync.Mutex
	workDir       string
	key           *rsa.PublicKey
	provider      *countedProvider
	audit         *eventLog
	policies      map[string]policy
	operations    map[string]*operation
	refs          map[string]*operation
	plans         map[string]string
	wireFaults    map[string]int
	attempts      map[string]int
	rpcRequests   map[string]int
	blocked       map[string]bool
	workers       int
	waitCancelled int
}

func newFixture(work string, m material, p *countedProvider, audit *eventLog) (*fixture, error) {
	key, err := m.key()
	if err != nil {
		return nil, err
	}
	return &fixture{workDir: work, key: &key.PublicKey, provider: p, audit: audit, policies: map[string]policy{"alice": {"project-a", "research-a", "1", "1"}, "bob": {"project-b", "research-b", "1", "1"}}, operations: map[string]*operation{}, refs: map[string]*operation{}, plans: map[string]string{}, wireFaults: map[string]int{}, attempts: map[string]int{}, rpcRequests: map[string]int{}, blocked: map[string]bool{}}, nil
}
func scopeKey(subject, project, key string) string { return subject + "|" + project + "|" + key }
func bindingKey(project, session string) string    { return project + "|" + session + "|binding-1" }
func (f *fixture) verify(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	c := &claims{}
	_, err := jwt.ParseWithClaims(token, c, func(*jwt.Token) (any, error) { return f.key, nil }, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer("https://urca.invalid/issuer"), jwt.WithAudience("urn:urca:fixture"), jwt.WithExpirationRequired())
	if err != nil {
		return nil, fmt.Errorf("%w: signed_claims_invalid", auth.ErrInvalidToken)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.policies[c.Subject]
	if !ok || c.Project != p.Project || c.Context != p.Context || c.Grant != p.Grant {
		return nil, fmt.Errorf("%w: current_authority_mismatch", auth.ErrInvalidToken)
	}
	return &auth.TokenInfo{UserID: c.Issuer + "|" + c.Subject + "|" + c.Project + "|" + c.Context + "|" + c.Grant, Expiration: c.ExpiresAt.Time, Extra: map[string]any{"claims": c, "token_sha256": fingerprint(token)}}, nil
}
func toolError(code string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: code}}, StructuredContent: map[string]any{"code": code, "admission": "rejected", "execution": "not_started", "effects": "none"}}
}
func toolResult(v any) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(mustJSON(v))}}, StructuredContent: v}
}
func (f *fixture) persist(event string, op *operation, denied bool) error {
	path := filepath.Join(f.workDir, "operations.jsonl")
	if denied {
		path = filepath.Join(f.workDir, "denied/journal.jsonl")
	}
	return appendSynced(path, map[string]any{"event": event, "operation": op})
}
func (f *fixture) finish(op *operation, execution, semantic, effects, retention, code string) {
	op.State = "terminal"
	op.Execution = execution
	op.Semantic = semantic
	op.Effects = effects
	op.Retention = retention
	op.Code = code
	if err := f.persist("terminal", op, false); err != nil {
		op.Code = "operation_journal_commit_failed"
	}
	f.audit.write("operation_terminal", map[string]any{"operation_ref": op.Ref, "execution": op.Execution, "effects": op.Effects, "retention": op.Retention, "code": op.Code})
	if !op.closed {
		op.closed = true
		close(op.done)
	}
}
func (f *fixture) snapshot(op *operation, duplicate bool) any {
	v := map[string]any{}
	json.Unmarshal(mustJSON(op), &v)
	v["duplicate"] = duplicate
	v["response_delivery"] = "prepared"
	v["native_stop"] = "unverified"
	return v
}
func (f *fixture) lookup(c *claims, a arguments) *operation {
	var op *operation
	if a.Ref != "" {
		op = f.refs[a.Ref]
	} else {
		op = f.operations[scopeKey(c.Subject, c.Project, a.Key)]
	}
	if op == nil || op.Subject != c.Subject || op.Project != c.Project || op.Context != c.Context {
		return nil
	}
	return op
}
func (f *fixture) handle(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return toolError("authority_missing"), nil
	}
	c := req.Extra.TokenInfo.Extra["claims"].(*claims)
	var a arguments
	d := json.NewDecoder(bytes.NewReader(req.Params.Arguments))
	d.DisallowUnknownFields()
	if d.Decode(&a) != nil {
		return toolError("arguments_invalid"), nil
	}
	f.mu.Lock()
	p := f.policies[c.Subject]
	if c.Grant != p.Grant || c.Context != p.Context || a.Project != p.Project || a.Session != p.Session || a.Context != p.Context || a.Binding != "1" {
		f.mu.Unlock()
		return toolError("context_or_authority_mismatch"), nil
	}
	name := req.Params.Name
	if name != "operation.observe" && name != "fixture.unprotected" {
		if (name == "operation.cancel" && !slices.Contains(c.Effects, "manage_operations")) || (name != "operation.cancel" && !slices.Contains(c.Effects, "read_retained_evidence")) {
			f.mu.Unlock()
			return toolError("effect_not_granted"), nil
		}
		op := f.lookup(c, a)
		if op == nil {
			f.mu.Unlock()
			return toolError("operation_not_accessible"), nil
		}
		if name == "operation.cancel" {
			if !op.closed {
				op.CancelRequested = true
				if op.State == "pending" {
					f.finish(op, "cancelled", "cancelled", "none", "not_applicable", "cancelled_before_dispatch")
				} else {
					f.persist("cancel_requested", op, false)
				}
			}
			v := f.snapshot(op, false)
			f.mu.Unlock()
			return toolResult(v), nil
		}
		if name == "evidence.read" {
			if op.Evidence == "" {
				f.mu.Unlock()
				return toolError("evidence_not_retained"), nil
			}
			path := filepath.Join(f.workDir, op.Evidence+".bin")
			digest := op.EvidenceSHA
			f.mu.Unlock()
			b, err := os.ReadFile(path)
			if err != nil {
				return toolError("evidence_unavailable"), nil
			}
			return toolResult(map[string]any{"data_base64": base64.StdEncoding.EncodeToString(b), "content_sha256": digest}), nil
		}
		v := f.snapshot(op, false)
		f.mu.Unlock()
		return toolResult(v), nil
	}
	if !slices.Contains(c.Effects, "observe_target") {
		f.mu.Unlock()
		return toolError("effect_not_granted"), nil
	}
	if a.Key == "" || len(a.Key) > 64 || a.Version != "1" || len(a.Payload) > 256 || a.BudgetMs < 50 || a.BudgetMs > 5000 {
		f.mu.Unlock()
		return toolError("intent_invalid"), nil
	}
	key := scopeKey(c.Subject, c.Project, a.Key)
	mode := f.plans[key]
	if name == "fixture.unprotected" {
		f.mu.Unlock()
		return f.unprotected(ctx, c, a, mode)
	}
	intent := fingerprint(string(mustJSON([]any{"observe", "1", a.Project, a.Session, a.Context, a.Binding, a.Payload, a.BudgetMs})))
	if op := f.operations[key]; op != nil {
		if op.Intent != intent {
			f.mu.Unlock()
			return toolError("intent_conflict"), nil
		}
		v := f.snapshot(op, true)
		f.mu.Unlock()
		return toolResult(v), nil
	}
	if f.blocked[bindingKey(p.Project, p.Session)] {
		f.mu.Unlock()
		return toolError("binding_reconciliation_required"), nil
	}
	if len(f.operations) >= 64 {
		f.mu.Unlock()
		return toolError("operation_budget_exhausted"), nil
	}
	ref := fmt.Sprintf("op-%04d", len(f.operations)+1)
	op := &operation{Ref: ref, Attempt: ref + "-attempt-1", Key: a.Key, Subject: c.Subject, Project: c.Project, Session: p.Session, Context: c.Context, Grant: c.Grant, Intent: intent, State: "pending", Execution: "not_started", Semantic: "unknown", Effects: "none", Retention: "not_applicable", Deadline: time.Now().UTC().Add(time.Duration(a.BudgetMs) * time.Millisecond), gate: make(chan struct{}), done: make(chan struct{}), mode: mode}
	if err := f.persist("accepted", op, mode == "journal-fail"); err != nil {
		f.mu.Unlock()
		return toolError("intent_journal_unavailable"), nil
	}
	f.operations[key], f.refs[ref] = op, op
	f.workers++
	f.audit.write("intent_committed", map[string]any{"operation_ref": ref, "intent_sha256": intent, "token_sha256": req.Extra.TokenInfo.Extra["token_sha256"]})
	f.mu.Unlock()
	go f.work(op)
	if a.Wait {
		select {
		case <-op.done:
		case <-ctx.Done():
			f.mu.Lock()
			f.waitCancelled++
			f.mu.Unlock()
			f.audit.write("delivery_wait_cancelled", map[string]any{"operation_ref": ref})
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	v := f.snapshot(op, false)
	f.mu.Unlock()
	return toolResult(v), nil
}
func (f *fixture) callProvider(ctx context.Context, req providerRequest) (map[string]string, error) {
	r, err := http.NewRequestWithContext(ctx, "POST", f.provider.url, bytes.NewReader(mustJSON(req)))
	if err != nil {
		return nil, err
	}
	r.Header.Set("X-Fixture-Provider-Key", f.provider.secret)
	r.Close = true
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var data map[string]string
	if err := json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&data); err != nil {
		return nil, err
	}
	if res.StatusCode == 503 && data["execution"] == "not_started" {
		return data, nil
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("provider status %d", res.StatusCode)
	}
	return data, nil
}
func (f *fixture) work(op *operation) {
	defer func() { f.mu.Lock(); f.workers--; f.mu.Unlock() }()
	if op.mode == "hold-before" {
		timer := time.NewTimer(time.Until(op.Deadline))
		defer timer.Stop()
		select {
		case <-op.gate:
		case <-op.done:
			return
		case <-timer.C:
		}
	}
	f.mu.Lock()
	if op.closed {
		f.mu.Unlock()
		return
	}
	if op.CancelRequested {
		f.finish(op, "cancelled", "cancelled", "none", "not_applicable", "cancelled_before_dispatch")
		f.mu.Unlock()
		return
	}
	if !time.Now().Before(op.Deadline) {
		f.finish(op, "not_started", "cancelled", "none", "not_applicable", "deadline_before_dispatch")
		f.mu.Unlock()
		return
	}
	p := f.policies[op.Subject]
	if op.Grant != p.Grant || op.Context != p.Context {
		f.finish(op, "not_started", "denied", "none", "not_applicable", "authority_changed_before_dispatch")
		f.mu.Unlock()
		return
	}
	op.State = "running"
	op.Execution = "running"
	op.Effects = "unknown"
	if err := f.persist("dispatching", op, false); err != nil {
		f.finish(op, "not_started", "failure", "none", "not_applicable", "dispatch_journal_unavailable")
		f.mu.Unlock()
		return
	}
	f.audit.write("provider_dispatch", map[string]any{"operation_ref": op.Ref, "attempt_ref": op.Attempt})
	f.mu.Unlock()
	ctx, cancel := context.WithDeadline(context.Background(), op.Deadline)
	defer cancel()
	data, err := f.callProvider(ctx, providerRequest{op.Ref, op.Attempt, op.Subject, op.Project, op.Key, op.mode})
	f.mu.Lock()
	defer f.mu.Unlock()
	if err != nil {
		f.blocked[bindingKey(op.Project, op.Session)] = true
		f.finish(op, "unknown", "unknown", "unknown", "unknown", "provider_reply_unavailable")
		return
	}
	if data["execution"] == "not_started" {
		f.finish(op, "not_started", "unavailable", "none", "not_applicable", "provider_refused")
		return
	}
	op.Counter = data["counter"]
	b := []byte(data["record_text"])
	ref := "evidence-" + op.Ref
	path := filepath.Join(f.workDir, ref+".bin")
	if op.mode == "retention-fail" {
		path = filepath.Join(f.workDir, "denied/evidence.bin")
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		f.finish(op, "completed", "success", "confirmed", "failed", "evidence_retention_failed")
		return
	}
	op.Evidence = ref
	op.EvidenceSHA = fingerprint(string(b))
	f.finish(op, "completed", "success", "confirmed", "retained", "")
}
func (f *fixture) unprotected(ctx context.Context, c *claims, a arguments, mode string) (*mcp.CallToolResult, error) {
	data, err := f.callProvider(ctx, providerRequest{"raw-" + c.Subject + "-" + a.Key, "unprotected-attempt", c.Subject, c.Project, a.Key, mode})
	if err != nil {
		return nil, err
	}
	return toolResult(data), nil
}

func (f *fixture) handler() http.Handler {
	s := mcp.NewServer(&mcp.Implementation{Name: "urca-continuity-fixture", Version: "u034-1"}, &mcp.ServerOptions{SupportedProtocolVersions: []string{"2025-11-25"}, SetCacheable: func(_ context.Context, _ mcp.Request, c *mcp.Cacheable) { c.TTLMs = 0; c.CacheScope = "private" }})
	for _, name := range []string{"operation.observe", "operation.get", "operation.cancel", "evidence.read", "fixture.unprotected"} {
		s.AddTool(&mcp.Tool{Name: name, InputSchema: json.RawMessage(`{"type":"object"}`)}, f.handle)
	}
	sdk := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{JSONResponse: true, SessionTimeout: 60 * time.Second})
	proxy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(io.LimitReader(r.Body, 16385))
		if err != nil || len(b) > 16384 {
			http.Error(w, "body bound", 413)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
		var rpc struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				RequestID json.RawMessage `json:"requestId"`
				Name      string          `json:"name"`
				Arguments arguments       `json:"arguments"`
			} `json:"params"`
		}
		json.Unmarshal(b, &rpc)
		c := auth.TokenInfoFromContext(r.Context()).Extra["claims"].(*claims)
		key := scopeKey(c.Subject, c.Project, rpc.Params.Arguments.Key)
		f.mu.Lock()
		f.rpcRequests[rpc.Method]++
		if rpc.Method == "tools/call" {
			f.attempts[key+"|"+rpc.Params.Name]++
		}
		mode := f.plans[key]
		fault := false
		if (rpc.Params.Name == "operation.observe" || rpc.Params.Name == "fixture.unprotected") && (mode == "wire-pre503" || mode == "wire-post503" || mode == "wire-postdrop") && f.wireFaults[key] == 0 {
			f.wireFaults[key]++
			fault = true
		}
		f.mu.Unlock()
		f.audit.write("mcp_request_received", map[string]any{"method": rpc.Method, "id": rpc.ID, "cancelled_request_id": rpc.Params.RequestID, "tool": rpc.Params.Name, "client_key": rpc.Params.Arguments.Key, "session_sha256": fingerprint(r.Header.Get("Mcp-Session-Id")), "token_sha256": fingerprint(r.Header.Get("Authorization"))})
		if fault && mode == "wire-pre503" {
			f.audit.write("wire_refused_before_domain", map[string]any{"scope_key": key})
			http.Error(w, "fixture pre-dispatch refusal", 503)
			return
		}
		if !fault {
			sdk.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		sdk.ServeHTTP(rec, r)
		f.audit.write("wire_reply_suppressed", map[string]any{"scope_key": key, "mode": mode, "prepared_status": rec.Code})
		if mode == "wire-post503" {
			http.Error(w, "fixture result delivery unavailable", 503)
			return
		}
		h, ok := w.(http.Hijacker)
		if !ok {
			panic("HTTP/1 hijacker unavailable")
		}
		conn, _, e := h.Hijack()
		if e == nil {
			conn.Close()
		}
	})
	mux := http.NewServeMux()
	mux.Handle("/mcp", auth.RequireBearerToken(f.verify, nil)(proxy))
	mux.HandleFunc("/state", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"operations": len(f.operations), "workers": f.workers, "attempts": f.attempts, "rpc_requests": f.rpcRequests, "wire_faults": f.wireFaults, "quarantined_bindings": f.blocked, "wait_cancellations": f.waitCancelled, "provider": f.provider.snapshot(), "provisioned_bindings": len(f.policies)})
	})
	mux.HandleFunc("/control", func(w http.ResponseWriter, r *http.Request) {
		var v struct{ Action, Subject, Key, Mode, Grant, Context string }
		if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&v) != nil {
			http.Error(w, "invalid control", 400)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		p, ok := f.policies[v.Subject]
		if !ok {
			http.Error(w, "unknown subject", 400)
			return
		}
		key := scopeKey(v.Subject, p.Project, v.Key)
		switch v.Action {
		case "plan":
			f.plans[key] = v.Mode
		case "release":
			if op := f.operations[key]; op != nil {
				if !op.released {
					op.released = true
					close(op.gate)
				}
				f.provider.release(op.Ref)
			}
		case "grant":
			if v.Grant != "" {
				p.Grant = v.Grant
			}
			if v.Context != "" {
				p.Context = v.Context
			}
			f.policies[v.Subject] = p
		default:
			http.Error(w, "unknown action", 400)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"accepted": true})
	})
	return mux
}
func serve(work string) error {
	var m material
	if err := load(filepath.Join(work, "private.json"), &m); err != nil {
		return err
	}
	key, err := os.ReadFile(filepath.Join(work, "private-provider-key"))
	if err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(work, "audit.jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	audit := &eventLog{writer: log}
	p := newProvider(work, string(key), audit)
	f, err := newFixture(work, m, p, audit)
	if err != nil {
		return err
	}
	providerServer := &http.Server{Addr: "127.0.0.1:18730", Handler: http.HandlerFunc(p.handler), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	go providerServer.ListenAndServe()
	server := &http.Server{Addr: "127.0.0.1:18731", Handler: f.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, MaxHeaderBytes: 16384}
	return server.ListenAndServe()
}
