package fileanalysis

import (
	"context"
	"encoding/base64"
	"fmt"
	"time"

	"urca/internal/domain"
	"urca/internal/ports"
)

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
