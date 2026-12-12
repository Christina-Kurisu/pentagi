package application

import (
	"fmt"

	"urca/internal/domain"
	"urca/internal/ports"
)

func (a *App) references(tx ports.Tx, kind string, value domain.Object) error {
	project := domain.Text(value, "project_ref")
	check := func(table, key, field, expected string) (domain.Object, error) {
		r, e := record(tx, table, key)
		if e != nil {
			return nil, fmt.Errorf("unsupported_transition")
		}
		if field != "" && domain.Text(r, field) != expected {
			return nil, fmt.Errorf("unsupported_transition")
		}
		return r, nil
	}
	switch kind {
	case "target":
		if ref := domain.Text(value, "artifact_ref"); ref != "" {
			_, e := check("artifact", ref, "project_ref", project)
			return e
		}
	case "execution_context":
		_, e := check("target", domain.Text(value, "target_ref"), "project_ref", project)
		return e
	case "research_session", "provider_binding":
		target, e := check("target", domain.Text(value, "target_ref"), "project_ref", project)
		if e != nil {
			return e
		}
		execution, e := check("execution_context", domain.Text(value, "execution_context_ref"), "project_ref", project)
		if e != nil {
			return e
		}
		if execution["target_ref"] != value["target_ref"] {
			return fmt.Errorf("unsupported_transition")
		}
		if kind == "research_session" {
			if value["target_revision_snapshot"] != target["target_revision"] || value["execution_revision_snapshot"] != execution["execution_revision"] {
				return fmt.Errorf("unsupported_transition")
			}
			return nil
		}
		session, e := check("research_session", domain.Text(value, "research_session_ref"), "project_ref", project)
		if e != nil {
			return e
		}
		if session["target_ref"] != value["target_ref"] || session["execution_context_ref"] != value["execution_context_ref"] {
			return fmt.Errorf("unsupported_transition")
		}
		if _, e = record(tx, "resource", domain.Text(value, "resource_ref")); e != nil {
			return fmt.Errorf("unsupported_transition")
		}
		provider := a.Providers[domain.Text(value, "realization_ref")]
		if provider == nil || provider.Qualification().Reference != value["qualification_ref"] {
			return fmt.Errorf("unsupported_transition")
		}
	case "resource":
		policy, e := record(tx, "coordination_policy", a.Installation)
		if e != nil || value["coordination_domain_ref"] != policy["unverified_coordination_domain_ref"] {
			return fmt.Errorf("unsupported_transition")
		}
	case "grant":
		if _, e := check("principal", domain.Text(value, "sub"), "installation_ref", a.Installation); e != nil {
			return e
		}
		scope := domain.Map(value, "scope")
		if _, e := check("project", domain.Text(scope, "project_ref"), "installation_ref", a.Installation); e != nil {
			return e
		}
		if live := domain.Map(scope, "live"); live != nil {
			c := domain.Map(live, "context")
			if c["project_ref"] != scope["project_ref"] {
				return fmt.Errorf("unsupported_transition")
			}
			binding, e := check("provider_binding", domain.Text(c, "provider_binding_ref"), "project_ref", domain.Text(c, "project_ref"))
			if e != nil {
				return e
			}
			if binding["resource_ref"] != live["resource_ref"] || binding["binding_revision"] != c["binding_revision"] {
				return fmt.Errorf("unsupported_transition")
			}
			session, e := record(tx, "research_session", domain.Text(c, "research_session_ref"))
			if e != nil || session["context_revision"] != c["context_revision"] {
				return fmt.Errorf("unsupported_transition")
			}
			for _, r := range []domain.Object{binding, session} {
				for _, field := range []string{"project_ref", "target_ref", "execution_context_ref", "research_session_ref"} {
					if r[field] != c[field] {
						return fmt.Errorf("unsupported_transition")
					}
				}
			}
		}
	}
	return nil
}
