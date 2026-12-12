package rea

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"urca/internal/domain"
)

func TestDiagnostics_Observe_RetainsUncertainSourceWithoutSuccessReference(t *testing.T) {
	p := setup(t, true)
	p.Mode = "missing-source"
	p.connect(t)
	result, e := p.Adapter.Observe(context.Background(), p.request(true))
	if e == nil || result.Execution != "completed" || result.Raw != nil {
		t.Fatal(result, e)
	}
	path := filepath.Join(p.Config.DiagnosticsDirectory, "attempt-a.json")
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	value, e := domain.Strict(raw, 1048576)
	if e != nil {
		t.Fatal(e)
	}
	capture := value.(domain.Object)
	if capture["execution"] != "completed" || capture["source_closure"] != "not_established" || capture["native_stop"] != "not_verified" || capture["operation_ref"] != "operation-a" || len(capture["wire_receipts"].([]any)) < 2 {
		t.Fatal(capture)
	}
	for _, item := range capture["wire_receipts"].([]any) {
		row := item.(domain.Object)
		b, e := base64.StdEncoding.DecodeString(domain.Text(row, "body_base64"))
		if e != nil || domain.Digest(b) != row["sha256"] {
			t.Fatal("uncertain original bytes", e)
		}
	}
	info, e := os.Stat(path)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, e)
	}
	if p.Observations.Load() != 1 {
		t.Fatal("uncertain source was replayed")
	}
}
