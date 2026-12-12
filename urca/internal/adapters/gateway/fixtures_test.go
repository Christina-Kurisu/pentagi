package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"urca/contracts"
	mcpadapter "urca/internal/adapters/mcp"
	"urca/internal/adapters/providers"
	"urca/internal/adapters/sqlite"
	"urca/internal/application"
	"urca/internal/domain"
	"urca/internal/platform"
	"urca/internal/ports"
)

type fixture struct {
	A        *application.App
	Store    *sqlite.Store
	Schemas  *platform.Schemas
	One, Two *providers.Fixture
	Key      *rsa.PrivateKey
	Claims   domain.Object
	P        application.Principal
	Dir      string
}

func load(t *testing.T, path string) domain.Object {
	t.Helper()
	b, e := contracts.Files.ReadFile("v0/" + path)
	if e != nil {
		t.Fatal(e)
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.UseNumber()
	var value domain.Object
	if e = decoder.Decode(&value); e != nil {
		t.Fatal(e)
	}
	return value
}
func setup(t *testing.T) *fixture {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	store, e := sqlite.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	schemas, e := platform.NewSchemas()
	if e != nil {
		t.Fatal(e)
	}
	one, two := &providers.Fixture{Kind: "fixture-a"}, &providers.Fixture{Kind: "fixture-b"}
	a, e := application.New(store, schemas, map[string]ports.Provider{"fixture-a": one, "fixture-b": two}, "installation-a")
	if e != nil {
		t.Fatal(e)
	}
	a.Signature = platform.VerifySignature
	f := &fixture{A: a, Store: store, Schemas: schemas, One: one, Two: two, Dir: dir}
	t.Cleanup(func() { a.Close(); store.Close() })
	registry := domain.Map(load(t, "fixtures/context-registry.json"), "baseline")
	for _, entry := range []struct{ table, kind string }{{"projects", "project"}, {"artifacts", "artifact"}, {"targets", "target"}, {"executions", "execution_context"}, {"sessions", "research_session"}} {
		for _, value := range domain.Map(domain.Map(registry, "registry"), entry.table) {
			f.manage(t, "put_"+entry.kind, nil, value.(domain.Object))
		}
	}
	f.manage(t, "put_coordination_policy", nil, domain.Map(registry, "coordination_policy"))
	for _, entry := range []struct{ table, kind string }{{"resources", "resource"}, {"bindings", "provider_binding"}} {
		for _, value := range domain.Map(domain.Map(registry, "registry"), entry.table) {
			f.manage(t, "put_"+entry.kind, nil, value.(domain.Object))
		}
	}
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	f.Key = key
	auth := domain.Map(load(t, "fixtures/authority-registry.json"), "authority")
	public := domain.Copy(domain.Map(auth, "key"))
	domain.Map(public, "jwk")["n"] = base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	f.manage(t, "put_public_key", nil, public)
	f.manage(t, "put_principal", nil, domain.Map(auth, "principal"))
	f.manage(t, "put_grant", nil, domain.Map(auth, "grant"))
	f.Claims = domain.Copy(domain.Map(auth, "claims"))
	now := time.Now().Unix()
	f.Claims["iat"] = json.Number(strconv64(now - 1))
	f.Claims["nbf"] = json.Number(strconv64(now - 1))
	f.Claims["exp"] = json.Number(strconv64(now + 240))
	f.P = f.authenticate(t, f.Claims)
	return f
}
func strconv64(n int64) string { return strconv.FormatInt(n, 10) }
func (f *fixture) manage(t *testing.T, action string, expected any, value domain.Object) domain.Object {
	t.Helper()
	result, e := f.A.Manage(context.Background(), domain.Object{"protocol": "urca-management-v1", "request_ref": "test-command", "command": domain.Object{"action": action, "expected_revision": expected, "record": value}})
	if e != nil {
		t.Fatalf("%s: %v", action, e)
	}
	return result
}
func (f *fixture) token(t *testing.T, claims domain.Object) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims(claims))
	token.Header["kid"] = "key-a"
	s, e := token.SignedString(f.Key)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func (f *fixture) authenticate(t *testing.T, claims domain.Object) application.Principal {
	t.Helper()
	var p application.Principal
	e := f.Store.Update(context.Background(), func(tx ports.Tx) error { var err error; p, err = f.A.Authenticate(tx, f.token(t, claims)); return err })
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func (f *fixture) request(t *testing.T, alias, key string) domain.Object {
	t.Helper()
	vectors := load(t, "fixtures/intent-vectors.json")
	index := 0
	if alias == "runtime_modules_observe" {
		index = 1
	}
	request := domain.Copy(domain.Map(vectors["codec_vectors"].([]any)[index].(domain.Object), "request"))
	catalog := load(t, "catalog.json")
	for _, v := range catalog["capabilities"].([]any) {
		item := v.(domain.Object)
		if item["alias"] == alias {
			identity := domain.Object{}
			for _, k := range []string{"capability_id", "alias", "contract_version", "schema_sha256"} {
				identity[k] = item[k]
			}
			request["capability"] = identity
		}
	}
	request["client_operation_key"] = key
	return request
}
func (f *fixture) get(t *testing.T, p application.Principal, ref string) domain.Object {
	t.Helper()
	op, e := f.A.Get(context.Background(), p, domain.Object{"context": domain.Object{"project_ref": "project-a"}, "selector": domain.Object{"operation_ref": ref}}, false)
	if e != nil {
		t.Fatal(e)
	}
	return op
}
func (f *fixture) terminal(t *testing.T, ref string) domain.Object {
	t.Helper()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		op := f.get(t, f.P, ref)
		if op["phase"] == "terminal" {
			return op
		}
		select {
		case <-timer.C:
			t.Fatal("operation failed to terminate")
		case <-tick.C:
		}
	}
}

