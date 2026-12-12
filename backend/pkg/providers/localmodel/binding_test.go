package localmodel

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/vxcontrol/langchaingo/llms"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/providers/pconfig"
)

func TestBinding_LoadBinding_AcceptsOnlyMatchingQualifiedConnection(t *testing.T) {
	path, spec, f := bindingFixture(t)
	binding, err := LoadBinding(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer binding.Close()
	if binding.Descriptor().ToolProtocol != "qualified" || len(binding.Revision()) != 64 {
		t.Fatalf("descriptor=%+v", binding.Descriptor())
	}
	selected, err := binding.Provider(context.Background(), spec.Owner, binding.Revision())
	if err != nil {
		t.Fatal(err)
	}
	before := len(f.snapshot())
	ctx := disclosure.Restrict(context.Background(), disclosure.Policy{}, true)
	_, err = selected.CallWithTools(ctx, pconfig.OptionsTypeAssistant, []llms.MessageContent{llms.TextParts(llms.ChatMessageTypeHuman, "private target body")}, nil, nil)
	if !errors.Is(err, disclosure.ErrDenied) || len(f.snapshot()) != before {
		t.Fatalf("disclosure guard changed: %v", err)
	}
	foreign := spec.Owner
	foreign.FlowID = 42
	if _, err = binding.Provider(context.Background(), foreign, binding.Revision()); !errors.Is(err, ErrConfiguration) {
		t.Fatalf("foreign scope err=%v", err)
	}
	if _, err = binding.Provider(context.Background(), spec.Owner, "old-revision"); !errors.Is(err, ErrConfiguration) {
		t.Fatalf("stale revision err=%v", err)
	}
}

func TestBinding_LoadBinding_RejectsMismatchedIncompleteAndAmbiguousProof(t *testing.T) {
	for _, mode := range []string{"model", "reasoning", "budget", "incomplete", "advertised model", "duplicate field", "unknown field"} {
		t.Run(mode, func(t *testing.T) {
			path, spec, _ := bindingFixture(t)
			proof, _ := os.ReadFile(spec.QualificationFile)
			var report ProbeReport
			_ = json.Unmarshal(proof, &report)
			switch mode {
			case "model":
				spec.Model = "other-model"
			case "reasoning":
				spec.PreserveReasoning = false
			case "budget":
				spec.MaxOutputTokens = 1024
			case "incomplete":
				report.FinalAnswerVerified = false
			case "advertised model":
				report.Connection.AdvertisedModels = []string{"other"}
			}
			raw, _ := json.Marshal(spec)
			if mode == "duplicate field" {
				raw = append([]byte(`{"version":1,`), raw[1:]...)
			}
			if mode == "unknown field" {
				raw = append([]byte(`{"fallback":"external",`), raw[1:]...)
			}
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			raw, _ = json.Marshal(report)
			if err := os.WriteFile(spec.QualificationFile, raw, 0600); err != nil {
				t.Fatal(err)
			}
			binding, err := LoadBinding(context.Background(), path)
			if binding != nil {
				binding.Close()
				t.Fatal("mismatched proof admitted")
			}
			if !errors.Is(err, ErrProtocol) && !errors.Is(err, ErrConfiguration) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestBinding_Check_RefusesChangedConfigurationCredentialsAndProof(t *testing.T) {
	for _, which := range []string{"configuration", "credential", "qualification"} {
		t.Run(which, func(t *testing.T) {
			path, spec, _ := bindingFixture(t)
			binding, err := LoadBinding(context.Background(), path)
			if err != nil {
				t.Fatal(err)
			}
			defer binding.Close()
			changed := path
			if which == "credential" {
				changed = spec.CredentialFile
			}
			if which == "qualification" {
				changed = spec.QualificationFile
			}
			file, err := os.OpenFile(changed, os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, err = file.WriteString(" ")
			file.Close()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := binding.Provider(context.Background(), spec.Owner, binding.Revision()); !errors.Is(err, ErrConfiguration) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}
