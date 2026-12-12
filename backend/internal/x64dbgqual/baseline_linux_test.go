package x64dbgqual

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestBaseline_VerifySource_RequiresCompletePinnedArchive(t *testing.T) {
	if err := VerifySource(context.Background(), "relative"); !errors.Is(err, ErrSource) {
		t.Fatalf("relative source: %v", err)
	}
	if err := VerifySource(context.Background(), t.TempDir()); !errors.Is(err, ErrSource) {
		t.Fatalf("empty source: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := VerifySource(ctx, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled source: %v", err)
	}
	source := os.Getenv("PENTAGI_X64DBG_SOURCE_ROOT")
	if source == "" {
		t.Skip("pinned source archive requires PENTAGI_X64DBG_SOURCE_ROOT")
	}
	for _, kind := range []string{"valid", "changed", "same extent", "missing", "extra", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			copy := t.TempDir()
			if err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				name, _ := filepath.Rel(source, path)
				target := filepath.Join(copy, name)
				if entry.IsDir() {
					return os.MkdirAll(target, 0700)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				return os.WriteFile(target, data, 0600)
			}); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "changed":
				if err := os.WriteFile(filepath.Join(copy, "LICENSE"), []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			case "same extent":
				path := filepath.Join(copy, "LICENSE")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				data[0] ^= 1
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			case "missing":
				if err := os.Remove(filepath.Join(copy, "LICENSE")); err != nil {
					t.Fatal(err)
				}
			case "extra":
				if err := os.WriteFile(filepath.Join(copy, "extra"), []byte("x"), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Remove(filepath.Join(copy, "LICENSE")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(source, "LICENSE"), filepath.Join(copy, "LICENSE")); err != nil {
					t.Fatal(err)
				}
			}
			err := VerifySource(context.Background(), copy)
			if kind == "valid" {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, ErrSource) {
				t.Fatalf("changed source accepted: %v", err)
			}
		})
	}
}
