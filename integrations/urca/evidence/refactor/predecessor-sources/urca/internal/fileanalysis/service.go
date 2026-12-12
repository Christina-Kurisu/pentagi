package fileanalysis

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"sync"
	"time"

	"urca/internal/domain"
	"urca/internal/ports"
)

type Service struct {
	store    ports.Store
	provider FileProvider
	config   Config
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	closing  bool
	wg       sync.WaitGroup
	failures sync.Map
	readOnly bool
}

func New(store ports.Store, provider FileProvider, config Config) (*Service, error) {
	if e := config.Validate(); e != nil {
		return nil, e
	}
	if provider == nil {
		return nil, fmt.Errorf("provider_required")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{store: store, provider: provider, config: config, ctx: ctx, cancel: cancel}
	e := store.Update(ctx, func(tx ports.Tx) error {
		old, e := tx.Get("file.config", "binding")
		if e != nil {
			return e
		}
		current := document(domain.JSON(config))
		if old != nil && !domain.Equal(old, current) {
			return fmt.Errorf("binding_changed")
		}
		if e = tx.Put("file.config", "binding", current); e != nil {
			return e
		}
		ops, e := tx.List("file.operation")
		if e != nil {
			return e
		}
		for _, op := range ops {
			if op["phase"] == "terminal" {
				continue
			}
			out := domain.Map(op, "outcomes")
			if out == nil {
				return fmt.Errorf("stored_operation_invalid")
			}
			unknown := op["phase"] == "fenced"
			op["phase"] = "terminal"
			op["quarantined"] = unknown
			out["execution"] = "not_started"
			out["retention"] = "not_applicable"
			if unknown {
				out["execution"] = "unknown"
				out["retention"] = "failed"
				op["cleanup"] = "unverified"
			}
			op["error"] = "continuity_failed"
			if e = tx.Put("file.operation", domain.Text(op, "operation_ref"), op); e != nil {
				return e
			}
			if e = tx.Put("file.group", "provider", domain.Object{"active": "", "quarantined": unknown}); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		cancel()
		return nil, e
	}
	return s, nil
}

func (s *Service) Close() {
	s.mu.Lock()
	s.closing = true
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Service) authorize(owner string, c domain.Object) error {
	if owner != s.config.Owner {
		return fmt.Errorf("not_authorized")
	}
	if !domain.Equal(c, contextObject(s.config.Context)) {
		return fmt.Errorf("stale_context")
	}
	return nil
}

func normalize(request domain.Object, owner string) (domain.Object, []byte, error) {
	parsed, e := domain.Decode(domain.JSON(request))
	if e != nil {
		return nil, nil, fmt.Errorf("invalid_request")
	}
	if e = validate("artifact_inspect", parsed); e != nil {
		return nil, nil, e
	}
	if !domain.Equal(parsed["capability"], Identity()) {
		return nil, nil, fmt.Errorf("unsupported")
	}
	bounds := domain.Object{"operation_timeout_ms": 180000, "max_inline_bytes": 8192}
	for k, v := range domain.Map(parsed, "bounds") {
		bounds[k] = v
	}
	parsed["bounds"] = bounds
	committed := domain.Object{"codec": "urca-file-intent-v1", "owner_ref": owner, "profile_id": ProfileID, "capability": parsed["capability"], "context": parsed["context"], "arguments": parsed["arguments"], "bounds": bounds}
	value, e := domain.Strict(domain.JSON(committed), 16384)
	if e != nil {
		return nil, nil, e
	}
	b, e := domain.Encode(value)
	if e != nil {
		return nil, nil, e
	}
	return parsed, append([]byte("URCA-FILE-INTENT\x00v1\x00"), b...), nil
}

func (s *Service) Submit(ctx context.Context, owner string, request domain.Object) (domain.Object, error) {
	raw, commit, e := normalize(request, owner)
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
	index := domain.Digest(domain.JSON([]string{owner, s.config.Context.Project, domain.Text(raw, "client_operation_key")}))
	e = s.store.Update(ctx, func(tx ports.Tx) error {
		saved, e := tx.Get("file.intent", index)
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
			op, e = tx.Get("file.operation", domain.Text(saved, "operation_ref"))
			if e != nil {
				return e
			}
			if op == nil {
				return fmt.Errorf("continuity_failed")
			}
			return nil
		}
		group, e := tx.Get("file.group", "provider")
		if e != nil {
			return e
		}
		if group["quarantined"] == true {
			return fmt.Errorf("resource_quarantined")
		}
		if domain.Text(group, "active") != "" {
			return fmt.Errorf("resource_busy")
		}
		rows, e := tx.List("file.operation")
		if e != nil {
			return e
		}
		if len(rows) >= 64 {
			return fmt.Errorf("capacity_exhausted")
		}
		ref := "fo-" + domain.Ref()
		op = domain.Object{"profile_id": ProfileID, "operation_ref": ref, "owner_ref": owner, "context": raw["context"], "capability": Identity(), "client_operation_key": raw["client_operation_key"], "intent_sha256": domain.Digest(commit), "phase": "pending", "outcomes": domain.Object{"execution": "not_started", "semantic": "unavailable", "completeness": "unknown", "retention": "pending", "delivery": "not_confirmed"}, "declared_effects": document(profileBytes)["declared_effects"], "cleanup": "not_applicable", "quarantined": false, "result": nil, "evidence_ref": nil, "error": nil, "request": raw}
		if e = tx.Put("file.operation", ref, op); e != nil {
			return e
		}
		if e = tx.Put("file.intent", index, domain.Object{"operation_ref": ref, "bytes_base64": base64.StdEncoding.EncodeToString(commit), "sha256": domain.Digest(commit)}); e != nil {
			return e
		}
		if e = tx.Put("file.group", "provider", domain.Object{"active": ref, "quarantined": false}); e != nil {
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

func (s *Service) run(ref string) {
	var op domain.Object
	e := s.store.Update(s.ctx, func(tx ports.Tx) error {
		var e error
		op, e = tx.Get("file.operation", ref)
		if e != nil {
			return e
		}
		if op == nil || op["phase"] != "pending" {
			return fmt.Errorf("continuity_failed")
		}
		op["phase"] = "fenced"
		return tx.Put("file.operation", ref, op)
	})
	if e != nil {
		s.failures.Store(ref, true)
		return
	}
	request := domain.Map(op, "request")
	ctx, cancel := context.WithTimeout(s.ctx, time.Duration(domain.Number(domain.Map(request, "bounds"), "operation_timeout_ms", 180000))*time.Millisecond)
	reply := s.provider.Inspect(ctx, Inspection{Procedure: domain.Text(domain.Map(request, "arguments"), "procedure")})
	cancel()
	if reply.Execution != "completed" && reply.Execution != "not_started" && reply.Execution != "unknown" {
		reply = Reply{Execution: "unknown", Code: "provider_result_invalid", Cleanup: "unverified", Quarantined: true}
	}
	if len(reply.Source) > 2097152 || len(domain.JSON(reply.Facts)) > 32768 {
		reply.Facts = nil
		reply.Source = nil
		reply.Code = "result_budget"
		reply.Quarantined = true
	}
	op["phase"] = "terminal"
	op["cleanup"] = reply.Cleanup
	op["quarantined"] = reply.Quarantined || reply.Execution == "unknown" || reply.Cleanup == "unverified"
	op["error"] = nil
	if reply.Code != "" {
		op["error"] = reply.Code
	}
	out := domain.Map(op, "outcomes")
	out["execution"] = reply.Execution
	out["retention"] = "not_applicable"
	out["semantic"] = "failed"
	if reply.Facts != nil {
		out["semantic"] = "succeeded"
		out["completeness"] = "selected_function_only"
		op["result"] = reply.Facts
	}
	var evidence []byte
	if len(reply.Source) > 0 {
		evidence = domain.JSON(domain.Object{"format": "urca-rea-file-source-v1", "operation_ref": ref, "context": op["context"], "provider_binding": contextObject(s.config.Context), "source_capture_kind": "SDK tool result serialization; not original HTTP bytes", "source_sha256": domain.Digest(reply.Source), "source_bytes": len(reply.Source), "source_base64": base64.StdEncoding.EncodeToString(reply.Source), "facts": reply.Facts})
		if len(evidence) > 2097152 {
			evidence = nil
			out["retention"] = "failed"
			op["error"] = "retention_budget"
		} else {
			out["retention"] = "saved"
			op["evidence_ref"] = "fe-" + domain.Digest(evidence)
		}
	}
	// Commit source and outcome together; preserve known execution if only source retention fails.
	commitCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	e = s.store.Update(commitCtx, func(tx ports.Tx) error {
		if len(evidence) > 0 {
			n, e := tx.BlobBytes()
			if e != nil {
				return e
			}
			if n+int64(len(evidence)) > 33554432 {
				return fmt.Errorf("retention_budget")
			}
			if e = tx.PutBlob(domain.Text(op, "evidence_ref"), evidence); e != nil {
				return e
			}
			if e = tx.Put("file.evidence", domain.Text(op, "evidence_ref"), domain.Object{"operation_ref": ref, "sha256": domain.Digest(evidence), "bytes": len(evidence)}); e != nil {
				return e
			}
		}
		if e := tx.Put("file.operation", ref, op); e != nil {
			return e
		}
		return tx.Put("file.group", "provider", domain.Object{"active": "", "quarantined": op["quarantined"]})
	})
	if e != nil {
		op["evidence_ref"] = nil
		op["error"] = "retention_failed"
		op["quarantined"] = true
		out["retention"] = "failed"
		e = s.store.Update(commitCtx, func(tx ports.Tx) error {
			if e := tx.Put("file.operation", ref, op); e != nil {
				return e
			}
			return tx.Put("file.group", "provider", domain.Object{"active": "", "quarantined": true})
		})
		if e != nil {
			s.failures.Store(ref, true)
		}
	}
}

func (s *Service) project(op domain.Object) domain.Object {
	result := domain.Copy(op)
	budget := domain.Number(domain.Map(domain.Map(result, "request"), "bounds"), "max_inline_bytes", 8192)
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
	if e := validate("operation_get", request); e != nil {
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
			index := domain.Digest(domain.JSON([]string{owner, s.config.Context.Project, key}))
			row, e := tx.Get("file.intent", index)
			if e != nil {
				return e
			}
			if row == nil {
				return fmt.Errorf("not_found")
			}
			ref = domain.Text(row, "operation_ref")
		}
		var e error
		op, e = tx.Get("file.operation", ref)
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
	if e := validate("evidence_read", request); e != nil {
		return nil, e
	}
	if e := s.authorize(owner, domain.Map(request, "context")); e != nil {
		return nil, e
	}
	var result domain.Object
	e := s.store.Update(ctx, func(tx ports.Tx) error {
		ref := domain.Text(request, "evidence_ref")
		meta, e := tx.Get("file.evidence", ref)
		if e != nil {
			return e
		}
		if meta == nil {
			return fmt.Errorf("not_found")
		}
		op, e := tx.Get("file.operation", domain.Text(meta, "operation_ref"))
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
