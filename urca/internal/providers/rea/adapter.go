package rea

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/domain"
)

type REA struct {
	config   Settings
	artifact string
	mu       sync.Mutex
}

func New(config Settings, artifact string) (*REA, error) {
	if e := config.Validate(); e != nil {
		return nil, e
	}
	return &REA{config: config, artifact: artifact}, nil
}

type boundedTransport struct{ base *http.Transport }

func (w boundedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == "DELETE" {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		r = r.Clone(ctx)
	}
	response, e := w.base.RoundTrip(r)
	if e != nil {
		return nil, e
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, 1048577))
	response.Body.Close()
	if e != nil || len(raw) > 1048576 || response.Header.Get("Content-Encoding") != "" {
		return nil, fmt.Errorf("provider_response_budget")
	}
	response.Body = io.NopCloser(bytes.NewReader(raw))
	return response, nil
}

func providerValue(result *mcp.CallToolResult) (domain.Object, error) {
	if result.IsError {
		return nil, fmt.Errorf("provider_refused")
	}
	raw := domain.JSON(result.StructuredContent)
	var wrapper domain.Object
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if len(raw) > 1048576 || d.Decode(&wrapper) != nil || wrapper == nil {
		return nil, fmt.Errorf("provider_result_invalid")
	}
	if wrapper["error"] != nil {
		return nil, fmt.Errorf("provider_refused")
	}
	if value, exists := wrapper["result"]; exists {
		if value == nil {
			return nil, nil
		}
		out, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("provider_result_invalid")
		}
		return out, nil
	}
	return wrapper, nil
}

func (a *REA) instance(status domain.Object) bool {
	identity := domain.Map(status, "server_identity")
	server := domain.Map(identity, "server")
	pkg := domain.Map(identity, "package")
	return server["name"] == "rea" && server["version"] == "7.1.0" && server["started_at"] == a.config.ServerStartedAt && server["command_path"] == a.config.ServerPath && pkg["name"] == "rea-agents" && pkg["version"] == "7.1.0"
}
func (a *REA) headless(status domain.Object) bool {
	binding := domain.Map(status, "analysis_provider_binding")
	profile := domain.Map(binding, "analysis_profile")
	p := domain.Map(profile, "parameters")
	return domain.Map(binding, "provider")["id"] == "ida" && p["mode"] == "headless" && p["registration_digest"] == a.config.RegistrationDigest
}

