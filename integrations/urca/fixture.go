package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fixture struct {
	mu           sync.Mutex
	dispatches   map[string]int
	observations int
	shapes       []any
	evidence     []byte
}

func (f *fixture) count(name string, observation bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dispatches[name]++
	if observation {
		f.observations++
	}
}

func (f *fixture) normalize(shape, capability string) any {
	idx := 0
	if shape == "B" {
		idx = 1
	}
	raw := f.shapes[idx].(map[string]any)[capability+"_payload"].(map[string]any)
	if idx == 0 {
		text := raw["content"].([]any)[0].(map[string]any)["text"].(string)
		raw = decode([]byte(text)).(map[string]any)
	}
	identity := map[string]any{"verification": "unverified", "artifact_sha256": nil, "process_generation": nil, "debugger_generation": nil}
	location := func(value string) any {
		return map[string]any{"kind": "runtime_virtual_address", "address_space_ref": "space-demo", "value": value}
	}
	if capability == "status" {
		var state, pid, pc, image string
		if idx == 0 {
			d := raw["data"].(map[string]any)
			if d["state"] == "PAUSED" {
				state = "paused"
			}
			pid, pc, image = d["pid"].(string), d["ip"].(string), d["module"].(string)
		} else {
			execution := raw["execution"].([]any)
			if execution[0] == "halted" {
				state = "paused"
			}
			pid, image = execution[1].(string), raw["image"].(string)
			v, err := strconv.ParseUint(raw["pc_decimal"].(string), 10, 64)
			if err != nil {
				panic(err)
			}
			pc = fmt.Sprintf("0x%x", v)
		}
		return map[string]any{"target_presence": "present", "execution_state": state, "process_id": pid, "instruction_location": location(pc), "current_module": image, "native_identity": identity}
	}
	var rows []any
	if idx == 0 {
		for i, item := range raw["rows"].([]any) {
			r := item.(map[string]any)
			size, err := strconv.ParseUint(r["size"].(string), 0, 64)
			if err != nil {
				panic(err)
			}
			rows = append(rows, map[string]any{"observation_module_ref": fmt.Sprintf("module-observed-%d", i+1), "name": r["path"], "base": location(r["base"].(string)), "size_bytes": strconv.FormatUint(size, 10)})
		}
	} else {
		for i, item := range raw["images"].([]any) {
			r := item.([]any)
			base, err := strconv.ParseUint(r[1].(string), 10, 64)
			if err != nil {
				panic(err)
			}
			rows = append(rows, map[string]any{"observation_module_ref": fmt.Sprintf("module-observed-%d", i+1), "name": r[0], "base": location(fmt.Sprintf("0x%x", base)), "size_bytes": r[2]})
		}
	}
	return map[string]any{"target_presence": "present", "process_id": "4242", "address_space_ref": "space-demo", "modules": rows, "inventory_coverage": "unknown", "delivered_items": len(rows), "omitted_items": nil, "native_identity": identity}
}

func result(v any) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(encoded(v))}}, StructuredContent: v}
}

func (f *fixture) handle(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	name := req.Params.Name
	a := decode(req.Params.Arguments).(map[string]any)
	f.count(name, false)
	switch name {
	case "status.observe", "modules.list":
		shape, _ := a["fixture"].(string)
		if shape != "A" && shape != "B" {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "fixture_shape_invalid"}}}, nil
		}
		f.mu.Lock()
		f.observations++
		f.mu.Unlock()
		capability := "status"
		if name == "modules.list" {
			capability = "modules"
		}
		return result(f.normalize(shape, capability)), nil
	case "wire.echo":
		r := result(json.RawMessage(req.Params.Arguments))
		r.Content = append(r.Content, &mcp.ResourceLink{URI: "fixture://urca/evidence/a", Name: "evidence-a", MIMEType: "application/octet-stream"})
		return r, nil
	case "fixture.error":
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "fixture_refused"}}, StructuredContent: map[string]any{"code": "fixture_refused", "execution": "not_started", "effects": "none", "retention": "not_attempted", "delivery": "returned"}}, nil
	case "evidence.read":
		offset, e1 := strconv.Atoi(fmt.Sprint(a["offset_bytes"]))
		limit, e2 := strconv.Atoi(fmt.Sprint(a["limit_bytes"]))
		digest := fmt.Sprintf("%x", sha256.Sum256(f.evidence))
		if e1 != nil || e2 != nil || offset < 0 || offset > len(f.evidence) || limit < 1 || limit > 16384 || a["expected_sha256"] != digest {
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "evidence_range_or_digest_invalid"}}}, nil
		}
		end := min(offset+limit, len(f.evidence))
		var next any
		if end < len(f.evidence) {
			next = strconv.Itoa(end)
		}
		return result(map[string]any{"data_base64": base64.StdEncoding.EncodeToString(f.evidence[offset:end]), "content_sha256": digest, "offset_bytes": strconv.Itoa(offset), "returned_bytes": strconv.Itoa(end - offset), "total_bytes": strconv.Itoa(len(f.evidence)), "next_offset_bytes": next, "complete": next == nil}), nil
	}
	return nil, fmt.Errorf("unexpected fixture tool")
}

