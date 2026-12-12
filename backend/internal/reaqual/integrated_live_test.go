//go:build rea && linux

package reaqual

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIntegrated_QualifyIntegrated_EnforcesRealFixedOwnerAndEvidenceIsolation(t *testing.T) {
	root, node := os.Getenv("PENTAGI_REA_INTEGRATED_ROOT"), os.Getenv("PENTAGI_REA_NODE")
	if root == "" || node == "" {
		t.Fatal("REA integrated tier requires PENTAGI_REA_INTEGRATED_ROOT and PENTAGI_REA_NODE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	report, err := QualifyIntegrated(ctx, node, root)
	raw, _ := json.MarshalIndent(report, "", "  ")
	if output := os.Getenv("PENTAGI_REA_INTEGRATED_REPORT"); output != "" {
		if writeErr := os.WriteFile(output, raw, 0600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	if err != nil {
		t.Fatalf("integrated qualification: %v; report=%s", err, raw)
	}
	if report.AnonymousInitialize != 401 || report.ForeignInitialize != 403 || report.AnonymousInitialized || report.ForeignInitialized {
		t.Fatal("rejected initialization was not recorded truthfully")
	}
	home := t.TempDir()
	host, startupErr := StartIntegratedHost(ctx, node, root, home, filepath.Join(home, "missing-configuration"))
	if host != nil || !errors.Is(startupErr, ErrHost) {
		t.Fatalf("missing configuration started a listener: %v %v", host, startupErr)
	}
	if !report.Authentication.Qualified || !report.WorkspaceIsolation.Qualified || !report.BoundClientConnect.Qualified || report.ProductionCatalog.Qualified || report.ProductionCatalog.Reason != "unsupported_schema" || !report.ChildExited || report.Activation != "disabled" || report.NativeReadiness != "unverified" || report.Retention.Qualified {
		t.Fatalf("untruthful gates: %s", raw)
	}
	if !report.RetainedAfterReplacement || !report.StaleSessionDenied || !report.ImmutableOwner || len(report.Retained) == 0 || len(report.Denials) != 50 || len(report.SchemaRejectedTools) != 56 || len(report.ToolNames) != 57 || !report.TextMatchesStructured {
		t.Fatalf("incomplete boundary proof: %s", raw)
	}
	for name, status := range report.Denials {
		expected := 403
		if len(name) > 9 && name[:9] == "anonymous" {
			expected = 401
		}
		if len(name) > 12 && name[:12] == "wrong bearer" {
			expected = 401
		}
		if name == "stale session" {
			expected = 404
		}
		if status != expected {
			t.Fatalf("%s=%d want %d", name, status, expected)
		}
	}
}
