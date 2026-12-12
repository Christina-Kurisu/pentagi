package application

import (
	"context"
	"encoding/base64"
	"fmt"
	"strconv"

	"urca/internal/domain"
	"urca/internal/ports"
)

func (a *App) Read(ctx context.Context, p Principal, request domain.Object) (domain.Object, error) {
	if e := a.Validator.Valid("evidence-read-v2", "Request", request); e != nil {
		return nil, e
	}
	var result domain.Object
	err := a.Store.Update(ctx, func(tx ports.Tx) error {
		c := domain.Map(request, "context")
		project := domain.Text(c, "project_ref")
		if e := a.permit(tx, p, "read_retained_evidence", project, nil); e != nil {
			return e
		}
		scope := domain.Map(p.Claims, "scope")
		if domain.Map(scope, "effects")["read_retained_evidence"] != true {
			return fmt.Errorf("not_authorized")
		}
		ev, e := tx.Get("evidence", domain.Text(request, "evidence_ref"))
		if e != nil {
			return e
		}
		if ev == nil || ev["project_ref"] != project || request["representation_ref"] != nil && ev["representation_ref"] != request["representation_ref"] {
			return fmt.Errorf("not_found")
		}
		op, e := tx.Get("operation", domain.Text(ev, "operation_ref"))
		if e != nil || op == nil {
			return fmt.Errorf("unavailable")
		}
		if e = a.permit(tx, p, "read_retained_evidence", project, op); e != nil {
			return fmt.Errorf("not_found")
		}
		if assertion := c["asserted_context"]; assertion != nil && !domain.Equal(assertion, ev["captured_context"]) {
			return fmt.Errorf("stale_context")
		}
		if digest := domain.Text(request, "expected_sha256"); digest != "" && digest != ev["content_sha256"] {
			return fmt.Errorf("digest_mismatch")
		}
		if ev["availability"] != "retained" {
			return fmt.Errorf("unavailable")
		}
		data, e := tx.Blob(domain.Text(ev, "representation_ref"))
		if e != nil {
			return e
		}
		if domain.Digest(data) != ev["content_sha256"] || fmt.Sprint(len(data)) != ev["byte_length"] {
			return fmt.Errorf("unavailable")
		}
		offset := uint64(0)
		if text := domain.Text(request, "offset_bytes"); text != "" {
			offset, e = strconv.ParseUint(text, 10, 64)
			if e != nil {
				return fmt.Errorf("range_invalid")
			}
		}
		if offset > uint64(len(data)) {
			return fmt.Errorf("range_invalid")
		}
		limit := domain.Number(request, "limit_bytes", 8192)
		end := offset + uint64(limit)
		if end > uint64(len(data)) {
			end = uint64(len(data))
		}
		var next any
		if end < uint64(len(data)) {
			next = strconv.FormatUint(end, 10)
		}
		result = domain.Object{"evidence_ref": ev["evidence_ref"], "representation_ref": ev["representation_ref"], "content_sha256": ev["content_sha256"], "offset_bytes": strconv.FormatUint(offset, 10), "next_offset_bytes": next, "total_bytes": fmt.Sprint(len(data)), "data_base64": base64.StdEncoding.EncodeToString(data[offset:end]), "eof": end == uint64(len(data))}
		return nil
	})
	return result, err
}
