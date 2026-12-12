package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header = r.Header.Clone()
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "gateway_probe_failed:", e)
		os.Exit(1)
	}
}
func run() error {
	var input struct {
		Endpoint, Token string
		Status, Modules map[string]any
	}
	decoder := json.NewDecoder(io.LimitReader(os.Stdin, 16384))
	decoder.UseNumber()
	if e := decoder.Decode(&input); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	session, e := mcp.NewClient(&mcp.Implementation{Name: "independent-urca-acceptance", Version: "1.0.0"}, &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}}).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: input.Endpoint, HTTPClient: &http.Client{Transport: bearer{input.Token}, Timeout: 10 * time.Second}, DisableStandaloneSSE: true, MaxRetries: -1, MaxEventSize: 65536}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		return e
	}
	defer session.Close()
	list, e := session.ListTools(ctx, nil)
	if e != nil || len(list.Tools) != 5 {
		return fmt.Errorf("catalog count %d error %v", len(list.Tools), e)
	}
	names := []string{}
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	call := func(name string, args any) (map[string]any, error) {
		result, e := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if e != nil {
			return nil, e
		}
		if result.IsError || len(result.Content) == 0 {
			return nil, fmt.Errorf("refused tool %s", name)
		}
		text, ok := result.Content[0].(*mcp.TextContent)
		if !ok {
			return nil, fmt.Errorf("result")
		}
		var value map[string]any
		e = json.Unmarshal([]byte(text.Text), &value)
		return value, e
	}
	status, e := call("runtime_status_observe", input.Status)
	if e != nil {
		return e
	}
	duplicate, e := call("runtime_status_observe", input.Status)
	if e != nil || duplicate["operation_ref"] != status["operation_ref"] {
		return fmt.Errorf("duplicate")
	}
	context := map[string]any{"project_ref": "project-a"}
	evidence, e := call("evidence_read", map[string]any{"context": context, "evidence_ref": status["evidence_ref"]})
	if e != nil {
		return e
	}
	if evidence["content_sha256"] != "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6" {
		return fmt.Errorf("bytes")
	}
	rawEvidence, e := base64.StdEncoding.DecodeString(evidence["data_base64"].(string))
	if e != nil || len(rawEvidence) != 258 || fmt.Sprintf("%x", sha256.Sum256(rawEvidence)) != "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6" {
		return fmt.Errorf("actual evidence bytes")
	}
	modules, e := call("runtime_modules_observe", input.Modules)
	if e != nil {
		return e
	}
	get, e := call("operation_get", map[string]any{"context": context, "selector": map[string]any{"operation_ref": status["operation_ref"]}})
	if e != nil || get["operation_ref"] != status["operation_ref"] {
		return fmt.Errorf("lookup")
	}
	cancelled, e := call("operation_cancel", map[string]any{"context": context, "operation_ref": status["operation_ref"]})
	if e != nil || cancelled["cancel_requested"] != true {
		return fmt.Errorf("cancel")
	}
	output := map[string]any{"protocol": session.InitializeResult().ProtocolVersion, "tools": names, "status": status, "modules": modules, "evidence_sha256": evidence["content_sha256"], "evidence_bytes": evidence["total_bytes"], "decoded_evidence_bytes": len(rawEvidence), "decoded_evidence_sha256": fmt.Sprintf("%x", sha256.Sum256(rawEvidence)), "duplicate_operation_preserved": true, "lookup_and_cancellation_passed": true, "raw_credentials_exported": false}
	return json.NewEncoder(os.Stdout).Encode(output)
}
