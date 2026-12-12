package reaqual

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProfile_PinnedProfile_PreservesIndependentInputsAndCopies(t *testing.T) {
	lab := LabProfile()
	if lab.SourceTree.Files != 6518 || lab.SourceTree.Bytes != 61432712 || lab.SourceTree.SHA256 != "7ac6f886301f91a77bcd7861afb65f85e7b44ece7456894b67f1990739839557" {
		t.Fatal("lab source commitment changed")
	}
	delete(lab.Files, "src/main/X64dbgLabRuntime.ts")
	if _, exists := LabProfile().Files["src/main/X64dbgLabRuntime.ts"]; !exists {
		t.Fatal("caller changed lab profile")
	}
	audited := AuditProfile()
	if audited.SourceTree.Files != 6515 || audited.SourceTree.Bytes != 61422270 || audited.SourceTree.SHA256 != "4b22fb3d718ba01654de4162e39fb62eea07bfa00399d226914fb36452d4afd9" || audited.Revision != "e77c419922491173d9566151d8a949d2f3a12a97 + fixed-owner-v1 + x64dbg-observation-v1 + debugger-semantic-v1 + debugger-lifecycle-v1 + debugger-audit-v1" {
		t.Fatal("audit source profile commitment changed")
	}
	delete(audited.Files, "src/main/DebuggerObservationRuntime.ts")
	if _, ok := AuditProfile().Files["src/main/DebuggerObservationRuntime.ts"]; !ok {
		t.Fatal("caller mutated audit profile")
	}
	lifecycle := LifecycleProfile()
	if lifecycle.Revision != "e77c419922491173d9566151d8a949d2f3a12a97 + fixed-owner-v1 + x64dbg-observation-v1 + debugger-semantic-v1 + debugger-lifecycle-v1" || lifecycle.SourceTree.Files != 6515 || lifecycle.SourceTree.Bytes != 61418988 || lifecycle.SourceTree.SHA256 != "f4640fef8b38c19e45f30bdf40e2f6e844861d37161ca44bd584d2bba5e375a8" || len(lifecycle.SourceTree.Roots) != 5 {
		t.Fatal("lifecycle source profile commitment changed")
	}
	delete(lifecycle.Files, "src/main/DebuggerObservationRuntime.ts")
	lifecycle.Operations[0] = "altered"
	nextLifecycle := LifecycleProfile()
	if _, ok := nextLifecycle.Files["src/main/DebuggerObservationRuntime.ts"]; !ok || nextLifecycle.Operations[0] != "observe_debugger_status" {
		t.Fatal("caller mutated lifecycle profile")
	}
	semantic := SemanticProfile()
	if semantic.Revision != "e77c419922491173d9566151d8a949d2f3a12a97 + fixed-owner-v1 + x64dbg-observation-v1 + debugger-semantic-v1" || semantic.SourceTree.Files != 6510 || semantic.SourceTree.Bytes != 61373856 || semantic.SourceTree.SHA256 != "d2bb3ff3ee529cc3952f3a5b1d168ecc2c3fcc0ba98241de79680325694aa355" || len(semantic.SourceTree.Roots) != 5 || len(semantic.Operations) != 3 || semantic.Operations[2] != "read_debugger_evidence" {
		t.Fatal("semantic source profile commitment changed")
	}
	delete(semantic.Files, "src/server/serviceToolBindings.ts")
	semantic.Operations[0] = "altered"
	nextSemantic := SemanticProfile()
	if _, ok := nextSemantic.Files["src/server/serviceToolBindings.ts"]; !ok || nextSemantic.Operations[0] != "observe_debugger_status" {
		t.Fatal("caller mutated semantic profile")
	}
	adapter := X64dbgProfile()
	if adapter.Revision != "e77c419922491173d9566151d8a949d2f3a12a97 + fixed-owner-v1 + x64dbg-observation-v1" || adapter.SourceTree.Files != 6504 || adapter.SourceTree.Bytes != 61344683 || adapter.SourceTree.SHA256 != "81fa0951b4764527839332d12fa6605d78c3b7ce56c2174c4fe36695c9a18b4a" || len(adapter.SourceTree.Roots) != 5 {
		t.Fatal("x64dbg source profile commitment changed")
	}
	delete(adapter.Files, "src/providers/x64dbg/X64dbgObservationAdapter.ts")
	if _, ok := X64dbgProfile().Files["src/providers/x64dbg/X64dbgObservationAdapter.ts"]; !ok {
		t.Fatal("caller mutated x64dbg profile")
	}
	integrated := IntegratedProfile()
	if integrated.Revision != "e77c419922491173d9566151d8a949d2f3a12a97 + fixed-owner-v1" || integrated.SourceTree.Files != 6487 || integrated.SourceTree.SHA256 != "58424e089108f05a7e844febf2063603ba50ddeb4e7df74519970f77a43a3ff0" {
		t.Fatal("integrated profile commitment changed")
	}
	p := PinnedProfile()
	if p.Version != 1 || p.Revision != "e77c419922491173d9566151d8a949d2f3a12a97" || p.PackageVersion != "7.0.0" || p.NodeVersion != "24.22.1" || p.PackageManager != "npm@11.21.3" || p.SDKServer != "2.4.0" || p.Protocol != "2025-11-25" || p.Activation != "qualification_only" || p.Fixture.Bytes != 61 {
		t.Fatalf("profile=%+v", p)
	}
	if p.SourceTree.Files != 6485 || p.SourceTree.Bytes != 61271052 || p.SourceTree.SHA256 != "bc3e8a90bceed3df27e570882137c7c397e962205460a4c2a6ffc7121ae82a10" || len(p.SourceTree.Roots) != 4 {
		t.Fatal("source tree commitment changed")
	}
	digest := sha256.Sum256(fixture)
	if hex.EncodeToString(digest[:]) != "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" || p.Fixture.SHA256 != "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" {
		t.Fatal("fixture commitment changed")
	}
	delete(p.Files, "package.json")
	p.Operations[0] = "altered"
	next := PinnedProfile()
	if _, ok := next.Files["package.json"]; !ok || next.Operations[0] != "binary_session" {
		t.Fatal("caller mutated pinned profile")
	}
}

