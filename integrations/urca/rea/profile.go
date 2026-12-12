package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"net/http"
	"os"
	"time"
)

type authenticated struct {
	token   string
	headers map[string]string
}

func (a authenticated) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header = r.Header.Clone()
	r.Header.Set("Authorization", "Bearer "+a.token)
	for k, v := range a.headers {
		r.Header.Set(k, v)
	}
	return http.DefaultTransport.RoundTrip(r)
}
func main() {
	if run() != nil {
		fmt.Fprintln(os.Stderr, "rea_profile_failed")
		os.Exit(1)
	}
}
func run() error {
	var input struct {
		Endpoint, Token string
		Headers         map[string]string
	}
	if e := json.NewDecoder(io.LimitReader(os.Stdin, 16384)).Decode(&input); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	s, e := mcp.NewClient(&mcp.Implementation{Name: "urca-rea-qualification", Version: "1"}, &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}}).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: input.Endpoint, HTTPClient: &http.Client{Transport: authenticated{input.Token, input.Headers}}, DisableStandaloneSSE: true, MaxRetries: -1, MaxEventSize: 2097152}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		return e
	}
	defer s.Close()
	list, e := s.ListTools(ctx, nil)
	if e != nil {
		return e
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"initialize": s.InitializeResult(), "list": list})
}
