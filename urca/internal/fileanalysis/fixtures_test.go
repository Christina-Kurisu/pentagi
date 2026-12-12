package fileanalysis

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"urca/internal/adapters/sqlite"
	"urca/internal/domain"
)

//go:embed rea-tools.json
var reaToolsBytes []byte

func configFixture() Config {
	return Config{Owner: "operator-a", Context: Context{Project: "project-a", Artifact: "artifact-a", Environment: "windows-a", Binding: "rea-ida-a", Revision: "1"}, Endpoint: "http://127.0.0.1:8765/mcp", Path: `C:\Users\test\Downloads\pentagi-rea-observe-x64.exe`, SHA256: "623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1", ServerStartedAt: "2026-12-11T04:11:26.586Z", ServerPath: `C:\Users\test\AppData\Roaming\npm\node_modules\rea-agents\scripts\rea.mjs`, RegistrationDigest: "48e59214b1b03202306da93d8358e00104912e5e2292904cdae8640ef0ee5796", AllowAnalysisProcess: true, AllowAnalysisWorkspace: true}
}
func requestFixture(key string) domain.Object {
	return domain.Object{"profile_id": "urca-file-analysis-v1", "intent_codec": "urca-file-intent-v1", "client_operation_key": key, "capability": domain.Object{"capability_id": "urca.artifact.inspect", "alias": "artifact_inspect", "contract_version": "1.0.0", "schema_sha256": domain.Digest(domain.JSON(Schema("artifact_inspect")))}, "context": contextObject(configFixture().Context), "arguments": domain.Object{"procedure": "FixtureProbe"}}
}
func analysisFixture(t *testing.T) domain.Object {
	t.Helper()
	raw, e := os.ReadFile("../../../integrations/urca/evidence/r1/actual/analysis.json")
	if e != nil {
		t.Fatal(e)
	}
	return domain.Map(document(raw), "structuredContent")
}

type providerFixture struct {
	calls   atomic.Int32
	reply   Reply
	entered chan struct{}
	release chan struct{}
}

func (p *providerFixture) Inspect(ctx context.Context, _ Inspection) Reply {
	p.calls.Add(1)
	if p.entered != nil {
		select {
		case p.entered <- struct{}{}:
		default:
		}
	}
	if p.release != nil {
		select {
		case <-ctx.Done():
			return Reply{Execution: "unknown", Code: "provider_dispatch_unknown", Cleanup: "unverified", Quarantined: true}
		case <-p.release:
		}
	}
	return p.reply
}
func serviceFixture(t *testing.T, p FileProvider) (*Service, *sqlite.Store) {
	t.Helper()
	store, e := sqlite.Open(filepath.Join(t.TempDir(), "state"))
	if e != nil {
		t.Fatal(e)
	}
	s, e := New(store, p, configFixture())
	if e != nil {
		store.Close()
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close(); store.Close() })
	return s, store
}
func terminal(t *testing.T, s *Service, ref string) domain.Object {
	t.Helper()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		op, e := s.Get(context.Background(), "operator-a", domain.Object{"context": contextObject(configFixture().Context), "selector": domain.Object{"operation_ref": ref}})
		if e != nil {
			t.Fatal(e)
		}
		if op["phase"] == "terminal" {
			return op
		}
		select {
		case <-timer.C:
			t.Fatal("operation did not become terminal")
		case <-tick.C:
		}
	}
}

type reaFixture struct {
	mu       sync.Mutex
	config   Config
	mode     string
	names    []string
	open     bool
	analyzed bool
	server   *httptest.Server
	analysis domain.Object
}