func TestProfile_VerifyInputs_RefusesDriftAndCancellation(t *testing.T) {
	for _, name := range []string{"valid", "missing", "changed", "symlink", "relative", "cancelled", "tree valid", "tree changed", "tree extra"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			ctx := context.Background()
			profile := Profile{Files: map[string]FilePin{"input.txt": {Bytes: 3, SHA256: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}}}
			if name != "missing" && name != "symlink" {
				if err := os.WriteFile(filepath.Join(root, "input.txt"), []byte("abc"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if name == "changed" {
				if err := os.WriteFile(filepath.Join(root, "input.txt"), []byte("abd"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if name == "symlink" {
				outside := filepath.Join(t.TempDir(), "input.txt")
				if err := os.WriteFile(outside, []byte("abc"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(root, "input.txt")); err != nil {
					t.Fatal(err)
				}
			}
			if name == "tree valid" || name == "tree changed" || name == "tree extra" {
				dir := filepath.Join(root, "source")
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				body := "abc"
				if name == "tree changed" {
					body = "abd"
				}
				if err := os.WriteFile(filepath.Join(dir, "unit.ts"), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
				if name == "tree extra" {
					if err := os.WriteFile(filepath.Join(dir, "extra.ts"), []byte("abc"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				profile.SourceTree = TreePin{Roots: []string{"source"}, Files: 1, Bytes: 3, SHA256: "5f0f30dfd6ab4cbe4264634e1dc28acaa28a488a2e08704d29ce04c15eb9742f"}
			}
			if name == "relative" {
				root = "relative"
			}
			if name == "cancelled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			err := profile.VerifyInputs(ctx, root)
			if name == "valid" || name == "tree valid" {
				if err != nil {
					t.Fatalf("valid source refused: %v", err)
				}
			} else if name == "cancelled" {
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancel=%v", err)
				}
			} else if !errors.Is(err, ErrProfile) {
				t.Fatalf("source drift=%v", err)
			}
		})
	}
}
