package reaqual

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
	"pentagi/pkg/mcp"
)

const hostCloseTimeout = 10 * time.Second

var ErrQualification = errors.New("REA runtime qualification failed")

type Gate struct {
	Qualified bool   `json:"qualified"`
	Reason    string `json:"reason"`
}
type Report struct {
	AnonymousInitialized  bool            `json:"anonymous_initialized"`
	ForeignInitialized    bool            `json:"foreign_scope_initialized"`
	TextMatchesStructured bool            `json:"text_matches_structured"`
	SchemaRejectedTools   []string        `json:"schema_rejected_tools"`
	Failures              []string        `json:"failures,omitempty"`
	ProfileRevision       string          `json:"profile_revision"`
	Node                  string          `json:"node"`
	Server                mcp.ServerInfo  `json:"server"`
	ToolNames             []string        `json:"tool_names"`
	Catalog               json.RawMessage `json:"catalog"`
	Identity              json.RawMessage `json:"identity"`
	Observation           json.RawMessage `json:"observation"`
	Fixture               FilePin         `json:"fixture"`
	ProductionConnect     Gate            `json:"production_client_connect"`
	ProductionCatalog     Gate            `json:"production_catalog_profile"`
	Authentication        Gate            `json:"integrated_authentication"`
	WorkspaceIsolation    Gate            `json:"workspace_isolation"`
	Retention             Gate            `json:"restart_evidence_retention"`
	NativeReadiness       string          `json:"native_readiness"`
	Activation            string          `json:"application_activation"`
	AnonymousInitialize   int             `json:"anonymous_initialize_http_status"`
	ForeignInitialize     int             `json:"foreign_scope_initialize_http_status"`
	ChildExited           bool            `json:"owned_child_exited"`
}

// Qualify launches only the pinned host and two named benign built-ins. It never
// selects a real debugger, writes operator deployment state or relaxes MCP gates.
func Qualify(ctx context.Context, node, root string) (report Report, returnErr error) {
	p := PinnedProfile()
	report.ProfileRevision = p.Revision
	report.Fixture = p.Fixture
	report.ProductionConnect = Gate{Reason: "not_run"}
	report.ProductionCatalog = Gate{Reason: "not_run"}
	report.NativeReadiness = "unverified"
	report.Activation = "disabled"
	report.Authentication = Gate{Reason: "not_qualified"}
	report.WorkspaceIsolation = Gate{Reason: "not_qualified"}
	report.Retention = Gate{Reason: "session_only_unqualified_restart"}
	if err := p.VerifyInputs(ctx, root); err != nil {
		return report, err
	}
	version, err := verifyNode(ctx, node, p.NodeVersion)
	if err != nil {
		return report, err
	}
	report.Node = version
	work, err := os.MkdirTemp("", "pentagi-rea-observation-")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(work)
	input := filepath.Join(work, "input")
	if err := os.Mkdir(input, 0700); err != nil {
		return report, err
	}
	path := filepath.Join(input, "artifact.txt")
	if err := os.WriteFile(path, fixture, 0600); err != nil {
		return report, err
	}
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	h, err := StartHost(startup, node, root, work)
	cancel()
	if err != nil {
		return report, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), hostCloseTimeout)
		defer cancel()
		err := h.Close(cleanup)
		report.ChildExited = h.Exited()
		if err != nil {
			returnErr = errors.Join(ErrQualification, err)
		}
	}()
	if err := observe(ctx, h.Endpoint(), input, &report, nil); err != nil {
		return report, err
	}
	report.ProductionConnect, report.ProductionCatalog = productionProbe(ctx, h.Endpoint(), work)
	report.AnonymousInitialize, report.AnonymousInitialized = initializeStatus(ctx, h.Endpoint(), false)
	report.ForeignInitialize, report.ForeignInitialized = initializeStatus(ctx, h.Endpoint(), true)
	if report.AnonymousInitialized {
		report.Authentication = Gate{Reason: "anonymous_initialize_accepted"}
	}
	if report.ForeignInitialized {
		report.WorkspaceIsolation = Gate{Reason: "scope_headers_not_enforced"}
	}
	return report, nil
}

