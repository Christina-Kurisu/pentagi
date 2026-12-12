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
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type policy struct{ Project, Session, Context, Grant string }
type record struct{ Subject, Project, Context, Operation, Evidence, Bytes string }
type arguments struct {
	Project   string `json:"project_ref"`
	Session   string `json:"research_session_ref"`
	Context   string `json:"context_revision"`
	Binding   string `json:"binding_revision"`
	Evidence  string `json:"evidence_ref,omitempty"`
	Operation string `json:"operation_ref,omitempty"`
}

type fixture struct {
	mu                  sync.Mutex
	key                 *rsa.PublicKey
	policies            map[string]policy
	records             map[string]record
	observations        int
	dispatches          map[string]int
	requests            map[string]int
	serverConstructions map[string]int
	audit               io.Writer
}

func newFixture(m material, audit io.Writer) (*fixture, error) {
	key, err := m.key()
	if err != nil {
		return nil, err
	}
	return &fixture{key: &key.PublicKey, policies: map[string]policy{"alice": {"project-a", "research-a", "1", "1"}, "bob": {"project-b", "research-b", "1", "1"}}, records: map[string]record{}, dispatches: map[string]int{}, requests: map[string]int{}, serverConstructions: map[string]int{}, audit: audit}, nil
}

func (f *fixture) log(v any) {
	if err := json.NewEncoder(f.audit).Encode(v); err != nil {
		panic(err)
	}
}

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
		f.log(map[string]any{"event": "authority_denied", "subject": c.Subject, "project": c.Project, "context": c.Context, "grant": c.Grant, "token_sha256": fingerprint(token)})
		return nil, fmt.Errorf("%w: current_authority_mismatch", auth.ErrInvalidToken)
	}
	return &auth.TokenInfo{UserID: c.Issuer + "|" + c.Subject + "|" + c.Project + "|" + c.Context + "|" + c.Grant, Expiration: c.ExpiresAt.Time, Extra: map[string]any{"claims": c, "token_sha256": fingerprint(token)}}, nil
}

func toolError(code string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: code}}, StructuredContent: map[string]any{"code": code, "execution": "not_started", "effects": "none"}}
}
func toolResult(v any) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(mustJSON(v))}}, StructuredContent: v}
}

func (f *fixture) handle(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return toolError("verified_authority_missing"), nil
	}
	c := req.Extra.TokenInfo.Extra["claims"].(*claims)
	var a arguments
	d := json.NewDecoder(bytes.NewReader(req.Params.Arguments))
	d.DisallowUnknownFields()
	if err := d.Decode(&a); err != nil {
		return toolError("arguments_invalid"), nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.policies[c.Subject]
	if c.Grant != p.Grant || c.Context != p.Context || c.Project != p.Project || a.Project != p.Project || a.Session != p.Session || a.Context != p.Context || a.Binding != "1" {
		return toolError("context_or_authority_mismatch"), nil
	}
	name := req.Params.Name
	if name == "status.observe" && !slices.Contains(c.Effects, "observe_target") {
		return toolError("effect_not_granted"), nil
	}
	if (name == "evidence.read" || name == "operation.get") && !slices.Contains(c.Effects, "read_retained_evidence") {
		return toolError("effect_not_granted"), nil
	}
	if (name == "alice.only" && c.Subject != "alice") || (name == "bob.only" && c.Subject != "bob") {
		return toolError("tool_not_granted"), nil
	}
	if name == "evidence.read" || name == "operation.get" {
		key := a.Evidence
		if name == "operation.get" {
			key = a.Operation
		}
		r, ok := f.records[key]
		if !ok || r.Subject != c.Subject || r.Project != c.Project || r.Context != c.Context {
			return toolError("record_not_accessible"), nil
		}
		f.dispatches[name]++
		if name == "operation.get" {
			return toolResult(map[string]any{"operation_ref": r.Operation, "execution": "completed", "retention": "retained", "principal": r.Subject, "context_revision": r.Context}), nil
		}
		return toolResult(map[string]any{"evidence_ref": r.Evidence, "data_base64": base64.StdEncoding.EncodeToString([]byte(r.Bytes)), "principal": r.Subject, "context_revision": r.Context}), nil
	}
	f.dispatches[name]++
	if name != "status.observe" {
		return toolResult(map[string]any{"principal": c.Subject, "project_ref": c.Project}), nil
	}
	f.observations++
	r := record{Subject: c.Subject, Project: c.Project, Context: c.Context, Operation: fmt.Sprintf("op-%s-%d", c.Subject, f.observations), Evidence: fmt.Sprintf("evidence-%s-%d", c.Subject, f.observations), Bytes: fmt.Sprintf("synthetic:%s:%s:%d", c.Subject, c.Context, f.observations)}
	f.records[r.Evidence], f.records[r.Operation] = r, r
	f.log(map[string]any{"event": "observation", "principal": c.Subject, "project": c.Project, "context": c.Context, "grant": c.Grant, "operation": r.Operation, "token_sha256": req.Extra.TokenInfo.Extra["token_sha256"], "observation_count": f.observations})
	return toolResult(map[string]any{"principal": c.Subject, "project_ref": c.Project, "research_session_ref": p.Session, "context_revision": c.Context, "operation_ref": r.Operation, "evidence_ref": r.Evidence, "execution": "completed", "retention": "retained", "native_identity": "synthetic_unverified"}), nil
}

