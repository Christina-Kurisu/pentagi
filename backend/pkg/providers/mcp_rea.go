package providers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"unicode/utf16"

	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/mcp"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/providers/pconfig"
	"pentagi/pkg/providers/provider"
	"pentagi/pkg/providers/tester/mock"
	"pentagi/pkg/tools"

	"github.com/google/uuid"
	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
)

type REAMockReport struct {
	Version         int               `json:"version"`
	Workflow        string            `json:"workflow"`
	Scope           string            `json:"scope"`
	Status          string            `json:"status"`
	NativeVerified  bool              `json:"native_verified"`
	Untrusted       bool              `json:"untrusted"`
	Workspace       string            `json:"workspace_id"`
	Instance        string            `json:"instance_id"`
	Disposition     string            `json:"disposition"`
	Coverage        string            `json:"inventory_coverage"`
	RetainedClosure bool              `json:"retained_source_closure"`
	Records         []json.RawMessage `json:"original_records"`
	Observations    []json.RawMessage `json:"observations"`
	Limitations     []string          `json:"limitations"`
}

func (r *REAMockReport) MatchesObservations(captured []json.RawMessage) bool {
	if r == nil || len(r.Observations) != len(captured) {
		return false
	}
	for i := range captured {
		if string(r.Observations[i]) != string(captured[i]) {
			return false
		}
	}
	return true
}

type reaEvidence struct {
	ID        string `json:"evidence_id"`
	Format    int    `json:"evidence_format"`
	Operation string `json:"operation"`
	Predicate string `json:"predicate_type"`
	Authority string `json:"authority"`
	Subject   struct {
		Identity struct {
			Kind string `json:"kind"`
		} `json:"identity"`
	} `json:"subject"`
	Provider   struct{ ID, Version string }    `json:"provider"`
	Parameters struct{ Capture, Phase string } `json:"parameters"`
	Raw        json.RawMessage                 `json:"raw_result"`
	Normalized struct {
		Outcome     string          `json:"outcome"`
		Identity    string          `json:"identity"`
		Process     json.RawMessage `json:"processGeneration"`
		Debugger    json.RawMessage `json:"debuggerGeneration"`
		Observation struct {
			Data struct {
				Disposition string `json:"disposition"`
				Inventory   *struct {
					Data struct {
						Coverage string `json:"coverage"`
					} `json:"data"`
				} `json:"inventory"`
			} `json:"data"`
		} `json:"observation"`
	} `json:"normalized_result"`
	Links []string `json:"evidence_links"`
}

func decodeREAJSON(raw json.RawMessage) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	nodes := 0
	var value func(int) (any, error)
	value = func(depth int) (any, error) {
		nodes++
		if depth > 64 || nodes > 65536 {
			return nil, ErrMCPInvestigation
		}
		token, err := decoder.Token()
		if err != nil {
			return nil, ErrMCPInvestigation
		}
		if delimiter, ok := token.(json.Delim); ok {
			switch delimiter {
			case '{':
				object := map[string]any{}
				for decoder.More() {
					key, err := decoder.Token()
					if err != nil {
						return nil, ErrMCPInvestigation
					}
					name, ok := key.(string)
					if !ok {
						return nil, ErrMCPInvestigation
					}
					if _, exists := object[name]; exists {
						return nil, ErrMCPInvestigation
					}
					child, err := value(depth + 1)
					if err != nil {
						return nil, err
					}
					object[name] = child
				}
				end, err := decoder.Token()
				if err != nil || end != json.Delim('}') {
					return nil, ErrMCPInvestigation
				}
				return object, nil
			case '[':
				array := []any{}
				for decoder.More() {
					child, err := value(depth + 1)
					if err != nil {
						return nil, err
					}
					array = append(array, child)
				}
				end, err := decoder.Token()
				if err != nil || end != json.Delim(']') {
					return nil, ErrMCPInvestigation
				}
				return array, nil
			default:
				return nil, ErrMCPInvestigation
			}
		}
		return token, nil
	}
	decoded, err := value(0)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrMCPInvestigation
	}
	return decoded, nil
}

