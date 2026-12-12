package rea

import (
	"testing"
	"urca/internal/domain"
)

func TestComponent_ComponentFacts_ReusesNativeInterpretationWithExplicitProducer(t *testing.T) {
	p := setup(t, true)
	request := p.request(true)
	facts, e := ComponentFacts(p.Config, request, p.Parent)
	if e != nil {
		t.Fatal(e)
	}
	if domain.Map(facts, "native_identity")["process_id"] != "4242" || domain.Map(facts, "source")["capture_kind"] != "normalized_json" || domain.Map(facts, "source")["provider_ref"] != "rea-component-x64dbg" {
		t.Fatal("component producer or native interpretation changed")
	}
	module := facts["modules"].([]any)[0].(domain.Object)
	if module["base_address"] != "0xffff800000001000" || module["size_bytes"] != "8192" {
		t.Fatal("wide native values changed")
	}
	request.Context = domain.Copy(request.Context)
	request.Context["context_revision"] = "4"
	if _, e = ComponentFacts(p.Config, request, p.Parent); e == nil || e.Error() != "component_context_mismatch" {
		t.Fatalf("mismatched context mapped: %v", e)
	}
}
