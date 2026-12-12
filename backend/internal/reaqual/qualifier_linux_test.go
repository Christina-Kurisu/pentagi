package reaqual

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestQualifier_Qualify_RefusesUnpinnedSourceBeforeExecuting(t *testing.T) {
	root := t.TempDir()
	report, err := Qualify(context.Background(), filepath.Join(root, "absent-node"), root)
	if !errors.Is(err, ErrProfile) || report.Activation != "disabled" || report.NativeReadiness != "unverified" || report.ChildExited || report.ProductionConnect.Qualified {
		t.Fatalf("qualification=%+v err=%v", report, err)
	}
}
