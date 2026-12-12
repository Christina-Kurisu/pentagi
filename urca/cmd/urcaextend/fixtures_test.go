package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"urca/contracts"
	"urca/internal/adapters/composition"
	mcpadapter "urca/internal/adapters/mcp"
	"urca/internal/adapters/sqlite"
	"urca/internal/application"
	"urca/internal/domain"
	"urca/internal/platform"
	"urca/internal/ports"
)

type nativePeer struct {
	calls   atomic.Int32
	block   chan struct{}
	entered chan struct{}
}

func (p *nativePeer) Qualification() ports.Qualification {
	return ports.Qualification{Reference: "qualification-peer", Available: true, Status: true, Modules: true, Effects: domain.Object{"observe_target": true, "mutate_provider_state_possible": true, "write_research_records": true, "access_provider_transport": true, "read_retained_evidence": true}, NativeIdentity: domain.Object{"verification": "unverified", "artifact_sha256": nil, "address_space_ref": "space-a"}}
}
func (p *nativePeer) Observe(ctx context.Context, r ports.Observation) (ports.Result, error) {
	p.calls.Add(1)
	if p.entered != nil {
		select {
		case p.entered <- struct{}{}:
		default:
		}
	}
	if p.block != nil {
		select {
		case <-ctx.Done():
			return ports.Result{Execution: "unknown", Effects: "unknown"}, ctx.Err()
		case <-p.block:
			return ports.Result{Execution: "unknown", Effects: "unknown"}, fmt.Errorf("lost reply after native dispatch")
		}
	}
	facts := domain.Object{"context": r.Context, "context_validity": "unchanged", "native_identity": domain.Object{"verification": "unverified", "process_id": "4242", "process_generation": nil, "debugger_generation": nil, "artifact_sha256": nil, "address_space_ref": "space-a", "verification_basis_ref": nil}, "source": domain.Object{"realization_ref": "fixture", "provider_ref": "fixture", "provider_version": "1.0.0", "adapter_version": "1.0.0", "capture_kind": "supplied_fixture"}}
	if r.Alias == "runtime_status_observe" {
		facts["state"] = "paused"
		facts["target_present"] = true
		facts["instruction_pointer"] = "0xffff800000001000"
	} else {
		facts["modules"] = []any{}
		facts["coverage"] = domain.Object{"scope": "selected_process", "completeness": "unknown", "omitted_count": nil}
	}
	return ports.Result{Facts: facts, Raw: []byte(`{"original":"native fixture receipt"}`), Execution: "completed", Effects: "occurred"}, nil
}

type fixture struct {
	root            string
	app             *application.App
	store           *sqlite.Store
	schema          *platform.Schemas
	inside, outside *nativePeer
	claims, other   domain.Object
	key             *rsa.PrivateKey
	sessions        []*sdk.ClientSession
	servers         []*httptest.Server
}

