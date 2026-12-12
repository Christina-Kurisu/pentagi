package application_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"urca/contracts"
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
