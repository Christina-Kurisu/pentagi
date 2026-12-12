package composition

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"urca/internal/domain"
	"urca/internal/platform"
	"urca/internal/ports"
)

type peer struct {
	mu       sync.Mutex
	name     string
	calls    []string
	run      func(context.Context, ports.Observation, int) (ports.Result, error)
	effects  domain.Object
	identity domain.Object
}

func (p *peer) Qualification() ports.Qualification {
	return ports.Qualification{Reference: "qualification-" + p.name, Available: true, Status: true, Modules: true, Effects: domain.Copy(p.effects), NativeIdentity: domain.Copy(p.identity)}
}
func (p *peer) Observe(ctx context.Context, r ports.Observation) (ports.Result, error) {
	if e := ctx.Err(); e != nil {
		return ports.Result{Execution: "not_started", Effects: "none"}, e
	}
	p.mu.Lock()
	p.calls = append(p.calls, r.Alias)
	n := len(p.calls)
	p.mu.Unlock()
	return p.run(ctx, r, n)
}
func facts(request ports.Observation) domain.Object {
	value := domain.Object{"context": domain.Copy(request.Context), "context_validity": "unchanged", "native_identity": domain.Object{"verification": "unverified", "process_id": "8480", "process_generation": nil, "debugger_generation": nil, "artifact_sha256": nil, "address_space_ref": "space-a", "verification_basis_ref": nil}, "source": domain.Object{"realization_ref": "contributor-a", "provider_ref": "fixture", "provider_version": "1.0.0", "adapter_version": "1.0.0", "capture_kind": "supplied_fixture"}}
	if request.Alias == "runtime_status_observe" {
		value["state"] = "paused"
		value["target_present"] = true
		value["instruction_pointer"] = "0xffff800000001000"
	} else {
		value["modules"] = []any{domain.Object{"name": "fixture.exe", "base_address": "0xffff800000001000", "size_bytes": "8192", "address_space_ref": "space-a"}}
		value["coverage"] = domain.Object{"scope": "selected_process", "completeness": "unknown", "omitted_count": nil}
	}
	return value
}
func setup(t *testing.T) (*Adapter, *peer, *peer, ports.Observation) {
	t.Helper()
	schema, e := platform.NewSchemas()
	if e != nil {
		t.Fatal(e)
	}
	identity := domain.Object{"verification": "unverified", "artifact_sha256": nil, "address_space_ref": "space-a"}
	mk := func(name string) *peer {
		p := &peer{name: name, effects: domain.Object{"observe_target": true, "mutate_provider_state_possible": true, "write_research_records": true, "access_provider_transport": true, "read_retained_evidence": name == "external"}, identity: domain.Copy(identity)}
		p.run = func(ctx context.Context, r ports.Observation, n int) (ports.Result, error) {
			if e := ctx.Err(); e != nil {
				return ports.Result{Execution: "not_started", Effects: "none"}, e
			}
			return ports.Result{Facts: facts(r), Raw: []byte(fmt.Sprintf(`{"source":"%s","ordinal":%d,"literal":"🙂 漢字"}`, name, n)), Execution: "completed", Effects: "occurred"}, nil
		}
		return p
	}
	inside, outside := mk("internal"), mk("external")
	a, e := New(Contributor{Name: "internal", Provider: inside}, Contributor{Name: "external", Provider: outside}, filepath.Join(t.TempDir(), "private"), schema)
	if e != nil {
		t.Fatal(e)
	}
	return a, inside, outside, ports.Observation{Alias: "runtime_modules_observe", Operation: "operation-a", Attempt: "attempt-a", MaxItems: 128, Context: domain.Object{"project_ref": "project-a", "target_ref": "target-a", "execution_context_ref": "execution-a", "research_session_ref": "session-a", "provider_binding_ref": "binding-a", "context_revision": "3", "binding_revision": "2"}}
}
