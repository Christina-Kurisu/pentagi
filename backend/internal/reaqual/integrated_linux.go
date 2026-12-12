package reaqual

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
	"pentagi/pkg/mcp"
)

type IntegratedReport struct {
	Report
	Denials                  map[string]int  `json:"denials"`
	Retained                 json.RawMessage `json:"retained_evidence"`
	RetainedAfterReplacement bool            `json:"retained_after_session_replacement"`
	StaleSessionDenied       bool            `json:"stale_session_denied"`
	ImmutableOwner           bool            `json:"configuration_reload_cannot_rebind"`
	BoundClientConnect       Gate            `json:"bound_production_client_connect"`
}

type fixedOwnerTransport struct {
	base    http.RoundTripper
	headers http.Header
}

func (t *fixedOwnerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	owned := request.Clone(request.Context())
	owned.Header = request.Header.Clone()
	for name, values := range t.headers {
		owned.Header[name] = append([]string(nil), values...)
	}
	response, err := t.base.RoundTrip(owned)
	if err == nil && response.StatusCode >= 200 && response.StatusCode < 300 {
		for name, values := range t.headers {
			if name == "Authorization" {
				continue
			}
			if response.Header.Get(name) != values[0] {
				response.Body.Close()
				return nil, ErrQualification
			}
		}
		if response.Header.Get("X-Pentagi-Workspace-Profile") != "fixed-owner-v1" {
			response.Body.Close()
			return nil, ErrQualification
		}
	}
	return response, err
}