func decodeREAEvidence(raw json.RawMessage) (reaEvidence, error) {
	var e reaEvidence
	if _, err := decodeREAJSON(raw); err != nil {
		return e, err
	}
	if json.Unmarshal(raw, &e) != nil || len(e.ID) != 67 || e.ID[:3] != "ev_" || e.Format != 2 || e.Predicate != "rea.analysis" || e.Authority != "external-service" || e.Subject.Identity.Kind != "unknown" || e.Provider.ID != "x64dbg" || e.Provider.Version != "1.9" || len(e.Raw) == 0 || len(e.Links) > 3 {
		return e, ErrMCPInvestigation
	}
	seen := map[string]bool{e.ID: true}
	for _, id := range e.Links {
		if len(id) != 67 || id[:3] != "ev_" || seen[id] {
			return e, ErrMCPInvestigation
		}
		if _, err := hex.DecodeString(id[3:]); err != nil {
			return e, ErrMCPInvestigation
		}
		seen[id] = true
	}
	if _, err := hex.DecodeString(e.ID[3:]); err != nil {
		return e, ErrMCPInvestigation
	}
	if id, err := uuid.Parse(e.Parameters.Capture); err != nil || id == uuid.Nil {
		return e, ErrMCPInvestigation
	}
	if e.Normalized.Outcome != "failed_or_unknown" && (e.Normalized.Identity != "unverified" || string(e.Normalized.Process) != "null" || string(e.Normalized.Debugger) != "null") {
		return e, ErrMCPInvestigation
	}
	return e, nil
}

type reaMockModel struct {
	*mock.Provider
	metadata                  map[string]tools.MCPToolMetadata
	primary, callID           string
	pendingName, pendingID    string
	pendingArgs               json.RawMessage
	called, failure, complete bool
	report                    *REAMockReport
	parent                    json.RawMessage
	queue                     []string
	units                     []uint16
	offset, bytes, calls      int
}

func (m *reaMockModel) CallWithTools(ctx context.Context, _ pconfig.ProviderOptionsType, chain []llms.MessageContent, available []llms.Tool, _ streaming.Callback) (*llms.ContentResponse, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if m.failure {
		return investigationStop(), nil
	}
	m.failure = true
	if !m.called {
		if !m.admit(available) {
			return investigationStop(), nil
		}
		m.called = true
		return m.call(m.primary, json.RawMessage(`{}`)), nil
	}
	if len(chain) == 0 || chain[len(chain)-1].Role != llms.ChatMessageTypeTool || len(chain[len(chain)-1].Parts) != 1 {
		return investigationStop(), nil
	}
	reply, ok := chain[len(chain)-1].Parts[0].(llms.ToolCallResponse)
	if !ok || reply.ToolCallID != m.pendingID || reply.Name != m.pendingName {
		return investigationStop(), nil
	}
	data, isError, err := m.consume(reply.Content)
	if err != nil {
		return investigationStop(), nil
	}
	if m.calls == 1 {
		m.report.Status = "observed_unverified"
		if isError {
			m.report.Status = "tool_error"
			// The native error references retained diagnostics, never a successful snapshot.
			var errorData map[string]json.RawMessage
			var details struct {
				Partial struct {
					Kind string `json:"kind"`
					ID   string `json:"evidence_id"`
				} `json:"partial_observation"`
			}
			if json.Unmarshal(data, &errorData) == nil {
				var projection struct {
					Details json.RawMessage `json:"details"`
				}
				if json.Unmarshal(errorData["error"], &projection) == nil && json.Unmarshal(projection.Details, &details) == nil && details.Partial.Kind == "retained-evidence" {
					m.queue = []string{details.Partial.ID}
				}
			}
		} else {
			e, err := decodeREAEvidence(data)
			if err != nil || e.Operation != m.primary || e.Normalized.Outcome != "" {
				return investigationStop(), nil
			}
			m.parent = append(json.RawMessage(nil), data...)
			m.queue = append([]string{e.ID}, e.Links...)
			m.report.Disposition = e.Normalized.Observation.Data.Disposition
			if e.Normalized.Observation.Data.Inventory != nil {
				m.report.Coverage = e.Normalized.Observation.Data.Inventory.Data.Coverage
			}
			if m.primary == "observe_debugger_modules" && (m.report.Disposition != "observed_unverified" && m.report.Disposition != "blocked" && m.report.Disposition != "changed" || m.report.Coverage != "unknown" && m.report.Coverage != "partial") {
				return investigationStop(), nil
			}
			if m.primary == "observe_debugger_modules" && (m.report.Disposition != "observed_unverified" || m.report.Coverage == "partial") {
				m.report.Status = "partial_or_changed"
			}
		}
	} else {
		if isError || m.acceptPage(data) != nil {
			return investigationStop(), nil
		}
	}
	if len(m.queue) != 0 {
		if m.calls >= 64 {
			return investigationStop(), nil
		}
		args, _ := json.Marshal(map[string]any{"evidence_id": m.queue[0], "offset": m.offset, "limit": 4096})
		return m.call("read_debugger_evidence", args), nil
	}
	if m.validateClosure() != nil {
		return investigationStop(), nil
	}
	m.failure = false
	m.complete = true
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: "REA lab observation ended; original Evidence and limitations are in the private operator report."}}}, nil
}

