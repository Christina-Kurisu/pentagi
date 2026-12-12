package application

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"urca/internal/capabilities/runtimeobservation"
	"urca/internal/domain"
	"urca/internal/ports"
)

func catalog() []domain.Object            { return runtimeobservation.Catalog() }
func identity(alias string) domain.Object { return runtimeobservation.Identity(alias) }
func keyRef(p Principal, c domain.Object, key string) string {
	return string(domain.JSON([]string{domain.Text(p.Claims, "iss"), domain.Text(p.Claims, "sub"), domain.Text(c, "project_ref"), key}))
}

func (a *App) Submit(ctx context.Context, p Principal, request domain.Object) (domain.Object, error) {
	var result domain.Object
	var queued string
	var deadline time.Time
	err := a.Store.Update(ctx, func(tx ports.Tx) error {
		if e := a.current(tx, p); e != nil {
			return e
		}
		c := domain.Map(request, "context")
		if c == nil {
			return fmt.Errorf("invalid_request")
		}
		key := domain.Text(request, "client_operation_key")
		if key == "" || len(key) > 128 || c["project_ref"] != domain.Map(p.Claims, "scope")["project_ref"] {
			return fmt.Errorf("invalid_request")
		}
		selector := domain.Object{"issuer": p.Claims["iss"], "subject": p.Claims["sub"], "project_ref": c["project_ref"], "client_operation_key": key}
		if e := a.Validator.Valid("submission", "KeyScope", selector); e != nil {
			return e
		}
		index := keyRef(p, c, key)
		saved, e := tx.Get("intent", index)
		if e != nil {
			return e
		}
		if saved != nil {
			op, e := tx.Get("operation", domain.Text(saved, "operation_ref"))
			if e != nil || op == nil {
				return fmt.Errorf("unavailable")
			}
			if e = a.permit(tx, p, "read_operation_state", domain.Text(c, "project_ref"), op); e != nil {
				return e
			}
			if saved["intent_codec"] != "urca-intent-v1" {
				return fmt.Errorf("unavailable")
			}
			if request["intent_codec"] != saved["intent_codec"] {
				return fmt.Errorf("intent_conflict")
			}
			if domain.Map(request, "capability")["contract_version"] != domain.Map(op, "capability")["contract_version"] {
				return fmt.Errorf("intent_conflict")
			}
			if e = a.Validator.Valid("submission", "Submission", request); e != nil {
				return e
			}
			bytes, digest, e := domain.Commit(request, p.Origin())
			if e != nil {
				return e
			}
			stored, e := base64.StdEncoding.DecodeString(domain.Text(saved, "intent_bytes_base64"))
			if e != nil || domain.Digest(stored) != saved["intent_sha256"] {
				return fmt.Errorf("unavailable")
			}
			if string(bytes) != string(stored) || digest != saved["intent_sha256"] {
				return fmt.Errorf("intent_conflict")
			}
			result, e = a.present(tx, op)
			return e
		}
		if e = a.Validator.Valid("submission", "Submission", request); e != nil {
			return e
		}
		alias := domain.Text(domain.Map(request, "capability"), "alias")
		if !domain.Equal(request["capability"], identity(alias)) {
			return fmt.Errorf("unsupported")
		}
		binding, resource, e := a.Resolve(tx, p, request)
		if e != nil {
			return e
		}
		group := domain.Text(resource, "coordination_domain_ref")
		state, e := tx.Get("group", group)
		if e != nil {
			return e
		}
		if state != nil {
			if state["quarantined"] == true {
				return fmt.Errorf("resource_quarantined")
			}
			if domain.Text(state, "active_operation_ref") != "" {
				return fmt.Errorf("resource_busy")
			}
		}
		rows, e := tx.List("intent")
		if e != nil {
			return e
		}
		if len(rows) >= 64 {
			return fmt.Errorf("capacity_exhausted")
		}
		bytes, digest, e := domain.Commit(request, p.Origin())
		if e != nil {
			return e
		}
		ref, attempt := domain.Ref(), domain.Ref()
		effects := domain.Copy(a.Providers[domain.Text(binding, "realization_ref")].Qualification().Effects)
		op := domain.Object{"operation_ref": ref, "attempt_ref": attempt, "project_ref": c["project_ref"], "origin": p.Origin(), "client_operation_key": key, "capability": request["capability"], "context": c, "resource_ref": resource["resource_ref"], "coordination_domain_ref": group, "phase": "pending", "outcomes": domain.Object{"execution": "not_started", "semantic": "unavailable", "completeness": "unknown", "retention": "pending", "delivery": "not_confirmed"}, "cancel_requested": false, "quarantined": false, "declared_effects": effects, "known_effects": "none", "result": nil, "evidence_ref": nil, "error": nil}
		if e = a.Validator.Valid("operation", "OperationRecord", op); e != nil {
			return e
		}
		if e = tx.Put("operation", ref, op); e != nil {
			return e
		}
		if e = tx.Put("intent", index, domain.Object{"operation_ref": ref, "intent_codec": "urca-intent-v1", "intent_bytes_base64": base64.StdEncoding.EncodeToString(bytes), "intent_sha256": digest}); e != nil {
			return e
		}
		budget := domain.Number(domain.Map(request, "bounds"), "operation_timeout_ms", 5000)
		deadline = time.Now().Add(time.Duration(budget) * time.Millisecond)
		maxItems := domain.Number(domain.Map(request, "arguments"), "max_items", 128)
		if e = tx.Put("dispatch", ref, domain.Object{"request": request, "realization_ref": binding["realization_ref"], "deadline_ms": json.Number(strconv.FormatInt(a.Now().Add(time.Duration(budget)*time.Millisecond).UnixMilli(), 10)), "max_items": json.Number(strconv.FormatInt(maxItems, 10)), "authority": domain.Copy(p.Claims), "verification_kid": p.Kid, "policy_profile": "urca-private-single-host-v1"}); e != nil {
			return e
		}
		if e = a.group(tx, group, ref, false); e != nil {
			return e
		}
		queued = ref
		result = op
		return nil
	})
	if err != nil {
		return nil, err
	}
	if queued != "" {
		select {
		case a.queue <- job{Ref: queued, Principal: p, Deadline: deadline}:
		case <-a.ctx.Done():
			return nil, fmt.Errorf("unavailable")
		}
	}
	return result, nil
}

