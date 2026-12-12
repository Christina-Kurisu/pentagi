package fileanalysis

import (
	"context"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"urca/internal/adapters/sqlite"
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

func TestService_Submit_RetainsImmutableIntentEvidenceAndRestartWithoutReplay(t *testing.T) {
	p := &providerFixture{reply: Reply{Execution: "completed", Cleanup: "confirmed", Facts: domain.Object{"pseudocode": "return a1 ^ 0x51A1u;"}, Source: []byte(`{"original":"provider answer"}`)}}
	s, store := serviceFixture(t, p)
	r := requestFixture("same-key")
	op, e := s.Submit(context.Background(), "operator-a", r)
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.Text(op, "operation_ref")
	op = terminal(t, s, ref)
	if domain.Map(op, "outcomes")["retention"] != "saved" || domain.Map(op, "outcomes")["execution"] != "completed" || domain.Map(op, "outcomes")["semantic"] != "succeeded" || domain.Map(op, "result")["pseudocode"] != "return a1 ^ 0x51A1u;" {
		t.Fatal(op)
	}
	if op["cleanup"] != "confirmed" || op["quarantined"] != false || op["request"] != nil {
		t.Fatal(op)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			duplicate, e := s.Submit(context.Background(), "operator-a", r)
			if e != nil || duplicate["operation_ref"] != ref {
				t.Error(duplicate, e)
			}
		}()
	}
	wg.Wait()
	r["delivery"] = domain.Object{"wait_ms": 20000}
	r["bounds"] = domain.Object{"operation_timeout_ms": 180000, "max_inline_bytes": 8192}
	if duplicate, e := s.Submit(context.Background(), "operator-a", r); e != nil || duplicate["operation_ref"] != ref {
		t.Fatal(duplicate, e)
	}
	changed := domain.Copy(r)
	domain.Map(changed, "arguments")["procedure"] = "OtherFunction"
	_, e = s.Submit(context.Background(), "operator-a", changed)
	requireCode(t, e, "intent_conflict")
	changed = domain.Copy(r)
	domain.Map(changed, "bounds")["operation_timeout_ms"] = 1000
	_, e = s.Submit(context.Background(), "operator-a", changed)
	requireCode(t, e, "intent_conflict")
	evidence := domain.Text(op, "evidence_ref")
	read := domain.Object{"context": contextObject(configFixture().Context), "evidence_ref": evidence, "offset": 0, "limit": 73, "expected_sha256": strings.TrimPrefix(evidence, "fe-")}
	var raw []byte
	for page := 0; page < 100; page++ {
		part, e := s.Read(context.Background(), "operator-a", read)
		if e != nil {
			t.Fatal(e)
		}
		data, e := base64.StdEncoding.DecodeString(domain.Text(part, "data_base64"))
		if e != nil {
			t.Fatal(e)
		}
		raw = append(raw, data...)
		if part["next_offset"] == nil {
			break
		}
		read["offset"] = part["next_offset"]
	}
	if domain.Digest(raw) != strings.TrimPrefix(evidence, "fe-") {
		t.Fatal("evidence bytes changed")
	}
	container := document(raw)
	source, e := base64.StdEncoding.DecodeString(domain.Text(container, "source_base64"))
	if e != nil || string(source) != `{"original":"provider answer"}` {
		t.Fatal(string(source), e)
	}
	read["expected_sha256"] = strings.Repeat("a", 64)
	_, e = s.Read(context.Background(), "operator-a", read)
	requireCode(t, e, "digest_mismatch")
	s.Close()
	restarted, e := New(store, p, configFixture())
	if e != nil {
		t.Fatal(e)
	}
	defer restarted.Close()
	duplicate, e := restarted.Submit(context.Background(), "operator-a", r)
	if e != nil || duplicate["operation_ref"] != ref || p.calls.Load() != 1 {
		t.Fatal(duplicate, e, p.calls.Load())
	}
	t.Logf("typed provider_invocations=%d after duplicates and restart", p.calls.Load())
	changedConfig := configFixture()
	changedConfig.SHA256 = strings.Repeat("b", 64)
	_, e = New(store, p, changedConfig)
	requireCode(t, e, "binding_changed")
}

