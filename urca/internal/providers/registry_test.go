package providers

import (
	"strings"
	"testing"
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
)

func TestRegistry_New_RejectsAmbiguousOrIncompleteRegistrations(t *testing.T) {
	entry := FunctionAdapter{ID: "test-v1", EvidenceFormat: "test-v1", CaptureKind: "SDK capture", Open: func(core.Binding, []byte) (functionanalysis.Provider, error) { return nil, nil }}
	for _, test := range []struct {
		name    string
		entries []FunctionAdapter
		code    string
	}{
		{"duplicate", []FunctionAdapter{entry, entry}, "provider_registration_duplicate"},
		{"invalid id", []FunctionAdapter{{ID: "../test", Open: entry.Open, EvidenceFormat: "test-v1", CaptureKind: "SDK capture"}}, "provider_registration_invalid"},
		{"no factory", []FunctionAdapter{{ID: "test-v1", EvidenceFormat: "test-v1", CaptureKind: "SDK capture"}}, "provider_registration_invalid"},
		{"no provenance", []FunctionAdapter{{ID: "test-v1", Open: entry.Open}}, "provider_registration_invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, e := New(test.entries...)
			if e == nil || !strings.Contains(e.Error(), test.code) {
				t.Fatal(e)
			}
		})
	}
}

func TestRegistry_Function_RejectsUnsupportedAndMissingProvider(t *testing.T) {
	entry := FunctionAdapter{ID: "test-v1", EvidenceFormat: "test-v1", CaptureKind: "SDK capture", Open: func(core.Binding, []byte) (functionanalysis.Provider, error) { return nil, nil }}
	registry, e := New(entry)
	if e != nil {
		t.Fatal(e)
	}
	binding := core.Binding{Owner: "owner-a", Context: core.Context{Project: "p", Artifact: "a", Environment: "e", Binding: "b", Revision: "1"}}
	for _, id := range []string{"missing", "test-v1"} {
		_, _, e = registry.Function(id, binding, []byte(`{}`))
		code := "provider_unsupported"
		if id == "test-v1" {
			code = "provider_required"
		}
		if e == nil || e.Error() != code {
			t.Fatal(id, e)
		}
	}
}
