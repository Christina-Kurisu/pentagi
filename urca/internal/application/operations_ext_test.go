package application_test

// Platform composition imports application, so these tests use its public port.

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"urca/internal/application"

	"urca/internal/domain"
	"urca/internal/ports"
)

func TestOperations_Submit_ConcurrentDuplicateAndConflictingIntent(t *testing.T) {
	f := setup(t)
	request := f.request(t, "runtime_status_observe", "same-key")
	refs := make(chan string, 16)
	failures := make(chan error, 16)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			op, e := f.A.Submit(context.Background(), f.P, domain.Copy(request))
			if e != nil {
				failures <- e
				return
			}
			refs <- domain.Text(op, "operation_ref")
		}()
	}
	wg.Wait()
	close(refs)
	close(failures)
	for e := range failures {
		t.Fatal(e)
	}
	ref := ""
	for r := range refs {
		if ref != "" && ref != r {
			t.Fatal("duplicate allocated another operation")
		}
		ref = r
	}
	op := f.terminal(t, ref)
	if domain.Map(op, "outcomes")["execution"] != "completed" || f.One.Calls.Load() != 1 {
		t.Fatal(op, f.One.Calls.Load())
	}
	if domain.Map(op, "outcomes")["delivery"] != "not_confirmed" {
		t.Fatal(op)
	}
	changed := domain.Copy(request)
	changed["bounds"] = domain.Object{"operation_timeout_ms": int64(4999)}
	v, e := domain.Strict(domain.JSON(changed), 16384)
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.A.Submit(context.Background(), f.P, v.(domain.Object))
	if e == nil || e.Error() != "intent_conflict" {
		t.Fatalf("changed intent: %v", e)
	}
	request["delivery"] = domain.Object{"wait_ms": 0}
	again, e := f.A.Submit(context.Background(), f.P, request)
	if e != nil || again["operation_ref"] != ref || f.One.Calls.Load() != 1 {
		t.Fatal(again, e)
	}
}

func TestOperations_Submit_UnknownQuarantinesFreshKeys(t *testing.T) {
	f := setup(t)
	f.One.Fault = "unknown"
	op, e := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "unknown-key"))
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.Text(op, "operation_ref")
	op = f.terminal(t, ref)
	if domain.Map(op, "outcomes")["retention"] != "failed" || op["quarantined"] != true || domain.Map(op, "outcomes")["execution"] != "unknown" {
		t.Fatal(op)
	}
	status, e := f.A.Manage(context.Background(), domain.Object{"protocol": "urca-management-v1", "request_ref": "quarantine-status", "command": domain.Object{"action": "status", "selector": domain.Object{"kind": "resource", "resource_ref": "resource-a"}}})
	if e != nil || domain.Map(domain.Map(status, "result"), "record")["reconciliation_state"] != "required" {
		t.Fatal(status, e)
	}
	_, e = f.A.Manage(context.Background(), domain.Object{"protocol": "urca-management-v1", "request_ref": "review", "command": domain.Object{"action": "request_reconciliation_review", "resource_ref": "resource-a", "expected_revision": "1", "basis_ref": "unverified-review"}})
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "fresh-key"))
	if e == nil || e.Error() != "resource_quarantined" {
		t.Fatal(e)
	}
	_, e = f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "unknown-key"))
	if e != nil || f.One.Calls.Load() != 1 {
		t.Fatal(e, f.One.Calls.Load())
	}
	baseline := domain.Map(domain.Map(load(t, "fixtures/context-registry.json"), "baseline"), "registry")
	resource := domain.Copy(domain.Map(baseline, "resources")["resource-a"].(domain.Object))
	resource["resource_ref"] = "resource-b"
	f.manage(t, "put_resource", nil, resource)
	binding := domain.Copy(domain.Map(baseline, "bindings")["binding-a"].(domain.Object))
	binding["provider_binding_ref"] = "binding-b"
	binding["binding_revision"] = "1"
	binding["resource_ref"] = "resource-b"
	binding["realization_ref"] = "fixture-b"
	binding["qualification_ref"] = "qualification-b"
	f.manage(t, "put_provider_binding", nil, binding)
	grant := domain.Copy(domain.Map(domain.Map(load(t, "fixtures/authority-registry.json"), "authority"), "grant"))
	grant["grant_revision"] = "5"
	live := domain.Map(domain.Map(grant, "scope"), "live")
	live["resource_ref"] = "resource-b"
	domain.Map(live, "context")["provider_binding_ref"] = "binding-b"
	domain.Map(live, "context")["binding_revision"] = "1"
	f.manage(t, "put_grant", "4", grant)
	claims := domain.Copy(f.Claims)
	claims["grant_revision"] = "5"
	claims["scope"] = grant["scope"]
	fresh := f.authenticate(t, claims)
	request := f.request(t, "runtime_status_observe", "new-alias-key")
	request["context"] = live["context"]
	if _, e = f.A.Submit(context.Background(), fresh, request); e == nil || e.Error() != "resource_quarantined" || f.Two.Calls.Load() != 0 {
		t.Fatal("alias escaped shared quarantine", e)
	}
}

