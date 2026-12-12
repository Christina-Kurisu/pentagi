package fileanalysis

import (
	"context"
	"sync"
	"testing"
	"time"

	"urca/internal/domain"
)

func TestQuery_Get_ValidatesConcurrentRequestsAfterSchemaMutation(t *testing.T) {
	p := &providerFixture{reply: Reply{Execution: "completed", Cleanup: "confirmed", Facts: domain.Object{"pseudocode": "retained"}}}
	s, _ := serviceFixture(t, p)
	op, e := s.Submit(context.Background(), "operator-a", requestFixture("parallel-reads"))
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.Text(op, "operation_ref")
	terminal(t, s, ref)
	schema := Schema("operation_get")
	schema["additionalProperties"] = true
	domain.Map(domain.Map(schema, "properties"), "selector")["additionalProperties"] = true

	var wg sync.WaitGroup
	for worker := 0; worker < 12; worker++ {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			for read := 0; read < 10; read++ {
				r := domain.Object{"context": contextObject(configFixture().Context), "selector": domain.Object{"operation_ref": ref}}
				got, e := s.Get(ctx, "operator-a", r)
				if e != nil || got["operation_ref"] != ref || domain.Map(got, "result")["pseudocode"] != "retained" {
					t.Error(got, e)
					return
				}
				for _, invalid := range []domain.Object{
					{"context": r["context"], "selector": r["selector"], "unexpected": true},
					{"context": r["context"], "selector": domain.Object{"operation_ref": ref, "unexpected": true}},
				} {
					_, e = s.Get(ctx, "operator-a", invalid)
					if e == nil || e.Error() != "invalid_request" {
						t.Error("invalid request accepted", e)
						return
					}
				}
			}
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("concurrent reads did not finish")
	}
	if p.calls.Load() != 1 {
		t.Fatal("reads dispatched analysis", p.calls.Load())
	}
}