func remoteFixture(t *testing.T, mode string) *reaFixture {
	t.Helper()
	p := &reaFixture{config: configFixture(), mode: mode, analysis: analysisFixture(t), open: mode == "existing"}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Context().Err() != nil {
			return
		}
		if r.Method == "DELETE" {
			w.WriteHeader(204)
			return
		}
		raw, e := io.ReadAll(r.Body)
		if e != nil {
			t.Error(e)
			return
		}
		request, e := domain.Decode(raw)
		if e != nil {
			t.Error(e)
			return
		}
		method := domain.Text(request, "method")
		var result domain.Object
		p.mu.Lock()
		defer p.mu.Unlock()
		switch method {
		case "initialize":
			result = domain.Object{"protocolVersion": "2025-11-25", "capabilities": domain.Object{"tools": domain.Object{}}, "serverInfo": domain.Object{"name": "rea", "version": "7.1.0"}}
		case "notifications/initialized":
			w.WriteHeader(202)
			return
		case "tools/list":
			tools := []any{}
			for name, schema := range document(reaToolsBytes) {
				if mode == "missing-tool" && name == "analyze_function" {
					continue
				}
				if mode == "schema" && name == "analyze_function" {
					schema = domain.Object{"type": "object"}
				}
				tools = append(tools, domain.Object{"name": name, "inputSchema": schema})
			}
			tools = append(tools, domain.Object{"name": "unselected_execute_anything", "inputSchema": domain.Object{"type": "object"}})
			result = domain.Object{"tools": tools}
		case "tools/call":
			params := domain.Map(request, "params")
			name := domain.Text(params, "name")
			p.names = append(p.names, name)
			var value any
			switch name {
			case "binary_session":
				started := p.config.ServerStartedAt
				if mode == "instance" || (mode == "replaced" && p.analyzed) {
					started = "replacement"
				}
				value = domain.Object{"open": p.open, "cleanup_pending": false, "server_identity": domain.Object{"server": domain.Object{"name": "rea", "version": "7.1.0", "started_at": started, "command_path": p.config.ServerPath}, "package": domain.Object{"name": "rea-agents", "version": "7.1.0"}}, "analysis_provider_candidates": []any{domain.Object{"provider": domain.Object{"id": "ida"}, "availability": domain.Object{"status": "available", "diagnostics": domain.Object{"mode": "headless"}}}}}
				v := value.(map[string]any)
				if mode == "unavailable" {
					v["analysis_provider_candidates"] = []any{}
				}
				if p.open {
					v["path"] = p.config.Path
					v["sha256"] = p.config.SHA256
					if mode == "hash" {
						v["sha256"] = strings.Repeat("b", 64)
					}
					if mode == "changed" && p.analyzed {
						v["path"] = `C:\other.exe`
					}
					kind := "headless"
					if mode == "gui" {
						kind = "gui"
					}
					v["analysis_provider_binding"] = domain.Object{"provider": domain.Object{"id": "ida"}, "analysis_profile": domain.Object{"parameters": domain.Object{"mode": kind, "registration_digest": p.config.RegistrationDigest}}}
				}
			case "open_binary":
				if mode == "missing-file" {
					result = domain.Object{"isError": true, "content": []any{domain.Object{"type": "text", "text": `{"error":{"code":"target_unavailable"}}`}}}
					break
				}
				p.open = true
				hash := p.config.SHA256
				if mode == "hash" {
					hash = strings.Repeat("b", 64)
				}
				value = domain.Object{"path": p.config.Path, "sha256": hash, "kind": "executable", "format": "pe", "architecture": "x86_64"}
			case "analyze_function":
				p.analyzed = true
				if mode == "lost" {
					http.Error(w, "response lost", 503)
					return
				}
				if mode == "tool-error" {
					result = domain.Object{"isError": true, "content": []any{domain.Object{"type": "text", "text": "analysis unavailable"}}}
					break
				}
				value = domain.Copy(p.analysis)
				if mode == "analysis-hash" {
					domain.Map(domain.Map(value.(map[string]any), "subject"), "identity")["sha256"] = strings.Repeat("b", 64)
				}
			case "inspect_analysis_view":
				id := domain.Text(p.analysis, "evidence_id")
				parent := id
				if mode == "retained" {
					parent = "different"
				}
				value = domain.Object{"normalized_result": domain.Object{"parent_evidence_id": parent, "parent_digest": id[3:]}}
			case "close_binary":
				if mode == "cleanup" {
					http.Error(w, "cleanup lost", 503)
					return
				}
				p.open = false
				value = nil
			default:
				t.Error("unselected tool called", name)
				http.Error(w, "invalid tool", 400)
				return
			}
			if result == nil {
				structured := value
				if name != "analyze_function" && name != "inspect_analysis_view" {
					structured = domain.Object{"result": value}
				}
				result = domain.Object{"content": []any{}, "structuredContent": structured}
			}
		default:
			t.Error("unexpected method", method)
			http.Error(w, "unexpected method", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Object{"jsonrpc": "2.0", "id": request["id"], "result": result})
	}))
	p.config.Endpoint = p.server.URL + "/mcp"
	t.Cleanup(p.server.Close)
	return p
}
func (p *reaFixture) count(name string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, v := range p.names {
		if v == name {
			n++
		}
	}
	return n
}

func requireCode(t *testing.T, e error, code string) {
	t.Helper()
	if e == nil || e.Error() != code {
		t.Fatal(fmt.Sprintf("want %s, got %v", code, e))
	}
}

type credentialTransport struct{ token string }

func (t credentialTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(r)
}