func (a *REA) Inspect(ctx context.Context, inspection functionanalysis.Inspection) (reply functionanalysis.Reply) {
	a.mu.Lock()
	defer a.mu.Unlock()
	reply = functionanalysis.Reply{Execution: "not_started", Cleanup: "not_applicable"}
	base := &http.Transport{Proxy: nil, DisableCompression: true, MaxResponseHeaderBytes: 8192}
	defer base.CloseIdleConnections()
	client := &http.Client{Transport: boundedTransport{base}, Timeout: 195 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	session, e := mcp.NewClient(&mcp.Implementation{Name: "urca-file-analysis", Version: "1.0.0"}, &mcp.ClientOptions{MultiRoundTrip: &mcp.MultiRoundTripOptions{Disabled: true}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: a.config.Endpoint, HTTPClient: client, DisableStandaloneSSE: true, MaxRetries: -1, MaxEventSize: 1048576}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		reply.Code = "provider_unavailable"
		return
	}
	defer session.Close()
	init := session.InitializeResult()
	if init.ProtocolVersion != "2025-11-25" || init.ServerInfo.Name != "rea" || init.ServerInfo.Version != "7.1.0" {
		reply.Code = "provider_identity_changed"
		return
	}
	expected := document(reaToolsBytes)
	found := map[string]int{}
	cursor := ""
	for page := 0; page < 16; page++ {
		tools, err := session.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			reply.Code = "provider_catalog_unavailable"
			return
		}
		for _, tool := range tools.Tools {
			if schema, selected := expected[tool.Name]; selected {
				found[tool.Name]++
				if !bytes.Equal(domain.JSON(schema), domain.JSON(tool.InputSchema)) {
					reply.Code = "provider_schema_changed"
					return
				}
			}
		}
		cursor = tools.NextCursor
		if cursor == "" {
			break
		}
	}
	if cursor != "" || len(found) != len(expected) {
		reply.Code = "provider_schema_changed"
		return
	}
	for _, count := range found {
		if count != 1 {
			reply.Code = "provider_schema_changed"
			return
		}
	}
	records := []any{}
	lifecycle := []any{}
	call := func(callCtx context.Context, name string, args domain.Object) (domain.Object, error) {
		result, err := session.CallTool(callCtx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			lifecycle = append(lifecycle, domain.Object{"tool": name, "state": "response_unknown"})
			return nil, fmt.Errorf("provider_dispatch_unknown")
		}
		if name == "analyze_function" || name == "inspect_analysis_view" {
			records = append(records, domain.Object{"tool": name, "arguments": args, "sdk_result": json.RawMessage(domain.JSON(result))})
		}
		value, err := providerValue(result)
		if name != "analyze_function" && name != "inspect_analysis_view" {
			projection := domain.Object{}
			if name == "binary_session" {
				for _, key := range []string{"open", "cleanup_pending", "path", "sha256", "server_identity", "analysis_provider_binding"} {
					if v, ok := value[key]; ok {
						projection[key] = v
					}
				}
			} else if name == "open_binary" {
				projection = value
			} else if name == "close_binary" {
				projection["result"] = value
			}
			lifecycle = append(lifecycle, domain.Object{"tool": name, "state": "response_received", "is_error": result.IsError, "projection": projection})
		}
		return value, err
	}
	statusArgs := domain.Object{"detail": "complete", "refresh_candidates": false}
	before, e := call(ctx, "binary_session", statusArgs)
	if e != nil {
		reply.Code = "provider_unavailable"
		return
	}
	if !a.instance(before) {
		reply.Code = "provider_instance_changed"
		return
	}
	if before["open"] != false || before["cleanup_pending"] != false {
		reply.Code = "provider_session_busy"
		return
	}
	available := false
	if candidates, ok := before["analysis_provider_candidates"].([]any); ok {
		for _, item := range candidates {
			candidate, ok := item.(map[string]any)
			if !ok {
				continue
			}
			availability := domain.Map(candidate, "availability")
			if domain.Map(candidate, "provider")["id"] == "ida" && availability["status"] == "available" && domain.Map(availability, "diagnostics")["mode"] == "headless" {
				available = true
			}
		}
	}
	if !available {
		reply.Code = "analysis_provider_unavailable"
		return
	}
	var owned domain.Object
	defer func() {
		defer func() {
			if reply.Execution == "unknown" {
				reply.Quarantined = true
			}
		}()
		if owned != nil {
			// Cleanup is independent of caller cancellation and requires the same headless instance and target.
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			state, err := call(cleanupCtx, "binary_session", statusArgs)
			if err == nil && a.instance(state) && a.headless(state) && state["open"] == true && state["path"] == owned["path"] && state["sha256"] == owned["sha256"] {
				closed, err := call(cleanupCtx, "close_binary", domain.Object{})
				if err == nil && closed == nil {
					after, err := call(cleanupCtx, "binary_session", statusArgs)
					if err == nil && a.instance(after) && after["open"] == false && after["cleanup_pending"] == false {
						reply.Cleanup = "confirmed"
					}
				}
			}
			if reply.Cleanup != "confirmed" {
				reply.Cleanup = "unverified"
				reply.Quarantined = true
				if reply.Code == "" {
					reply.Code = "cleanup_unverified"
				}
			}
		}
		if len(records) > 0 || len(lifecycle) > 0 {
			reply.Source = domain.JSON(domain.Object{"format": "rea-file-sdk-capture-v1", "server_instance": a.config.ServerStartedAt, "server_path": a.config.ServerPath, "registration_digest": a.config.RegistrationDigest, "records": records, "lifecycle_projections": lifecycle, "cleanup": reply.Cleanup})
		}
	}()
	reply.Execution = "unknown"
	reply.Cleanup = "unverified"
	opened, e := call(ctx, "open_binary", domain.Object{"path": a.config.Path, "provider_id": "ida"})
	if e != nil {
		if e.Error() == "provider_refused" {
			state, err := call(ctx, "binary_session", statusArgs)
			if err == nil && a.instance(state) && state["open"] == false && state["cleanup_pending"] == false {
				reply.Execution = "not_started"
				reply.Cleanup = "not_applicable"
				reply.Code = "target_unavailable"
				return
			}
		}
		reply.Code = "provider_dispatch_unknown"
		reply.Quarantined = true
		return
	}
	if opened == nil || domain.Text(opened, "path") == "" || !hashPattern.MatchString(domain.Text(opened, "sha256")) {
		reply.Code = "provider_identity_invalid"
		reply.Quarantined = true
		return
	}
	owned = opened
	reply.Execution = "completed"
	if opened["path"] != a.config.Path || opened["sha256"] != a.config.SHA256 {
		reply.Code = "artifact_identity_mismatch"
		return
	}
	bound, e := call(ctx, "binary_session", statusArgs)
	if e != nil || !a.instance(bound) || !a.headless(bound) {
		reply.Code = "provider_binding_changed"
		reply.Quarantined = true
		return
	}
	reply.Execution = "unknown"
	analysis, e := call(ctx, "analyze_function", domain.Object{"procedure": inspection.Procedure, "detail": "complete"})
	if e != nil {
		reply.Code = e.Error()
		if reply.Code == "provider_refused" {
			reply.Execution = "completed"
		}
		return
	}
	reply.Execution = "completed"
	if analysis["operation"] != "analyze_function" || domain.Map(analysis, "parameters")["procedure"] != inspection.Procedure || domain.Map(analysis, "provider")["id"] != "ida" || domain.Map(domain.Map(analysis, "subject"), "identity")["sha256"] != a.config.SHA256 || domain.Map(analysis, "subject")["local_path"] != a.config.Path {
		reply.Code = "analysis_identity_mismatch"
		return
	}
	profile := domain.Map(analysis, "analysis_profile")
	params := domain.Map(profile, "parameters")
	if params["mode"] != "headless" || params["registration_digest"] != a.config.RegistrationDigest {
		reply.Code = "provider_binding_changed"
		reply.Quarantined = true
		return
	}
	id := domain.Text(analysis, "evidence_id")
	if len(id) != 67 || id[:3] != "ev_" || !hashPattern.MatchString(id[3:]) {
		reply.Code = "evidence_identity_invalid"
		return
	}
	summary, e := call(ctx, "inspect_analysis_view", domain.Object{"source": domain.Object{"kind": "retained-evidence", "evidence_id": id}, "view": domain.Object{"kind": "summary"}})
	if e != nil {
		reply.Code = "provider_evidence_unavailable"
		return
	}
	normal := domain.Map(summary, "normalized_result")
	if normal["parent_evidence_id"] != id || normal["parent_digest"] != id[3:] {
		reply.Code = "evidence_identity_mismatch"
		return
	}
	facts := domain.Map(analysis, "normalized_result")
	if domain.Map(facts, "procedure")["name"] == nil || domain.Text(facts, "pseudocode") == "" || domain.Map(domain.Map(facts, "facet_availability"), "pseudocode")["available"] != true {
		reply.Code = "analysis_unavailable"
		return
	}
	reply.Facts = domain.Object{"artifact_ref": a.artifact, "artifact_sha256": a.config.SHA256, "provider_ref": "ida", "provider_instance": a.config.ServerStartedAt, "source_evidence_id": id, "procedure": facts["procedure"], "pseudocode": facts["pseudocode"], "assembly": facts["assembly"], "facet_availability": facts["facet_availability"], "relationship_coverage": analysis["relationship_coverage"], "limitations": analysis["limitations"], "analysis_profile": profile, "source_capture_kind": "SDK tool result serialization; not original HTTP bytes"}
	return
}
