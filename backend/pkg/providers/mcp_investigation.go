package providers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/providers/pconfig"
	"pentagi/pkg/providers/provider"
	"pentagi/pkg/providers/tester/mock"
	"pentagi/pkg/tools"

	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
)

var ErrMCPInvestigation = errors.New("MCP mock investigation refused")

type MockInvestigationReport struct {
	Version        int             `json:"version"`
	Workflow       string          `json:"workflow"`
	Scope          string          `json:"scope"`
	Status         string          `json:"status"`
	Untrusted      bool            `json:"untrusted"`
	NativeVerified bool            `json:"native_verified"`
	CallID         string          `json:"call_id"`
	ToolName       string          `json:"tool_name"`
	Workspace      string          `json:"workspace_id"`
	Instance       string          `json:"instance_id"`
	Outcome        string          `json:"outcome"`
	Semantic       string          `json:"semantic"`
	ResultSHA256   string          `json:"canonical_result_sha256"`
	Text           []string        `json:"literal_text"`
	ProducerData   json.RawMessage `json:"producer_data,omitempty"`
	Fixture        json.RawMessage `json:"observed_fixture,omitempty"`
	Conclusion     string          `json:"conclusion"`
	Limitations    []string        `json:"limitations"`
	observation    json.RawMessage
}

// MatchesObservation binds the report to the exact envelope consumed by the
// scripted model, independently of the operator's captured copy.
func (r *MockInvestigationReport) MatchesObservation(raw json.RawMessage) bool {
	return r != nil && string(r.observation) == string(raw)
}

type mcpInvestigationModel struct {
	*mock.Provider
	metadata                    tools.MCPToolMetadata
	callID, workspace, instance string
	called                      bool
	report                      *MockInvestigationReport
	failure                     bool
}

func (m *mcpInvestigationModel) CallWithTools(ctx context.Context, _ pconfig.ProviderOptionsType, chain []llms.MessageContent, available []llms.Tool, _ streaming.Callback) (*llms.ContentResponse, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// Performer model retries must never turn a rejected transcript into a tool call.
	if m.failure {
		return investigationStop(), nil
	}
	m.failure = true
	if !m.called {
		if len(available) != 1 || available[0].Function == nil || available[0].Function.Name != m.metadata.ModelName {
			return investigationStop(), nil
		}
		raw, err := json.Marshal(available[0].Function.Parameters)
		var schema struct {
			Type       string   `json:"type"`
			Required   []string `json:"required"`
			Additional *bool    `json:"additionalProperties"`
			Properties map[string]struct {
				Type string   `json:"type"`
				Enum []string `json:"enum"`
			} `json:"properties"`
		}
		if err != nil || json.Unmarshal(raw, &schema) != nil || schema.Type != "object" || len(schema.Required) != 1 || schema.Required[0] != "fixture_id" || schema.Additional == nil || *schema.Additional || len(schema.Properties) != 1 {
			return investigationStop(), nil
		}
		field := schema.Properties["fixture_id"]
		if field.Type != "string" || len(field.Enum) != 1 || field.Enum[0] != "synthetic-x64-001" {
			return investigationStop(), nil
		}
		m.called = true
		m.failure = false
		return &llms.ContentResponse{Choices: []*llms.ContentChoice{{ToolCalls: []llms.ToolCall{{ID: m.callID, Type: "function", FunctionCall: &llms.FunctionCall{Name: available[0].Function.Name, Arguments: `{"fixture_id":"synthetic-x64-001"}`}}}}}}, nil
	}
	if len(chain) == 0 || chain[len(chain)-1].Role != llms.ChatMessageTypeTool || len(chain[len(chain)-1].Parts) != 1 {
		return investigationStop(), nil
	}
	reply, ok := chain[len(chain)-1].Parts[0].(llms.ToolCallResponse)
	if !ok || reply.ToolCallID != m.callID || reply.Name != m.metadata.ModelName {
		return investigationStop(), nil
	}
	report, err := m.consume(reply.Content)
	if err != nil {
		return investigationStop(), nil
	}
	m.report = report
	m.failure = false
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: "Synthetic investigation ended; operator report is separate from this completion."}}}, nil
}

func investigationStop() *llms.ContentResponse {
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: "Synthetic investigation stopped; no report was established."}}}
}

