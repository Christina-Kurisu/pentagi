package application_test

// Platform composition imports application, so these tests use its public port.

import (
	"context"
	"encoding/base64"
	"fmt"
	"testing"

	"urca/internal/domain"
	"urca/internal/ports"
)

func TestEvidence_Read_CapacityHistoricalBytesAndRetentionFailure(t *testing.T) {
	f := setup(t)
	var first domain.Object
	for i := 0; i < 64; i++ {
		op, e := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", fmt.Sprintf("capacity-%d", i)))
		if e != nil {
			t.Fatal(i, e)
		}
		op = f.terminal(t, domain.Text(op, "operation_ref"))
		if i == 0 {
			first = op
		}
	}
	if f.One.Calls.Load() != 64 {
		t.Fatal(f.One.Calls.Load())
	}
	if _, e := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "overflow")); e == nil || e.Error() != "capacity_exhausted" {
		t.Fatal(e)
	}
	request := f.request(t, "runtime_status_observe", "capacity-0")
	if _, e := f.A.Submit(context.Background(), f.P, request); e != nil {
		t.Fatal(e)
	}
	target := domain.Copy(domain.Map(domain.Map(domain.Map(load(t, "fixtures/context-registry.json"), "baseline"), "registry"), "targets")["target-a"].(domain.Object))
	target["enabled"] = false
	target["target_revision"] = "5"
	f.manage(t, "put_target", "4", target)
	if _, e := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "capacity-0")); e != nil {
		t.Fatal("known operation required live readiness", e)
	}
	read := domain.Object{"context": domain.Object{"project_ref": "project-a"}, "evidence_ref": first["evidence_ref"], "limit_bytes": 24}
	vector := load(t, "fixtures/evidence-vectors.json")
	assembled := []byte{}
	for _, item := range vector["pages"].([]any) {
		expected := item.(domain.Object)
		read["offset_bytes"] = expected["offset_bytes"]
		page, e := f.A.Read(context.Background(), f.P, read)
		if e != nil {
			t.Fatal(e)
		}
		if page["data_base64"] != expected["data_base64"] || page["next_offset_bytes"] != expected["next_offset_bytes"] {
			t.Fatal(page)
		}
		read["representation_ref"] = page["representation_ref"]
		read["expected_sha256"] = page["content_sha256"]
		b, e := base64.StdEncoding.DecodeString(domain.Text(page, "data_base64"))
		if e != nil {
			t.Fatal(e)
		}
		assembled = append(assembled, b...)
	}
	if string(assembled) != vector["record_text"] || f.One.Calls.Load() != 64 {
		t.Fatal("historical read changed bytes or observed target")
	}
	read["expected_sha256"] = "0000000000000000000000000000000000000000000000000000000000000000"
	if _, e := f.A.Read(context.Background(), f.P, read); e == nil || e.Error() != "digest_mismatch" {
		t.Fatal(e)
	}
	f2 := setup(t)
	if e := f2.Store.Update(context.Background(), func(tx ports.Tx) error { return tx.PutBlob("quota-fixture", make([]byte, 67108864)) }); e != nil {
		t.Fatal(e)
	}
	op, e := f2.A.Submit(context.Background(), f2.P, f2.request(t, "runtime_status_observe", "retention"))
	if e != nil {
		t.Fatal(e)
	}
	op = f2.terminal(t, domain.Text(op, "operation_ref"))
	out := domain.Map(op, "outcomes")
	if out["execution"] != "completed" || out["retention"] != "failed" || op["evidence_ref"] != nil || f2.One.Calls.Load() != 1 {
		t.Fatal(op)
	}
}
