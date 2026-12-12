package localmodel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPrivate_LoadBinding_RefusesUnsafeFiles(t *testing.T) {
	for _, mode := range []string{"symlink", "fifo", "public mode"} {
		t.Run(mode, func(t *testing.T) {
			path, _, _ := bindingFixture(t)
			if err := os.Rename(path, path+".original"); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "symlink":
				if err := os.Symlink(path+".original", path); err != nil {
					t.Fatal(err)
				}
			case "fifo":
				if err := syscall.Mkfifo(path, 0600); err != nil {
					t.Fatal(err)
				}
			case "public mode":
				raw, err := os.ReadFile(path + ".original")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, raw, 0644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := LoadBinding(context.Background(), path); !errors.Is(err, ErrConfiguration) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestPrivate_LoadBinding_KeepsModelFilesOutsideServedRoots(t *testing.T) {
	path, _, _ := bindingFixture(t)
	if binding, err := LoadBinding(context.Background(), path, filepath.Dir(path)); !errors.Is(err, ErrConfiguration) {
		if binding != nil {
			binding.Close()
		}
		t.Fatalf("err=%v", err)
	}
	outside := t.TempDir()
	binding, err := LoadBinding(context.Background(), path, outside)
	if err != nil {
		t.Fatal(err)
	}
	binding.Close()
}