// QualifyIntegrated checks a patched isolated host, never application admission.
func QualifyIntegrated(ctx context.Context, node, root string) (report IntegratedReport, returnErr error) {
	p := IntegratedProfile()
	report.ProfileRevision, report.Fixture = p.Revision, p.Fixture
	report.Activation, report.NativeReadiness = "disabled", "unverified"
	report.Retention = Gate{Reason: "session_only_unqualified_restart"}
	report.Denials = make(map[string]int)
	if err := p.VerifyInputs(ctx, root); err != nil {
		return report, err
	}
	version, err := verifyNode(ctx, node, p.NodeVersion)
	if err != nil {
		return report, err
	}
	report.Node = version
	work, err := os.MkdirTemp("", "pentagi-rea-integrated-")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(work)
	input := filepath.Join(work, "input")
	if err := os.Mkdir(input, 0700); err != nil {
		return report, err
	}
	if err := os.WriteFile(filepath.Join(input, "artifact.txt"), fixture, 0600); err != nil {
		return report, err
	}
	tokenPath, configPath := filepath.Join(work, "token"), filepath.Join(work, "owner.json")
	token := "synthetic-fixed-owner-credential-00000000000000000000000000000000"
	if err := os.WriteFile(tokenPath, []byte(token+"\n"), 0600); err != nil {
		return report, err
	}
	config := map[string]any{"version": 1, "credential_file": tokenPath, "owner": map[string]string{"tenant_id": "lab", "user_id": "7", "flow_id": "41"}, "workspace": map[string]string{"workspace_id": "workspace-a", "instance_id": "instance-a", "generation": "1"}}
	if err := os.WriteFile(configPath, mustJSON(config), 0600); err != nil {
		return report, err
	}
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	host, err := StartIntegratedHost(startup, node, root, work, configPath)
	cancel()
	if err != nil {
		return report, err
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), hostCloseTimeout)
		defer stop()
		err := host.Close(cleanup)
		report.ChildExited = host.Exited()
		returnErr = errors.Join(returnErr, err)
	}()
	base := http.DefaultTransport.(*http.Transport).Clone()
	defer base.CloseIdleConnections()
	headers := http.Header{}
	for name, value := range map[string]string{"Authorization": "Bearer " + token, "X-Pentagi-Tenant": "lab", "X-Pentagi-User": "7", "X-Pentagi-Flow": "41", "X-Pentagi-Workspace": "workspace-a", "X-Pentagi-Instance": "instance-a", "X-Pentagi-Generation": "1"} {
		headers.Set(name, value)
	}
	scoped := &fixedOwnerTransport{base: base, headers: headers}
	report.BoundClientConnect, report.ProductionCatalog = boundProbe(ctx, host.Endpoint(), tokenPath)
	if !report.BoundClientConnect.Qualified {
		return report, ErrQualification
	}
	report.ProductionConnect = report.BoundClientConnect
	if err := observe(ctx, host.Endpoint(), input, &report.Report, scoped); err != nil {
		return report, err
	}
	var observation struct {
		Structured json.RawMessage `json:"structuredContent"`
	}
	var identity struct {
		ID string `json:"evidence_id"`
	}
	if json.Unmarshal(report.Observation, &observation) != nil || json.Unmarshal(observation.Structured, &identity) != nil || identity.ID == "" {
		return report, ErrQualification
	}
	client := protocol.NewClient(&protocol.Implementation{Name: "approved-integration-probe", Version: "1"}, &protocol.ClientOptions{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	open := func() (*protocol.ClientSession, error) {
		return client.Connect(ctx, &protocol.StreamableClientTransport{Endpoint: host.Endpoint(), HTTPClient: &http.Client{Transport: scoped, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, MaxRetries: -1, DisableStandaloneSSE: true, MaxEventSize: 2097152}, &protocol.ClientSessionOptions{ProtocolVersion: p.Protocol})
	}
	first, err := open()
	if err != nil {
		return report, ErrQualification
	}
	defer first.Close()
	uri := "rea://evidence/" + identity.ID
	// This read resolves the current producer's record, never an imported fixture.
	read := func(session *protocol.ClientSession) (json.RawMessage, error) {
		result, err := session.ReadResource(ctx, &protocol.ReadResourceParams{URI: uri})
		if err != nil || len(result.Contents) != 1 || result.Contents[0].URI != uri {
			return nil, ErrQualification
		}
		raw := json.RawMessage(result.Contents[0].Text)
		var value any
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.UseNumber()
		if d.Decode(&value) != nil || string(mustJSON(value)) != string(mustJSON(json.RawMessage(observation.Structured))) {
			return nil, ErrQualification
		}
		return raw, nil
	}
	report.Retained, err = read(first)
	if err != nil {
		return report, err
	}
	httpClient := &http.Client{Transport: base, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	probe := func(name, method, path, session, changed, value string, expected int, body any) error {
		request, err := http.NewRequestWithContext(ctx, method, host.Endpoint()+path, strings.NewReader(string(mustJSON(body))))
		if err != nil {
			return err
		}
		request.Header = headers.Clone()
		request.Header.Set("Accept", "application/json, text/event-stream")
		request.Header.Set("Content-Type", "application/json")
		if session != "" {
			request.Header.Set("Mcp-Session-Id", session)
		}
		if changed != "" {
			if value == "" {
				request.Header.Del(changed)
			} else {
				request.Header.Set(changed, value)
			}
		}
		response, err := httpClient.Do(request)
		if err != nil {
			return err
		}
		_, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		response.Body.Close()
		report.Denials[name] = response.StatusCode
		if readErr != nil || response.StatusCode != expected {
			return ErrQualification
		}
		return nil
	}
	initialize := map[string]any{"jsonrpc": "2.0", "id": 99, "method": "initialize", "params": map[string]any{"protocolVersion": p.Protocol, "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "foreign", "version": "1"}}}
	for _, mutation := range []struct {
		name, key, value string
		status           int
	}{{"anonymous", "Authorization", "", 401}, {"wrong bearer", "Authorization", "Bearer foreign", 401}, {"foreign flow", "X-Pentagi-Flow", "42", 403}, {"foreign tenant", "X-Pentagi-Tenant", "foreign", 403}, {"foreign user", "X-Pentagi-User", "8", 403}, {"foreign workspace", "X-Pentagi-Workspace", "foreign", 403}, {"foreign instance", "X-Pentagi-Instance", "foreign", 403}, {"stale generation", "X-Pentagi-Generation", "2", 403}} {
		for _, operation := range []struct {
			name, method, path string
			body               any
			session            bool
		}{
			{"initialize", "POST", "", initialize, false},
			{"tool", "POST", "", map[string]any{"jsonrpc": "2.0", "id": 100, "method": "tools/call", "params": map[string]any{"name": "binary_session", "arguments": map[string]any{}}}, true},
			{"evidence", "POST", "", map[string]any{"jsonrpc": "2.0", "id": 101, "method": "resources/read", "params": map[string]string{"uri": uri}}, true},
			{"delete", "DELETE", "", nil, true}, {"stream", "GET", "", nil, true}, {"plain route", "GET", "/plain", nil, false},
		} {
			sid := ""
			if operation.session {
				sid = first.ID()
			}
			if err := probe(mutation.name+"/"+operation.name, operation.method, operation.path, sid, mutation.key, mutation.value, mutation.status, operation.body); err != nil {
				return report, err
			}
		}
	}
	if _, err := read(first); err != nil {
		return report, err
	}
	config["owner"].(map[string]string)["flow_id"] = "42"
	if err := os.WriteFile(configPath, mustJSON(config), 0600); err != nil {
		return report, err
	}
	if err := probe("configuration cannot rebind", "POST", "", "", "X-Pentagi-Flow", "42", 403, initialize); err != nil {
		return report, err
	}
	report.ImmutableOwner = true
	second, err := open()
	if err != nil {
		return report, err
	}
	defer second.Close()
	if err := probe("stale session", "POST", "", first.ID(), "", "", 404, initialize); err != nil {
		return report, err
	}
	report.StaleSessionDenied = true
	retained, err := read(second)
	if err != nil || string(retained) != string(report.Retained) {
		return report, ErrQualification
	}
	report.RetainedAfterReplacement = true
	report.AnonymousInitialize = report.Denials["anonymous/initialize"]
	report.ForeignInitialize = report.Denials["foreign flow/initialize"]
	report.Authentication = Gate{Qualified: true, Reason: "fixed_credential_before_dispatch"}
	report.WorkspaceIsolation = Gate{Qualified: true, Reason: "fixed_owner_v1_listener_lifetime"}
	return report, nil
}

func boundProbe(ctx context.Context, endpoint, token string) (Gate, Gate) {
	authority, err := mcp.NewPolicyAuthority(mcp.AuthorizationPolicy{Enabled: true})
	if err != nil {
		return Gate{}, Gate{}
	}
	registry := mcp.NewWorkspaceRegistry()
	binding, err := registry.Bind(mcp.ServerConfig{Name: "rea", URL: endpoint, TokenFile: token, ConnectTimeout: 10 * time.Second, DiscoveryTimeout: 30 * time.Second, CallTimeout: 10 * time.Second, MaxCatalogBytes: 1048576, MaxResultBytes: 1048576, MaxTools: 128, MaxPages: 32}, mcp.WorkspaceIdentity{WorkspaceID: "workspace-a", InstanceID: "instance-a", Generation: 1}, mcp.WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: 41}, authority)
	if err != nil {
		return Gate{Reason: "binding_refused"}, Gate{}
	}
	caller := mcp.WorkspaceCaller{AuthorizationContext: mcp.AuthorizationContext{Principal: mcp.Principal{TenantID: "lab", UserID: 7, AgentRole: "pentester"}, PolicyRevision: 1}, FlowID: 41, InstanceGeneration: 1}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), hostCloseTimeout)
		defer cancel()
		_ = binding.Close(cleanup, caller)
	}()
	stale := caller
	stale.PolicyRevision = 2
	if err := binding.Connect(ctx, stale); !errors.Is(err, mcp.ErrNotApproved) || requestKind(err) != "stale_policy_revision" {
		return Gate{Reason: "stale_policy_revision_not_denied"}, Gate{}
	}
	if err := binding.Connect(ctx, caller); err != nil {
		return Gate{Reason: requestKind(err)}, Gate{}
	}
	if _, err := binding.RefreshCatalog(ctx, caller, mcp.CatalogOptions{Profile: mcp.PortableObjectV1}); err != nil {
		return Gate{Qualified: true, Reason: "fixed_owner_v1_connected"}, Gate{Reason: requestKind(err)}
	}
	return Gate{Qualified: true, Reason: "fixed_owner_v1_connected"}, Gate{Qualified: true, Reason: "portable_object_v1_admitted"}
}
