package main

import (
	"context"
	"flag"
	"io"
	"os"
	"path/filepath"
	"time"

	"pentagi/pkg/mcp"
)

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("mcpstate", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("dir", "", "new absolute private journal directory")
	if flags.Parse(args) != nil || flags.NArg() != 0 || !filepath.IsAbs(*path) || filepath.Clean(*path) != *path {
		io.WriteString(stderr, "Usage: mcpstate -dir /absolute/new/private/state\n")
		return 2
	}
	registry, err := mcp.CreateDurableWorkspaceRegistry(*path)
	if err != nil {
		io.WriteString(stderr, "Private state initialization refused.\n")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if registry.Shutdown(ctx) != nil {
		io.WriteString(stderr, "Private state finalization failed.\n")
		return 2
	}
	io.WriteString(stdout, "{\"initialized\":true,\"network_operations\":0}\n")
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
