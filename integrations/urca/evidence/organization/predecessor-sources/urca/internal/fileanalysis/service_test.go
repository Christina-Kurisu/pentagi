package fileanalysis

import (
	"context"
	"testing"

	"urca/internal/domain"
	"urca/internal/ports"
)

func TestService_New_RecoversFenceWithoutAnalysisAndPreservesQuarantine(t *testing.T) {
	p := &providerFixture{reply: Reply{Execution: "completed", Cleanup: "confirmed"}}
	s, store := serviceFixture(t, p)
	r := requestFixture("crashed")
	op, e := s.Submit(context.Background(), "operator-a", r)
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
	restarted, e := New(store, p, configFixture())
	if e != nil {
		t.Fatal(e)
	}
	defer restarted.Close()
	op, e = restarted.Submit(context.Background(), "operator-a", r)
	if e != nil || op["phase"] != "terminal" || domain.Map(op, "outcomes")["execution"] != "unknown" || op["quarantined"] != true || p.calls.Load() != 1 {
		t.Fatal(op, e, p.calls.Load())
	}
	_, e = restarted.Submit(context.Background(), "operator-a", requestFixture("fresh"))
	requireCode(t, e, "resource_quarantined")
}