func (m *reaMockModel) admit(available []llms.Tool) bool {
	if len(available) != 3 || len(m.metadata) != 3 {
		return false
	}
	seen := map[string]bool{}
	for _, tool := range available {
		if tool.Function == nil {
			return false
		}
		var meta tools.MCPToolMetadata
		for _, entry := range m.metadata {
			if entry.ModelName == tool.Function.Name {
				meta = entry
			}
		}
		if meta.RawName == "" || seen[meta.RawName] {
			return false
		}
		seen[meta.RawName] = true
		encoded, _ := json.Marshal(tool.Function.Parameters)
		if !mcp.ValidateREAQualificationSchema(meta.RawName, encoded) {
			return false
		}
	}
	return seen["observe_debugger_status"] && seen["observe_debugger_modules"] && seen["read_debugger_evidence"]
}

func (m *reaMockModel) call(raw string, args json.RawMessage) *llms.ContentResponse {
	m.pendingName, m.pendingArgs = m.metadata[raw].ModelName, args
	m.pendingID = m.callID
	if m.calls > 0 {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s:rea-evidence-v1:%d", m.callID, m.calls)))
		m.pendingID = "call_mcp_" + hex.EncodeToString(sum[:])
	}
	m.calls++
	m.failure = false
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{ToolCalls: []llms.ToolCall{{ID: m.pendingID, Type: "function", FunctionCall: &llms.FunctionCall{Name: m.pendingName, Arguments: string(args)}}}}}}
}

func (m *reaMockModel) consume(content string) (json.RawMessage, bool, error) {
	var reply struct {
		Status, Outcome, Semantic string
		Observation               json.RawMessage
	}
	if json.Unmarshal([]byte(content), &reply) != nil {
		return nil, false, ErrMCPInvestigation
	}
	var envelope struct {
		Version    int
		Untrusted  bool
		Server     string
		Raw        string `json:"raw_name"`
		Model      string `json:"model_name"`
		Call       string `json:"call_id"`
		Contract   string `json:"contract_sha256"`
		Catalog    string `json:"catalog_revision"`
		Generation uint64 `json:"instance_generation"`
		Digest     string `json:"canonical_result_sha256"`
		Result     json.RawMessage
	}
	if json.Unmarshal(reply.Observation, &envelope) != nil {
		return nil, false, ErrMCPInvestigation
	}
	meta := m.metadata[envelope.Raw]
	sum := sha256.Sum256(envelope.Result)
	if reply.Status != "disclosed_untrusted" || reply.Outcome != "reply_received" || envelope.Version != 1 || !envelope.Untrusted || envelope.Server != meta.Server || envelope.Model != m.pendingName || envelope.Model != meta.ModelName || envelope.Call != m.pendingID || envelope.Contract != meta.ContractSHA256 || envelope.Catalog != meta.CatalogRevision || envelope.Generation != meta.InstanceGeneration || envelope.Digest != hex.EncodeToString(sum[:]) {
		return nil, false, ErrMCPInvestigation
	}
	var result struct {
		Structured json.RawMessage               `json:"structuredContent"`
		IsError    bool                          `json:"isError"`
		Content    []struct{ Type, Text string } `json:"content"`
	}
	if json.Unmarshal(envelope.Result, &result) != nil || result.IsError && reply.Semantic != "tool_error" || !result.IsError && reply.Semantic != "reply" {
		return nil, false, ErrMCPInvestigation
	}
	if len(result.Structured) == 0 && result.IsError && len(result.Content) == 1 && result.Content[0].Type == "text" && json.Valid([]byte(result.Content[0].Text)) {
		result.Structured = json.RawMessage(result.Content[0].Text)
	}
	m.bytes += len(reply.Observation)
	if m.bytes > 1048576 {
		return nil, false, ErrMCPInvestigation
	}
	m.report.Observations = append(m.report.Observations, append(json.RawMessage(nil), reply.Observation...))
	return result.Structured, result.IsError, nil
}

