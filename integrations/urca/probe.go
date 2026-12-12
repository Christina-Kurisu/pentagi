package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func probe(parent context.Context, endpoint, output string, trace *transcript, countsEndpoint string) error {
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "urca-wire-probe", Version: "u032-1"}, nil)
	s, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: &http.Client{Transport: &wireTransport{trace}, Timeout: 15 * time.Second}, DisableStandaloneSSE: true, MaxRetries: -1, MaxEventSize: 65536}, &mcp.ClientSessionOptions{ProtocolVersion: protocol})
	if err != nil {
		return err
	}
	defer s.Close()
	report := map[string]any{"initialize": s.InitializeResult()}
	snapshot := func(key string) error {
		if countsEndpoint == "" {
			return nil
		}
		req, err := http.NewRequestWithContext(ctx, "GET", countsEndpoint, nil)
		if err != nil {
			return err
		}
		res, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		b, err := io.ReadAll(io.LimitReader(res.Body, 16384))
		if err != nil {
			return err
		}
		report[key] = decode(b)
		return nil
	}
	var tools []*mcp.Tool
	var toolPages []*mcp.ListToolsResult
	cursor := ""
	for i := 0; i < 16; i++ {
		r, err := s.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			return err
		}
		toolPages = append(toolPages, r)
		tools = append(tools, r.Tools...)
		if r.NextCursor == "" {
			break
		}
		if r.NextCursor == cursor || i == 15 {
			return fmt.Errorf("unbounded tool pagination")
		}
		cursor = r.NextCursor
	}
	report["tool_pages"] = toolPages
	report["tools"] = tools
	var resources []*mcp.Resource
	var resourcePages []*mcp.ListResourcesResult
	cursor = ""
	for i := 0; i < 16; i++ {
		r, err := s.ListResources(ctx, &mcp.ListResourcesParams{Cursor: cursor})
		if err != nil {
			return err
		}
		resourcePages = append(resourcePages, r)
		resources = append(resources, r.Resources...)
		if r.NextCursor == "" {
			break
		}
		if r.NextCursor == cursor || i == 15 {
			return fmt.Errorf("unbounded resource pagination")
		}
		cursor = r.NextCursor
	}
	report["resource_pages"] = resourcePages
	report["resources"] = resources
	templates, err := s.ListResourceTemplates(ctx, nil)
	if err != nil {
		return err
	}
	report["resource_templates"] = templates
	reads := map[string]any{}
	for _, resource := range resources {
		r, err := s.ReadResource(ctx, &mcp.ReadResourceParams{URI: resource.URI})
		if err != nil {
			return err
		}
		reads[resource.URI] = r
	}
	report["resource_reads"] = reads
	if err := snapshot("counts_after_discovery"); err != nil {
		return err
	}
	calls := map[string]any{}
	call := func(key, name string, args any) error {
		r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			calls[key] = map[string]any{"error": err.Error()}
			return nil
		}
		calls[key] = r
		return nil
	}
	for _, shape := range []string{"A", "B"} {
		for _, name := range []string{"status.observe", "modules.list"} {
			call(shape+"/"+name, name, map[string]any{"fixture": shape})
		}
	}
	call("wire", "wire.echo", json.RawMessage(`{"integers":[9007199254740991,9007199254740992,9007199254740993,9223372036854775807,18446744073709551615,-9223372036854775808],"decimal_u64":"18446744073709551615","location":{"kind":"runtime_virtual_address","address_space_ref":"space-demo","value":"0xffff800000001000"},"text":"<untrusted> 雪🙂\u0000\r\n","null_value":null}`))
	call("tool_error", "fixture.error", map[string]any{})
	call("unknown_tool", "fixture.unknown", map[string]any{})
	call("invalid_shape", "status.observe", map[string]any{"fixture": "invalid"})
	if err := snapshot("counts_before_evidence"); err != nil {
		return err
	}
	for offset := 0; offset < 258; offset += 24 {
		call(fmt.Sprintf("page/%d", offset), "evidence.read", map[string]any{"offset_bytes": fmt.Sprint(offset), "limit_bytes": "24", "expected_sha256": "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6"})
	}
	call("utf8_split", "evidence.read", map[string]any{"offset_bytes": "250", "limit_bytes": "1", "expected_sha256": "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6"})
	call("eof", "evidence.read", map[string]any{"offset_bytes": "258", "limit_bytes": "24", "expected_sha256": "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6"})
	call("wrong_digest", "evidence.read", map[string]any{"offset_bytes": "0", "limit_bytes": "24", "expected_sha256": "wrong"})
	call("bad_offset", "evidence.read", map[string]any{"offset_bytes": "259", "limit_bytes": "24", "expected_sha256": "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6"})
	if err := snapshot("counts_after_evidence"); err != nil {
		return err
	}
	report["calls"] = calls
	return os.WriteFile(output, append(encoded(report), '\n'), 0600)
}