func TestService_Submit_FencesBeforeDispatchAndRejectsOtherOwnersAndBusyRequests(t *testing.T) {
	p := &providerFixture{entered: make(chan struct{}, 1), release: make(chan struct{}), reply: Reply{Execution: "unknown", Cleanup: "unverified", Code: "provider_dispatch_unknown"}}
	s, store := serviceFixture(t, p)
	r := requestFixture("fenced")
	_, e := s.Submit(context.Background(), "other-owner", r)
	requireCode(t, e, "not_authorized")
	wrong := domain.Copy(r)
	domain.Map(wrong, "context")["artifact_ref"] = "different"
	_, e = s.Submit(context.Background(), "operator-a", wrong)
	requireCode(t, e, "stale_context")
	op, e := s.Submit(context.Background(), "operator-a", r)
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.Text(op, "operation_ref")
	select {
	case <-p.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("provider never entered")
	}
	e = store.Update(context.Background(), func(tx ports.Tx) error {
		stored, e := tx.Get("file.operation", ref)
		if e != nil {
			return e
		}
		if stored["phase"] != "fenced" || domain.Text(stored, "intent_sha256") == "" {
			t.Error(stored)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Submit(context.Background(), "operator-a", requestFixture("fresh"))
	requireCode(t, e, "resource_busy")
	duplicate, e := s.Submit(context.Background(), "operator-a", r)
	if e != nil || duplicate["operation_ref"] != ref || p.calls.Load() != 1 {
		t.Fatal(duplicate, e)
	}
	lookup := domain.Object{"context": r["context"], "selector": domain.Object{"operation_ref": ref}}
	_, e = s.Get(context.Background(), "other-owner", lookup)
	requireCode(t, e, "not_authorized")
	close(p.release)
	op = terminal(t, s, ref)
	if domain.Map(op, "outcomes")["execution"] != "unknown" || op["quarantined"] != true {
		t.Fatal(op)
	}
	_, e = s.Submit(context.Background(), "operator-a", requestFixture("fresh"))
	requireCode(t, e, "resource_quarantined")
	if p.calls.Load() != 1 {
		t.Fatal(p.calls.Load())
	}
}

type retentionFault struct {
	ports.Store
	fail atomic.Bool
}
type retentionTx struct {
	ports.Tx
	ctx   context.Context
	owner *retentionFault
}

func (t retentionTx) PutBlob(ref string, raw []byte) error {
	if e := t.ctx.Err(); e != nil {
		return e
	}
	if t.owner.fail.CompareAndSwap(true, false) {
		return fmt.Errorf("injected_source_write_failure")
	}
	return t.Tx.PutBlob(ref, raw)
}
func (s *retentionFault) Update(ctx context.Context, fn func(ports.Tx) error) error {
	return s.Store.Update(ctx, func(tx ports.Tx) error { return fn(retentionTx{Tx: tx, ctx: ctx, owner: s}) })
}

func TestService_Submit_RetainsKnownExecutionWhenSourceRetentionFails(t *testing.T) {
	p := &providerFixture{reply: Reply{Execution: "completed", Cleanup: "confirmed", Facts: domain.Object{"pseudocode": "known"}, Source: []byte(`{"original":true}`)}}
	s, store := serviceFixture(t, p)
	s.Close()
	fault := &retentionFault{Store: store}
	fault.fail.Store(true)
	app, e := New(fault, p, configFixture())
	if e != nil {
		t.Fatal(e)
	}
	defer app.Close()
	op, e := app.Submit(context.Background(), "operator-a", requestFixture("retention-failed"))
	if e != nil {
		t.Fatal(e)
	}
	op = terminal(t, app, domain.Text(op, "operation_ref"))
	if domain.Map(op, "outcomes")["execution"] != "completed" || domain.Map(op, "outcomes")["retention"] != "failed" || op["evidence_ref"] != nil || op["error"] != "retention_failed" || domain.Map(op, "result")["pseudocode"] != "known" || p.calls.Load() != 1 {
		t.Fatal(op, p.calls.Load())
	}
}

func TestService_Submit_MapsProviderFailuresWithoutReplay(t *testing.T) {
	for _, test := range []struct {
		mode, execution, code string
		quarantine            bool
		analyze               int
	}{
		{"lost", "unknown", "provider_dispatch_unknown", true, 1},
		{"schema", "not_started", "provider_schema_changed", false, 0},
		{"hash", "completed", "artifact_identity_mismatch", false, 0},
		{"unavailable", "not_started", "analysis_provider_unavailable", false, 0},
	} {
		t.Run(test.mode, func(t *testing.T) {
			p := remoteFixture(t, test.mode)
			provider, e := NewREA(p.config)
			if e != nil {
				t.Fatal(e)
			}
			base, store := serviceFixture(t, &providerFixture{})
			base.Close()
			// Each selected provider endpoint is sealed into its own private state.
			e = store.Update(context.Background(), func(tx ports.Tx) error { return tx.Delete("file.config", "binding") })
			if e != nil {
				t.Fatal(e)
			}
			s, e := New(store, provider, p.config)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			r := requestFixture("provider-failure")
			op, e := s.Submit(context.Background(), "operator-a", r)
			if e != nil {
				t.Fatal(e)
			}
			ref := domain.Text(op, "operation_ref")
			op = terminal(t, s, ref)
			if domain.Map(op, "outcomes")["execution"] != test.execution || op["error"] != test.code || op["quarantined"] != test.quarantine || domain.Map(op, "outcomes")["semantic"] != "failed" {
				t.Fatal(op)
			}
			duplicate, e := s.Submit(context.Background(), "operator-a", r)
			if e != nil || duplicate["operation_ref"] != ref || p.count("analyze_function") != test.analyze {
				t.Fatal(duplicate, e, p.names)
			}
		})
	}
}

func TestService_Get_ValidatesConcurrentRequestsAfterSchemaMutation(t *testing.T) {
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

func TestService_Submit_RejectsInvalidProviderOutcomes(t *testing.T) {
	for _, test := range []struct{ name, execution, cleanup, expected string }{
		{"unknown execution value", "invalid", "confirmed", "unknown"},
		{"unknown cleanup value", "completed", "invalid", "completed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := &providerFixture{reply: Reply{Execution: test.execution, Cleanup: test.cleanup, Facts: domain.Object{"pseudocode": "return 7;"}}}
			app, _ := serviceFixture(t, p)
			op, e := app.Submit(context.Background(), "operator-a", requestFixture("invalid-outcome"))
			if e != nil {
				t.Fatal(e)
			}
			op = terminal(t, app, domain.Text(op, "operation_ref"))
			if domain.Map(op, "outcomes")["execution"] != test.expected || op["cleanup"] != "unverified" || op["quarantined"] != true || op["error"] != "provider_result_invalid" {
				t.Fatal(op)
			}
			_, e = app.Submit(context.Background(), "operator-a", requestFixture("fresh-after-invalid"))
			requireCode(t, e, "resource_quarantined")
			if p.calls.Load() != 1 {
				t.Fatal(p.calls.Load())
			}
		})
	}
}

type pendingStore struct {
	ports.Store
	updates atomic.Int32
	entered chan struct{}
}

func (p *pendingStore) Update(ctx context.Context, fn func(ports.Tx) error) error {
	if p.updates.Add(1) == 3 {
		close(p.entered)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
			return fmt.Errorf("pending shutdown timed out")
		}
	}
	return p.Store.Update(ctx, fn)
}

func TestService_Close_PreservesDispatchBoundaryOnRestart(t *testing.T) {
	for _, tc := range []struct {
		phase, execution, admission string
		calls                       int32
	}{
		{"pending", "not_started", "available", 0},
		{"fenced", "unknown", "resource_quarantined", 1},
	} {
		t.Run(tc.phase, func(t *testing.T) {
			ctx := context.Background()
			p := &providerFixture{entered: make(chan struct{}, 1), release: make(chan struct{})}
			seed, store := serviceFixture(t, p)
			seed.Close()
			var db ports.Store = store
			var entered <-chan struct{} = p.entered
			if tc.phase == "pending" {
				gate := &pendingStore{Store: store, entered: make(chan struct{})}
				db = gate
				entered = gate.entered
			}
			s, err := New(db, p, configFixture())
			if err != nil {
				t.Fatal(err)
			}
			req := requestFixture("shutdown")
			op, err := s.Submit(ctx, "operator-a", req)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("dispatch checkpoint never reached")
			}
			if state, err := s.Readiness(ctx); err != nil || state != "resource_busy" {
				t.Errorf("active: %q %v", state, err)
			}
			done := make(chan struct{})
			go func() { s.Close(); close(done) }()
			select {
			case <-done:
			case <-time.After(6 * time.Second):
				t.Fatal("shutdown did not finish")
			}
			_, err = s.Readiness(ctx)
			requireCode(t, err, "unavailable")
			current, err := New(store, p, configFixture())
			if err != nil {
				t.Fatal(err)
			}
			defer current.Close()
			recovered, err := current.Submit(ctx, "operator-a", req)
			if err != nil || recovered["operation_ref"] != op["operation_ref"] || recovered["phase"] != "terminal" || domain.Map(recovered, "outcomes")["execution"] != tc.execution || recovered["quarantined"] != (tc.phase == "fenced") || p.calls.Load() != tc.calls {
				t.Fatal("unexpected restart", recovered, err, p.calls.Load())
			}
			if status, e := current.Readiness(ctx); e != nil || status != tc.admission {
				t.Fatalf("after restart: %q %v", status, e)
			}
			t.Logf("execution=%s admission=%s provider_invocations=%d", tc.execution, tc.admission, p.calls.Load())
		})
	}
}

func TestService_Submit_PreservesFactsAfterCleanupFailure(t *testing.T) {
	p := remoteFixture(t, "cleanup")
	provider, err := NewREA(p.config)
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s, err := New(store, provider, p.config)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req := requestFixture("late-failure")
	op, err := s.Submit(context.Background(), "operator-a", req)
	if err != nil {
		t.Fatal(err)
	}
	ref := domain.Text(op, "operation_ref")
	op = terminal(t, s, ref)
	out := domain.Map(op, "outcomes")
	if op["cleanup"] != "unverified" || op["quarantined"] != true || op["error"] != "cleanup_unverified" || out["execution"] != "completed" || out["semantic"] != "succeeded" || out["completeness"] != "selected_function_only" || out["retention"] != "saved" || out["delivery"] != "not_confirmed" || op["evidence_ref"] == nil || !strings.Contains(domain.Text(domain.Map(op, "result"), "pseudocode"), "return a1 ^ 0x51A1u;") {
		t.Fatal("lost facts after cleanup", op)
	}
	dup, err := s.Submit(context.Background(), "operator-a", req)
	if err != nil || !domain.Equal(dup, op) {
		t.Fatal(dup, err)
	}
	_, err = s.Submit(context.Background(), "operator-a", requestFixture("another"))
	requireCode(t, err, "resource_quarantined")
	if p.count("open_binary") != 1 || p.count("analyze_function") != 1 || p.count("close_binary") != 1 {
		t.Fatal("unexpected replay", p.names)
	}
	t.Logf("cleanup=%v outcomes=%v native=%v", op["cleanup"], out, p.names)
}

func TestService_Submit_RejectsMissingOrForeignFacts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		facts domain.Object
	}{
		{"missing", nil}, {"incomplete", domain.Object{"artifact_ref": "artifact-a"}}, {"foreign", domain.Object{"pseudocode": "fixture", "artifact_ref": "artifact-b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &providerFixture{reply: Reply{Execution: "completed", Cleanup: "confirmed", Facts: tc.facts}}
			s, _ := serviceFixture(t, p)
			req := requestFixture("missing-facts")
			op, err := s.Submit(context.Background(), "operator-a", req)
			if err != nil {
				t.Fatal(err)
			}
			op = terminal(t, s, domain.Text(op, "operation_ref"))
			if op["error"] != "provider_result_invalid" || op["result"] != nil || op["quarantined"] != true || domain.Map(op, "outcomes")["semantic"] != "failed" {
				t.Fatal("invalid facts accepted", op)
			}
			dup, err := s.Submit(context.Background(), "operator-a", req)
			if err != nil || dup["operation_ref"] != op["operation_ref"] || p.calls.Load() != 1 {
				t.Fatal("duplicate replay", err)
			}
		})
	}
}
