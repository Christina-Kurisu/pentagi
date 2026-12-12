package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"

	"urca/internal/domain"
	"urca/internal/ports"
)

func (s *Service) Submit(ctx context.Context, owner string, request domain.Object) (domain.Object, error) {
	raw, commit, e := s.definition.Normalize(request, owner)
	if e != nil {
		return nil, e
	}
	if e = s.authorize(owner, domain.Map(raw, "context")); e != nil {
		return nil, e
	}
	if s.readOnly {
		return nil, fmt.Errorf("history_only")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return nil, fmt.Errorf("unavailable")
	}
	var op domain.Object
	queued := false
	index := domain.Digest(domain.JSON([]string{owner, s.binding.Context.Project, domain.Text(raw, "client_operation_key")}))
	e = s.store.Update(ctx, func(tx ports.Tx) error {
		saved, e := tx.Get(s.kind("intent"), index)
		if e != nil {
			return e
		}
		if saved != nil {
			previous, e := base64.StdEncoding.DecodeString(domain.Text(saved, "bytes_base64"))
			if e != nil || domain.Digest(previous) != saved["sha256"] {
				return fmt.Errorf("continuity_failed")
			}
			if !bytes.Equal(previous, commit) {
				return fmt.Errorf("intent_conflict")
			}
			op, e = tx.Get(s.kind("operation"), domain.Text(saved, "operation_ref"))
			if e != nil {
				return e
			}
			if op == nil {
				return fmt.Errorf("continuity_failed")
			}
			return nil
		}
		group, e := tx.Get(s.kind("group"), "provider")
		if e != nil {
			return e
		}
		if group["quarantined"] == true {
			return fmt.Errorf("resource_quarantined")
		}
		if domain.Text(group, "active") != "" {
			return fmt.Errorf("resource_busy")
		}
		rows, e := tx.List(s.kind("operation"))
		if e != nil {
			return e
		}
		if len(rows) >= s.definition.Limits.Operations {
			return fmt.Errorf("capacity_exhausted")
		}
		ref := "fo-" + domain.Ref()
		op = domain.Object{"profile_id": s.definition.Profile, "operation_ref": ref, "owner_ref": owner, "context": raw["context"], "capability": s.definition.Identity(), "client_operation_key": raw["client_operation_key"], "intent_sha256": domain.Digest(commit), "phase": "pending", "outcomes": domain.Object{"execution": "not_started", "semantic": "unavailable", "completeness": "unknown", "retention": "pending", "delivery": "not_confirmed"}, "declared_effects": s.definition.Effects(), "cleanup": "not_applicable", "quarantined": false, "result": nil, "evidence_ref": nil, "error": nil, "request": raw}
		if e = tx.Put(s.kind("operation"), ref, op); e != nil {
			return e
		}
		if e = tx.Put(s.kind("intent"), index, domain.Object{"operation_ref": ref, "bytes_base64": base64.StdEncoding.EncodeToString(commit), "sha256": domain.Digest(commit)}); e != nil {
			return e
		}
		if e = tx.Put(s.kind("group"), "provider", domain.Object{"active": ref, "quarantined": false}); e != nil {
			return e
		}
		queued = true
		return nil
	})
	if e != nil {
		return nil, e
	}
	if queued {
		s.wg.Add(1)
		ref := domain.Text(op, "operation_ref")
		go func() { defer s.wg.Done(); s.run(ref) }()
	}
	return s.project(op), nil
}
