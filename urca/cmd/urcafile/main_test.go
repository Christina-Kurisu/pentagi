package main

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

func TestMain_Run_RefusesUnselectedListenerAndPublicConfiguration(t *testing.T) {
	oldArgs, oldFlags := os.Args, flag.CommandLine
	t.Cleanup(func() { os.Args = oldArgs; flag.CommandLine = oldFlags })
	public := filepath.Join(t.TempDir(), "provider.json")
	if e := os.WriteFile(public, []byte(`{"invalid":"configuration"}`), 0644); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(public, 0644); e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct{ name, listen, code string }{
		{"unselected listener", "0.0.0.0:18750", "loopback_required"},
		{"public configuration", "127.0.0.1:18750", "private_file_required"},
	} {
		t.Run(test.name, func(t *testing.T) {
			flag.CommandLine = flag.NewFlagSet("urcafile", flag.ContinueOnError)
			os.Args = []string{"urcafile", "--listen", test.listen, "--state", filepath.Join(t.TempDir(), "state"), "--config", public, "--token-file", public}
			e := run()
			if e == nil || e.Error() != test.code {
				t.Fatalf("want %s, got %v", test.code, e)
			}
		})
	}
}