func realGateway(t *testing.T, f *fixture, timeout string) (string, func(), func()) {
	t.Helper()
	binary := os.Getenv("URCA_U3_GATEWAY_BINARY")
	if binary == "" {
		t.Skip("actual pinned gateway requires URCA_U3_GATEWAY_BINARY")
	}
	server := httptest.NewServer(mcpadapter.New(f.A))
	t.Cleanup(server.Close)
	endpoint, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(endpoint.Port())
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	gatewayPort := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	dir := t.TempDir()
	raw, e := os.ReadFile("../../../../integrations/urca/gateway/gateway.json")
	if e != nil {
		t.Fatal(e)
	}
	var config domain.Object
	json.Unmarshal(raw, &config)
	domain.Map(domain.Map(config, "gateways"), "urca")["port"] = gatewayPort
	route := config["routes"].([]any)[0].(map[string]any)
	policies := domain.Map(route, "policies")
	for key := range domain.Map(policies, "timeout") {
		domain.Map(policies, "timeout")[key] = timeout
	}
	jwks := filepath.Join(dir, "jwks.json")
	public := domain.Map(domain.Map(load(t, "fixtures/authority-registry.json"), "authority"), "key")["jwk"].(domain.Object)
	public["n"] = base64.RawURLEncoding.EncodeToString(f.Key.N.Bytes())
	if e = os.WriteFile(jwks, domain.JSON(domain.Object{"keys": []any{public}}), 0600); e != nil {
		t.Fatal(e)
	}
	domain.Map(domain.Map(policies, "jwtAuth"), "jwks")["file"] = jwks
	target := domain.Map(route["backends"].([]any)[0].(map[string]any), "mcp")["targets"].([]any)[0].(map[string]any)
	domain.Map(target, "mcp")["port"] = port
	path := filepath.Join(dir, "gateway.json")
	if e = os.WriteFile(path, domain.JSON(config), 0600); e != nil {
		t.Fatal(e)
	}
	var command *exec.Cmd
	var done chan error
	stopped := true
	stop := func() {
		if stopped {
			return
		}
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGTERM)
		select {
		case <-done:
			stopped = true
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
			select {
			case <-done:
				stopped = true
			case <-time.After(5 * time.Second):
				t.Error("gateway process did not stop")
			}
		}
	}
	log := &bytes.Buffer{}
	start := func() {
		command = exec.Command(binary, "-f", path)
		command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "SESSION_KEY=" + strings.Repeat("ab", 32)}
		command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		command.Stdout = log
		command.Stderr = log
		done = make(chan error, 1)
		if e = command.Start(); e != nil {
			t.Fatal(e)
		}
		stopped = false
		go func() { done <- command.Wait() }()
		deadline := time.NewTimer(10 * time.Second)
		defer deadline.Stop()
		for {
			conn, e := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", gatewayPort), 50*time.Millisecond)
			if e == nil {
				conn.Close()
				return
			}
			select {
			case e := <-done:
				stopped = true
				t.Fatalf("gateway startup: %v %s", e, log.String())
			case <-deadline.C:
				t.Fatal("gateway readiness timed out")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	t.Cleanup(stop)
	start()
	ingress, e := New(f.A, fmt.Sprintf("http://127.0.0.1:%d/mcp", gatewayPort))
	if e != nil {
		t.Fatal(e)
	}
	edge := httptest.NewServer(ingress)
	t.Cleanup(edge.Close)
	return edge.URL, stop, start
}

func gatewayRPC(t *testing.T, endpoint, token, sid, method string, params any, timeout time.Duration) (int, domain.Object, string, error) {
	t.Helper()
	body := domain.JSON(domain.Object{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	r, e := http.NewRequest("POST", endpoint+"/mcp", bytes.NewReader(body))
	if e != nil {
		return 0, nil, "", e
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	if sid != "" {
		r.Header.Set("Mcp-Session-Id", sid)
		r.Header.Set("Mcp-Protocol-Version", "2025-11-25")
	}
	response, e := (&http.Client{Timeout: timeout}).Do(r)
	if e != nil {
		return 0, nil, "", e
	}
	defer response.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(response.Body, 65537))
	if e != nil {
		return response.StatusCode, nil, "", e
	}
	decoded, e := domain.Strict(raw, 65536)
	if e != nil {
		return response.StatusCode, nil, "", e
	}
	return response.StatusCode, decoded.(domain.Object), response.Header.Get("Mcp-Session-Id"), nil
}
func gatewayConnect(t *testing.T, endpoint, token string) string {
	t.Helper()
	code, _, sid, e := gatewayRPC(t, endpoint, token, "", "initialize", domain.Object{"protocolVersion": "2025-11-25", "capabilities": domain.Object{}, "clientInfo": domain.Object{"name": "u3-continuity", "version": "1"}}, 5*time.Second)
	if e != nil || code != 200 || sid == "" {
		t.Fatal("initialize", code, e)
	}
	return sid
}
func gatewayCall(t *testing.T, endpoint, token, sid, alias string, args domain.Object) (domain.Object, bool) {
	t.Helper()
	code, value, _, e := gatewayRPC(t, endpoint, token, sid, "tools/call", domain.Object{"name": alias, "arguments": args}, 5*time.Second)
	if e != nil || code != 200 {
		t.Fatal("call", code, e, value)
	}
	result := domain.Map(value, "result")
	rows, ok := result["content"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatal(result)
	}
	raw := domain.Text(rows[0].(domain.Object), "text")
	decoded, e := domain.Strict([]byte(raw), 65536)
	if e != nil {
		t.Fatal(e)
	}
	return decoded.(domain.Object), result["isError"] == true
}