func (m *reaMockModel) acceptPage(data json.RawMessage) error {
	var page struct {
		ID     string          `json:"evidence_id"`
		Offset *int            `json:"offset"`
		Text   json.RawMessage `json:"text"`
		Next   json.RawMessage `json:"next_offset"`
		Units  string          `json:"units"`
	}
	if json.Unmarshal(data, &page) != nil || len(m.queue) == 0 || page.ID != m.queue[0] || page.Offset == nil || *page.Offset != m.offset || page.Units != "utf16-code-units" {
		return ErrMCPInvestigation
	}
	units, err := reaUTF16(page.Text)
	if err != nil || len(units) > 4096 {
		return ErrMCPInvestigation
	}
	m.units = append(m.units, units...)
	if string(page.Next) != "null" {
		var next int
		if len(units) == 0 || json.Unmarshal(page.Next, &next) != nil || next != m.offset+len(units) {
			return ErrMCPInvestigation
		}
		m.offset = next
		return nil
	}
	for i := 0; i < len(m.units); i++ {
		u := m.units[i]
		if u >= 0xd800 && u <= 0xdbff {
			if i+1 >= len(m.units) || m.units[i+1] < 0xdc00 || m.units[i+1] > 0xdfff {
				return ErrMCPInvestigation
			}
			i++
		} else if u >= 0xdc00 && u <= 0xdfff {
			return ErrMCPInvestigation
		}
	}
	raw := json.RawMessage(string(utf16.Decode(m.units)))
	e, err := decodeREAEvidence(raw)
	if err != nil || e.ID != m.queue[0] {
		return ErrMCPInvestigation
	}
	m.report.Records = append(m.report.Records, raw)
	m.queue, m.units, m.offset = m.queue[1:], nil, 0
	return nil
}

// JSON pages may divide a surrogate pair. Keep code units until the record ends.
func reaUTF16(raw json.RawMessage) ([]uint16, error) {
	var validated string
	if json.Unmarshal(raw, &validated) != nil || len(raw) < 2 || raw[0] != '"' {
		return nil, ErrMCPInvestigation
	}
	units := []uint16{}
	for i := 1; i < len(raw)-1; {
		if raw[i] == '\\' {
			if i+1 >= len(raw)-1 {
				return nil, ErrMCPInvestigation
			}
			if raw[i+1] == 'u' {
				if i+6 > len(raw)-1 {
					return nil, ErrMCPInvestigation
				}
				value, err := strconv.ParseUint(string(raw[i+2:i+6]), 16, 16)
				if err != nil {
					return nil, err
				}
				units = append(units, uint16(value))
				i += 6
			} else {
				var part string
				if json.Unmarshal(append(append([]byte{'"'}, raw[i:i+2]...), '"'), &part) != nil {
					return nil, ErrMCPInvestigation
				}
				units = append(units, utf16.Encode([]rune(part))...)
				i += 2
			}
		} else {
			end := i
			for end < len(raw)-1 && raw[end] != '\\' {
				end++
			}
			units = append(units, utf16.Encode([]rune(string(raw[i:end])))...)
			i = end
		}
	}
	return units, nil
}

func reaObject(value any) (map[string]any, bool) {
	object, ok := value.(map[string]any)
	return object, ok
}

