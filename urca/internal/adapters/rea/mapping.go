package rea

import (
	"context"
	"encoding/base64"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"urca/internal/domain"
	"urca/internal/ports"
)

func coordinate(value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	s, ok := value.(string)
	if !ok || !regexp.MustCompile(`^0[xX][0-9a-fA-F]{1,16}$`).MatchString(s) {
		return nil, fmt.Errorf("rea_coordinate_invalid")
	}
	n, ok := new(big.Int).SetString(s[2:], 16)
	if !ok || n.BitLen() > 64 {
		return nil, fmt.Errorf("rea_coordinate_invalid")
	}
	return "0x" + n.Text(16), nil
}
func decimal(value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	s, ok := value.(string)
	if !ok || !regexp.MustCompile(`^[1-9][0-9]{0,9}$`).MatchString(s) {
		return nil, fmt.Errorf("rea_pid_invalid")
	}
	n, _ := new(big.Int).SetString(s, 10)
	if n == nil || n.BitLen() > 32 {
		return nil, fmt.Errorf("rea_pid_invalid")
	}
	return s, nil
}
func (a *Adapter) validate(evidence domain.Object, operation string) error {
	if !regexp.MustCompile(`^ev_[0-9a-f]{64}$`).MatchString(domain.Text(evidence, "evidence_id")) || domain.Number(evidence, "evidence_format", 0) != 2 || evidence["operation"] != operation || evidence["authority"] != "external-service" || domain.Map(evidence, "provider")["id"] != "x64dbg" || domain.Map(evidence, "provider")["version"] != "1.9" || domain.Map(domain.Map(evidence, "subject"), "identity")["kind"] != "unknown" {
		return fmt.Errorf("rea_evidence_profile_invalid")
	}
	normalized := domain.Map(evidence, "normalized_result")
	connection := domain.Map(normalized, "connection")
	if normalized["identity"] != "unverified" || normalized["processGeneration"] != nil || normalized["debuggerGeneration"] != nil || normalized["expectedPid"] != a.config.ExpectedPID || connection["endpoint"] != a.config.NativeEndpoint || connection["serverName"] != a.profile["native_name"] || connection["serverVersion"] != a.profile["native_version"] || connection["protocol"] != a.profile["native_protocol"] || domain.Text(connection, "connectionGeneration") == "" {
		return fmt.Errorf("rea_native_profile_invalid")
	}
	return nil
}
func (a *Adapter) Observe(ctx context.Context, request ports.Observation) (ports.Result, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	none := ports.Result{Execution: "not_started", Effects: "none"}
	if a.closed || a.sealed || !domain.Equal(request.Context, a.config.Context) {
		return none, fmt.Errorf("rea_unavailable")
	}
	tool := "observe_debugger_status"
	if request.Alias == "runtime_modules_observe" {
		tool = "observe_debugger_modules"
	} else if request.Alias != "runtime_status_observe" {
		return none, fmt.Errorf("unsupported")
	}
	a.wire.reset()
	completed := false
	failed := func(e error) (ports.Result, error) {
		if !a.wire.hasDispatched() {
			return none, e
		}
		a.sealed = true
		execution := "unknown"
		if completed {
			execution = "completed"
		}
		if retained := a.retainFailure(request, e.Error(), execution); retained != nil {
			e = retained
		}
		return ports.Result{Execution: execution, Effects: "unknown"}, e
	}
	inline, e := a.call(ctx, tool, domain.Object{})
	if e != nil {
		return failed(e)
	}
	id := domain.Text(inline, "evidence_id")
	if id == "" {
		id = domain.Text(domain.Map(inline, "summary"), "evidence_id")
	}
	if id == "" {
		return failed(fmt.Errorf("rea_retained_reference_missing"))
	}
	if !regexp.MustCompile(`^ev_[0-9a-f]{64}$`).MatchString(id) {
		return failed(fmt.Errorf("rea_retained_reference_invalid"))
	}
	completed = true
	raw, parent, e := a.read(ctx, id)
	if e != nil {
		return failed(e)
	}
	if e = a.validate(parent, tool); e != nil {
		return failed(e)
	}
	records := []any{domain.Object{"evidence_id": id, "utf8_base64": base64.StdEncoding.EncodeToString(raw), "sha256": domain.Digest(raw), "bytes": len(raw)}}
	links, ok := parent["evidence_links"].([]any)
	if !ok || len(links) > 3 {
		return failed(fmt.Errorf("rea_source_links_invalid"))
	}
	seen := map[string]bool{id: true}
	capture := domain.Map(parent, "parameters")["capture"]
	normalized := domain.Map(parent, "normalized_result")
	if !domain.Equal(parent["raw_result"], domain.Map(normalized, "observation")["rawResult"]) {
		return failed(fmt.Errorf("rea_original_conflict"))
	}
	data := domain.Map(domain.Map(normalized, "observation"), "data")
	expectedPhases := []string{}
	if tool == "observe_debugger_modules" {
		expectedPhases = append(expectedPhases, "before")
		if data["inventory"] != nil {
			expectedPhases = append(expectedPhases, "inventory")
		}
		if data["after"] != nil {
			expectedPhases = append(expectedPhases, "after")
		}
	}
	if len(links) != len(expectedPhases) {
		return failed(fmt.Errorf("rea_source_closure_incomplete"))
	}
	for i, link := range links {
		sourceID, ok := link.(string)
		if !ok || seen[sourceID] {
			return failed(fmt.Errorf("rea_source_links_invalid"))
		}
		seen[sourceID] = true
		sourceRaw, source, e := a.read(ctx, sourceID)
		if e != nil {
			return failed(e)
		}
		operation := "debugger_status"
		if expectedPhases[i] == "inventory" {
			operation = "debugger_module_inventory"
		}
		if e = a.validate(source, operation); e != nil {
			return failed(e)
		}
		if childLinks, ok := source["evidence_links"].([]any); !ok || len(childLinks) != 0 {
			return failed(fmt.Errorf("rea_source_closure_incomplete"))
		}
		parameters := domain.Map(source, "parameters")
		if parameters["capture"] != capture || parameters["phase"] != expectedPhases[i] || !domain.Equal(domain.Map(domain.Map(source, "normalized_result"), "observation"), data[expectedPhases[i]]) || !domain.Equal(domain.Map(source, "normalized_result")["connection"], normalized["connection"]) {
			return failed(fmt.Errorf("rea_source_link_mismatch"))
		}
		records = append(records, domain.Object{"evidence_id": sourceID, "utf8_base64": base64.StdEncoding.EncodeToString(sourceRaw), "sha256": domain.Digest(sourceRaw), "bytes": len(sourceRaw)})
	}
	facts, e := a.mapFacts(request, parent)
	if e != nil {
		return failed(e)
	}
	capsule := domain.JSON(domain.Object{"format": "urca-rea-source-closure-v1", "profile": "urca-rea-debugger-lab-v1", "parent_evidence_id": id, "records": records, "wire_receipts": a.wire.snapshot(), "native_identity": "unverified", "native_stop": "not_verified", "resource_ownership": "operator", "source_closure": "complete"})
	if len(capsule) > 1048576 {
		return failed(fmt.Errorf("rea_capture_budget"))
	}
	return ports.Result{Facts: facts, Raw: capsule, Execution: "completed", Effects: "occurred"}, nil
}
func (a *Adapter) mapFacts(request ports.Observation, parent domain.Object) (domain.Object, error) {
	normalized := domain.Map(parent, "normalized_result")
	data := domain.Map(domain.Map(normalized, "observation"), "data")
	native := domain.Object{"verification": "unverified", "process_id": nil, "process_generation": nil, "debugger_generation": nil, "artifact_sha256": nil, "address_space_ref": a.config.AddressSpaceRef, "verification_basis_ref": nil}
	facts := domain.Object{"context": domain.Copy(request.Context), "native_identity": native, "context_validity": "unchanged", "source": domain.Object{"realization_ref": "rea-lab-v1", "provider_ref": "rea-x64dbg", "provider_version": "7.0.0", "adapter_version": "1.0.0", "capture_kind": "provider_wire"}}
	status := data
	if request.Alias == "runtime_modules_observe" {
		status = domain.Map(domain.Map(data, "before"), "data")
	}
	pid, e := decimal(status["pid"])
	if e != nil {
		return nil, e
	}
	native["process_id"] = pid
	if pid != nil && pid != a.config.ExpectedPID {
		facts["context_validity"] = "changed"
	}
	if request.Alias == "runtime_status_observe" {
		state := domain.Text(status, "state")
		var present any
		switch state {
		case "paused", "running":
			present = true
		case "no_target":
			present = false
			native["process_id"] = nil
			facts["context_validity"] = "changed"
		case "locked", "unknown":
			state = "unknown"
			present = nil
			facts["context_validity"] = "unknown"
		default:
			return nil, fmt.Errorf("rea_status_invalid")
		}
		ip, e := coordinate(status["address"])
		if e != nil {
			return nil, e
		}
		if state == "no_target" {
			ip = nil
		}
		facts["state"] = state
		facts["target_present"] = present
		facts["instruction_pointer"] = ip
	} else {
		disposition := domain.Text(data, "disposition")
		if disposition != "observed_unverified" && disposition != "blocked" && disposition != "changed" {
			return nil, fmt.Errorf("rea_disposition_invalid")
		}
		inventory := domain.Map(domain.Map(data, "inventory"), "data")
		coverage := "unknown"
		var omitted any
		rows := []any{}
		if disposition == "changed" {
			facts["context_validity"] = "changed"
		}
		if disposition == "blocked" {
			facts["context_validity"] = "unknown"
		}
		if data["inventory"] != nil {
			coverage = domain.Text(inventory, "coverage")
			if coverage != "unknown" && coverage != "partial" {
				return nil, fmt.Errorf("rea_coverage_invalid")
			}
			items, ok := inventory["modules"].([]any)
			if !ok || len(items) > 4096 {
				return nil, fmt.Errorf("rea_inventory_invalid")
			}
			for _, item := range items {
				row, ok := item.(domain.Object)
				if !ok {
					return nil, fmt.Errorf("rea_inventory_invalid")
				}
				base, e := coordinate(row["base"])
				if e != nil || base == nil {
					return nil, fmt.Errorf("rea_module_address_invalid")
				}
				size, e := coordinate(row["size"])
				if e != nil || size == nil {
					return nil, fmt.Errorf("rea_module_size_invalid")
				}
				n, ok := new(big.Int).SetString(strings.TrimPrefix(size.(string), "0x"), 16)
				if !ok {
					return nil, fmt.Errorf("rea_module_size_invalid")
				}
				name := domain.Text(row, "path")
				if name == "" {
					return nil, fmt.Errorf("rea_module_name_invalid")
				}
				rows = append(rows, domain.Object{"name": name, "base_address": base, "size_bytes": n.Text(10), "address_space_ref": native["address_space_ref"]})
			}
		}
		maximum := request.MaxItems
		if maximum == 0 {
			maximum = 128
		}
		if maximum < 1 || maximum > 256 {
			return nil, fmt.Errorf("rea_item_bound_invalid")
		}
		if len(rows) > maximum {
			if coverage == "unknown" {
				omitted = nil
			} else {
				omitted = fmt.Sprint(len(rows) - maximum)
			}
			rows = rows[:maximum]
			coverage = "partial"
		}
		facts["modules"] = rows
		facts["coverage"] = domain.Object{"scope": "selected_process", "completeness": coverage, "omitted_count": omitted}
	}
	return facts, nil
}
