//go:build rea && linux

package reaqual

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestSemantic_QualifySemantic_RoutesOnlyIndividuallyApprovedNativeContracts(t *testing.T) {
	endpoint, token := os.Getenv("PENTAGI_REA_SEMANTIC_ENDPOINT"), os.Getenv("PENTAGI_REA_SEMANTIC_TOKEN_FILE")
	if endpoint == "" || token == "" {
		t.Fatal("semantic tier requires PENTAGI_REA_SEMANTIC_ENDPOINT and PENTAGI_REA_SEMANTIC_TOKEN_FILE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	report, err := QualifySemantic(ctx, endpoint, token)
	raw, _ := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatalf("semantic qualification: %v; report=%s", err, raw)
	}
	if report.ApplicationActivation != "disabled" || report.NativeReadiness != "unverified" || len(report.Catalog.Tools) != 3 {
		t.Fatalf("scope changed: %s", raw)
	}
	want := []string{"unapproved status", "unapproved modules", "foreign flow", "foreign role", "stale policy", "stale generation", "unapproved Evidence reader"}
	if len(report.Denied) != len(want) {
		t.Fatalf("denials: %v", report.Denied)
	}
	for i, label := range want {
		if report.Denied[i] != label {
			t.Fatalf("denial[%d]=%q", i, report.Denied[i])
		}
	}
	var modules struct {
		Structured struct {
			Links      []string `json:"evidence_links"`
			Normalized struct {
				Identity    string `json:"identity"`
				Observation struct {
					Data struct {
						Disposition string `json:"disposition"`
						Inventory   struct {
							Data struct {
								Coverage string `json:"coverage"`
							} `json:"data"`
						} `json:"inventory"`
					} `json:"data"`
				} `json:"observation"`
			} `json:"normalized_result"`
		} `json:"structuredContent"`
	}
	if json.Unmarshal(report.Modules, &modules) != nil || len(modules.Structured.Links) != 3 || modules.Structured.Normalized.Identity != "unverified" || modules.Structured.Normalized.Observation.Data.Disposition != "observed_unverified" || modules.Structured.Normalized.Observation.Data.Inventory.Data.Coverage != "unknown" {
		t.Fatalf("original module Evidence lost: %s", report.Modules)
	}
	var page struct {
		Meta struct {
			Provenance struct {
				Untrusted bool `json:"untrusted_content"`
			} `json:"provenance"`
		} `json:"_meta"`
		Structured struct {
			Text string `json:"text"`
			Next *int   `json:"next_offset"`
		} `json:"structuredContent"`
	}
	var readEvidence struct {
		Operation string   `json:"operation"`
		Links     []string `json:"evidence_links"`
	}
	if json.Unmarshal(report.Read, &page) != nil || !page.Meta.Provenance.Untrusted || page.Structured.Next != nil || json.Unmarshal([]byte(page.Structured.Text), &readEvidence) != nil || readEvidence.Operation != "observe_debugger_modules" || len(readEvidence.Links) != 3 {
		t.Fatalf("approved exact Evidence reader lost the complete record: %s", report.Read)
	}
	if path := os.Getenv("PENTAGI_REA_SEMANTIC_GO_REPORT"); path != "" {
		if err := os.WriteFile(path, append(raw, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
