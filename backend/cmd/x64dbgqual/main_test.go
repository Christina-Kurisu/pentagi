package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMain_Run_ReportsBlockedInputsAndRejectsInvalidRequestsWithoutEchoingSecrets(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("offline file inspection is qualified on Linux")
	}
	pending, err := os.ReadFile("../../../integrations/x64dbg/lab.pending.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"pending", "invalid", "unknown flag", "missing file", "directory", "oversized", "complete"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "manifest.json")
			data := pending
			args := []string{"-manifest", path}
			want := 2
			switch kind {
			case "pending":
				want = 3
			case "complete":
				selected := os.Getenv("PENTAGI_X64DBG_COMPLETE_MANIFEST")
				source := os.Getenv("PENTAGI_X64DBG_SOURCE_ROOT")
				artifacts := os.Getenv("PENTAGI_X64DBG_ARTIFACT_ROOT")
				if selected == "" || source == "" || artifacts == "" {
					t.Skip("offline artifact integration inputs unavailable")
				}
				data, err = os.ReadFile(selected)
				if err != nil {
					t.Fatal(err)
				}
				args = append(args, "-source-root", source, "-artifact-root", artifacts)
				want = 0
			case "invalid":
				data = []byte(`{"token":"SECRET_VALUE_57"}`)
			case "unknown flag":
				args = append(args, "-token", "SECRET_VALUE_57")
			case "missing file":
				path = filepath.Join(root, "missing")
				args = []string{"-manifest", path}
			case "directory":
				path = root
				args = []string{"-manifest", root}
			case "oversized":
				data = []byte(strings.Repeat(" ", 65537))
			}
			if kind != "missing file" && kind != "directory" {
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			code := run(context.Background(), args, &stdout, &stderr)
			if code != want {
				t.Fatalf("exit=%d want=%d stderr=%s", code, want, stderr.String())
			}
			if strings.Contains(stdout.String()+stderr.String(), "SECRET_VALUE_57") {
				t.Fatal("private input echoed")
			}
			if (kind == "pending" || kind == "complete") && (!strings.Contains(stdout.String(), `"runtime":"not_probed"`) || !strings.Contains(stdout.String(), `"activation":"disabled"`)) {
				t.Fatalf("blocked report lost scope: %s", stdout.String())
			}
		})
	}
}
