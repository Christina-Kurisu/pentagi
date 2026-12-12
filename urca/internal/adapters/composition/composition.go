package composition

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"urca/internal/domain"
	"urca/internal/ports"
)

type Contributor struct {
	Name     string
	Provider ports.Provider
}
type Adapter struct {
	validator     ports.Validator
	mu            sync.Mutex
	internal      Contributor
	external      Contributor
	qualification ports.Qualification
	diagnostics   string
	sealed        bool
}

func New(internal, external Contributor, diagnostics string, validator ports.Validator) (*Adapter, error) {
	if internal.Provider == nil || external.Provider == nil || internal.Name == "" || external.Name == "" || internal.Name == external.Name || !filepath.IsAbs(diagnostics) {
		return nil, fmt.Errorf("composition_selection_invalid")
	}
	left, right := internal.Provider.Qualification(), external.Provider.Qualification()
	if !left.Available || !left.Status || !right.Available || !right.Modules || !domain.Equal(left.NativeIdentity, right.NativeIdentity) || left.NativeIdentity["verification"] != "unverified" {
		return nil, fmt.Errorf("composition_qualification_incompatible")
	}
	effects := domain.Object{}
	for _, q := range []ports.Qualification{left, right} {
		if validator.Valid("authority", "EffectRights", q.Effects) != nil {
			return nil, fmt.Errorf("composition_effects_invalid")
		}
		for name, value := range q.Effects {
			if value == true {
				effects[name] = true
			} else if effects[name] == nil {
				effects[name] = false
			}
		}
	}
	if e := os.MkdirAll(diagnostics, 0700); e != nil {
		return nil, e
	}
	info, e := os.Lstat(diagnostics)
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, fmt.Errorf("composition_private_state_required")
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Getuid()) {
		return nil, fmt.Errorf("composition_private_state_required")
	}
	return &Adapter{validator: validator, internal: internal, external: external, diagnostics: diagnostics, qualification: ports.Qualification{Reference: "qualification-mixed-v1", Available: true, Status: true, Modules: true, Effects: effects, NativeIdentity: domain.Copy(left.NativeIdentity)}}, nil
}
func (a *Adapter) Qualification() ports.Qualification {
	q := a.qualification
	q.Effects = domain.Copy(q.Effects)
	q.NativeIdentity = domain.Copy(q.NativeIdentity)
	return q
}
func retainedPart(name, stage string, request ports.Observation, result ports.Result, e error) domain.Object {
	var reason any
	if e != nil {
		reason = "contributor_failed"
	}
	return domain.Object{"contributor_ref": name, "stage": stage, "requested_alias": request.Alias, "captured_context": domain.Copy(request.Context), "execution": result.Execution, "effects": result.Effects, "error": reason, "facts": result.Facts, "original_capsule_base64": base64.StdEncoding.EncodeToString(result.Raw), "original_capsule_sha256": domain.Digest(result.Raw), "original_capsule_bytes": len(result.Raw)}
}
func (a *Adapter) retain(request ports.Observation, raw []byte) error {
	if len(raw) > 1048576 {
		return fmt.Errorf("composition_diagnostics_budget")
	}
	path := filepath.Join(a.diagnostics, domain.Digest([]byte(request.Attempt))+".json")
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	closed := f.Close()
	if e != nil {
		return e
	}
	return closed
}
func (a *Adapter) Observe(ctx context.Context, request ports.Observation) (ports.Result, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	none := ports.Result{Execution: "not_started", Effects: "none"}
	if a.sealed {
		return none, fmt.Errorf("composition_sealed")
	}
	if request.Alias != "runtime_status_observe" && request.Alias != "runtime_modules_observe" {
		return none, fmt.Errorf("unsupported")
	}
	if e := ctx.Err(); e != nil {
		return none, e
	}
	parts := []any{}
	execution, effects := "not_started", "none"
	status := []domain.Object{}
	var inventory domain.Object
	partial := false
	capsule := func(disposition string) []byte {
		return domain.JSON(domain.Object{"format": "urca-composition-v1", "operation_ref": request.Operation, "attempt_ref": request.Attempt, "captured_context": request.Context, "disposition": disposition, "contributors": parts, "native_identity": "unverified", "atomic_snapshot": false, "native_stop": "not_verified", "coordination_scope": "domain_requests_only"})
	}
	fail := func(reason string, unknown bool) (ports.Result, error) {
		if unknown {
			a.sealed = true
			execution = "unknown"
			effects = "unknown"
		}
		for _, part := range parts {
			p := part.(domain.Object)
			delete(p, "original_capsule_base64")
		}
		raw := capsule(reason)
		if e := a.retain(request, raw); e != nil {
			return ports.Result{Execution: execution, Effects: effects}, fmt.Errorf("composition_diagnostic_retention_failed")
		}
		return ports.Result{Execution: execution, Effects: effects}, fmt.Errorf("composition_%s", reason)
	}
	invoke := func(contributor Contributor, stage, alias string) (ports.Result, error) {
		selected := request
		selected.Alias = alias
		selected.Attempt = domain.Digest([]byte(request.Attempt + ":" + stage))
		result, e := contributor.Provider.Observe(ctx, selected)
		part := retainedPart(contributor.Name, stage, selected, result, e)
		sourcePath := domain.Digest([]byte(request.Attempt+":"+stage)) + ".source"
		if len(result.Raw) > 1048576 {
			return ports.Result{Execution: result.Execution, Effects: result.Effects}, fmt.Errorf("contributor_capture_budget")
		}
		file, writeError := os.OpenFile(filepath.Join(a.diagnostics, sourcePath), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if writeError == nil {
			_, writeError = file.Write(result.Raw)
			if writeError == nil {
				writeError = file.Sync()
			}
			closed := file.Close()
			if writeError == nil {
				writeError = closed
			}
		}
		if writeError != nil {
			e = fmt.Errorf("contributor_retention_failed")
		} else {
			part["private_source_ref"] = sourcePath
		}
		parts = append(parts, part)
		component := "runtime-status"
		if alias == "runtime_modules_observe" {
			component = "runtime-modules"
		}
		if result.Execution == "completed" && (a.validator.Valid(component, "Result", result.Facts) != nil || !domain.Equal(result.Facts["context"], request.Context)) {
			e = fmt.Errorf("contributor_facts_invalid")
		}
		if result.Effects != "none" && result.Effects != "occurred" {
			result.Execution = "unknown"
			e = fmt.Errorf("contributor_effects_unknown")
		}
		if result.Effects == "occurred" {
			effects = "occurred"
		}
		if e != nil {
			part["error"] = "contributor_failed"
		}
		return result, e
	}
	before, e := invoke(a.internal, "before", "runtime_status_observe")
	if before.Execution == "completed" {
		execution = "completed"
		if before.Effects == "occurred" {
			effects = "occurred"
		}
	}
	if before.Execution != "completed" || e != nil {
		return fail("before_failed", before.Execution != "not_started" && before.Execution != "completed")
	}
	status = append(status, before.Facts)
	if request.Alias == "runtime_status_observe" {
		facts := domain.Copy(before.Facts)
		facts["source"] = a.source()
		raw := capsule("complete")
		if len(raw) > 1048576 {
			return fail("capture_budget", false)
		}
		return ports.Result{Facts: facts, Raw: raw, Execution: "completed", Effects: effects}, nil
	}
	modules, e := invoke(a.external, "inventory", "runtime_modules_observe")
	if modules.Execution != "completed" || e != nil {
		return fail("inventory_failed", modules.Execution != "not_started" && modules.Execution != "completed")
	}
	inventory = modules.Facts
	if inventory == nil {
		return fail("inventory_missing", false)
	}

	after, e := invoke(a.internal, "after", "runtime_status_observe")
	if after.Execution != "completed" || e != nil {
		if after.Execution == "not_started" {
			partial = true
		} else {
			return fail("after_failed", after.Execution != "completed")
		}
	} else {
		status = append(status, after.Facts)
	}
	facts := domain.Copy(inventory)
	facts["source"] = a.source()
	for _, observed := range status {
		if observed == nil || observed["context_validity"] != "unchanged" || !domain.Equal(observed["context"], request.Context) || !domain.Equal(observed["native_identity"], facts["native_identity"]) {
			partial = true
		}
	}
	if len(status) == 2 && (status[0]["state"] != status[1]["state"] || status[0]["instruction_pointer"] != status[1]["instruction_pointer"]) {
		facts["context_validity"] = "changed"
		partial = true
	}
	if partial && facts["context_validity"] != "changed" {
		facts["context_validity"] = "unknown"
	}
	if partial {
		coverage := domain.Map(facts, "coverage")
		if coverage == nil {
			return fail("coverage_missing", false)
		}
		coverage["completeness"] = "partial"
		coverage["omitted_count"] = nil
	}
	disposition := "complete"
	if partial {
		disposition = "partial"
	}
	raw := capsule(disposition)
	if len(raw) > 1048576 {
		return fail("capture_budget", false)
	}
	return ports.Result{Facts: facts, Raw: raw, Execution: "completed", Effects: effects}, nil
}
func (a *Adapter) source() domain.Object {
	return domain.Object{"realization_ref": "mixed-v1", "provider_ref": "rea-internal-external-composition", "provider_version": "1.0.0", "adapter_version": "1.0.0", "capture_kind": "normalized_json"}
}
