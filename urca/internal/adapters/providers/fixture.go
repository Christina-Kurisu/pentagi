package providers

import (
	"context"
	"fmt"
	"math/big"
	"sync/atomic"
	"time"

	"urca/contracts"
	"urca/internal/domain"
	"urca/internal/ports"
)

type Fixture struct {
	Kind     string
	Fault    string
	Delay    time.Duration
	Calls    atomic.Int64
	OnEffect func(ports.Observation)
}

func (f *Fixture) Qualification() ports.Qualification {
	ref := "qualification-a"
	if f.Kind == "fixture-b" {
		ref = "qualification-b"
	}
	return ports.Qualification{Reference: ref, Available: f.Fault != "unavailable", Status: true, Modules: f.Fault != "no_target", Effects: domain.Object{"observe_target": true, "mutate_provider_state_possible": true, "write_research_records": true, "access_provider_transport": true, "read_retained_evidence": false}, NativeIdentity: domain.Object{"verification": "unverified", "artifact_sha256": nil, "address_space_ref": "space-a"}}
}

func (f *Fixture) Observe(ctx context.Context, request ports.Observation) (ports.Result, error) {
	if request.Alias != "runtime_status_observe" && request.Alias != "runtime_modules_observe" || request.Alias == "runtime_modules_observe" && !f.Qualification().Modules {
		return ports.Result{Execution: "not_started", Effects: "none"}, fmt.Errorf("unsupported")
	}
	if f.Fault == "unavailable" {
		return ports.Result{Execution: "not_started", Effects: "none"}, fmt.Errorf("provider_failed")
	}
	f.Calls.Add(1)
	if f.OnEffect != nil {
		f.OnEffect(request)
	}
	if f.Delay > 0 {
		timer := time.NewTimer(f.Delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ports.Result{}, fmt.Errorf("timeout")
		case <-timer.C:
		}
	}
	if f.Fault == "unknown" {
		return ports.Result{}, fmt.Errorf("provider_failed")
	}
	file := "status"
	if request.Alias == "runtime_modules_observe" {
		file = "module"
	}
	b, e := contracts.Files.ReadFile("v0/fixtures/" + file + "-vectors.json")
	if e != nil {
		return ports.Result{}, e
	}
	value, e := domain.Strict(b, 65536)
	if e != nil {
		return ports.Result{}, e
	}
	vectors := value.(domain.Object)
	kind := "a"
	if f.Kind == "fixture-b" {
		kind = "b"
	}
	raw := domain.Map(vectors, "raw_"+kind)
	provider := "provider-a"
	if kind == "b" {
		provider = "provider-b"
	}
	identity := domain.Object{"verification": "unverified", "process_id": "4242", "process_generation": nil, "debugger_generation": nil, "artifact_sha256": nil, "address_space_ref": "space-a", "verification_basis_ref": nil}
	facts := domain.Object{"context": domain.Copy(request.Context), "native_identity": identity, "context_validity": "unchanged", "source": domain.Object{"realization_ref": f.Kind, "provider_ref": provider, "provider_version": "1.0.0", "adapter_version": "1.0.0", "capture_kind": "supplied_fixture"}}
	if request.Alias == "runtime_status_observe" {
		facts["target_present"] = true
		if kind == "a" {
			identity["process_id"] = raw["pid"]
		} else {
			identity["process_id"] = raw["process"]
		}
	} else {
		facts["coverage"] = domain.Object{"scope": "selected_process", "completeness": "unknown", "omitted_count": nil}
	}
	if request.Alias == "runtime_status_observe" {
		if kind == "a" {
			facts["state"] = "paused"
			facts["instruction_pointer"] = raw["ip"]
		} else {
			n, ok := new(big.Int).SetString(domain.Text(raw, "pc_decimal"), 10)
			if !ok {
				return ports.Result{}, fmt.Errorf("provider_failed")
			}
			facts["instruction_pointer"] = "0x" + n.Text(16)
			if raw["halted"] == true {
				facts["state"] = "paused"
			} else {
				facts["state"] = "running"
			}
		}
		if f.Fault == "no_target" {
			facts["state"] = "no_target"
			identity["process_id"] = nil
			facts["target_present"] = false
			facts["instruction_pointer"] = nil
		}
	} else {
		items := []any{}
		if kind == "a" {
			for _, item := range raw["rows"].([]any) {
				row := item.(domain.Object)
				n, ok := new(big.Int).SetString(domain.Text(row, "size")[2:], 16)
				if !ok {
					return ports.Result{}, fmt.Errorf("provider_failed")
				}
				items = append(items, domain.Object{"name": row["path"], "base_address": row["base"], "size_bytes": n.Text(10), "address_space_ref": "space-a"})
			}
		} else {
			for _, item := range raw["images"].([]any) {
				row := item.(domain.Object)
				n, ok := new(big.Int).SetString(domain.Text(row, "start_decimal"), 10)
				if !ok {
					return ports.Result{}, fmt.Errorf("provider_failed")
				}
				items = append(items, domain.Object{"name": row["label"], "base_address": "0x" + n.Text(16), "size_bytes": row["length_decimal"], "address_space_ref": "space-a"})
			}
		}
		facts["modules"] = items
		if f.Fault == "empty_complete" {
			facts["modules"] = []any{}
			facts["coverage"] = domain.Object{"scope": "selected_process", "completeness": "complete", "omitted_count": "0"}
		}
		if f.Fault == "empty_unknown" {
			facts["modules"] = []any{}
		}
		if request.MaxItems > 0 && len(items) > request.MaxItems {
			facts["modules"] = items[:request.MaxItems]
			facts["coverage"] = domain.Object{"scope": "selected_process", "completeness": "partial", "omitted_count": fmt.Sprint(len(items) - request.MaxItems)}
		}
	}
	if f.Fault == "changed" {
		facts["context_validity"] = "changed"
	}
	capture := domain.JSON(raw)
	if file == "status" && kind == "a" {
		old, e := contracts.Files.ReadFile("v0/fixtures/evidence-vectors.json")
		if e != nil {
			return ports.Result{}, e
		}
		v, e := domain.Strict(old, 65536)
		if e != nil {
			return ports.Result{}, e
		}
		capture = []byte(domain.Text(v.(domain.Object), "record_text"))
	}
	if f.Fault == "no_target" {
		capture = domain.JSON(domain.Object{"state": "NO_TARGET"})
	}
	if f.Fault == "malformed" {
		delete(facts, "state")
	}
	return ports.Result{Facts: facts, Raw: capture, Execution: "completed", Effects: "occurred"}, nil
}
