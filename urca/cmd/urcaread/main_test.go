package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain_Run_RequiresExplicitPrivateProviderConfiguration(t *testing.T) {
	args, flags := os.Args, flag.CommandLine
	defer func() { os.Args = args; flag.CommandLine = flags }()
	for _, entry := range []struct {
		name, body, want string
		mode             os.FileMode
	}{{"world-readable", "{}", "private_file_required", 0644}, {"malformed", "{", "syntax", 0600}, {"unknown-field", `{"unapproved":true}`, `json: unknown field "unapproved"`, 0600}, {"missing-context", "{}", "rea_context_invalid", 0600}} {
		t.Run(entry.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "provider.json")
			if e := os.WriteFile(path, []byte(entry.body), entry.mode); e != nil {
				t.Fatal(e)
			}
			flag.CommandLine = flag.NewFlagSet("urcaread", flag.ContinueOnError)
			os.Args = []string{"urcaread", "--state", filepath.Join(dir, "state"), "--installation", "installation-a", "--rea-config", path}
			e := run()
			if e == nil || !strings.Contains(e.Error(), entry.want) {
				t.Fatal(e, entry.want)
			}
		})
	}
}
