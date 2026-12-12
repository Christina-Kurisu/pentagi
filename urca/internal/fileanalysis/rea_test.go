package fileanalysis

import (
	"context"
	"strings"
	"testing"
	"time"

	"urca/internal/domain"
)

func TestREA_Inspect_UsesSelectedSchemasIdentityAndOwnedLifecycle(t *testing.T) {
	for _, test := range []struct {
		mode, execution, code, cleanup string
		open, analyze, close           int
	}{
		{"normal", "completed", "", "confirmed", 1, 1, 1},
		{"schema", "not_started", "provider_schema_changed", "not_applicable", 0, 0, 0},
		{"missing-tool", "not_started", "provider_schema_changed", "not_applicable", 0, 0, 0},
		{"instance", "not_started", "provider_instance_changed", "not_applicable", 0, 0, 0},
		{"existing", "not_started", "provider_session_busy", "not_applicable", 0, 0, 0},
		{"unavailable", "not_started", "analysis_provider_unavailable", "not_applicable", 0, 0, 0},
		{"missing-file", "not_started", "target_unavailable", "not_applicable", 1, 0, 0},
		{"hash", "completed", "artifact_identity_mismatch", "confirmed", 1, 0, 1},
		{"gui", "completed", "provider_binding_changed", "unverified", 1, 0, 0},
		{"changed", "completed", "cleanup_unverified", "unverified", 1, 1, 0},
		{"replaced", "completed", "cleanup_unverified", "unverified", 1, 1, 0},
		{"lost", "unknown", "provider_dispatch_unknown", "confirmed", 1, 1, 1},
		{"tool-error", "completed", "provider_refused", "confirmed", 1, 1, 1},
		{"retained", "completed", "evidence_identity_mismatch", "confirmed", 1, 1, 1},
		{"analysis-hash", "completed", "analysis_identity_mismatch", "confirmed", 1, 1, 1},
		{"cleanup", "completed", "cleanup_unverified", "unverified", 1, 1, 1},
	} {
		t.Run(test.mode, func(t *testing.T) {
			p := remoteFixture(t, test.mode)
			a, e := NewREA(p.config)
			if e != nil {
				t.Fatal(e)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			r := a.Inspect(ctx, Inspection{Procedure: "FixtureProbe"})
			if r.Execution != test.execution || r.Code != test.code || r.Cleanup != test.cleanup {
				t.Fatalf("%+v", r)
			}
			if p.count("open_binary") != test.open || p.count("analyze_function") != test.analyze || p.count("close_binary") != test.close {
				t.Fatal(p.names)
			}
			if test.cleanup == "unverified" && !r.Quarantined {
				t.Fatal("uncertain cleanup not quarantined")
			}
			if test.mode == "normal" {
				if r.Facts["artifact_ref"] != "artifact-a" || !strings.Contains(domain.Text(r.Facts, "pseudocode"), "return a1 ^ 0x51A1u;") || r.Facts["artifact_sha256"] != "623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1" || domain.Map(r.Facts, "relationship_coverage")["status"] != "unknown" {
					t.Fatal(r.Facts)
				}
				if !strings.Contains(string(r.Source), `"sdk_result"`) || !strings.Contains(string(r.Source), `"raw_result"`) {
					t.Fatal("original SDK result lost")
				}
				if p.count("binary_session") != 4 || p.count("inspect_analysis_view") != 1 {
					t.Fatal(p.names)
				}
			} else if r.Facts != nil && test.mode != "changed" && test.mode != "replaced" && test.mode != "cleanup" {
				t.Fatal("invalid result exposed as known facts", r.Facts)
			}
		})
	}
}
