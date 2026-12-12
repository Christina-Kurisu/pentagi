package core

import (
	"testing"
	"urca/internal/domain"
)

func TestTypes_BindingValidate_RejectsUnboundOwnerOrContext(t *testing.T) {
	binding := Binding{Owner: "owner-a", Context: Context{Project: "p", Artifact: "a", Environment: "e", Binding: "b", Revision: "1"}}
	binding.Sealed = domain.Object{"owner_ref": "owner-a", "context": contextObject(binding.Context), "provider": domain.Object{"artifact_path": "/samples/a.bin"}}
	if e := binding.Validate(); e != nil {
		t.Fatal(e)
	}
	for _, field := range []string{"owner_ref", "context"} {
		changed := binding
		changed.Sealed = domain.Copy(binding.Sealed)
		changed.Sealed[field] = "different"
		if e := changed.Validate(); e == nil || e.Error() != "configuration_invalid" {
			t.Fatal(field, e)
		}
	}
	binding.Owner = ""
	if e := binding.Validate(); e == nil || e.Error() != "configuration_invalid" {
		t.Fatal(e)
	}
}

func TestTypes_DecodeConfig_RejectsDuplicateUnknownAndTrailingFields(t *testing.T) {
	for _, raw := range []string{`{"selected":"a","selected":"b"}`, `{"unexpected":"a"}`, `{"selected":"a"} {}`, `{"selected":false}`} {
		var out struct {
			Selected string `json:"selected"`
		}
		if e := DecodeConfig([]byte(raw), &out); e == nil || e.Error() != "configuration_invalid" {
			t.Fatal(raw, e)
		}
	}
}
