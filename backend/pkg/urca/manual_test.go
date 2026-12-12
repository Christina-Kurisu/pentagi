package urca

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManual_OpenManual_SeparatesProjectAccessFromInferenceAndExecution(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	token := filepath.Join(root, "token")
	path := filepath.Join(root, "manual.json")
	if err := os.WriteFile(token, []byte(strings.Repeat("q", 40)), 0600); err != nil {
		t.Fatal(err)
	}
	f := selectedFile()
	f.CredentialFile = token
	owner := Owner{"lab", 7, 41}
	cfg := ManualConfig{Version: 3, Role: "manual", Owner: owner, StateDirectory: state, Gateway: "http://127.0.0.1:1/mcp", Readiness: "http://127.0.0.1:1/ready", File: f}
	allow := func(ctx context.Context, _ Owner) error { return ctx.Err() }
	for _, tc := range []struct {
		field string
		value any
	}{
		{"version", 2}, {"role", "assistant"}, {"allow_model_results", true}, {"model_binding_file", "secret"}, {"gateway", "https://invalid.example/mcp"}, {"readiness", "http://invalid.example/ready"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			body := objectJSON(encode(cfg))
			body[tc.field] = tc.value
			if err := os.WriteFile(path, encode(body), 0600); err != nil {
				t.Fatal(err)
			}
			if m, e := OpenManual(ctx, path, "lab", allow, nil); !errors.Is(e, ErrDenied) {
				if m != nil {
					m.Close()
				}
				t.Fatal("invalid manual configuration accepted", e)
			}
		})
	}
	if err := os.WriteFile(path, encode(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenManual(ctx, path, "other", allow, nil); !errors.Is(err, ErrDenied) {
		t.Fatal("wrong tenant", err)
	}
	m, err := OpenManual(ctx, path, "lab", allow, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	v, err := m.View(ctx, owner, 0)
	if err != nil || v.Admission != "unavailable" || v.History || v.CanRun || v.Project.Context["project_ref"] != "project-a" || len(v.Project.Conversations) != 0 {
		t.Fatal("offline readiness", v, err)
	}
	if _, err = m.Run(ctx, owner, "forged"); !errors.Is(err, ErrDenied) {
		t.Fatal("view only confirmation", err)
	}
	if err = os.WriteFile(token, []byte(strings.Repeat("z", 40)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = m.View(ctx, owner, 0); !errors.Is(err, ErrDenied) {
		t.Fatal("credential drift", err)
	}
}

func TestManual_OpenManual_RejectsMismatchedWorkstationLimitsWithoutBlockingProjectView(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	write := func(name string, data []byte) string {
		file := filepath.Join(root, name)
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	f := &FileSelection{Profile: "urca-file-analysis-v1", DomainOwner: "operator", Context: Object{"project_ref": "project", "artifact_ref": "fixture", "environment_ref": "vm", "provider_binding_ref": "binding", "binding_revision": "1"}, ArtifactLabel: "fixture", ProviderLabel: "local", Procedure: "FixtureProbe", CredentialFile: write("token", []byte(strings.Repeat("q", 40)))}
	owner := Owner{"fixture", 7, 41}
	model := write("model", encode(Object{"version": 1, "owner": Object{"tenant_id": "fixture", "user_id": 7, "flow_id": 41, "provider": "custom"}, "credential_file": write("credential", []byte("synthetic")), "qualification_file": write("proof", []byte("{}")), "max_output_tokens": 4096, "timeout_seconds": 240}))
	cfg := Config{Version: 2, Role: "assistant", Owner: owner, StateDirectory: state, Gateway: "http://127.0.0.1:1/mcp", File: f, ModelBindingFile: model, ExpectedReturnedModel: "local", AllowModelResults: true}
	manual := ManualConfig{Version: 3, Role: "manual", Owner: owner, StateDirectory: state, Gateway: cfg.Gateway, Readiness: "http://127.0.0.1:1/ready", File: f, AssistanceFile: write("assistant", encode(cfg))}
	allow := func(ctx context.Context, _ Owner) error { return ctx.Err() }
	for _, tc := range []struct {
		name   string
		budget WorkstationBudget
		status string
	}{
		{"valid", WorkstationBudget{65536, 16384, 57344, 4096, 240}, "configured"},
		{"no output reserve", WorkstationBudget{32768, 16384, 32768, 4096, 240}, "binding_unavailable"},
		{"output drift", WorkstationBudget{65536, 16384, 57344, 768, 240}, "binding_unavailable"},
		{"timeout drift", WorkstationBudget{65536, 16384, 57344, 4096, 60}, "binding_unavailable"},
		{"inverted limits", WorkstationBudget{65536, 16384, 8192, 4096, 240}, "binding_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manual.Workstation = &tc.budget
			m, err := OpenManual(ctx, write("manual", encode(manual)), "fixture", allow, allow)
			if err != nil {
				t.Fatal(err)
			}
			defer m.Close()
			v, err := m.View(ctx, owner, 0)
			if err != nil || v.Assistance != tc.status || v.Project.Context["project_ref"] != "project" || (v.Budget != nil) != (tc.status == "configured") {
				t.Fatal(v, err)
			}
		})
	}
}
