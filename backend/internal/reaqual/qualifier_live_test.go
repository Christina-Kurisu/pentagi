//go:build rea && linux

package reaqual

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestQualifier_Qualify_RecordsRealHostContractsWithoutActivation(t *testing.T) {
	root, node := os.Getenv("PENTAGI_REA_RUNTIME_ROOT"), os.Getenv("PENTAGI_REA_NODE")
	if root == "" || node == "" {
		t.Fatal("REA tier requires PENTAGI_REA_RUNTIME_ROOT and PENTAGI_REA_NODE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	report, err := Qualify(ctx, node, root)
	raw, _ := json.MarshalIndent(report, "", "  ")
	if output := os.Getenv("PENTAGI_REA_REPORT"); output != "" {
		if writeErr := os.WriteFile(output, raw, 0600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	if err != nil {
		t.Fatalf("real host qualification: %v; report=%s", err, raw)
	}
	if report.Server.Name != "rea" || report.Server.Version != "7.0.0" || report.Server.ProtocolVersion != "2025-11-25" || report.Activation != "disabled" || report.NativeReadiness != "unverified" || !report.ChildExited || len(report.Observation) == 0 || !report.TextMatchesStructured || len(report.ToolNames) != 57 {
		t.Fatalf("untruthful qualification=%s", raw)
	}
	if !report.ProductionConnect.Qualified || report.ProductionCatalog.Qualified || len(report.SchemaRejectedTools) != 56 || !report.AnonymousInitialized || !report.ForeignInitialized || report.AnonymousInitialize != 200 || report.ForeignInitialize != 200 {
		t.Fatalf("pinned boundary behavior changed: %s", raw)
	}
	if report.Authentication.Qualified || report.WorkspaceIsolation.Qualified || report.Retention.Qualified {
		t.Fatalf("unsupported integration grant=%s", raw)
	}
	t.Logf("real REA baseline: tools=%d connect=%+v catalog=%+v auth=%+v", len(report.ToolNames), report.ProductionConnect, report.ProductionCatalog, report.Authentication)
}
