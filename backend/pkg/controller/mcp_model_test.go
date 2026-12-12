package controller

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pentagi/internal/mcptest"
	"pentagi/pkg/database"
	"pentagi/pkg/providers/localmodel"
)

func modelRuntimeFixture(t *testing.T) (mcpRuntimeRig, *localmodel.Binding, string, func() []byte) {
	t.Helper()
	rig := newMCPRuntimeRig(t, mcptest.Options{Result: "disclosure"})
	var mu sync.Mutex
	var requests [][]byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/models" {
			w.Write([]byte(`{"data":[{"id":"served-model"}]}`))
			return
		}
		var body struct {
			Messages []struct{ Role, Content string }
			Tools    []struct{ Function struct{ Name string } }
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if json.Unmarshal(raw, &body) != nil {
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		requests = append(requests, raw)
		mu.Unlock()
		message := map[string]any{"role": "assistant"}
		finish := "tool_calls"
		if len(body.Messages) > 0 && body.Messages[len(body.Messages)-1].Role == "tool" {
			message["content"] = body.Messages[len(body.Messages)-1].Content
			finish = "stop"
		} else {
			if len(body.Tools) != 1 {
				w.WriteHeader(400)
				return
			}
			args := `{"fixture_id":"synthetic-x64-001"}`
			if body.Tools[0].Function.Name == "probe_read_value" {
				args = `{"key":"sample"}`
			}
			message["tool_calls"] = []any{map[string]any{"id": "selected-call", "type": "function", "function": map[string]any{"name": body.Tools[0].Function.Name, "arguments": args}}}
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message, "finish_reason": finish}}})
	}))
	t.Cleanup(server.Close)
	dir := t.TempDir()
	token := filepath.Join(dir, "token")
	proof := filepath.Join(dir, "proof.json")
	path := filepath.Join(dir, "model.json")
	if err := os.WriteFile(token, []byte("fixture-key"), 0600); err != nil {
		t.Fatal(err)
	}
	connection, err := localmodel.Open(context.Background(), localmodel.Config{Endpoint: server.URL + "/v1", Model: "local-model", Credential: "fixture-key", CredentialReference: token, PreserveReasoning: true, Timeout: 5 * time.Second, MaxTokens: 512})
	if err != nil {
		t.Fatal(err)
	}
	report, err := connection.Probe(context.Background())
	connection.Close()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(report)
	if err := os.WriteFile(proof, raw, 0600); err != nil {
		t.Fatal(err)
	}
	spec := localmodel.BindingConfig{Version: 1, Owner: localmodel.BindingScope{TenantID: "lab", UserID: 7, FlowID: 41, Provider: "custom"}, Endpoint: server.URL + "/v1", Model: "local-model", CredentialFile: token, QualificationFile: proof, PreserveReasoning: true, TimeoutSeconds: 5, MaxOutputTokens: 512}
	raw, _ = json.Marshal(spec)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	binding, err := localmodel.LoadBinding(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(binding.Close)
	rig.db.flow = &database.Flow{ID: 41, UserID: 7, ModelProviderName: "custom", ModelProviderType: database.ProviderTypeCustom, Model: "local-model"}
	fc := &flowController{db: rig.db, cfg: rig.runtime.cfg, subs: rig.runtime.subs}
	WithMCPDeployment(rig.deployment, binding)(fc)
	rig.runtime = fc.mcp
	return rig, binding, path, func() []byte {
		mu.Lock()
		defer mu.Unlock()
		return []byte(strings.Join(func() []string {
			var s []string
			for _, r := range requests {
				s = append(s, string(r))
			}
			return s
		}(), "\n"))
	}
}

func TestMCPModel_State_ReportsQualifiedProviderAndPlansWithoutNativeResults(t *testing.T) {
	rig, binding, _, transcript := modelRuntimeFixture(t)
	state, err := rig.runtime.State(context.Background(), 7, 41)
	if err != nil || state.Model == nil || state.Model.Status != "ready" || state.Model.RequestedModel != "local-model" || state.Model.BindingRevision != binding.Revision() || state.Model.ResultReasoning {
		t.Fatalf("state=%+v err=%v", state.Model, err)
	}
	reply, err := rig.runtime.WebRequest(context.Background(), 7, 41, MCPWebRequest{MCPAction: rig.action, InstanceID: "mock-instance-001", ModelBinding: binding.Revision(), Mode: "chat", Message: "Show fixture metadata"})
	if err != nil || !reply.ResultRetained || rig.server.Snapshot().Counters.Started != 1 {
		t.Fatalf("reply=%+v err=%v", reply, err)
	}
	if strings.Contains(string(transcript()), "MCP_PRIVATE_RESULT_") {
		t.Fatal("native result reached the planning model")
	}
}

func TestMCPModel_WebRequest_RejectsChangedOrUnconfiguredModelBeforePlanning(t *testing.T) {
	for _, change := range []string{"missing revision", "old revision", "selection", "snapshot", "disabled"} {
		t.Run(change, func(t *testing.T) {
			rig, binding, path, transcript := modelRuntimeFixture(t)
			revision := binding.Revision()
			switch change {
			case "missing revision":
				revision = ""
			case "old revision":
				revision = "old-binding"
			case "selection":
				rig.db.mu.Lock()
				rig.db.flow.Model = "other-model"
				rig.db.mu.Unlock()
			case "snapshot":
				if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
					t.Fatal(err)
				}
			case "disabled":
				rig.runtime.localModel = nil
			}
			before := string(transcript())
			_, err := rig.runtime.WebRequest(context.Background(), 7, 41, MCPWebRequest{MCPAction: rig.action, InstanceID: "mock-instance-001", ModelBinding: revision, Mode: "chat", Message: "Show metadata"})
			if !errors.Is(err, ErrMCPDenied) && !errors.Is(err, ErrMCPNotReady) {
				t.Fatalf("err=%v", err)
			}
			if string(transcript()) != before || rig.server.Snapshot().Counters.Started != 0 {
				t.Fatal("changed model planned or dispatched work")
			}
		})
	}
}
