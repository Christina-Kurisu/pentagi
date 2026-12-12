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
	"strings"
	"syscall"
	"time"

	"pentagi/pkg/providers/localmodel"
)

func readCredential(path string) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", localmodel.ErrConfiguration
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", localmodel.ErrConfiguration
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return "", localmodel.ErrConfiguration
	}
	raw, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil || len(raw) == 0 || len(raw) > 4096 {
		return "", localmodel.ErrConfiguration
	}
	token := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if token == "" || strings.ContainsAny(token, "\r\n\x00") {
		return "", localmodel.ErrConfiguration
	}
	return token, nil
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("localmodelqual", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	endpoint := flags.String("endpoint", "", "literal loopback OpenAI-compatible /v1 endpoint")
	model := flags.String("model", "", "requested model name or accepted alias")
	credential := flags.String("token-file", "", "absolute private credential file")
	timeout := flags.Duration("timeout", 90*time.Second, "overall probe deadline, up to 120s")
	budget := flags.Int("max-tokens", 2048, "maximum output tokens per model call")
	preserve := flags.Bool("preserve-reasoning", true, "preserve endpoint reasoning fields across tool rounds")
	probe := flags.Bool("probe", false, "perform the harmless function/result/final-answer exchange")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *endpoint == "" || *model == "" || *credential == "" {
		io.WriteString(stderr, "Usage: localmodelqual -endpoint http://127.0.0.1:8080/v1 -model MODEL -token-file /private/token [-probe] [-timeout 90s] [-max-tokens 2048]\n")
		return 2
	}
	token, err := readCredential(*credential)
	if err != nil {
		io.WriteString(stderr, "Private model credential unavailable.\n")
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	connection, err := localmodel.Open(ctx, localmodel.Config{Endpoint: *endpoint, Model: *model, Credential: token, CredentialReference: *credential, PreserveReasoning: *preserve, Timeout: *timeout, MaxTokens: *budget})
	if err != nil {
		status := "unavailable"
		code := 3
		if errors.Is(err, localmodel.ErrConfiguration) {
			status = "invalid_configuration"
			code = 2
		}
		if errors.Is(err, localmodel.ErrUnauthorized) {
			status = "authentication_refused"
		}
		if errors.Is(err, localmodel.ErrProtocol) {
			status = "incompatible"
		}
		if json.NewEncoder(stdout).Encode(map[string]any{"status": status, "mcp_dispatched": false}) != nil {
			return 2
		}
		return code
	}
	defer connection.Close()
	if !*probe {
		if json.NewEncoder(stdout).Encode(connection.Descriptor()) != nil {
			return 2
		}
		return 0
	}
	report, err := connection.Probe(ctx)
	if json.NewEncoder(stdout).Encode(report) != nil {
		return 2
	}
	if err != nil {
		return 3
	}
	return 0
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
