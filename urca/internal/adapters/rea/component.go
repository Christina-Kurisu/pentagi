package rea

import (
	"fmt"
	"urca/internal/domain"
	"urca/internal/ports"
)

// ComponentFacts reuses the qualified native interpretation for records produced by the internally hosted REA service.
func ComponentFacts(config Config, request ports.Observation, parent domain.Object) (domain.Object, error) {
	if !domain.Equal(config.Context, request.Context) {
		return nil, fmt.Errorf("component_context_mismatch")
	}
	profile, e := domain.Decode(profileBytes)
	if e != nil {
		return nil, e
	}
	adapter := &Adapter{config: config, profile: profile}
	operation := "observe_debugger_status"
	if request.Alias == "runtime_modules_observe" {
		operation = "observe_debugger_modules"
	}
	if e = adapter.validate(parent, operation); e != nil {
		return nil, e
	}
	facts, e := adapter.mapFacts(request, parent)
	if e != nil {
		return nil, e
	}
	facts["source"] = domain.Object{"realization_ref": "rea-component-v1", "provider_ref": "rea-component-x64dbg", "provider_version": "7.0.0", "adapter_version": "1.0.0", "capture_kind": "normalized_json"}
	if !domain.Equal(parent["raw_result"], domain.Map(domain.Map(parent, "normalized_result"), "observation")["rawResult"]) {
		return nil, fmt.Errorf("component_original_conflict")
	}
	return facts, nil
}
