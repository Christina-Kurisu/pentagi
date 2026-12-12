package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFixture_Handle_PreservesWireAndCounts(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "trace.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	trace := &transcript{f: f}
	s := httptest.NewServer(fixtureHandler("../../URCA_INITIAL_CONTRACT_EXAMPLES.json", trace))
	defer s.Close()
	output := filepath.Join(dir, "report.json")
	if err := probe(context.Background(), s.URL+"/mcp", output, trace, s.URL+"/counts"); err != nil {
		t.Fatal(err)
	}
	r := decode(readFile(output)).(map[string]any)
	calls := r["calls"].(map[string]any)
	for _, shape := range []string{"A", "B"} {
		status := calls[shape+"/status.observe"].(map[string]any)["structuredContent"].(map[string]any)
		if status["execution_state"] != "paused" || status["process_id"] != "4242" || status["instruction_location"].(map[string]any)["value"] != "0xffff800000001000" {
			t.Fatalf("%s status facts: %v", shape, status)
		}
		modules := calls[shape+"/modules.list"].(map[string]any)["structuredContent"].(map[string]any)
		if modules["inventory_coverage"] != "unknown" || modules["delivered_items"] != json.Number("2") {
			t.Fatalf("%s module facts: %v", shape, modules)
		}
	}
	wire := calls["wire"].(map[string]any)["structuredContent"].(map[string]any)
	if got := wire["integers"].([]any)[4]; got != json.Number("18446744073709551615") {
		t.Fatalf("uint64 changed: %v", got)
	}
	page := calls["page/0"].(map[string]any)["structuredContent"].(map[string]any)
	if page["content_sha256"] != "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6" {
		t.Fatalf("evidence digest changed: %v", page)
	}
	b, err := base64.StdEncoding.DecodeString(page["data_base64"].(string))
	if err != nil || string(b) != `{"capture":"source-fixtu` {
		t.Fatalf("first evidence bytes: %q, %v", b, err)
	}
	before := r["counts_before_evidence"].(map[string]any)["observations"]
	after := r["counts_after_evidence"].(map[string]any)["observations"]
	if before != json.Number("4") || after != json.Number("4") {
		t.Fatalf("observation count before/after paging: %v/%v", before, after)
	}
}
