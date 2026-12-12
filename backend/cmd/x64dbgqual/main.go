package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"path/filepath"

	"pentagi/internal/x64dbgqual"
)

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("x64dbgqual", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	manifest := flags.String("manifest", "", "absolute lab manifest path")
	source := flags.String("source-root", "", "absolute pinned source archive directory")
	artifacts := flags.String("artifact-root", "", "absolute directory containing plugin.dp64, x64dbg.exe and fixture.exe")
	if flags.Parse(args) != nil || flags.NArg() != 0 || !filepath.IsAbs(*manifest) || filepath.Clean(*manifest) != *manifest {
		io.WriteString(stderr, "Usage: x64dbgqual -manifest /path/lab.json [-source-root /path/source] [-artifact-root /path/artifacts]\n")
		return 2
	}
	raw, err := readManifest(*manifest)
	if err != nil {
		io.WriteString(stderr, "Lab manifest unavailable.\n")
		return 2
	}
	report, err := x64dbgqual.Inspect(ctx, raw, x64dbgqual.Inputs{SourceRoot: *source, ArtifactRoot: *artifacts})
	if errors.Is(err, x64dbgqual.ErrManifest) {
		io.WriteString(stderr, "Invalid lab manifest.\n")
		return 2
	}
	if json.NewEncoder(stdout).Encode(report) != nil {
		return 2
	}
	if err != nil {
		if errors.Is(err, x64dbgqual.ErrBlocked) {
			return 3
		}
		io.WriteString(stderr, "Offline verification failed.\n")
		return 2
	}
	return 0
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
