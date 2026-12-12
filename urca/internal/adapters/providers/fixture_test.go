package providers

import (
	"context"
	"testing"

	"urca/internal/domain"
	"urca/internal/ports"
)

func TestFixture_Observe_IndependentShapesAndBoundedCoverage(t *testing.T) {
	c := domain.Object{"project_ref": "project-a", "target_ref": "target-a", "execution_context_ref": "execution-a", "research_session_ref": "session-a", "provider_binding_ref": "binding-a", "context_revision": "3", "binding_revision": "2"}
	for _, kind := range []string{"fixture-a", "fixture-b"} {
		t.Run(kind, func(t *testing.T) {
			provider := &Fixture{Kind: kind}
			status, e := provider.Observe(context.Background(), ports.Observation{Context: c, Alias: "runtime_status_observe"})
			if e != nil || status.Execution != "completed" {
				t.Fatal(e)
			}
			if status.Facts["state"] != "paused" || status.Facts["instruction_pointer"] != "0xffff800000001000" || domain.Map(status.Facts, "native_identity")["verification"] != "unverified" || domain.Map(status.Facts, "source")["realization_ref"] != kind {
				t.Fatal(status.Facts)
			}
			modules, e := provider.Observe(context.Background(), ports.Observation{Context: c, Alias: "runtime_modules_observe", MaxItems: 1})
			if e != nil || modules.Execution != "completed" {
				t.Fatal(e)
			}
			rows := modules.Facts["modules"].([]any)
			if len(rows) != 1 || rows[0].(domain.Object)["size_bytes"] != "4096" || rows[0].(domain.Object)["base_address"] != "0xffff800000001000" || domain.Map(modules.Facts, "coverage")["completeness"] != "partial" || domain.Map(modules.Facts, "coverage")["omitted_count"] != "1" || provider.Calls.Load() != 2 {
				t.Fatal(modules.Facts)
			}
		})
	}
	provider := &Fixture{Kind: "fixture-a", Fault: "no_target"}
	status, e := provider.Observe(context.Background(), ports.Observation{Context: c, Alias: "runtime_status_observe"})
	if e != nil || status.Facts["state"] != "no_target" || status.Facts["target_present"] != false || domain.Map(status.Facts, "native_identity")["process_id"] != nil {
		t.Fatal(status, e)
	}
	if _, e = provider.Observe(context.Background(), ports.Observation{Context: c, Alias: "runtime_modules_observe"}); e == nil || e.Error() != "unsupported" || provider.Calls.Load() != 1 {
		t.Fatal(e)
	}
}
