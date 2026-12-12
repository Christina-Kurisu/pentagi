package main

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

func TestMain_Run_RefusesUnqualifiedTopology(t *testing.T) {
	originalArgs, originalFlags := os.Args, flag.CommandLine
	defer func() { os.Args = originalArgs; flag.CommandLine = originalFlags }()
	for _, entry := range []struct {
		name string
		args []string
		want string
	}{
		{"missing state", []string{"--installation", "installation-a"}, "configuration_required"},
		{"nonloopback", []string{"--listen", "0.0.0.0:18740", "--gateway", "http://example.invalid/mcp"}, "loopback_required"},
		{"same endpoints", []string{"--domain", "127.0.0.1:18740", "--gateway", "http://example.invalid/mcp"}, "configuration_required"},
		{"recursive route", []string{"--gateway", "http://127.0.0.1:18740/mcp"}, "recursive_route"},
		{"invalid installation", []string{"--installation", "bad/value"}, "installation_invalid"},
		{"unqualified gateway", []string{"--gateway", "http://example.invalid/mcp"}, "gateway_endpoint_invalid"},
	} {
		t.Run(entry.name, func(t *testing.T) {
			flag.CommandLine = flag.NewFlagSet("urcaroute", flag.ContinueOnError)
			base := []string{"urcaroute", "--state", filepath.Join(t.TempDir(), "state"), "--installation", "installation-a"}
			if entry.name == "missing state" {
				base = []string{"urcaroute"}
			}
			os.Args = append(base, entry.args...)
			e := run()
			if e == nil || e.Error() != entry.want {
				t.Fatal("topology refusal", e, "expected", entry.want)
			}
		})
	}
}