func (f *fixture) server(r *http.Request) *mcp.Server {
	ti := auth.TokenInfoFromContext(r.Context())
	if ti == nil {
		return nil
	}
	c := ti.Extra["claims"].(*claims)
	f.mu.Lock()
	f.serverConstructions[c.Subject]++
	f.mu.Unlock()
	s := mcp.NewServer(&mcp.Implementation{Name: "urca-authority-fixture", Version: "u033-1"}, &mcp.ServerOptions{SupportedProtocolVersions: []string{"2025-11-25"}, SetCacheable: func(_ context.Context, _ mcp.Request, cache *mcp.Cacheable) {
		cache.TTLMs = 0
		cache.CacheScope = "private"
	}})
	for _, name := range []string{"status.observe", "evidence.read", "operation.get", c.Subject + ".only"} {
		s.AddTool(&mcp.Tool{Name: name, Description: fmt.Sprintf("Synthetic catalog: principal=%s project=%s context=%s grant=%s", c.Subject, c.Project, c.Context, c.Grant), InputSchema: json.RawMessage(`{"type":"object"}`)}, f.handle)
	}
	return s
}

func (f *fixture) handler() http.Handler {
	h := auth.RequireBearerToken(f.verify, nil)(mcp.NewStreamableHTTPHandler(f.server, &mcp.StreamableHTTPOptions{JSONResponse: true, SessionTimeout: 45 * time.Second}))
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(io.LimitReader(r.Body, 16385))
		if err != nil || len(b) > 16384 {
			http.Error(w, "request_bound", 413)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
		var rpc struct {
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		json.Unmarshal(b, &rpc)
		f.mu.Lock()
		f.requests[rpc.Method]++
		f.log(map[string]any{"event": "http_request", "method": r.Method, "rpc_method": rpc.Method, "tool": rpc.Params.Name, "token_sha256": fingerprint(r.Header.Get("Authorization")), "asserted_subject": r.Header.Get("X-Pentagi-Subject")})
		f.mu.Unlock()
		h.ServeHTTP(w, r)
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"observations": f.observations, "dispatches": f.dispatches, "requests": f.requests, "server_instances": f.serverConstructions, "policies": f.policies, "record_keys": len(f.records), "provisioned_research_contexts": len(f.policies)})
	})
	mux.HandleFunc("/control", func(w http.ResponseWriter, r *http.Request) {
		var change struct{ Subject, Grant, Context string }
		if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&change) != nil {
			http.Error(w, "invalid control", 400)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		p, ok := f.policies[change.Subject]
		if !ok {
			http.Error(w, "unknown subject", 400)
			return
		}
		if change.Grant != "" {
			p.Grant = change.Grant
		}
		if change.Context != "" {
			p.Context = change.Context
		}
		f.policies[change.Subject] = p
		json.NewEncoder(w).Encode(p)
	})
	return mux
}

func serve(work string) error {
	var m material
	if err := load(filepath.Join(work, "private.json"), &m); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(work, "fixture.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	f, err := newFixture(m, file)
	if err != nil {
		return err
	}
	s := &http.Server{Addr: "127.0.0.1:18731", Handler: f.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, MaxHeaderBytes: 16384}
	return s.ListenAndServe()
}