func TestOperations_Get_CancellationBeforeAndAfterFence(t *testing.T) {
	for _, after := range []bool{false, true} {
		t.Run(fmt.Sprint(after), func(t *testing.T) {
			f := setup(t)
			started := make(chan struct{})
			release := make(chan struct{})
			var once sync.Once
			t.Cleanup(func() { once.Do(func() { close(release) }) })
			if after {
				f.One.OnEffect = func(ports.Observation) {
					close(started)
					select {
					case <-release:
					case <-time.After(5 * time.Second):
						t.Error("fixture release timed out")
					}
				}
			} else {
				f.A.BeforeFence = func(ctx context.Context, _ string) {
					close(started)
					select {
					case <-release:
					case <-ctx.Done():
					}
				}
			}
			op, e := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "cancel-key"))
			if e != nil {
				t.Fatal(e)
			}
			ref := domain.Text(op, "operation_ref")
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("dispatch boundary not reached")
			}
			op, e = f.A.Get(context.Background(), f.P, domain.Object{"context": domain.Object{"project_ref": "project-a"}, "operation_ref": ref}, true)
			if e != nil {
				t.Fatal(e)
			}
			if op["cancel_requested"] != true {
				t.Fatal(op)
			}
			if !after && domain.Map(op, "outcomes")["execution"] != "not_started" {
				t.Fatal(op)
			}
			if after && domain.Map(op, "outcomes")["execution"] != "unknown" {
				t.Fatal(op)
			}
			if after && op["known_effects"] != "unknown" {
				t.Fatal("fenced work claimed absent effects", op)
			}
			once.Do(func() { close(release) })
			op = f.terminal(t, ref)
			expected := int64(0)
			if after {
				expected = 1
			}
			t.Logf("cancel after fence=%v outcomes=%v effects=%v calls=%d", after, op["outcomes"], op["known_effects"], f.One.Calls.Load())
			if f.One.Calls.Load() != expected {
				t.Fatal(f.One.Calls.Load())
			}
			if after && domain.Map(op, "outcomes")["execution"] != "completed" {
				t.Fatal(op)
			}
		})
	}
}

func TestOperations_Submit_QueuedRevocationPreventsDispatch(t *testing.T) {
	f := setup(t)
	started := make(chan struct{})
	release := make(chan struct{})
	f.A.BeforeFence = func(ctx context.Context, _ string) {
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
		}
	}
	op, e := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "queued"))
	if e != nil {
		t.Fatal(e)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("queue boundary missing")
	}
	_, e = f.A.Manage(context.Background(), domain.Object{"protocol": "urca-management-v1", "request_ref": "revoke", "command": domain.Object{"action": "revoke_grant", "grant_ref": "grant-a", "expected_revision": "4"}})
	if e != nil {
		t.Fatal(e)
	}
	close(release)
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		var saved domain.Object
		e = f.Store.Update(context.Background(), func(tx ports.Tx) error {
			var err error
			saved, err = tx.Get("operation", domain.Text(op, "operation_ref"))
			return err
		})
		if e != nil {
			t.Fatal(e)
		}
		if saved["phase"] == "terminal" {
			t.Logf("revoked reason=%v calls=%d", saved["error"], f.One.Calls.Load())
			if domain.Map(saved, "error")["code"] != "not_authorized" || domain.Map(saved, "outcomes")["execution"] != "not_started" || f.One.Calls.Load() != 0 {
				t.Fatal(saved)
			}
			break
		}
		select {
		case <-timer.C:
			t.Fatal("queued refusal did not finish")
		case <-time.After(time.Millisecond):
		}
	}
	if _, e = f.A.Get(context.Background(), f.P, domain.Object{"context": domain.Object{"project_ref": "project-a"}, "selector": domain.Object{"operation_ref": op["operation_ref"]}}, false); e == nil || !strings.Contains(e.Error(), "not_authorized") {
		t.Fatal(e)
	}
}