func (a *App) Get(ctx context.Context, p Principal, request domain.Object, cancel bool) (domain.Object, error) {
	definition, right := "GetRequest", "read_operation_state"
	if cancel {
		definition, right = "CancelRequest", "request_operation_cancellation"
	}
	if e := a.Validator.Valid("operation", definition, request); e != nil {
		return nil, e
	}
	var result domain.Object
	err := a.Store.Update(ctx, func(tx ports.Tx) error {
		c := domain.Map(request, "context")
		project := domain.Text(c, "project_ref")
		if e := a.permit(tx, p, right, project, nil); e != nil {
			return e
		}
		ref := domain.Text(request, "operation_ref")
		if !cancel {
			s := domain.Map(request, "selector")
			ref = domain.Text(s, "operation_ref")
			if key := domain.Text(s, "client_operation_key"); key != "" {
				row, e := tx.Get("intent", keyRef(p, c, key))
				if e != nil {
					return e
				}
				if row == nil {
					return fmt.Errorf("not_found")
				}
				ref = domain.Text(row, "operation_ref")
			}
		}
		op, e := tx.Get("operation", ref)
		if e != nil {
			return e
		}
		if op == nil || op["project_ref"] != project {
			return fmt.Errorf("not_found")
		}
		if e = a.permit(tx, p, right, project, op); e != nil {
			return fmt.Errorf("not_found")
		}
		if assertion := c["asserted_context"]; assertion != nil && !domain.Equal(assertion, op["context"]) {
			return fmt.Errorf("stale_context")
		}
		if cancel {
			op["cancel_requested"] = true
			if op["phase"] == "pending" {
				op["phase"] = "terminal"
				domain.Map(op, "outcomes")["execution"] = "not_started"
				domain.Map(op, "outcomes")["retention"] = "not_applicable"
				op["error"] = domain.Object{"code": "cancelled", "retryable": false}
				if e = a.group(tx, domain.Text(op, "coordination_domain_ref"), "", false); e != nil {
					return e
				}
			}
			if e = tx.Put("operation", ref, op); e != nil {
				return e
			}
		}
		result, e = a.present(tx, op)
		return e
	})
	return result, err
}

