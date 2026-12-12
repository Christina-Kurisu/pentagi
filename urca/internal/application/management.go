package application

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"urca/internal/domain"
	"urca/internal/ports"
)

var managementTypes = map[string]struct{ component, definition, ref, revision string }{
	"project": {"context", "ProjectRecord", "project_ref", "project_revision"}, "target": {"context", "TargetRecord", "target_ref", "target_revision"}, "execution_context": {"context", "ExecutionContextRecord", "execution_context_ref", "execution_revision"}, "research_session": {"context", "ResearchSessionRecord", "research_session_ref", "context_revision"}, "provider_binding": {"context", "ProviderBindingRecord", "provider_binding_ref", "binding_revision"}, "resource": {"context", "ResourceRecord", "resource_ref", "resource_revision"}, "artifact": {"context", "ArtifactDescriptor", "artifact_ref", ""}, "coordination_policy": {"context", "CoordinationPolicy", "installation_ref", ""}, "principal": {"authority", "PrincipalRecord", "sub", "principal_revision"}, "grant": {"authority", "CurrentGrant", "grant_ref", "grant_revision"}, "public_key": {"authority", "PublicKeyRecord", "kid", "key_revision"},
}

func nextRevision(current string) (string, error) {
	n, e := strconv.ParseUint(current, 10, 64)
	if e != nil || n == ^uint64(0) {
		return "", fmt.Errorf("revision_conflict")
	}
	return strconv.FormatUint(n+1, 10), nil
}