func TestOperations_Submit_PrincipalNamespaceAndFixtureReplacement(t *testing.T) {
	f := setup(t)
	op, e := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "principal-key"))
	if e != nil {
		t.Fatal(e)
	}
	original := f.terminal(t, domain.Text(op, "operation_ref"))
	auth := domain.Map(load(t, "fixtures/authority-registry.json"), "authority")
	principal := domain.Copy(domain.Map(auth, "principal"))
	principal["sub"] = "principal-b"
	f.manage(t, "put_principal", nil, principal)
	grant := domain.Copy(domain.Map(auth, "grant"))
	grant["sub"] = "principal-b"
	grant["grant_ref"] = "grant-b"
	grant["grant_revision"] = "1"
	f.manage(t, "put_grant", nil, grant)
	claims := domain.Copy(f.Claims)
	claims["sub"] = "principal-b"
	claims["grant_ref"] = "grant-b"
	claims["grant_revision"] = "1"
	other := f.authenticate(t, claims)
	op, e = f.A.Submit(context.Background(), other, f.request(t, "runtime_status_observe", "principal-key"))
	if e != nil {
		t.Fatal(e)
	}
	if op["operation_ref"] == original["operation_ref"] {
		t.Fatal("principal namespace collapsed")
	}
	f.terminal(t, domain.Text(op, "operation_ref"))
	if f.One.Calls.Load() != 2 {
		t.Fatal(f.One.Calls.Load())
	}
	baseline := domain.Map(domain.Map(load(t, "fixtures/context-registry.json"), "baseline"), "registry")
	session := domain.Copy(domain.Map(baseline, "sessions")["session-a"].(domain.Object))
	session["context_revision"] = "4"
	f.manage(t, "put_research_session", "3", session)
	binding := domain.Copy(domain.Map(baseline, "bindings")["binding-a"].(domain.Object))
	binding["provider_binding_ref"] = "binding-b"
	binding["binding_revision"] = "1"
	binding["realization_ref"] = "fixture-b"
	binding["qualification_ref"] = "qualification-b"
	f.manage(t, "put_provider_binding", nil, binding)
	grant = domain.Copy(domain.Map(auth, "grant"))
	grant["grant_revision"] = "5"
	live := domain.Map(domain.Map(grant, "scope"), "live")
	c := domain.Map(live, "context")
	c["context_revision"] = "4"
	c["provider_binding_ref"] = "binding-b"
	c["binding_revision"] = "1"
	f.manage(t, "put_grant", "4", grant)
	claims = domain.Copy(f.Claims)
	claims["grant_revision"] = "5"
	claims["scope"] = grant["scope"]
	fresh := f.authenticate(t, claims)
	request := f.request(t, "runtime_status_observe", "replacement")
	request["context"] = c
	op, e = f.A.Submit(context.Background(), fresh, request)
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.Text(op, "operation_ref")
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		op = f.get(t, fresh, ref)
		if op["phase"] == "terminal" {
			break
		}
		select {
		case <-timer.C:
			t.Fatal("replacement did not finish")
		case <-time.After(time.Millisecond):
		}
	}
	facts := domain.Map(op, "result")
	if facts["state"] != "paused" || facts["instruction_pointer"] != "0xffff800000001000" || domain.Map(facts, "source")["provider_ref"] != "provider-b" || f.Two.Calls.Load() != 1 {
		t.Fatal(op)
	}
	if f.get(t, fresh, domain.Text(original, "operation_ref"))["operation_ref"] != original["operation_ref"] {
		t.Fatal("fresh authority lost historical operation")
	}
}

