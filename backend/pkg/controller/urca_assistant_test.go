package controller

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/urca"
)

type urcaAssistantDB struct{ database.Querier }

func (q *urcaAssistantDB) GetUser(ctx context.Context, id int64) (database.GetUserRow, error) {
	if e := ctx.Err(); e != nil {
		return database.GetUserRow{}, e
	}
	return database.GetUserRow{ID: 7, Status: "active", Privileges: []string{"flows.view", "flows.edit"}}, nil
}
func (q *urcaAssistantDB) GetUserFlow(ctx context.Context, p database.GetUserFlowParams) (database.Flow, error) {
	if e := ctx.Err(); e != nil {
		return database.Flow{}, e
	}
	return database.Flow{ID: 41, UserID: 7, Model: "local-model", ModelProviderName: "custom", ModelProviderType: "custom"}, nil
}
func TestURCAAssistant_NewURCAAssistant_RetainsHistoryWhenModelCannotOpen(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	store, e := urca.OpenStore(state)
	if e != nil {
		t.Fatal(e)
	}
	owner := urca.Owner{Tenant: "test", User: 7, Flow: 41}
	c := urca.Conversation{ID: "retained", Owner: owner, Revision: "1", Binding: "previous", Turns: []urca.Turn{{ID: "turn", State: "completed", Answer: "Retained answer evidence-42"}}}
	if e = store.Create(context.Background(), c); e != nil {
		t.Fatal(e)
	}
	store.Close()
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	keyPath := filepath.Join(root, "issuer.pem")
	os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0600)
	model := filepath.Join(root, "model.json")
	os.WriteFile(model, []byte(`{}`), 0600)
	path := filepath.Join(root, "host.json")
	raw, _ := json.Marshal(urca.Config{Version: 1, Role: "assistant", Owner: owner, StateDirectory: state, ModelBindingFile: model, AllowModelResults: true, Gateway: "http://127.0.0.1:18740/mcp", IssuerKeyFile: keyPath, Kid: "key-u5", ExpectedReturnedModel: "served-model", Claims: urca.Object{"iss": "urn:issuer:u5", "aud": "urn:domain:u5", "sub": "pentagi:test:user:7", "grant_ref": "grant-1", "grant_revision": "4", "scope": urca.Object{"project_ref": "project-41", "operator_sink_ref": "sink-1", "live": urca.Object{"context": urca.Object{"project_ref": "project-41", "target_ref": "target-1", "execution_context_ref": "execution-1", "research_session_ref": "session-1", "provider_binding_ref": "binding-1", "context_revision": "1", "binding_revision": "1"}}}}})
	os.WriteFile(path, raw, 0600)
	data := filepath.Join(root, "data")
	static := filepath.Join(root, "fe")
	os.Mkdir(data, 0755)
	os.Mkdir(static, 0755)
	t.Setenv("URCA_ASSISTANT_CONFIG", path)
	assistant := NewURCAAssistant(&urcaAssistantDB{}, &config.Config{TenantID: "test", DataDir: data, StaticDir: static})
	defer assistant.Close()
	if assistant.Runtime == nil || assistant.Ready || !assistant.Runtime.ReadOnly {
		t.Fatal("unavailable model did not provide a read-only history host")
	}
	got, e := assistant.Runtime.Read(context.Background(), owner, "retained")
	if e != nil || got.Turns[0].Answer != "Retained answer evidence-42" {
		t.Fatalf("retained answer unavailable: %+v %v", got, e)
	}
	if _, e = assistant.Runtime.Submit(context.Background(), owner, "retained", urca.Submit{Key: "do-not-run", ExpectedRevision: got.Revision, Message: "observe"}); !errors.Is(e, urca.ErrUnavailable) {
		t.Fatalf("unavailable model accepted work: %v", e)
	}
	owner.User = 8
	if _, e = assistant.Runtime.Read(context.Background(), owner, "retained"); !errors.Is(e, urca.ErrDenied) {
		t.Fatalf("foreign owner read fallback history: %v", e)
	}
}
