package application

import (
	"context"
	"crypto/rsa"
	"fmt"
	"sync"
	"time"

	"urca/internal/domain"
	"urca/internal/ports"
)

type App struct {
	Store        ports.Store
	Validator    ports.Validator
	Providers    map[string]ports.Provider
	Installation string
	Now          func() time.Time
	Signature    func(string, *rsa.PublicKey) error
	BeforeFence  func(context.Context, string)
	OperatorUID  string
	failures     sync.Map
	queue        chan job
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
}
type job struct {
	Ref       string
	Principal Principal
	Deadline  time.Time
}

func New(store ports.Store, validator ports.Validator, providers map[string]ports.Provider, installation string) (*App, error) {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{Store: store, Validator: validator, Providers: providers, Installation: installation, Now: defaultClock, queue: make(chan job, 64), ctx: ctx, cancel: cancel}
	e := store.Update(ctx, func(tx ports.Tx) error {
		ops, e := tx.List("operation")
		if e != nil {
			return e
		}
		for _, op := range ops {
			if a.Validator.Valid("operation", "OperationRecord", op) != nil {
				return fmt.Errorf("stored_operation_invalid")
			}
			phase := domain.Text(op, "phase")
			if phase == "terminal" {
				continue
			}
			out := domain.Map(op, "outcomes")
			op["phase"] = "terminal"
			if phase == "fenced" {
				out["execution"] = "unknown"
				out["retention"] = "failed"
				op["known_effects"] = "unknown"
				op["quarantined"] = true
				op["error"] = domain.Object{"code": "continuity_failed", "retryable": false}
				if e = a.group(tx, domain.Text(op, "coordination_domain_ref"), "", true); e != nil {
					return e
				}
			} else {
				out["execution"] = "not_started"
				out["retention"] = "not_applicable"
				op["error"] = domain.Object{"code": "cancelled", "retryable": false}
				if e = a.group(tx, domain.Text(op, "coordination_domain_ref"), "", false); e != nil {
					return e
				}
			}
			if e = tx.Put("operation", domain.Text(op, "operation_ref"), op); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		cancel()
		return nil, e
	}
	for i := 0; i < 4; i++ {
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case j := <-a.queue:
					a.run(j)
				}
			}
		}()
	}
	return a, nil
}
func (a *App) Close() { a.cancel(); a.wg.Wait() }
func (a *App) group(tx ports.Tx, ref, active string, quarantine bool) error {
	value, e := tx.Get("group", ref)
	if e != nil {
		return e
	}
	if value == nil {
		value = domain.Object{"quarantined": false, "active_operation_ref": ""}
	}
	value["active_operation_ref"] = active
	if quarantine {
		value["quarantined"] = true
		resources, e := tx.List("resource")
		if e != nil {
			return e
		}
		for _, row := range resources {
			resource := domain.Map(row, "record")
			if resource["coordination_domain_ref"] == ref {
				if e = tx.Put("cleanup", domain.Text(resource, "resource_ref"), domain.Object{"resource_ref": resource["resource_ref"], "coordination_domain_ref": ref, "owner_ref": resource["owner_ref"], "cleanup_authority": resource["cleanup_authority"], "outcome": "unverified", "native_stop": "not_verified"}); e != nil {
					return e
				}
			}
		}
	}
	return tx.Put("group", ref, value)
}
func (a *App) Resolve(tx ports.Tx, p Principal, request domain.Object) (domain.Object, domain.Object, error) {
	c := domain.Map(request, "context")
	project := domain.Text(c, "project_ref")
	alias := domain.Text(domain.Map(request, "capability"), "alias")
	right := "observe_runtime_status"
	if alias == "runtime_modules_observe" {
		right = "observe_runtime_modules"
	}
	if e := a.permit(tx, p, right, project, nil); e != nil {
		return nil, nil, e
	}
	scope := domain.Map(p.Claims, "scope")
	grant, e := record(tx, "grant", domain.Text(p.Claims, "grant_ref"))
	if e != nil {
		return nil, nil, e
	}
	for _, s := range []domain.Object{scope, domain.Map(grant, "scope")} {
		live := domain.Map(s, "live")
		if live == nil || !domain.Equal(live["context"], c) {
			return nil, nil, fmt.Errorf("stale_context")
		}

		if domain.Map(s, "rights")["allow_unverified_native"] != true {
			return nil, nil, fmt.Errorf("not_authorized")
		}
	}
	proj, e := record(tx, "project", project)
	if e != nil || domain.Text(proj, "state") != "active" || domain.Text(proj, "installation_ref") != a.Installation {
		return nil, nil, fmt.Errorf("stale_context")
	}
	session, e := record(tx, "research_session", domain.Text(c, "research_session_ref"))
	if e != nil {
		return nil, nil, e
	}
	binding, e := record(tx, "provider_binding", domain.Text(c, "provider_binding_ref"))
	if e != nil {
		return nil, nil, e
	}
	for _, r := range []domain.Object{session, binding} {
		for _, key := range []string{"project_ref", "target_ref", "execution_context_ref", "research_session_ref"} {
			if r[key] != c[key] {
				return nil, nil, fmt.Errorf("stale_context")
			}
		}
		if domain.Text(r, "state") != "active" {
			return nil, nil, fmt.Errorf("stale_context")
		}
	}
	if session["context_revision"] != c["context_revision"] || binding["binding_revision"] != c["binding_revision"] {
		return nil, nil, fmt.Errorf("stale_context")
	}
	target, e := record(tx, "target", domain.Text(c, "target_ref"))
	if e != nil {
		return nil, nil, e
	}
	execution, e := record(tx, "execution_context", domain.Text(c, "execution_context_ref"))
	if e != nil {
		return nil, nil, e
	}
	if target["project_ref"] != project || target["enabled"] != true || execution["project_ref"] != project || execution["target_ref"] != target["target_ref"] || session["target_revision_snapshot"] != target["target_revision"] || session["execution_revision_snapshot"] != execution["execution_revision"] {
		return nil, nil, fmt.Errorf("stale_context")
	}
	resource, e := record(tx, "resource", domain.Text(binding, "resource_ref"))
	if e != nil {
		return nil, nil, e
	}
	policy, e := record(tx, "coordination_policy", a.Installation)
	if e != nil {
		return nil, nil, e
	}
	if resource["installation_ref"] != a.Installation || resource["coordination_scope"] != "domain_requests_only" || resource["native_correspondence"] != "unverified" || resource["coordination_domain_ref"] != policy["unverified_coordination_domain_ref"] {
		return nil, nil, fmt.Errorf("unsupported")
	}
	if resource["reconciliation_state"] != "clear" {
		return nil, nil, fmt.Errorf("resource_quarantined")
	}
	for _, s := range []domain.Object{scope, domain.Map(grant, "scope")} {
		if domain.Map(s, "live")["resource_ref"] != resource["resource_ref"] {
			return nil, nil, fmt.Errorf("not_authorized")
		}
	}
	provider := a.Providers[domain.Text(binding, "realization_ref")]
	if provider == nil {
		return nil, nil, fmt.Errorf("unsupported")
	}
	qualified := provider.Qualification()
	if !qualified.Available {
		return nil, nil, fmt.Errorf("unavailable")
	}
	if qualified.Reference != binding["qualification_ref"] || alias == "runtime_status_observe" && !qualified.Status || alias == "runtime_modules_observe" && !qualified.Modules {
		return nil, nil, fmt.Errorf("unsupported")
	}
	if a.Validator.Valid("authority", "EffectRights", qualified.Effects) != nil {
		return nil, nil, fmt.Errorf("unsupported")
	}
	for _, s := range []domain.Object{scope, domain.Map(grant, "scope")} {
		for effect, needed := range qualified.Effects {
			if needed == true && domain.Map(s, "effects")[effect] != true {
				return nil, nil, fmt.Errorf("not_authorized")
			}
		}
	}
	basis := qualified.NativeIdentity
	if basis["verification"] != "unverified" {
		return nil, nil, fmt.Errorf("unsupported")
	}
	if space := basis["address_space_ref"]; space != nil && execution["address_space_ref"] != nil && space != execution["address_space_ref"] {
		return nil, nil, fmt.Errorf("stale_context")
	}
	if target["artifact_ref"] != nil {
		artifact, e := record(tx, "artifact", domain.Text(target, "artifact_ref"))
		if e != nil {
			return nil, nil, e
		}
		if artifact["project_ref"] != project || artifact["artifact_sha256"] != nil && basis["artifact_sha256"] != nil && artifact["artifact_sha256"] != basis["artifact_sha256"] {
			return nil, nil, fmt.Errorf("stale_context")
		}
	}
	return binding, resource, nil
}