func (m *reaMockModel) validateGraph() error {
	parent, err := decodeREAJSON(m.report.Records[0])
	if err != nil {
		return err
	}
	root, ok := reaObject(parent)
	if !ok {
		return ErrMCPInvestigation
	}
	normalized, ok := reaObject(root["normalized_result"])
	if !ok {
		return ErrMCPInvestigation
	}
	if m.report.Status == "tool_error" {
		if normalized["outcome"] != "failed_or_unknown" || len(m.report.Records) != 1 {
			return ErrMCPInvestigation
		}
		return nil
	}
	observation, ok := reaObject(normalized["observation"])
	if !ok {
		return ErrMCPInvestigation
	}
	data, ok := reaObject(observation["data"])
	if !ok {
		return ErrMCPInvestigation
	}
	if !reflect.DeepEqual(root["raw_result"], observation["rawResult"]) {
		return ErrMCPInvestigation
	}
	if m.primary == "observe_debugger_status" {
		if len(m.report.Records) != 1 {
			return ErrMCPInvestigation
		}
		return validateREAStatus(data)
	}
	before, ok := reaObject(data["before"])
	if !ok {
		return ErrMCPInvestigation
	}
	beforeData, ok := reaObject(before["data"])
	if !ok || validateREAStatus(beforeData) != nil {
		return ErrMCPInvestigation
	}
	phases := []map[string]any{before}
	if data["disposition"] == "blocked" {
		inventory, hasInventory := data["inventory"]
		after, hasAfter := data["after"]
		if !hasInventory || !hasAfter || inventory != nil || after != nil || !reflect.DeepEqual(root["raw_result"], before["rawResult"]) {
			return ErrMCPInvestigation
		}
	} else {
		inventory, ok := reaObject(data["inventory"])
		if !ok {
			return ErrMCPInvestigation
		}
		after, ok := reaObject(data["after"])
		if !ok {
			return ErrMCPInvestigation
		}
		inventoryData, ok := reaObject(inventory["data"])
		if !ok {
			return ErrMCPInvestigation
		}
		if _, ok := inventoryData["modules"].([]any); !ok {
			return ErrMCPInvestigation
		}
		afterData, ok := reaObject(after["data"])
		if !ok || validateREAStatus(afterData) != nil {
			return ErrMCPInvestigation
		}
		phases = append(phases, inventory, after)
		rawFrames, ok := root["raw_result"].([]any)
		if !ok || len(rawFrames) != 3 {
			return ErrMCPInvestigation
		}
		for i, phase := range phases {
			if !reflect.DeepEqual(rawFrames[i], phase["rawResult"]) {
				return ErrMCPInvestigation
			}
		}
	}
	if len(m.report.Records) != len(phases)+1 {
		return ErrMCPInvestigation
	}
	for i, phase := range phases {
		source, err := decodeREAJSON(m.report.Records[i+1])
		if err != nil {
			return err
		}
		record, ok := reaObject(source)
		if !ok {
			return ErrMCPInvestigation
		}
		expected := map[string]any{"observation": phase}
		for _, key := range []string{"connection", "expectedPid", "identity", "processGeneration", "debuggerGeneration"} {
			value, exists := normalized[key]
			if !exists {
				return ErrMCPInvestigation
			}
			expected[key] = value
		}
		if !reflect.DeepEqual(record["normalized_result"], expected) || !reflect.DeepEqual(record["raw_result"], phase["rawResult"]) || !reflect.DeepEqual(record["provider"], root["provider"]) {
			return ErrMCPInvestigation
		}
	}
	return nil
}

func validateREAStatus(data map[string]any) error {
	state, ok := data["state"].(string)
	if !ok || (state != "paused" && state != "running" && state != "locked" && state != "no_target" && state != "unknown") {
		return ErrMCPInvestigation
	}
	for _, key := range []string{"pid", "address", "module", "stackPointer"} {
		value, exists := data[key]
		if !exists {
			return ErrMCPInvestigation
		}
		if value != nil {
			if _, ok := value.(string); !ok {
				return ErrMCPInvestigation
			}
		}
	}
	return nil
}

func (m *reaMockModel) validateClosure() error {
	if len(m.report.Records) == 0 {
		if m.report.Status == "tool_error" {
			return nil
		}
		return ErrMCPInvestigation
	}
	parent, err := decodeREAEvidence(m.report.Records[0])
	if err != nil || parent.Operation != m.primary {
		return ErrMCPInvestigation
	}
	if len(m.parent) != 0 {
		inline, inlineErr := decodeREAJSON(m.parent)
		retained, retainedErr := decodeREAJSON(m.report.Records[0])
		if inlineErr != nil || retainedErr != nil || !reflect.DeepEqual(inline, retained) {
			return ErrMCPInvestigation
		}
	}
	if len(parent.Links)+1 != len(m.report.Records) {
		return ErrMCPInvestigation
	}
	seen := map[string]bool{parent.ID: true}
	for i, raw := range m.report.Records[1:] {
		e, err := decodeREAEvidence(raw)
		if err != nil || e.ID != parent.Links[i] || seen[e.ID] || e.Parameters.Capture != parent.Parameters.Capture || len(e.Links) != 0 {
			return ErrMCPInvestigation
		}
		phase, op := "before", "debugger_status"
		if i == 1 {
			phase, op = "inventory", "debugger_module_inventory"
		}
		if i == 2 {
			phase = "after"
		}
		if e.Parameters.Phase != phase || e.Operation != op {
			return ErrMCPInvestigation
		}
		seen[e.ID] = true
	}
	if err := m.validateGraph(); err != nil {
		return err
	}
	m.report.RetainedClosure = true
	return nil
}

