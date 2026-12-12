package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain_Run_InitializesOnlyFreshPrivateStateWithoutNetwork(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	var out, diagnostic bytes.Buffer
	if code := run([]string{"-dir", path}, &out, &diagnostic); code != 0 || out.String() != "{\"initialized\":true,\"network_operations\":0}\n" || diagnostic.Len() != 0 {
		t.Fatalf("initialization: %d %s %s", code, out.String(), diagnostic.String())
	}
	journal := filepath.Join(path, "bindings.json")
	before, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(journal)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("private journal: %v %v", info, err)
	}
	for _, args := range [][]string{{"-dir", path}, {"-dir", "relative"}, {"-unknown", "PRIVATE_SENTINEL"}} {
		out.Reset()
		diagnostic.Reset()
		if code := run(args, &out, &diagnostic); code != 2 || out.Len() != 0 || strings.Contains(diagnostic.String(), "PRIVATE_SENTINEL") {
			t.Fatalf("invalid request: %d %s %s", code, out.String(), diagnostic.String())
		}
		after, err := os.ReadFile(journal)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("existing state changed: %v", err)
		}
	}
}
