package rea

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"urca/internal/domain"
	"urca/internal/ports"
)

type peer struct {
	Adapter      *Adapter
	Config       Config
	Parent       domain.Object
	Records      map[string]string
	Mode         string
	Observations atomic.Int64
	Reads        atomic.Int64
	Close        func()
}

func setup(t *testing.T, modules bool) *peer {
	t.Helper()
	p := &peer{Records: map[string]string{}}
	token := strings.Repeat("t", 48)
	path := filepath.Join(t.TempDir(), "token")
	if e := os.WriteFile(path, []byte(token), 0600); e != nil {
		t.Fatal(e)
	}
	p.Config = Config{DiagnosticsDirectory: filepath.Join(t.TempDir(), "diagnostics"), CredentialFile: path, ExpectedPID: "4242", AddressSpaceRef: "space-a", NativeEndpoint: "http://127.0.0.1:19001/", Headers: map[string]string{"X-Pentagi-Tenant": "lab", "X-Pentagi-User": "7", "X-Pentagi-Flow": "41", "X-Pentagi-Workspace": "workspace-a", "X-Pentagi-Instance": "instance-a", "X-Pentagi-Generation": "1"}, Context: domain.Object{"project_ref": "project-a", "target_ref": "target-a", "execution_context_ref": "execution-a", "research_session_ref": "session-a", "provider_binding_ref": "binding-a", "context_revision": "3", "binding_revision": "2"}}
	connection := domain.Object{"endpoint": p.Config.NativeEndpoint, "connectionGeneration": "owned-generation", "serverName": "x64dbg-MCP Server", "serverVersion": "1.9", "protocol": "2024-11-05"}
	scoped := func(observation domain.Object) domain.Object {
		return domain.Object{"observation": observation, "connection": connection, "expectedPid": "4242", "identity": "unverified", "processGeneration": nil, "debuggerGeneration": nil}
	}
	observed := func(data domain.Object) domain.Object {
		return domain.Object{"data": data, "rawResult": domain.Object{"content": []any{domain.Object{"type": "text", "text": "literal native source 🙂 漢字"}}}, "limitations": []any{"native identity unverified"}}
	}
	before := observed(domain.Object{"state": "paused", "pid": "4242", "address": "0xFFFF800000001000"})
	evidence := func(id, operation string, observation domain.Object, phase any, links []any) domain.Object {
		return domain.Object{"evidence_id": id, "evidence_format": 2, "operation": operation, "authority": "external-service", "subject": domain.Object{"identity": domain.Object{"kind": "unknown"}}, "provider": domain.Object{"id": "x64dbg", "version": "1.9"}, "parameters": domain.Object{"capture": "capture-a", "phase": phase}, "normalized_result": scoped(observation), "raw_result": observation["rawResult"], "evidence_links": links}
	}
	id := "ev_" + strings.Repeat("a", 64)
	p.Parent = evidence(id, "observe_debugger_status", before, nil, []any{})
	if modules {
		inventory := observed(domain.Object{"coverage": "unknown", "modules": []any{domain.Object{"base": "0xFFFF800000001000", "size": "0x2000", "path": "C:\\fixture\\synthetic.exe"}, domain.Object{"base": "0xFFFF800000003000", "size": "0x3000", "path": "helper.dll"}}})
		sources := []any{}
		for i, entry := range []struct {
			phase, operation string
			value            domain.Object
		}{{"before", "debugger_status", before}, {"inventory", "debugger_module_inventory", inventory}, {"after", "debugger_status", before}} {
			child := "ev_" + strings.Repeat(string(rune('b'+i)), 64)
			sources = append(sources, child)
			p.Records[child] = string(domain.JSON(evidence(child, entry.operation, entry.value, entry.phase, []any{})))
		}
		p.Parent = evidence(id, "observe_debugger_modules", observed(domain.Object{"disposition": "observed_unverified", "before": before, "inventory": inventory, "after": before}), nil, sources)
		originals := []any{before["rawResult"], inventory["rawResult"], before["rawResult"]}
		p.Parent["raw_result"] = originals
		domain.Map(domain.Map(p.Parent, "normalized_result"), "observation")["rawResult"] = originals
	}
	p.Records[id] = string(domain.JSON(p.Parent))
	raw, e := os.ReadFile("testdata/rea-catalog.json")
	if e != nil {
		t.Fatal(e)
	}
	var catalog domain.Object
	if e = json.Unmarshal(raw, &catalog); e != nil {
		t.Fatal(e)
	}
	expectedHeaders := map[string]string{}
	for k, v := range p.Config.Headers {
		expectedHeaders[k] = v
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("wrong credential")
		}
		for k, v := range expectedHeaders {
			if r.Header.Get(k) != v {
				t.Error("wrong fixed owner")
			}
			w.Header().Set(k, v)
		}
		if r.Method == "DELETE" {
			w.WriteHeader(204)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		request, e := domain.Decode(raw)
		if e != nil {
			t.Error(e)
			return
		}
		method := domain.Text(request, "method")
		result := domain.Object{}
		switch method {
		case "initialize":
			result = domain.Copy(domain.Map(catalog, "initialize"))
			if p.Mode == "wrong-server" {
				domain.Map(result, "serverInfo")["version"] = "other"
			}
		case "tools/list":
			result = domain.Copy(domain.Map(catalog, "list"))
			if p.Mode == "catalog" {
				result["tools"].([]any)[0].(domain.Object)["description"] = "changed"
			}
		case "notifications/initialized", "notifications/cancelled":
			w.WriteHeader(202)
			return
		case "tools/call":
			params := domain.Map(request, "params")
			name := domain.Text(params, "name")
			if name == "observe_debugger_status" || name == "observe_debugger_modules" {
				p.Observations.Add(1)
				if p.Mode == "timeout" {
					select {
					case <-r.Context().Done():
						return
					case <-time.After(200 * time.Millisecond):
					}
				}
				if p.Mode == "error" {
					result = domain.Object{"isError": true, "content": []any{domain.Object{"type": "text", "text": `{"error":"provider unavailable"}`}}}
				} else {
					result = domain.Object{"structuredContent": p.Parent, "content": []any{domain.Object{"type": "text", "text": string(domain.JSON(p.Parent))}}}
				}
			} else if name == "read_debugger_evidence" {
				p.Reads.Add(1)
				args := domain.Map(params, "arguments")
				id := domain.Text(args, "evidence_id")
				text, ok := p.Records[id]
				if !ok {
					t.Error("unrecognized evidence selector")
				}
				offset := int(domain.Number(args, "offset", -1))
				limit := int(domain.Number(args, "limit", 0))
				units := utf16.Encode([]rune(text))
				if offset < 0 || limit < 1 || offset > len(units) {
					t.Error("bad page request")
					return
				}
				end := offset + limit
				if end > len(units) {
					end = len(units)
				}
				var next any
				if end < len(units) {
					next = end
				}
				part := string(utf16.Decode(units[offset:end]))
				page := domain.Object{"evidence_id": id, "offset": offset, "text": part, "next_offset": next, "units": "utf16-code-units"}
				if p.Mode == "page-offset" {
					page["offset"] = offset + 1
				}
				if p.Mode == "missing-source" && id != domain.Text(p.Parent, "evidence_id") {
					result = domain.Object{"isError": true}
				} else {
					result = domain.Object{"structuredContent": page}
				}
			} else {
				t.Error("unapproved tool", name)
			}
		default:
			t.Error("unsupported MCP method", method)
		}
		w.Header().Set("Content-Type", "application/json")
		wire := domain.JSON(domain.Object{"jsonrpc": "2.0", "id": request["id"], "result": result})
		if p.Mode == "unicode-page" && domain.Text(domain.Map(request, "params"), "name") == "read_debugger_evidence" {
			page := domain.Map(result, "structuredContent")
			args := domain.Map(domain.Map(request, "params"), "arguments")
			source := p.Records[domain.Text(args, "evidence_id")]
			units := utf16.Encode([]rune(source))
			offset := int(domain.Number(args, "offset", 0))
			end := offset + 16384
			if end > len(units) {
				end = len(units)
			}
			page["text"] = "PAGE_SENTINEL"
			wire = domain.JSON(domain.Object{"jsonrpc": "2.0", "id": request["id"], "result": result})
			var quoted strings.Builder
			quoted.WriteByte('"')
			for _, unit := range units[offset:end] {
				fmt.Fprintf(&quoted, `\u%04x`, unit)
			}
			quoted.WriteByte('"')
			wire = []byte(strings.Replace(string(wire), `"PAGE_SENTINEL"`, quoted.String(), 1))
		}
		_, _ = w.Write(wire)
	}))
	p.Config.Endpoint = server.URL + "/mcp"
	p.Close = server.Close
	t.Cleanup(server.Close)
	return p
}
func (p *peer) connect(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, e := New(ctx, p.Config)
	if e != nil {
		t.Fatal(e)
	}
	p.Adapter = a
	t.Cleanup(func() {
		if e := a.Close(); e != nil {
			t.Error(e)
		}
	})
}
func (p *peer) request(modules bool) ports.Observation {
	alias := "runtime_status_observe"
	if modules {
		alias = "runtime_modules_observe"
	}
	return ports.Observation{Alias: alias, Context: domain.Copy(p.Config.Context), MaxItems: 128, Operation: "operation-a", Attempt: "attempt-a"}
}