func TestOperations_Submit_NarrowedRightsAndBoundedPresentation(t *testing.T) {
	f := setup(t)
	claims := domain.Copy(f.Claims)
	domain.Map(domain.Map(claims, "scope"), "effects")["mutate_provider_state_possible"] = false
	narrow := f.authenticate(t, claims)
	if _, e := f.A.Submit(context.Background(), narrow, f.request(t, "runtime_status_observe", "denied-effect")); e == nil || e.Error() != "not_authorized" || f.One.Calls.Load() != 0 {
		t.Fatal(e)
	}
	request := f.request(t, "runtime_status_observe", "inline-bound")
	request["bounds"] = domain.Object{"max_inline_bytes": 1}
	op, e := f.A.Submit(context.Background(), f.P, request)
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.Text(op, "operation_ref")
	op = f.terminal(t, ref)
	if op["result"] != nil || domain.Map(op, "outcomes")["completeness"] != "partial" || domain.Map(op, "outcomes")["execution"] != "completed" || op["evidence_ref"] == nil {
		t.Fatal(op)
	}
	dup, err := f.A.Submit(context.Background(), f.P, request)
	if err != nil || !domain.Equal(dup, op) {
		t.Fatal("duplicate exceeded inline bound", err)
	}
	t.Logf("inline omitted outcomes=%v calls=%d", op["outcomes"], f.One.Calls.Load())
	claims = domain.Copy(f.Claims)
	domain.Map(domain.Map(claims, "scope"), "rights")["request_operation_cancellation"] = false
	readOnly := f.authenticate(t, claims)
	if _, e = f.A.Get(context.Background(), readOnly, domain.Object{"context": domain.Object{"project_ref": "project-a"}, "operation_ref": ref}, true); e == nil || e.Error() != "not_authorized" {
		t.Fatal(e)
	}
	if f.get(t, f.P, ref)["cancel_requested"] != false || f.One.Calls.Load() != 1 {
		t.Fatal("inspection rights changed work")
	}
}

func TestOperations_Submit_MalformedKnownReplyPreservesExecutionUncertainty(t *testing.T) {
	f := setup(t)
	f.One.Fault = "malformed"
	op, e := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "malformed"))
	if e != nil {
		t.Fatal(e)
	}
	op = f.terminal(t, domain.Text(op, "operation_ref"))
	out := domain.Map(op, "outcomes")
	if out["execution"] != "completed" || out["semantic"] != "failed" || out["retention"] != "failed" || op["known_effects"] != "unknown" || op["quarantined"] != true || op["evidence_ref"] != nil || f.One.Calls.Load() != 1 {
		t.Fatal(op)
	}
}

type terminalFailure struct {
	ports.Store
	armed atomic.Bool
}
type terminalTx struct {
	ctx context.Context
	ports.Tx
	owner *terminalFailure
}

func (t terminalTx) Put(kind, key string, value domain.Object) error {
	if e := t.ctx.Err(); e != nil {
		return e
	}
	if kind == "operation" && value["phase"] == "terminal" && domain.Map(value, "outcomes")["execution"] == "completed" && t.owner.armed.CompareAndSwap(true, false) {
		return fmt.Errorf("injected_terminal_write_failure")
	}
	return t.Tx.Put(kind, key, value)
}
func (s *terminalFailure) Update(ctx context.Context, fn func(ports.Tx) error) error {
	return s.Store.Update(ctx, func(tx ports.Tx) error { return fn(terminalTx{Tx: tx, owner: s, ctx: ctx}) })
}