func (m *mcpInvestigationModel) consume(content string) (*MockInvestigationReport, error) {
	var reply struct {
		Status, Outcome, Semantic string
		Observation               json.RawMessage `json:"observation"`
	}
	if json.Unmarshal([]byte(content), &reply) != nil {
		return nil, ErrMCPInvestigation
	}
	if len(reply.Observation) == 0 {
		if reply.Status != "withheld" || (reply.Outcome != "unknown" && reply.Outcome != "not_dispatched" && reply.Outcome != "reply_received") {
			return nil, ErrMCPInvestigation
		}
		return nil, nil
	}
	var envelope struct {
		Version    int             `json:"version"`
		Untrusted  bool            `json:"untrusted"`
		Server     string          `json:"server"`
		RawName    string          `json:"raw_name"`
		ModelName  string          `json:"model_name"`
		CallID     string          `json:"call_id"`
		Contract   string          `json:"contract_sha256"`
		Catalog    string          `json:"catalog_revision"`
		Generation uint64          `json:"instance_generation"`
		Digest     string          `json:"canonical_result_sha256"`
		Result     json.RawMessage `json:"result"`
	}
	if json.Unmarshal(reply.Observation, &envelope) != nil {
		return nil, ErrMCPInvestigation
	}
	digest := sha256.Sum256(envelope.Result)
	if reply.Status != "disclosed_untrusted" || reply.Outcome != "reply_received" || envelope.Version != 1 || !envelope.Untrusted || envelope.CallID != m.callID || envelope.Server != m.metadata.Server || envelope.RawName != "fixture_metadata" || envelope.ModelName != m.metadata.ModelName || envelope.Contract != m.metadata.ContractSHA256 || envelope.Catalog != m.metadata.CatalogRevision || envelope.Generation != m.metadata.InstanceGeneration || envelope.Digest != hex.EncodeToString(digest[:]) {
		return nil, ErrMCPInvestigation
	}
	var result struct {
		Content    []struct{ Type, Text string } `json:"content"`
		Structured json.RawMessage               `json:"structuredContent"`
		IsError    bool                          `json:"isError"`
	}
	if json.Unmarshal(envelope.Result, &result) != nil || (result.IsError && reply.Semantic != "tool_error") || (!result.IsError && reply.Semantic != "reply") {
		return nil, ErrMCPInvestigation
	}
	r := &MockInvestigationReport{Version: 1, Workflow: "mock-investigation-v1", Scope: "synthetic-fixture-only", Status: "unverified", Untrusted: true, CallID: m.callID, ToolName: m.metadata.ModelName, Workspace: m.workspace, Instance: m.instance, Outcome: reply.Outcome, Semantic: reply.Semantic, ResultSHA256: envelope.Digest, Text: []string{}, ProducerData: append(json.RawMessage(nil), result.Structured...), Conclusion: "The reply does not establish the declared fixture identity.", Limitations: []string{"Untrusted synthetic observation; no native target was inspected.", "No real debugger compatibility, vulnerability or bounty eligibility was established."}, observation: append(json.RawMessage(nil), reply.Observation...)}
	for _, part := range result.Content {
		if part.Type == "text" {
			r.Text = append(r.Text, part.Text)
		}
	}
	if result.IsError {
		r.Status = "tool_error"
		r.Conclusion = "The tool reported an error; no successful observation was established."
		return r, nil
	}
	var data struct {
		Origin      string            `json:"origin"`
		Synthetic   bool              `json:"synthetic"`
		Workspace   string            `json:"workspace"`
		Instance    string            `json:"instance"`
		Partial     *bool             `json:"partial"`
		Profile     string            `json:"profile"`
		Summary     *bool             `json:"summary"`
		Fixture     json.RawMessage   `json:"fixture"`
		Omissions   []json.RawMessage `json:"omissions"`
		Limitations []json.RawMessage `json:"limitations"`
	}
	if json.Unmarshal(result.Structured, &data) != nil {
		return r, nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(result.Structured, &fields) != nil {
		return r, nil
	}
	if _, present := fields["partial"]; present && data.Partial == nil {
		return r, nil
	}
	if _, present := fields["summary"]; present && data.Summary == nil {
		return r, nil
	}
	if data.Profile == "summary" || data.Summary != nil && *data.Summary {
		r.Status = "summary"
		r.Conclusion = "A summary was received; it cannot substitute for a complete observation."
		return r, nil
	}
	if data.Partial != nil && *data.Partial || len(data.Omissions) != 0 || len(data.Limitations) != 0 {
		r.Status = "partial"
		r.Conclusion = "Only a partial observation was received; it cannot establish the complete fixture."
		return r, nil
	}
	if data.Profile != "" {
		return r, nil
	}
	var fixture struct {
		ID, File, SHA256, Architecture string
		Bytes                          int
		Executable                     *bool
	}
	if json.Unmarshal(data.Fixture, &fixture) == nil && data.Origin == "pentagi-mcp-mock" && data.Synthetic && data.Workspace == m.workspace && data.Instance == m.instance && fixture.ID == "synthetic-x64-001" && fixture.File == "artifact.txt" && fixture.SHA256 == "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" && fixture.Architecture == "synthetic-x64" && fixture.Bytes == 61 && fixture.Executable != nil && !*fixture.Executable {
		r.Status = "completed"
		r.Fixture = append(json.RawMessage(nil), data.Fixture...)
		r.Conclusion = "The returned metadata matches the declared synthetic fixture."
	}
	return r, nil
}

// RunMCPInvestigation consumes the tool response through the production performer
// and returns a report solely for the private operator destination. Nil means no
// new observation was available, including duplicate and unknown invocations.
func RunMCPInvestigation(ctx context.Context, db database.Querier, cfg *config.Config, flowID int64, executor tools.ContextToolsExecutor, callID string, metadata tools.MCPToolMetadata, workspace, instance string) (*MockInvestigationReport, error) {
	scoped, ok := executor.(interface {
		MCPDisclosure() (disclosure.Policy, bool)
	})
	if !ok || db == nil || cfg == nil || flowID <= 0 {
		return nil, ErrMCPInvestigation
	}
	policy, enabled := scoped.MCPDisclosure()
	if !enabled || !policy.Allows(disclosure.Model) || !policy.Allows(disclosure.ModelMetadata) {
		return nil, ErrMCPInvestigation
	}
	ctx = disclosure.Restrict(ctx, policy, true)
	if !disclosure.ForModel(ctx) {
		return nil, ErrMCPInvestigation
	}
	model := &mcpInvestigationModel{Provider: mock.NewProvider(provider.ProviderOpenAI, "mcp-local-mock", "gpt-5.6-sol"), metadata: metadata, callID: callID, workspace: workspace, instance: instance}
	err := performMCPMock(ctx, db, cfg, flowID, executor, model)
	if err != nil || model.failure {
		return nil, errors.Join(ErrMCPInvestigation, err)
	}
	return model.report, nil
}
