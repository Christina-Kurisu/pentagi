package composition

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"urca/internal/domain"
	"urca/internal/platform"
	"urca/internal/ports"
)

func TestComposition_Observe_UnionsEffectsAndPreservesContributors(t *testing.T) {
	a, inside, outside, request := setup(t)
	q := a.Qualification()
	if q.Effects["read_retained_evidence"] != true {
		t.Fatal("external effect not declared before dispatch")
	}
	q.Effects["read_retained_evidence"] = false
	if a.Qualification().Effects["read_retained_evidence"] != true {
		t.Fatal("qualification aliases caller map")
	}
	result, e := a.Observe(context.Background(), request)
	if e != nil || result.Execution != "completed" || result.Effects != "occurred" {
		t.Fatalf("result=%+v err=%v", result, e)
	}
	if len(inside.calls) != 2 || len(outside.calls) != 1 {
		t.Fatal("composition recipe changed")
	}
	if result.Facts["context_validity"] != "unchanged" || domain.Map(result.Facts, "coverage")["completeness"] != "unknown" {
		t.Fatal("coverage or validity promoted")
	}
	capsule, e := domain.Decode(result.Raw)
	if e != nil {
		t.Fatal(e)
	}
	if capsule["atomic_snapshot"] != false || len(capsule["contributors"].([]any)) != 3 {
		t.Fatal("missing composition provenance")
	}
	for _, v := range capsule["contributors"].([]any) {
		part := v.(domain.Object)
		original, _ := base64.StdEncoding.DecodeString(part["original_capsule_base64"].(string))
		if fmt.Sprintf("%x", sha256.Sum256(original)) != part["original_capsule_sha256"] || !strings.Contains(string(original), "🙂 漢字") {
			t.Fatal("original contributor bytes changed")
		}
		saved, e := os.ReadFile(a.diagnostics + "/" + part["private_source_ref"].(string))
		if e != nil || string(saved) != string(original) {
			t.Fatal("contributor not privately retained")
		}
	}
}
func TestComposition_Observe_KeepsPartialInventoryAndUnknownExecutionSeparate(t *testing.T) {
	for _, mode := range []string{"before denied", "inventory denied", "inventory unknown", "after denied", "after unknown", "after changed", "malformed facts", "unknown effects"} {
		t.Run(mode, func(t *testing.T) {
			a, inside, outside, request := setup(t)
			insideRun, outsideRun := inside.run, outside.run
			inside.run = func(ctx context.Context, r ports.Observation, n int) (ports.Result, error) {
				if mode == "before denied" && n == 1 || mode == "after denied" && n == 2 {
					return ports.Result{Execution: "not_started", Effects: "none"}, errors.New("not dispatched")
				}
				if mode == "after unknown" && n == 2 {
					return ports.Result{Execution: "unknown", Effects: "unknown"}, errors.New("lost reply")
				}
				result, e := insideRun(ctx, r, n)
				if mode == "after changed" && n == 2 {
					result.Facts["instruction_pointer"] = "0xffff800000003000"
				}
				if mode == "malformed facts" {
					result.Facts = nil
				}
				if mode == "unknown effects" {
					result.Effects = "unknown"
				}
				return result, e
			}
			outside.run = func(ctx context.Context, r ports.Observation, n int) (ports.Result, error) {
				if mode == "inventory denied" {
					return ports.Result{Execution: "not_started", Effects: "none"}, errors.New("not dispatched")
				}
				if mode == "inventory unknown" {
					return ports.Result{Execution: "unknown", Effects: "unknown"}, errors.New("lost reply")
				}
				return outsideRun(ctx, r, n)
			}
			result, e := a.Observe(context.Background(), request)
			switch mode {
			case "after denied", "after changed":
				if e != nil || result.Execution != "completed" || len(result.Facts["modules"].([]any)) != 1 || domain.Map(result.Facts, "coverage")["completeness"] != "partial" {
					t.Fatalf("known partial inventory lost: %+v %v", result, e)
				}
				validity := "unknown"
				if mode == "after changed" {
					validity = "changed"
				}
				if result.Facts["context_validity"] != validity {
					t.Fatal("failed check reported unchanged context")
				}
			default:
				if e == nil || !strings.HasPrefix(e.Error(), "composition_") {
					t.Fatalf("failure accepted: %v", e)
				}
				want := "completed"
				if mode == "before denied" {
					want = "not_started"
				}
				if strings.Contains(mode, "unknown") {
					want = "unknown"
				}
				if result.Execution != want {
					t.Fatalf("wrong execution %q, want %q", result.Execution, want)
				}
				if mode == "inventory denied" && result.Facts != nil {
					t.Fatal("missing inventory represented as successful empty result")
				}
				files, _ := os.ReadDir(a.diagnostics)
				found := false
				for _, file := range files {
					if strings.HasSuffix(file.Name(), ".json") {
						found = true
					}
				}
				if !found {
					t.Fatal("failed composition lost diagnostics")
				}
			}
		})
	}
}
func TestComposition_New_RefusesIncompatibleNativeScopeAndEffects(t *testing.T) {
	a, inside, outside, _ := setup(t)
	schema, _ := platform.NewSchemas()
	for _, mode := range []string{"space", "effects"} {
		t.Run(mode, func(t *testing.T) {
			identity, effects := domain.Copy(outside.identity), domain.Copy(outside.effects)
			if mode == "space" {
				outside.identity["address_space_ref"] = "space-other"
			} else {
				outside.effects["hidden_mutation"] = true
			}
			_, e := New(Contributor{Name: "internal", Provider: inside}, Contributor{Name: "external", Provider: outside}, filepath.Join(t.TempDir(), "private"), schema)
			want := "composition_qualification_incompatible"
			if mode == "effects" {
				want = "composition_effects_invalid"
			}
			if e == nil || e.Error() != want {
				t.Fatalf("wrong incompatibility result: %v", e)
			}
			outside.identity = identity
			outside.effects = effects
		})
	}
	if a.Qualification().NativeIdentity["address_space_ref"] != "space-a" {
		t.Fatal("registration aliased native scope")
	}
}