func TestOperations_Submit_TerminalWriteFailurePreservesFenceAndQuarantine(t *testing.T) {
	f := setup(t)
	f.A.Close()
	fault := &terminalFailure{Store: f.Store}
	app, e := application.New(fault, f.Schemas, map[string]ports.Provider{"fixture-a": f.One}, "installation-a")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(app.Close)
	fault.armed.Store(true)
	op, e := app.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "commit-failure"))
	if e != nil {
		t.Fatal(e)
	}
	ref := domain.Text(op, "operation_ref")
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		_, e = app.Get(context.Background(), f.P, domain.Object{"context": domain.Object{"project_ref": "project-a"}, "selector": domain.Object{"operation_ref": ref}}, false)
		if e != nil && e.Error() == "continuity_failed" {
			break
		}
		select {
		case <-timer.C:
			t.Fatal("terminal fault did not surface continuity failure")
		case <-time.After(time.Millisecond):
		}
	}
	if f.One.Calls.Load() != 1 {
		t.Fatal(f.One.Calls.Load())
	}
	if _, e = app.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "fresh-after-fault")); e == nil || e.Error() != "resource_quarantined" {
		t.Fatal(e)
	}
	app.Close()
	recovered, e := application.New(f.Store, f.Schemas, map[string]ports.Provider{"fixture-a": f.One}, "installation-a")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(recovered.Close)
	saved, e := recovered.Get(context.Background(), f.P, domain.Object{"context": domain.Object{"project_ref": "project-a"}, "selector": domain.Object{"operation_ref": ref}}, false)
	if e != nil || saved["quarantined"] != true || domain.Map(saved, "outcomes")["execution"] != "unknown" || f.One.Calls.Load() != 1 {
		t.Fatal(saved, e)
	}
}

func TestOperations_Submit_RechecksDispatchReason(t *testing.T) {
	for _, reason := range []string{"timeout", "stale_context"} {
		t.Run(reason, func(t *testing.T) {
			f := setup(t)
			var clock atomic.Int64
			clock.Store(time.Now().Unix())
			f.A.Now = func() time.Time { return time.Unix(clock.Load(), 0) }
			entered, release := make(chan struct{}), make(chan struct{})
			f.A.BeforeFence = func(ctx context.Context, _ string) {
				close(entered)
				select {
				case <-release:
				case <-ctx.Done():
				case <-time.After(5 * time.Second):
					t.Error("dispatch release timed out")
				}
			}
			ctx := context.Background()
			req := f.request(t, "runtime_status_observe", "dispatch-reason")
			op, err := f.A.Submit(ctx, f.P, req)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("dispatch checkpoint timed out")
			}
			switch reason {
			case "timeout":
				clock.Add(6)
			case "stale_context":
				target := domain.Copy(domain.Map(domain.Map(domain.Map(load(t, "fixtures/context-registry.json"), "baseline"), "registry"), "targets")["target-a"].(domain.Object))
				target["enabled"] = false
				target["target_revision"] = "5"
				f.manage(t, "put_target", "4", target)
			}
			close(release)
			saved := f.terminal(t, domain.Text(op, "operation_ref"))
			out := domain.Map(saved, "outcomes")
			if err != nil || saved["phase"] != "terminal" || domain.Map(saved, "error")["code"] != reason || out["execution"] != "not_started" || out["retention"] != "not_applicable" || saved["known_effects"] != "none" || saved["evidence_ref"] != nil || f.One.Calls.Load() != 0 {
				t.Fatal("dispatch reason", saved, err)
			}
			t.Logf("reason=%s outcomes=%v calls=%d", reason, out, f.One.Calls.Load())
		})
	}
}

type evidenceFault struct{ ports.Store }
type evidenceTx struct {
	ports.Tx
	ctx context.Context
}

func (s evidenceFault) Update(ctx context.Context, fn func(ports.Tx) error) error {
	return s.Store.Update(ctx, func(tx ports.Tx) error { return fn(evidenceTx{tx, ctx}) })
}
func (tx evidenceTx) PutBlob(string, []byte) error {
	if err := tx.ctx.Err(); err != nil {
		return err
	}
	return fmt.Errorf("injected blob failure")
}