func observe(ctx context.Context, endpoint, path string, report *Report, roundTripper http.RoundTripper) error {
	p := PinnedProfile()
	transport := &protocol.StreamableClientTransport{Endpoint: endpoint, HTTPClient: &http.Client{Transport: roundTripper, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, MaxRetries: -1, DisableStandaloneSSE: true, MaxEventSize: 16777216}
	client := protocol.NewClient(&protocol.Implementation{Name: "pentagi-rea-qualification", Version: "1"}, &protocol.ClientOptions{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	session, err := client.Connect(ctx, transport, &protocol.ClientSessionOptions{ProtocolVersion: p.Protocol})
	if err != nil {
		return ErrQualification
	}
	defer session.Close()
	init := session.InitializeResult()
	if init == nil || init.ServerInfo == nil || init.ProtocolVersion != p.Protocol || init.ServerInfo.Name != "rea" || init.ServerInfo.Version != p.PackageVersion {
		return ErrQualification
	}
	report.Server = mcp.ServerInfo{Name: init.ServerInfo.Name, Version: init.ServerInfo.Version, ProtocolVersion: init.ProtocolVersion}
	var tools []*protocol.Tool
	cursor := ""
	seen := map[string]bool{}
	for page := 0; page < 32; page++ {
		result, err := session.ListTools(ctx, &protocol.ListToolsParams{Cursor: cursor})
		if err != nil {
			return ErrQualification
		}
		tools = append(tools, result.Tools...)
		if len(tools) > 1024 {
			return ErrQualification
		}
		if result.NextCursor == "" {
			break
		}
		if seen[result.NextCursor] || page == 31 {
			return ErrQualification
		}
		seen[result.NextCursor] = true
		cursor = result.NextCursor
	}
	for _, tool := range tools {
		raw, _ := json.Marshal(tool.InputSchema)
		if _, _, err := mcp.ProjectSchema(raw, mcp.PortableObjectV1); err != nil {
			report.SchemaRejectedTools = append(report.SchemaRejectedTools, tool.Name)
		}
	}
	report.Catalog, err = json.Marshal(tools)
	if err != nil || len(report.Catalog) > 16777216 {
		return ErrQualification
	}
	found := map[string]bool{}
	for _, tool := range tools {
		if found[tool.Name] {
			return ErrQualification
		}
		found[tool.Name] = true
		report.ToolNames = append(report.ToolNames, tool.Name)
	}
	for _, name := range p.Operations {
		if !found[name] {
			return ErrQualification
		}
	}
	identity, err := session.CallTool(ctx, &protocol.CallToolParams{Name: "binary_session", Arguments: map[string]any{}})
	report.Identity, _ = json.Marshal(identity)
	if err != nil {
		report.Failures = append(report.Failures, "binary_session: "+err.Error())
		return ErrQualification
	}
	if identity.IsError {
		report.Failures = append(report.Failures, "binary_session_tool_error")
		return ErrQualification
	}
	observation, err := session.CallTool(ctx, &protocol.CallToolParams{Name: "inspect_artifact", Arguments: map[string]any{"path": path, "detail": "complete"}})
	report.Observation, _ = json.Marshal(observation)
	if err != nil {
		report.Failures = append(report.Failures, "inspect_artifact: "+err.Error())
		return ErrQualification
	}
	if observation.IsError {
		report.Failures = append(report.Failures, "inspect_artifact_tool_error")
		return ErrQualification
	}
	if len(observation.Content) == 0 {
		return ErrQualification
	}
	text, ok := observation.Content[0].(*protocol.TextContent)
	if !ok {
		return ErrQualification
	}
	decoder := json.NewDecoder(strings.NewReader(text.Text))
	decoder.UseNumber()
	var literal any
	if decoder.Decode(&literal) != nil || !bytes.Equal(mustJSON(literal), mustJSON(observation.StructuredContent)) {
		return ErrQualification
	}
	report.TextMatchesStructured = true
	var provenance struct {
		Provenance struct {
			Source    string `json:"source"`
			Untrusted bool   `json:"untrusted_content"`
		} `json:"provenance"`
	}
	if json.Unmarshal(mustJSON(observation.Meta), &provenance) != nil || provenance.Provenance.Source != "analysis_target" || !provenance.Provenance.Untrusted {
		return ErrQualification
	}
	if len(report.Observation) > 2097152 {
		return ErrQualification
	}
	var evidence struct {
		ID         string `json:"evidence_id"`
		Operation  string `json:"operation"`
		Confidence string `json:"confidence"`
		Authority  string `json:"authority"`
		Provider   struct {
			ID string `json:"id"`
		} `json:"provider"`
		Normalized struct {
			Substeps []struct {
				Evidence struct {
					Normalized struct {
						Coverage struct {
							Status string `json:"status"`
						} `json:"coverage"`
						Nodes []struct {
							ArtifactID string `json:"artifact_id"`
							SHA256     string `json:"sha256"`
							Size       int64  `json:"size"`
							Format     string `json:"format"`
						} `json:"nodes"`
						Occurrences []struct {
							ArtifactID string `json:"artifact_id"`
							Path       string `json:"logical_path"`
							Executable bool   `json:"executable"`
							HashStatus string `json:"hash_status"`
						} `json:"occurrences"`
					} `json:"normalized_result"`
				} `json:"evidence"`
			} `json:"substeps"`
		} `json:"normalized_result"`
	}
	if json.Unmarshal(mustJSON(observation.StructuredContent), &evidence) != nil {
		return ErrQualification
	}
	if len(evidence.ID) != 67 || !strings.HasPrefix(evidence.ID, "ev_") || evidence.Operation != "inspect_artifact" || evidence.Confidence != "observed" || evidence.Authority != "shipped-artifact" || evidence.Provider.ID != "rea-artifact-graph" || len(evidence.Normalized.Substeps) != 1 {
		return ErrQualification
	}
	graph := evidence.Normalized.Substeps[0].Evidence.Normalized
	if graph.Coverage.Status != "complete" || len(graph.Nodes) != 2 || len(graph.Occurrences) != 2 {
		return ErrQualification
	}
	fileFound, occurrenceFound := false, false
	leafID := ""
	for _, node := range graph.Nodes {
		if node.SHA256 == p.Fixture.SHA256 && node.Size == 61 && node.Format == "file" {
			fileFound = true
			leafID = node.ArtifactID
		}
	}
	for _, occurrence := range graph.Occurrences {
		if occurrence.Path == "artifact.txt" && occurrence.ArtifactID == leafID && !occurrence.Executable && occurrence.HashStatus == "verified" {
			occurrenceFound = true
		}
	}
	if !fileFound || !occurrenceFound {
		return ErrQualification
	}
	return nil
}

func productionProbe(ctx context.Context, endpoint, work string) (Gate, Gate) {
	token := filepath.Join(work, "probe-token")
	if os.WriteFile(token, []byte("synthetic-qualification-token"), 0600) != nil {
		return Gate{Reason: "probe_setup_failed"}, Gate{Reason: "not_run"}
	}
	client, err := mcp.NewClient(mcp.ServerConfig{Name: "rea", URL: endpoint, TokenFile: token, ConnectTimeout: 10 * time.Second, DiscoveryTimeout: 30 * time.Second, CallTimeout: 10 * time.Second, MaxCatalogBytes: 1048576, MaxResultBytes: 1048576, MaxTools: 128, MaxPages: 32})
	if err != nil {
		return Gate{Reason: "configuration_refused"}, Gate{Reason: "not_run"}
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), hostCloseTimeout)
		defer cancel()
		_ = client.Close(cleanup)
	}()
	if err := client.Connect(ctx); err != nil {
		return Gate{Reason: requestKind(err)}, Gate{Reason: "not_run"}
	}
	if _, err := client.RefreshCatalog(ctx, mcp.CatalogOptions{Profile: mcp.PortableObjectV1}); err != nil {
		return Gate{Qualified: true, Reason: "exact_protocol_connected"}, Gate{Reason: requestKind(err)}
	}
	return Gate{Qualified: true, Reason: "exact_protocol_connected"}, Gate{Qualified: true, Reason: "portable_object_v1_admitted"}
}
func requestKind(err error) string {
	var failure *mcp.RequestError
	if errors.As(err, &failure) {
		return failure.Kind
	}
	return "refused"
}

type credentialProbe struct {
	base    *http.Transport
	foreign bool
	status  atomic.Int64
}

func (p *credentialProbe) RoundTrip(request *http.Request) (*http.Response, error) {
	owned := request.Clone(request.Context())
	owned.Header = request.Header.Clone()
	if p.foreign {
		owned.Header.Set("Authorization", "Bearer synthetic-wrong-principal")
		for key, value := range map[string]string{"X-Pentagi-Workspace-Profile": "fixed-owner-v1", "X-Pentagi-Tenant": "foreign", "X-Pentagi-User": "999", "X-Pentagi-Flow": "999", "X-Pentagi-Workspace": "foreign", "X-Pentagi-Instance": "foreign", "X-Pentagi-Generation": "999"} {
			owned.Header.Set(key, value)
		}
	}
	response, err := p.base.RoundTrip(owned)
	if response != nil {
		p.status.CompareAndSwap(0, int64(response.StatusCode))
	}
	return response, err
}
func initializeStatus(ctx context.Context, endpoint string, foreign bool) (int, bool) {
	p := PinnedProfile()
	probe := &credentialProbe{base: http.DefaultTransport.(*http.Transport).Clone(), foreign: foreign}
	defer probe.base.CloseIdleConnections()
	client := protocol.NewClient(&protocol.Implementation{Name: "unapproved-qualification-probe", Version: "1"}, &protocol.ClientOptions{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	session, err := client.Connect(ctx, &protocol.StreamableClientTransport{Endpoint: endpoint, HTTPClient: &http.Client{Transport: probe, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, MaxRetries: -1, DisableStandaloneSSE: true, MaxEventSize: 1048576}, &protocol.ClientSessionOptions{ProtocolVersion: p.Protocol})
	if err != nil {
		return int(probe.status.Load()), false
	}
	defer session.Close()
	result := session.InitializeResult()
	return int(probe.status.Load()), result != nil && result.ServerInfo != nil && result.ProtocolVersion == p.Protocol && result.ServerInfo.Name == "rea" && result.ServerInfo.Version == p.PackageVersion
}

func mustJSON(value any) json.RawMessage { raw, _ := json.Marshal(value); return raw }

func verifyNode(ctx context.Context, node, wanted string) (string, error) {
	if !filepath.IsAbs(node) {
		return "", ErrQualification
	}
	version := exec.CommandContext(ctx, node, "--version")
	version.Env = []string{"PATH=" + filepath.Dir(node) + ":/usr/bin:/bin"}
	output, err := version.Output()
	if err != nil || strings.TrimSpace(string(output)) != "v"+wanted {
		return "", ErrQualification
	}
	return strings.TrimSpace(string(output)), nil
}