func load(t *testing.T, path string) domain.Object {
	t.Helper()
	raw, e := contracts.Files.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	v, e := domain.Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func setup(t *testing.T) *fixture {
	t.Helper()
	schema, e := platform.NewSchemas()
	if e != nil {
		t.Fatal(e)
	}
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	f := &fixture{root: filepath.Join(t.TempDir(), "state"), schema: schema, key: key, inside: &nativePeer{}, outside: &nativePeer{}}
	f.open(t)
	registry := domain.Map(load(t, "v0/fixtures/context-registry.json"), "baseline")
	records := domain.Map(registry, "registry")
	for _, entry := range []struct{ table, kind string }{{"projects", "project"}, {"artifacts", "artifact"}, {"targets", "target"}, {"executions", "execution_context"}, {"sessions", "research_session"}} {
		for _, row := range domain.Map(records, entry.table) {
			f.manage(t, "put_"+entry.kind, nil, row.(domain.Object))
		}
	}
	f.manage(t, "put_coordination_policy", nil, domain.Map(registry, "coordination_policy"))
	resource := domain.Copy(domain.Map(domain.Map(records, "resources"), "resource-a"))
	f.manage(t, "put_resource", nil, resource)
	resource["resource_ref"] = "resource-b"
	f.manage(t, "put_resource", nil, resource)
	session := domain.Copy(domain.Map(domain.Map(records, "sessions"), "session-a"))
	session["research_session_ref"] = "session-b"
	f.manage(t, "put_research_session", nil, session)
	binding := domain.Copy(domain.Map(domain.Map(records, "bindings"), "binding-a"))
	binding["realization_ref"] = "mixed"
	binding["qualification_ref"] = "qualification-mixed-v1"
	f.manage(t, "put_provider_binding", nil, binding)
	binding["provider_binding_ref"] = "binding-b"
	binding["research_session_ref"] = "session-b"
	binding["resource_ref"] = "resource-b"
	binding["realization_ref"] = "external"
	binding["qualification_ref"] = "qualification-peer"
	f.manage(t, "put_provider_binding", nil, binding)
	authority := domain.Map(load(t, "v0/fixtures/authority-registry.json"), "authority")
	public := domain.Copy(domain.Map(authority, "key"))
	domain.Map(public, "jwk")["n"] = base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	f.manage(t, "put_public_key", nil, public)
	principal := domain.Copy(domain.Map(authority, "principal"))
	grant := domain.Copy(domain.Map(authority, "grant"))
	f.claims = domain.Copy(domain.Map(authority, "claims"))
	f.manage(t, "put_principal", nil, principal)
	f.manage(t, "put_grant", nil, grant)
	principal["sub"] = "principal-b"
	f.manage(t, "put_principal", nil, principal)
	f.other = domain.Copy(f.claims)
	f.other["sub"] = "principal-b"
	f.other["grant_ref"] = "grant-b"
	scope := domain.Map(f.other, "scope")
	live := domain.Map(scope, "live")
	domain.Map(live, "context")["research_session_ref"] = "session-b"
	domain.Map(live, "context")["provider_binding_ref"] = "binding-b"
	live["resource_ref"] = "resource-b"
	grant["sub"] = "principal-b"
	grant["grant_ref"] = "grant-b"
	grant["scope"] = scope
	f.manage(t, "put_grant", nil, grant)
	t.Cleanup(func() { f.close(); f.store.Close() })
	return f
}
func (f *fixture) open(t *testing.T) {
	t.Helper()
	store, e := sqlite.Open(f.root)
	if e != nil {
		t.Fatal(e)
	}
	f.store = store
	diag := filepath.Join(f.root, "composition-"+fmt.Sprint(time.Now().UnixNano()))
	mixed, e := composition.New(composition.Contributor{Name: "internal", Provider: f.inside}, composition.Contributor{Name: "external", Provider: f.outside}, diag, f.schema)
	if e != nil {
		t.Fatal(e)
	}
	f.app, e = application.New(store, f.schema, map[string]ports.Provider{"mixed": mixed, "external": f.outside}, "installation-a")
	if e != nil {
		t.Fatal(e)
	}
	f.app.Signature = platform.VerifySignature
}
func (f *fixture) close() {
	for _, session := range f.sessions {
		session.Close()
	}
	f.sessions = nil
	for _, server := range f.servers {
		server.Close()
	}
	f.servers = nil
	f.app.Close()
}
func (f *fixture) manage(t *testing.T, action string, revision any, record domain.Object) {
	t.Helper()
	if _, e := f.app.Manage(context.Background(), domain.Object{"protocol": "urca-management-v1", "request_ref": "u6-fixture", "command": domain.Object{"action": action, "expected_revision": revision, "record": record}}); e != nil {
		t.Fatal(e)
	}
}
func (f *fixture) client(t *testing.T, claims domain.Object) *sdk.ClientSession {
	t.Helper()
	claims = domain.Copy(claims)
	now := time.Now().Unix()
	claims["iat"] = now - 1
	claims["nbf"] = now - 1
	claims["exp"] = now + 180
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims(claims))
	token.Header["kid"] = "key-a"
	signed, e := token.SignedString(f.key)
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(mcpadapter.New(f.app))
	f.servers = append(f.servers, server)
	session, e := sdk.NewClient(&sdk.Implementation{Name: "u6-fixture", Version: "1"}, nil).Connect(context.Background(), &sdk.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: &http.Client{Transport: authTransport{token: signed}}, DisableStandaloneSSE: true, MaxRetries: -1}, &sdk.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		t.Fatal(e)
	}
	f.sessions = append(f.sessions, session)
	return session
}

type authTransport struct{ token string }

func (a authTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header = r.Header.Clone()
	r.Header.Set("Authorization", "Bearer "+a.token)
	return http.DefaultTransport.RoundTrip(r)
}
func call(t *testing.T, c *sdk.ClientSession, name string, args domain.Object) (domain.Object, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	r, e := c.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
	if e != nil {
		t.Fatal(e)
	}
	value, e := domain.Decode([]byte(r.Content[0].(*sdk.TextContent).Text))
	if e != nil {
		t.Fatal(e)
	}
	return value, r.IsError
}
func request(t *testing.T, claims domain.Object, key string) domain.Object {
	t.Helper()
	catalog := load(t, "v0/catalog-u2.json")
	var identity domain.Object
	for _, v := range catalog["capabilities"].([]any) {
		entry := v.(domain.Object)
		if entry["alias"] == "runtime_status_observe" {
			identity = domain.Object{}
			for _, k := range []string{"capability_id", "alias", "contract_version", "schema_sha256"} {
				identity[k] = entry[k]
			}
		}
	}
	return domain.Object{"capability": identity, "intent_codec": "urca-intent-v1", "client_operation_key": key, "context": domain.Copy(domain.Map(domain.Map(claims, "scope"), "live"))["context"], "delivery": domain.Object{"wait_ms": 0}}
}
func terminal(t *testing.T, c *sdk.ClientSession, key string) domain.Object {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		op, e := call(t, c, "operation_get", domain.Object{"context": domain.Object{"project_ref": "project-a"}, "selector": domain.Object{"client_operation_key": key}})
		if e {
			t.Fatal(op)
		}
		if op["phase"] == "terminal" {
			return op
		}
		select {
		case <-deadline:
			t.Fatal("operation did not reach terminal state")
		case <-time.After(5 * time.Millisecond):
		}
	}
}
