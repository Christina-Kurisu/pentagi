package core

import (
	"context"
	"encoding/base64"
	"fmt"

	"urca/internal/domain"
	"urca/internal/ports"
)

func (s *Service) project(op domain.Object) domain.Object {
	result := domain.Copy(op)
	budget := domain.Number(domain.Map(domain.Map(result, "request"), "bounds"), "max_inline_bytes", s.definition.Limits.InlineBytes)
	delete(result, "request")
	if len(domain.JSON(result["result"])) > int(budget) {
		result["result"] = nil
		result["inline_omitted"] = true
	}
	if _, failed := s.failures.Load(domain.Text(op, "operation_ref")); failed {
		result["error"] = "continuity_failed"
		result["quarantined"] = true
		domain.Map(result, "outcomes")["retention"] = "failed"
	}
	return result
}

func (s *Service) Get(ctx context.Context, owner string, request domain.Object) (domain.Object, error) {
	if e := s.definition.Validate("operation_get", request); e != nil {
		return nil, e
	}
	if e := s.authorize(owner, domain.Map(request, "context")); e != nil {
		return nil, e
	}
	selector := domain.Map(request, "selector")
	if len(selector) != 1 {
		return nil, fmt.Errorf("invalid_request")
	}
	var op domain.Object
	e := s.store.Update(ctx, func(tx ports.Tx) error {
		ref := domain.Text(selector, "operation_ref")
		if key := domain.Text(selector, "client_operation_key"); key != "" {
			index := domain.Digest(domain.JSON([]string{owner, s.binding.Context.Project, key}))
			row, e := tx.Get(s.kind("intent"), index)
			if e != nil {
				return e
			}
			if row == nil {
				return fmt.Errorf("not_found")
			}
			ref = domain.Text(row, "operation_ref")
		}
		var e error
		op, e = tx.Get(s.kind("operation"), ref)
		if e != nil {
			return e
		}
		if op == nil || op["owner_ref"] != owner || !domain.Equal(op["context"], request["context"]) {
			return fmt.Errorf("not_found")
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	return s.project(op), nil
}

func (s *Service) Read(ctx context.Context, owner string, request domain.Object) (domain.Object, error) {
	if e := s.definition.Validate("evidence_read", request); e != nil {
		return nil, e
	}
	if e := s.authorize(owner, domain.Map(request, "context")); e != nil {
		return nil, e
	}
	var result domain.Object
	e := s.store.Update(ctx, func(tx ports.Tx) error {
		ref := domain.Text(request, "evidence_ref")
		meta, e := tx.Get(s.kind("evidence"), ref)
		if e != nil {
			return e
		}
		if meta == nil {
			return fmt.Errorf("not_found")
		}
		op, e := tx.Get(s.kind("operation"), domain.Text(meta, "operation_ref"))
		if e != nil {
			return e
		}
		if op == nil || op["owner_ref"] != owner || !domain.Equal(op["context"], request["context"]) {
			return fmt.Errorf("not_found")
		}
		if meta["sha256"] != request["expected_sha256"] {
			return fmt.Errorf("digest_mismatch")
		}
		raw, e := tx.Blob(ref)
		if e != nil {
			return e
		}
		if domain.Digest(raw) != meta["sha256"] {
			return fmt.Errorf("continuity_failed")
		}
		offset := int(domain.Number(request, "offset", -1))
		limit := int(domain.Number(request, "limit", 0))
		if offset > len(raw) {
			return fmt.Errorf("range_invalid")
		}
		end := min(offset+limit, len(raw))
		result = domain.Object{"evidence_ref": ref, "sha256": meta["sha256"], "total_bytes": len(raw), "offset": offset, "data_base64": base64.StdEncoding.EncodeToString(raw[offset:end]), "next_offset": nil}
		if end < len(raw) {
			result["next_offset"] = end
		}
		return nil
	})
	return result, e
}