func (a *App) Manage(ctx context.Context, request domain.Object) (domain.Object, error) {
	if e := a.Validator.Valid("management", "Request", request); e != nil {
		return nil, e
	}
	command := domain.Map(request, "command")
	action := domain.Text(command, "action")
	result := domain.Object{"kind": "acknowledgement"}
	var revision any
	auditRef := domain.Ref()
	err := a.Store.Update(ctx, func(tx ports.Tx) (err error) {
		defer func() {
			if err == nil {
				err = a.audit(tx, auditRef, action, domain.Text(request, "request_ref"), revision)
			}
		}()
		if action == "request_reconciliation_review" {
			resource, e := tx.Get("resource", domain.Text(command, "resource_ref"))
			if e != nil || resource == nil {
				return fmt.Errorf("unavailable")
			}
			if resource["revision"] != command["expected_revision"] {
				return fmt.Errorf("revision_conflict")
			}
			reviews, e := tx.List("reconciliation_review")
			if e != nil {
				return e
			}
			if len(reviews) >= 256 {
				return fmt.Errorf("unavailable")
			}
			return tx.Put("reconciliation_review", auditRef, domain.Object{"audit_ref": auditRef, "resource_ref": command["resource_ref"], "expected_revision": command["expected_revision"], "basis_ref": command["basis_ref"], "actor_uid": a.OperatorUID, "status": "review_only"})
		}
		if action == "status" {
			selector := domain.Map(command, "selector")
			kind := domain.Text(selector, "kind")
			if kind == "installation" {
				result = domain.Object{"kind": "installation", "installation_ref": a.Installation, "ready": true, "store_revision": "1"}
				return nil
			}
			spec, ok := managementTypes[kind]
			if !ok {
				return fmt.Errorf("invalid_request")
			}
			row, e := tx.Get(kind, domain.Text(selector, spec.ref))
			if e != nil || row == nil {
				return fmt.Errorf("unavailable")
			}
			revision = row["revision"]
			result = domain.Object{"kind": kind, "record": row["record"]}
			if kind == "resource" {
				resource := domain.Copy(domain.Map(row, "record"))
				group, e := tx.Get("group", domain.Text(resource, "coordination_domain_ref"))
				if e != nil {
					return e
				}
				if group != nil {
					if group["quarantined"] == true {
						resource["reconciliation_state"] = "required"
					}
					if active := domain.Text(group, "active_operation_ref"); active != "" {
						resource["active_operation_ref"] = active
					}
				}
				result["record"] = resource
			}
			return nil
		}
		if action == "revoke_token" {
			value := domain.Map(command, "record")
			if value["installation_ref"] != a.Installation || value["iss"] != "urn:urca:authority:"+a.Installation {
				return fmt.Errorf("not_authorized")
			}
			rows, e := tx.List("revoked_token")
			if e != nil {
				return e
			}
			if len(rows) >= 1024 {
				return fmt.Errorf("unavailable")
			}
			return tx.Put("revoked_token", domain.Text(value, "jti"), value)
		}
		if strings.HasPrefix(action, "revoke_") {
			kind := strings.TrimPrefix(action, "revoke_")
			spec, ok := managementTypes[kind]
			if !ok {
				return fmt.Errorf("invalid_request")
			}
			key := domain.Text(command, spec.ref)
			row, e := tx.Get(kind, key)
			if e != nil || row == nil {
				return fmt.Errorf("unavailable")
			}
			if row["revision"] != command["expected_revision"] {
				return fmt.Errorf("revision_conflict")
			}
			next, e := nextRevision(domain.Text(row, "revision"))
			if e != nil {
				return e
			}
			value := domain.Map(row, "record")
			value["state"] = "revoked"
			value[spec.revision] = next
			row["revision"] = next
			revision = next
			return tx.Put(kind, key, row)
		}
		kind := strings.TrimPrefix(action, "put_")
		spec, ok := managementTypes[kind]
		if !ok {
			return fmt.Errorf("invalid_request")
		}
		value := domain.Map(command, "record")
		if e := a.Validator.Valid(spec.component, spec.definition, value); e != nil {
			return e
		}
		key := domain.Text(value, spec.ref)
		old, e := tx.Get(kind, key)
		if e != nil {
			return e
		}
		if old == nil && command["expected_revision"] != nil || old != nil && old["revision"] != command["expected_revision"] {
			return fmt.Errorf("revision_conflict")
		}
		next := "1"
		if old != nil {
			next, e = nextRevision(domain.Text(old, "revision"))
			if e != nil {
				return e
			}
		} else if spec.revision != "" {
			next = domain.Text(value, spec.revision)
		}
		if spec.revision != "" && value[spec.revision] != next {
			return fmt.Errorf("revision_conflict")
		}
		if install := value["installation_ref"]; install != nil && install != a.Installation {
			return fmt.Errorf("not_authorized")
		}
		if issuer := value["iss"]; issuer != nil && issuer != "urn:urca:authority:"+a.Installation {
			return fmt.Errorf("not_authorized")
		}
		if project := domain.Text(value, "project_ref"); project != "" && kind != "project" {
			if _, e := record(tx, "project", project); e != nil {
				return fmt.Errorf("unsupported_transition")
			}
		}
		if kind == "public_key" {
			if _, e := PublicKey(value); e != nil {
				return e
			}
		}
		if old != nil {
			prior := domain.Map(old, "record")
			if kind == "public_key" && prior["state"] == "revoked" && value["state"] == "active" {
				return fmt.Errorf("unsupported_transition")
			}
			switch kind {
			case "artifact":
				if prior["artifact_sha256"] != value["artifact_sha256"] || prior["project_ref"] != value["project_ref"] {
					return fmt.Errorf("unsupported_transition")
				}
			case "public_key":
				if !domain.Equal(prior["jwk"], value["jwk"]) {
					return fmt.Errorf("unsupported_transition")
				}
			case "provider_binding":
				for _, field := range []string{"project_ref", "target_ref", "execution_context_ref", "research_session_ref", "resource_ref", "realization_ref"} {
					if prior[field] != value[field] {
						return fmt.Errorf("unsupported_transition")
					}
				}
			case "resource":
				for _, field := range []string{"installation_ref", "coordination_domain_ref", "owner_ref", "owner_kind"} {
					if prior[field] != value[field] {
						return fmt.Errorf("unsupported_transition")
					}
				}
			case "coordination_policy":
				if !domain.Equal(prior, value) {
					return fmt.Errorf("unsupported_transition")
				}
			}
		}
		if kind == "resource" && (value["native_correspondence"] != "unverified" || value["partition_basis_ref"] != nil || value["active_operation_ref"] != nil) {
			return fmt.Errorf("unsupported_transition")
		}
		if kind == "provider_binding" && a.Providers[domain.Text(value, "realization_ref")] == nil {
			return fmt.Errorf("unsupported_transition")
		}
		if e = a.references(tx, kind, value); e != nil {
			return e
		}
		rows, e := tx.List(kind)
		if e != nil {
			return e
		}
		if len(rows) >= 256 && old == nil {
			return fmt.Errorf("unavailable")
		}
		revision = next
		return tx.Put(kind, key, domain.Object{"revision": next, "record": value})
	})
	if err != nil {
		return nil, err
	}
	return domain.Object{"protocol": "urca-management-v1", "request_ref": request["request_ref"], "status": "accepted", "audit_ref": auditRef, "committed_revision": revision, "result": result}, nil
}

func (a *App) audit(tx ports.Tx, ref, action, request string, revision any) error {
	counter, e := tx.Get("counter", "audit")
	if e != nil {
		return e
	}
	n := int64(1)
	if counter != nil {
		n = domain.Number(counter, "next", 1)
	}
	if n >= 9007199254740991 {
		return fmt.Errorf("unavailable")
	}
	rows, e := tx.List("audit")
	if e != nil {
		return e
	}
	if len(rows) >= 1024 {
		oldest := rows[0]
		for _, row := range rows {
			if domain.Number(row, "sequence", 0) < domain.Number(oldest, "sequence", 0) {
				oldest = row
			}
		}
		if e = tx.Delete("audit", domain.Text(oldest, "audit_ref")); e != nil {
			return e
		}
	}
	if e = tx.Put("audit", ref, domain.Object{"audit_ref": ref, "action": action, "request_ref": request, "actor_uid": a.OperatorUID, "revision": revision, "sequence": json.Number(strconv.FormatInt(n, 10))}); e != nil {
		return e
	}
	return tx.Put("counter", "audit", domain.Object{"next": json.Number(strconv.FormatInt(n+1, 10))})
}