type captureWriter struct {
	http.ResponseWriter
	buf    bytes.Buffer
	status int
}

func (w *captureWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }
func (w *captureWriter) Write(b []byte) (int, error) {
	if w.buf.Len()+len(b) > 65536 {
		panic("fixture response exceeds bound")
	}
	w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}
func (w *captureWriter) Flush() { http.NewResponseController(w.ResponseWriter).Flush() }

func fixtureHandler(examples string, trace *transcript) http.Handler {
	data := decode(readFile(examples)).(map[string]any)
	f := &fixture{dispatches: map[string]int{}, shapes: data["fixtures"].([]any), evidence: []byte(data["evidence_fixture"].(map[string]any)["record_text"].(string))}
	s := mcp.NewServer(&mcp.Implementation{Name: "urca-counted-fixture", Version: "u032-1"}, &mcp.ServerOptions{PageSize: 1, SupportedProtocolVersions: []string{protocol}})
	for _, name := range []string{"status.observe", "modules.list", "evidence.read", "wire.echo", "fixture.error"} {
		schema := json.RawMessage(`{"type":"object","additionalProperties":true}`)
		if name == "status.observe" || name == "modules.list" {
			schema = json.RawMessage(`{"type":"object","properties":{"fixture":{"type":"string","enum":["A","B"]}},"required":["fixture"],"additionalProperties":false}`)
		}
		if name == "wire.echo" {
			schema = json.RawMessage(`{"type":"object","properties":{"integers":{"type":"array","items":{"type":"integer","minimum":-9223372036854775808,"maximum":18446744073709551615}},"decimal_u64":{"type":"string","pattern":"^[0-9]+$"},"location":{"$ref":"#/$defs/location"}},"$defs":{"location":{"type":"object","properties":{"value":{"type":"string"},"kind":{"enum":["runtime_virtual_address"]}}}},"additionalProperties":true}`)
		}
		s.AddTool(&mcp.Tool{Name: name, InputSchema: schema, OutputSchema: json.RawMessage(`{"type":"object"}`)}, f.handle)
	}
	for _, key := range []string{"a", "b"} {
		uri := "fixture://urca/evidence/" + key
		s.AddResource(&mcp.Resource{URI: uri, Name: "evidence-" + key, MIMEType: "application/octet-stream"}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: req.Params.URI, MIMEType: "application/octet-stream", Blob: f.evidence}}}, nil
		})
	}
	s.AddResourceTemplate(&mcp.ResourceTemplate{URITemplate: "fixture://urca/page/{offset}", Name: "evidence-page"}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: req.Params.URI, Text: "template-fixture"}}}, nil
	})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{JSONResponse: true, SessionTimeout: 60 * time.Second})
	mux := http.NewServeMux()
	mux.HandleFunc("/counts", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"dispatches": f.dispatches, "observations": f.observations})
	})
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 16385))
		if err != nil || len(body) > 16384 {
			http.Error(w, "fixture body bound", http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		cw := &captureWriter{ResponseWriter: w, status: 200}
		h.ServeHTTP(cw, r)
		trace.write(map[string]any{"method": r.Method, "request": string(body), "request_protocol": r.Header.Get("Mcp-Protocol-Version"), "status": cw.status, "content_type": cw.Header().Get("Content-Type"), "response": cw.buf.String()})
	})
	return mux
}

func serve(addr, examples string, trace *transcript) error {
	server := &http.Server{Addr: addr, Handler: fixtureHandler(examples, trace), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, MaxHeaderBytes: 16384}
	return server.ListenAndServe()
}