func TestOperations_Submit_PreservesFactsOnBlobFailure(t *testing.T) {
	f := setup(t)
	f.A.Close()
	app, err := application.New(evidenceFault{f.Store}, f.Schemas, map[string]ports.Provider{"fixture-a": f.One}, "installation-a")
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	f.A = app
	f.One.Fault = "changed"
	req := f.request(t, "runtime_status_observe", "blob-failure")
	op, err := app.Submit(context.Background(), f.P, req)
	if err != nil {
		t.Fatal(err)
	}
	ref := domain.Text(op, "operation_ref")
	op = f.terminal(t, ref)
	out := domain.Map(op, "outcomes")
	if out["execution"] != "completed" || out["semantic"] != "available" || out["completeness"] != "partial" || out["retention"] != "failed" || out["delivery"] != "not_confirmed" || op["known_effects"] != "occurred" || domain.Map(op, "result")["context_validity"] != "changed" || op["evidence_ref"] != nil || domain.Map(op, "error")["code"] != "retention_failed" {
		t.Fatal("lost partial facts", op)
	}
	duplicate, err := app.Submit(context.Background(), f.P, req)
	if err != nil || !domain.Equal(duplicate, op) || f.One.Calls.Load() != 1 {
		t.Fatal("replayed", err, duplicate)
	}
	t.Logf("effects=%v outcomes=%v evidence=%v calls=%d", op["known_effects"], out, op["evidence_ref"], f.One.Calls.Load())
}

type mismatchedProvider struct {
	ports.Provider
	field string
}

func (p mismatchedProvider) Observe(ctx context.Context, r ports.Observation) (ports.Result, error) {
	result, err := p.Provider.Observe(ctx, r)
	if err == nil {
		switch p.field {
		case "context":
			domain.Map(result.Facts, "context")["target_ref"] = "target-b"
		case "source":
			domain.Map(result.Facts, "source")["realization_ref"] = "fixture-b"
		case "space":
			domain.Map(result.Facts, "native_identity")["address_space_ref"] = "space-b"
		}
	}
	return result, err
}

func TestOperations_Submit_RejectsUnrelatedProviderFactsWithoutFallback(t *testing.T) {
	for _, field := range []string{"context", "source", "space"} {
		t.Run(field, func(t *testing.T) {
			f := setup(t)
			f.A.Providers["fixture-a"] = mismatchedProvider{f.One, field}
			req := f.request(t, "runtime_status_observe", "unrelated")
			op, err := f.A.Submit(context.Background(), f.P, req)
			if err != nil {
				t.Fatal(err)
			}
			op = f.terminal(t, domain.Text(op, "operation_ref"))
			out := domain.Map(op, "outcomes")
			if out["execution"] != "completed" || out["semantic"] != "failed" || op["quarantined"] != true || op["result"] != nil || op["evidence_ref"] != nil || domain.Map(op, "error")["code"] != "provider_failed" {
				t.Fatal("unrelated facts accepted", out)
			}
			dup, err := f.A.Submit(context.Background(), f.P, req)
			if err != nil || dup["operation_ref"] != op["operation_ref"] || f.One.Calls.Load() != 1 || f.Two.Calls.Load() != 0 {
				t.Fatal("fallback or replay", err)
			}
		})
	}
}

type changedEffects struct {
	ports.Provider
	changed atomic.Bool
}

func (p *changedEffects) Qualification() ports.Qualification {
	q := p.Provider.Qualification()
	if p.changed.Load() {
		q.Effects["mutate_provider_state_possible"] = false
	}
	return q
}

func TestOperations_Submit_RefusesChangedEffectsBeforeDispatch(t *testing.T) {
	f := setup(t)
	provider := &changedEffects{Provider: f.One}
	f.A.Providers["fixture-a"] = provider
	f.A.BeforeFence = func(context.Context, string) { provider.changed.Store(true) }
	op, err := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "effect-drift"))
	if err != nil {
		t.Fatal(err)
	}
	op = f.terminal(t, domain.Text(op, "operation_ref"))
	if domain.Map(op, "error")["code"] != "stale_context" || domain.Map(op, "outcomes")["execution"] != "not_started" || f.One.Calls.Load() != 0 || f.Two.Calls.Load() != 0 {
		t.Fatal("changed effects dispatched", op["error"])
	}
}
