package reaqual

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestIntegrated_QualifyIntegrated_RefusesUnpinnedSourceBeforeExecuting(t *testing.T) {
	root := t.TempDir()
	report, err := QualifyIntegrated(context.Background(), filepath.Join(root, "absent-node"), root)
	if !errors.Is(err, ErrProfile) || report.Activation != "disabled" || report.NativeReadiness != "unverified" || report.Authentication.Qualified || report.WorkspaceIsolation.Qualified || report.ChildExited {
		t.Fatalf("qualification=%+v err=%v", report, err)
	}
}