func (a *App) present(tx ports.Tx, op domain.Object) (domain.Object, error) {
	ref := domain.Text(op, "operation_ref")
	result := domain.Copy(op)
	dispatch, e := tx.Get("dispatch", ref)
	if e != nil {
		return nil, e
	}
	if dispatch != nil {
		budget := domain.Number(domain.Map(domain.Map(dispatch, "request"), "bounds"), "max_inline_bytes", 16384)
		if result["result"] != nil && int64(len(domain.JSON(result["result"]))) > budget {
			result["result"] = nil
			domain.Map(result, "outcomes")["completeness"] = "partial"
		}
	}
	if _, failed := a.failures.Load(ref); failed {
		return nil, fmt.Errorf("continuity_failed")
	}
	return result, nil
}

func (a *App) run(j job) {
	if a.BeforeFence != nil {
		a.BeforeFence(a.ctx, j.Ref)
	}
	var op, dispatch, native domain.Object
	err := a.Store.Update(a.ctx, func(tx ports.Tx) error {
		var e error
		op, e = tx.Get("operation", j.Ref)
		if e != nil {
			return e
		}
		if op == nil || op["phase"] != "pending" {
			return fmt.Errorf("cancelled")
		}
		dispatch, e = tx.Get("dispatch", j.Ref)
		if e != nil || dispatch == nil {
			return fmt.Errorf("unavailable")
		}
		request := domain.Map(dispatch, "request")
		binding, resource, e := a.Resolve(tx, j.Principal, request)
		if e == nil {
			if binding["realization_ref"] != dispatch["realization_ref"] || resource["resource_ref"] != op["resource_ref"] || resource["coordination_domain_ref"] != op["coordination_domain_ref"] {
				e = fmt.Errorf("stale_context")
			} else {
				q := a.Providers[domain.Text(binding, "realization_ref")].Qualification()
				if !domain.Equal(q.Effects, op["declared_effects"]) {
					e = fmt.Errorf("stale_context")
				}
				native = domain.Copy(q.NativeIdentity)
			}
		}
		if e != nil || !time.Now().Before(j.Deadline) || a.Now().UnixMilli() >= domain.Number(dispatch, "deadline_ms", 0) {
			code := "timeout"
			if e != nil {
				switch e.Error() {
				case "not_authorized", "stale_context", "unsupported", "resource_quarantined", "unavailable":
					code = e.Error()
				default:
					code = "unavailable"
				}
			}
			op["phase"] = "terminal"
			domain.Map(op, "outcomes")["retention"] = "not_applicable"
			op["error"] = domain.Object{"code": code, "retryable": false}
			if x := tx.Put("operation", j.Ref, op); x != nil {
				return x
			}
			return a.group(tx, domain.Text(op, "coordination_domain_ref"), "", false)
		}
		op["phase"] = "fenced"
		op["known_effects"] = "unknown"
		domain.Map(op, "outcomes")["execution"] = "unknown"
		return tx.Put("operation", j.Ref, op)
	})
	if err != nil || op == nil || op["phase"] != "fenced" {
		return
	}
	ctx, cancel := context.WithDeadline(a.ctx, j.Deadline)
	defer cancel()
	provider := a.Providers[domain.Text(dispatch, "realization_ref")]
	result, observeErr := provider.Observe(ctx, ports.Observation{Context: domain.Map(op, "context"), Alias: domain.Text(domain.Map(op, "capability"), "alias"), MaxItems: int(domain.Number(dispatch, "max_items", 128)), Operation: j.Ref, Attempt: domain.Text(op, "attempt_ref")})
	var evidenceFailed bool
	commit := func(tx ports.Tx) error {
		current, e := tx.Get("operation", j.Ref)
		if e != nil || current == nil {
			return e
		}
		out := domain.Map(current, "outcomes")
		current["phase"] = "terminal"
		if result.Execution != "completed" && result.Execution != "not_started" {
			out["retention"] = "failed"
			current["quarantined"] = true
			current["known_effects"] = "unknown"
			current["error"] = domain.Object{"code": "continuity_failed", "retryable": false}
			if e = a.group(tx, domain.Text(current, "coordination_domain_ref"), "", true); e != nil {
				return e
			}
		} else if result.Execution == "not_started" {
			out["execution"] = "not_started"
			out["retention"] = "not_applicable"
			current["error"] = domain.Object{"code": "provider_failed", "retryable": false}
			if e = a.group(tx, domain.Text(current, "coordination_domain_ref"), "", false); e != nil {
				return e
			}
		} else {
			component := "runtime-status"
			if domain.Text(domain.Map(op, "capability"), "alias") == "runtime_modules_observe" {
				component = "runtime-modules"
			}
			identity := domain.Map(result.Facts, "native_identity")
			mismatch := !domain.Equal(result.Facts["context"], op["context"]) || domain.Map(result.Facts, "source")["realization_ref"] != dispatch["realization_ref"]
			for _, key := range []string{"address_space_ref", "artifact_sha256"} {
				if native[key] != nil && identity[key] != nil && !domain.Equal(native[key], identity[key]) {
					mismatch = true
				}
			}
			if e = a.Validator.Valid(component, "Result", result.Facts); e != nil || observeErr != nil || mismatch {
				out["execution"] = "completed"
				out["semantic"] = "failed"
				out["retention"] = "failed"
				current["known_effects"] = "unknown"
				current["quarantined"] = true
				current["error"] = domain.Object{"code": "provider_failed", "retryable": false}
				if e = a.group(tx, domain.Text(current, "coordination_domain_ref"), "", true); e != nil {
					return e
				}
				return tx.Put("operation", j.Ref, current)
			}
			out["execution"] = "completed"
			out["semantic"] = "available"
			out["completeness"] = "complete"
			if result.Facts["context_validity"] != "unchanged" || component == "runtime-modules" && domain.Map(result.Facts, "coverage")["completeness"] != "complete" {
				out["completeness"] = "partial"
			}
			current["known_effects"] = result.Effects
			if result.Effects != "none" && result.Effects != "occurred" {
				current["known_effects"] = "unknown"
			}
			current["result"] = result.Facts
			out["retention"] = "retained"
			var total int64
			if !evidenceFailed {
				total, e = tx.BlobBytes()
				if e != nil {
					evidenceFailed = true
					return e
				}
			}
			if evidenceFailed || len(result.Raw) > 1048576 || total+int64(len(result.Raw)) > 67108864 {
				out["retention"] = "failed"
				current["error"] = domain.Object{"code": "retention_failed", "retryable": false}
			} else {
				ev, rep := domain.Ref(), domain.Ref()
				metadata := domain.Object{"evidence_ref": ev, "representation_ref": rep, "project_ref": current["project_ref"], "operation_ref": j.Ref, "attempt_ref": current["attempt_ref"], "captured_context": current["context"], "source": result.Facts["source"], "availability": "retained", "content_sha256": domain.Digest(result.Raw), "byte_length": fmt.Sprint(len(result.Raw))}
				if e = tx.PutBlob(rep, result.Raw); e != nil {
					evidenceFailed = true
					return e
				}
				if e = tx.Put("evidence", ev, metadata); e != nil {
					evidenceFailed = true
					return e
				}
				current["evidence_ref"] = ev
			}
			if e = a.group(tx, domain.Text(current, "coordination_domain_ref"), "", false); e != nil {
				return e
			}
		}
		return tx.Put("operation", j.Ref, current)
	}
	commitErr := a.Store.Update(context.Background(), commit)
	if commitErr != nil && evidenceFailed {
		// The failed transaction rolled back the blob. Commit only the validated facts and retention failure.
		commitErr = a.Store.Update(context.Background(), commit)
	}
	if commitErr != nil {
		_ = a.Store.Update(context.Background(), func(tx ports.Tx) error {
			saved, e := tx.Get("operation", j.Ref)
			if e != nil || saved == nil {
				return e
			}
			saved["quarantined"] = true
			saved["error"] = domain.Object{"code": "continuity_failed", "retryable": false}
			if e = a.group(tx, domain.Text(saved, "coordination_domain_ref"), "", true); e != nil {
				return e
			}
			return tx.Put("operation", j.Ref, saved)
		})
		a.failures.Store(j.Ref, result)
	}
}
