package rea

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"urca/internal/domain"
	"urca/internal/platform"
)

func TestMapping_Observe_ExactFactsOriginalClosureAndBounds(t *testing.T) {
	for _, modules := range []bool{false, true} {
		t.Run(map[bool]string{false: "status", true: "modules"}[modules], func(t *testing.T) {
			p := setup(t, modules)
			p.connect(t)
			request := p.request(modules)
			if modules {
				request.MaxItems = 1
			}
			result, e := p.Adapter.Observe(context.Background(), request)
			if e != nil || result.Execution != "completed" || result.Effects != "occurred" || p.Observations.Load() != 1 {
				t.Fatal(result, e)
			}
			schemas, e := platform.NewSchemas()
			if e != nil {
				t.Fatal(e)
			}
			component := "runtime-status"
			if modules {
				component = "runtime-modules"
			}
			if e = schemas.Valid(component, "Result", result.Facts); e != nil {
				t.Fatal(e)
			}
			if domain.Map(result.Facts, "native_identity")["verification"] != "unverified" || domain.Map(result.Facts, "native_identity")["address_space_ref"] != "space-a" || domain.Map(result.Facts, "native_identity")["process_generation"] != nil {
				t.Fatal(result.Facts)
			}
			if modules {
				rows := result.Facts["modules"].([]any)
				if len(rows) != 1 || rows[0].(domain.Object)["base_address"] != "0xffff800000001000" || rows[0].(domain.Object)["size_bytes"] != "8192" || domain.Map(result.Facts, "coverage")["completeness"] != "partial" || domain.Map(result.Facts, "coverage")["omitted_count"] != nil {
					t.Fatal(result.Facts)
				}
			} else if result.Facts["state"] != "paused" || result.Facts["instruction_pointer"] != "0xffff800000001000" {
				t.Fatal(result.Facts)
			}
			value, e := domain.Strict(result.Raw, 1048576)
			if e != nil {
				t.Fatal(e)
			}
			capture := value.(domain.Object)
			records := capture["records"].([]any)
			expected := 1
			if modules {
				expected = 4
			}
			if len(records) != expected || capture["source_closure"] != "complete" || capture["native_stop"] != "not_verified" {
				t.Fatal(capture)
			}
			for _, entry := range records {
				row := entry.(domain.Object)
				raw, e := base64.StdEncoding.DecodeString(domain.Text(row, "utf8_base64"))
				if e != nil || string(raw) != p.Records[domain.Text(row, "evidence_id")] {
					t.Fatal("source bytes changed", e)
				}
				if row["sha256"] != domain.Digest(raw) {
					t.Fatal("source commitment changed")
				}
			}
			if strings.Contains(string(result.Raw), strings.Repeat("t", 48)) {
				t.Fatal("transport secret retained")
			}
			if p.Reads.Load() != int64(expected) {
				t.Fatal("source reads", p.Reads.Load())
			}
		})
	}
}
func TestMapping_Observe_UnknownAndPartialFactsNeverBecomeAbsentOrComplete(t *testing.T) {
	for _, mode := range []string{"no-target", "unknown-state", "changed", "bad-coordinate", "conflicting-original", "missing-source", "missing-link", "blocked", "wrong-source", "page-offset", "error", "wrong-context"} {
		t.Run(mode, func(t *testing.T) {
			modules := mode == "changed" || mode == "missing-source" || mode == "missing-link" || mode == "blocked" || mode == "wrong-source"
			p := setup(t, modules)
			data := domain.Map(domain.Map(domain.Map(p.Parent, "normalized_result"), "observation"), "data")
			switch mode {
			case "no-target":
				data["state"] = "no_target"
				data["pid"] = nil
				data["address"] = nil
			case "unknown-state":
				data["state"] = "unknown"
				data["pid"] = nil
				data["address"] = nil
			case "bad-coordinate":
				data["address"] = "0x10000000000000000"
			case "changed":
				data["disposition"] = "changed"
			case "conflicting-original":
				p.Parent["raw_result"] = domain.Object{"different": "original"}
			case "missing-link":
				p.Parent["evidence_links"] = []any{}
			case "blocked":
				data["disposition"] = "blocked"
				data["inventory"] = nil
				data["after"] = nil
				p.Parent["raw_result"] = domain.Map(data, "before")["rawResult"]
				domain.Map(domain.Map(p.Parent, "normalized_result"), "observation")["rawResult"] = p.Parent["raw_result"]
				p.Parent["evidence_links"] = p.Parent["evidence_links"].([]any)[:1]
			case "wrong-source":
				child := p.Parent["evidence_links"].([]any)[0].(string)
				var row domain.Object
				json.Unmarshal([]byte(p.Records[child]), &row)
				domain.Map(row, "parameters")["capture"] = "another-observation"
				p.Records[child] = string(domain.JSON(row))
			}
			p.Records[domain.Text(p.Parent, "evidence_id")] = string(domain.JSON(p.Parent))
			p.Mode = mode
			p.connect(t)
			request := p.request(modules)
			if mode == "wrong-context" {
				request.Context["project_ref"] = "other"
			}
			result, e := p.Adapter.Observe(context.Background(), request)
			switch mode {
			case "no-target":
				if e != nil || result.Facts["state"] != "no_target" || result.Facts["target_present"] != false || result.Facts["instruction_pointer"] != nil {
					t.Fatal(result, e)
				}
			case "unknown-state":
				if e != nil || result.Facts["state"] != "unknown" || result.Facts["context_validity"] != "unknown" {
					t.Fatal(result, e)
				}
			case "changed":
				if e != nil || result.Facts["context_validity"] != "changed" || domain.Map(result.Facts, "coverage")["completeness"] != "unknown" || len(result.Facts["modules"].([]any)) != 2 {
					t.Fatal(result, e)
				}
			case "blocked":
				if e != nil || result.Facts["context_validity"] != "unknown" || len(result.Facts["modules"].([]any)) != 0 || domain.Map(result.Facts, "coverage")["completeness"] != "unknown" {
					t.Fatal(result, e)
				}
			case "wrong-context":
				if e == nil || e.Error() != "rea_unavailable" || result.Execution != "not_started" || p.Observations.Load() != 0 {
					t.Fatal(result, e)
				}
			default:
				execution := "completed"
				if mode == "error" {
					execution = "unknown"
				}
				if e == nil || result.Execution != execution || result.Effects != "unknown" || result.Raw != nil || p.Observations.Load() != 1 {
					t.Fatal(result, e)
				}
				_, again := p.Adapter.Observe(context.Background(), request)
				if again == nil || again.Error() != "rea_unavailable" || p.Observations.Load() != 1 {
					t.Fatal("uncertain replay", again)
				}
			}
		})
	}
}
