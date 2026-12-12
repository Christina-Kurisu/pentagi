package fileanalysis

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"urca/internal/domain"
	"urca/internal/ports"
)

func TestHistory_OpenHistory_RetainsOriginalEvidenceAndRefusesDispatch(t *testing.T) {
	p := &providerFixture{reply: Reply{Execution: "completed", Cleanup: "confirmed", Facts: domain.Object{"pseudocode": "retained fact"}, Source: []byte(`{"source":"preserved"}`)}}
	s, store := serviceFixture(t, p)
	request := requestFixture("retained-history")
	op, e := s.Submit(context.Background(), "operator-a", request)
	if e != nil {
		t.Fatal(e)
	}
	op = terminal(t, s, domain.Text(op, "operation_ref"))
	s.Close()
	history, e := OpenHistory(store)
	if e != nil {
		t.Fatal(e)
	}
	defer history.Close()
	got, e := history.Get(context.Background(), "operator-a", domain.Object{"context": request["context"], "selector": domain.Object{"client_operation_key": "retained-history"}})
	if e != nil || got["operation_ref"] != op["operation_ref"] || got["evidence_ref"] != op["evidence_ref"] || domain.Map(got, "result")["pseudocode"] != "retained fact" {
		t.Fatal(got, e)
	}
	ref := domain.Text(op, "evidence_ref")
	page, e := history.Read(context.Background(), "operator-a", domain.Object{"context": request["context"], "evidence_ref": ref, "expected_sha256": strings.TrimPrefix(ref, "fe-"), "offset": 0, "limit": 16384})
	if e != nil {
		t.Fatal(e)
	}
	raw, e := base64.StdEncoding.DecodeString(domain.Text(page, "data_base64"))
	if e != nil || domain.Digest(raw) != strings.TrimPrefix(ref, "fe-") {
		t.Fatal("retained bytes changed", e)
	}
	for _, key := range []string{"retained-history", "fresh-history"} {
		_, e = history.Submit(context.Background(), "operator-a", requestFixture(key))
		requireCode(t, e, "history_only")
	}
	_, e = history.Submit(context.Background(), "another-owner", request)
	requireCode(t, e, "not_authorized")
	if p.calls.Load() != 1 {
		t.Fatal("history mode used provider", p.calls.Load())
	}
}

func TestHistory_OpenHistory_RecoversUncertaintyWithoutClearingQuarantine(t *testing.T) {
	p := &providerFixture{reply: Reply{Execution: "completed", Cleanup: "confirmed"}}
	s, store := serviceFixture(t, p)
	op, e := s.Submit(context.Background(), "operator-a", requestFixture("interrupted-history"))
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.Text(op, "operation_ref")
	terminal(t, s, ref)
	s.Close()
	e = store.Update(context.Background(), func(tx ports.Tx) error {
		row, e := tx.Get("file.operation", ref)
		if e != nil {
			return e
		}
		row["phase"] = "fenced"
		return tx.Put("file.operation", ref, row)
	})
	if e != nil {
		t.Fatal(e)
	}
	history, e := OpenHistory(store)
	if e != nil {
		t.Fatal(e)
	}
	got, e := history.Get(context.Background(), "operator-a", domain.Object{"context": contextObject(configFixture().Context), "selector": domain.Object{"operation_ref": ref}})
	if e != nil || domain.Map(got, "outcomes")["execution"] != "unknown" || got["quarantined"] != true {
		t.Fatal(got, e)
	}
	history.Close()
	active, e := New(store, p, configFixture())
	if e != nil {
		t.Fatal(e)
	}
	defer active.Close()
	_, e = active.Submit(context.Background(), "operator-a", requestFixture("new-after-history"))
	requireCode(t, e, "resource_quarantined")
	if p.calls.Load() != 1 {
		t.Fatal(p.calls.Load())
	}
}