// RunREAMock uses the production performer with a bounded local script. The mounted
// profile is a trusted lab selection, not proof of a peer's native target identity.
func RunREAMock(ctx context.Context, db database.Querier, cfg *config.Config, flowID int64, executor tools.ContextToolsExecutor, callID string, metadata []tools.MCPToolMetadata, workspace, instance string, investigate bool) (*REAMockReport, error) {
	return runREAWorkflow(ctx, db, cfg, flowID, executor, callID, metadata, workspace, instance, investigate, mcp.REAMockProfile)
}

func RunREALab(ctx context.Context, db database.Querier, cfg *config.Config, flowID int64, executor tools.ContextToolsExecutor, callID string, metadata []tools.MCPToolMetadata, workspace, instance string, investigate bool) (*REAMockReport, error) {
	return runREAWorkflow(ctx, db, cfg, flowID, executor, callID, metadata, workspace, instance, investigate, mcp.REALabProfile)
}

func runREAWorkflow(ctx context.Context, db database.Querier, cfg *config.Config, flowID int64, executor tools.ContextToolsExecutor, callID string, metadata []tools.MCPToolMetadata, workspace, instance string, investigate bool, profile string) (*REAMockReport, error) {
	scoped, ok := executor.(interface {
		MCPDisclosure() (disclosure.Policy, bool)
	})
	if !ok || db == nil || cfg == nil || flowID <= 0 {
		return nil, ErrMCPInvestigation
	}
	policy, enabled := scoped.MCPDisclosure()
	if !enabled || policy.Profile() != profile || !mcp.IsREAQualificationProfile(profile) || !policy.Allows(disclosure.Model) || !policy.Allows(disclosure.ModelMetadata) {
		return nil, ErrMCPInvestigation
	}
	ctx = disclosure.Restrict(ctx, policy, true)
	if !disclosure.ForModel(ctx) {
		return nil, ErrMCPInvestigation
	}
	primary := "observe_debugger_status"
	if investigate {
		primary = "observe_debugger_modules"
	}
	workflow := "rea-mock-observation-v1"
	qualification := "Operator-selected REA lab with mock downstream; no Windows debugger was qualified."
	if profile == mcp.REALabProfile {
		workflow = "rea-lab-observation-v1"
		qualification = "Operator-triggered real x64dbg lab over explicitly allowed local QEMU TCP forwarding; transport encryption is not qualified."
	}
	m := &reaMockModel{Provider: mock.NewProvider(provider.ProviderOpenAI, "mcp-rea-mock", "gpt-5.6-sol"), metadata: map[string]tools.MCPToolMetadata{}, primary: primary, callID: callID, report: &REAMockReport{Version: 1, Workflow: workflow, Scope: profile, Untrusted: true, Workspace: workspace, Instance: instance, Coverage: "unknown", Records: []json.RawMessage{}, Observations: []json.RawMessage{}, Limitations: []string{qualification, "Native process/debugger generations and artifact identity are unverified.", "Retained record closure does not prove inventory completeness or an atomic snapshot.", "Native Evidence IDs are preserved; Go checks structure and transport attribution, not the native Evidence hashing algorithm."}}}
	for _, meta := range metadata {
		if _, duplicate := m.metadata[meta.RawName]; duplicate {
			return nil, ErrMCPInvestigation
		}
		m.metadata[meta.RawName] = meta
	}
	err := performMCPControlled(ctx, db, cfg, flowID, executor, m, 68)
	if err != nil || m.failure || !m.complete {
		return nil, errors.Join(ErrMCPInvestigation, err)
	}
	return m.report, nil
}
