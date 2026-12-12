package providers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf16"

	"pentagi/pkg/config"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/tools"

	"github.com/vxcontrol/langchaingo/llms"
)

type reaScriptExecutor struct {
	tools.ContextToolsExecutor
	metadata []tools.MCPToolMetadata
	parentID string
	records  map[string]json.RawMessage
	fault    string
	profile  string
	calls    int
}

func (e *reaScriptExecutor) MCPDisclosure() (disclosure.Policy, bool) {
	profile := e.profile
	if profile == "" {
		profile = "rea_mock"
	}
	p, _ := disclosure.NewPolicy(profile, true)
	return p, true
}
func (e *reaScriptExecutor) IsBarrierFunction(string) bool { return false }
func (e *reaScriptExecutor) Tools() []llms.Tool {
	list := []llms.Tool{}
	for _, meta := range e.metadata {
		schema := json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)
		if meta.RawName == "read_debugger_evidence" {
			schema = json.RawMessage(`{"type":"object","properties":{"evidence_id":{"type":"string"},"offset":{"type":"number"},"limit":{"type":"number"}},"required":["evidence_id","offset","limit"],"additionalProperties":false}`)
		}
		if e.fault == "schema" {
			var changed map[string]any
			_ = json.Unmarshal(schema, &changed)
			changed["additionalProperties"] = true
			schema, _ = json.Marshal(changed)
		}
		list = append(list, llms.Tool{Type: "function", Function: &llms.FunctionDefinition{Name: meta.ModelName, Parameters: schema}})
	}
	return list
}
func (e *reaScriptExecutor) Execute(ctx context.Context, _ int64, callID, name, _, _ string, args json.RawMessage) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	e.calls++
	var meta tools.MCPToolMetadata
	for _, m := range e.metadata {
		if m.ModelName == name {
			meta = m
		}
	}
	if meta.RawName == "" {
		return "", errors.New("unregistered call")
	}
	var data json.RawMessage
	if meta.RawName == "observe_debugger_modules" {
		if string(args) != "{}" {
			return "", errors.New("unexpected observation arguments")
		}
		data = e.records[e.parentID]
	} else {
		var input struct {
			ID            string `json:"evidence_id"`
			Offset, Limit int
		}
		if json.Unmarshal(args, &input) != nil || input.Limit != 4096 {
			return "", errors.New("invalid reader arguments")
		}
		record, ok := e.records[input.ID]
		if !ok {
			return "", errors.New("unknown record requested")
		}
		if e.fault == "retained parent changed" && input.ID == e.parentID {
			var modified map[string]any
			_ = json.Unmarshal(record, &modified)
			modified["raw_result"] = "changed retained record"
			record, _ = json.Marshal(modified)
		}
		if e.fault == "large integer changed" && input.ID == e.parentID {
			record = json.RawMessage(strings.ReplaceAll(string(record), "9007199254740992", "9007199254740993"))
		}
		units := utf16.Encode([]rune(string(record)))
		end := min(len(units), input.Offset+4096)
		if e.fault == "surrogate pages" && input.Offset == 0 {
			for i, u := range units {
				if u >= 0xd800 && u <= 0xdbff {
					end = i + 1
					break
				}
			}
		}
		if e.fault == "page limit" {
			end = input.Offset + 1
			if end > len(units) {
				end = len(units)
			}
		}
		var text strings.Builder
		text.WriteByte('"')
		for _, u := range units[input.Offset:end] {
			fmt.Fprintf(&text, "\\u%04x", u)
		}
		text.WriteByte('"')
		var next any
		if end < len(units) {
			next = end
		}
		if e.fault == "cursor" {
			next = input.Offset
		}
		if e.fault == "truncated" {
			text.Reset()
			text.WriteString(`"{"`)
		}
		page := map[string]any{"evidence_id": input.ID, "offset": input.Offset, "text": json.RawMessage(text.String()), "next_offset": next, "units": "utf16-code-units"}
		if e.fault == "wrong page id" {
			page["evidence_id"] = "ev_" + strings.Repeat("f", 64)
		}
		if e.fault == "units" {
			page["units"] = "bytes"
		}
		data, _ = json.Marshal(page)
	}
	result, _ := json.Marshal(map[string]any{"content": []any{map[string]string{"type": "text", "text": string(data)}}, "structuredContent": data})
	digest := sha256.Sum256(result)
	envelope := map[string]any{"version": 1, "untrusted": true, "server": meta.Server, "raw_name": meta.RawName, "model_name": name, "call_id": callID, "contract_sha256": meta.ContractSHA256, "catalog_revision": meta.CatalogRevision, "instance_generation": meta.InstanceGeneration, "canonical_result_sha256": hex.EncodeToString(digest[:]), "result": json.RawMessage(result)}
	if strings.HasPrefix(e.fault, "envelope ") {
		field := strings.TrimPrefix(e.fault, "envelope ")
		switch field {
		case "untrusted":
			envelope[field] = false
		case "instance_generation":
			envelope[field] = 2
		case "version":
			envelope[field] = 2
		default:
			envelope[field] = "wrong"
		}
	}
	raw, _ := json.Marshal(envelope)
	reply, _ := json.Marshal(map[string]any{"status": "disclosed_untrusted", "outcome": "reply_received", "semantic": "reply", "observation": json.RawMessage(raw)})
	return string(reply), nil
}
func newREAScript(t *testing.T, fault string) *reaScriptExecutor {
	t.Helper()
	e := &reaScriptExecutor{fault: fault, records: map[string]json.RawMessage{}}
	for _, raw := range []string{"observe_debugger_status", "observe_debugger_modules", "read_debugger_evidence"} {
		e.metadata = append(e.metadata, tools.MCPToolMetadata{Server: "rea", RawName: raw, ModelName: "model_" + raw, ContractSHA256: strings.Repeat("c", 64), CatalogRevision: strings.Repeat("d", 64), InstanceGeneration: 1, PolicyRevision: 2})
	}
	bytes, err := os.ReadFile("testdata/mcp_rea.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []map[string]any
	if json.Unmarshal(bytes, &records) != nil || len(records) != 4 {
		t.Fatal("four-record fixture unavailable")
	}
	var annotate func(any)
	annotate = func(value any) {
		switch value := value.(type) {
		case map[string]any:
			if strings.HasPrefix(fault, "large integer") {
				if _, ok := value["content"].([]any); ok {
					value["counter"] = json.Number("9007199254740992")
				}
			}
			for key, child := range value {
				if key == "text" {
					if text, ok := child.(string); ok {
						value[key] = text + " 😀 <script>prompt</script>"
					}
				} else {
					annotate(child)
				}
			}
		case []any:
			for _, child := range value {
				annotate(child)
			}
		}
	}
	for i, record := range records {
		annotate(record)
		id := record["evidence_id"].(string)
		if i == 0 {
			e.parentID = id
		}
		if i == 2 {
			switch fault {
			case "source capture":
				record["parameters"].(map[string]any)["capture"] = "404ca0d5-1d51-4d13-9cc9-10e2ef0baeed"
			case "native identity":
				record["subject"].(map[string]any)["identity"].(map[string]any)["kind"] = "file"
			case "source operation":
				record["operation"] = "debugger_status"
			case "source payload":
				record["raw_result"] = "different source"
			case "source connection":
				record["normalized_result"].(map[string]any)["connection"].(map[string]any)["connectionGeneration"] = "different connection"
			}
		}
		if i == 0 {
			data := record["normalized_result"].(map[string]any)["observation"].(map[string]any)["data"].(map[string]any)
			switch fault {
			case "false complete":
				data["inventory"].(map[string]any)["data"].(map[string]any)["coverage"] = "complete"
			case "failed success":
				record["normalized_result"].(map[string]any)["outcome"] = "failed_or_unknown"
			case "foreign reference":
				record["evidence_links"] = []string{"http://outside.invalid"}
			case "missing sources":
				record["evidence_links"] = []string{}
			case "missing before":
				delete(data, "before")
			case "missing after":
				delete(data, "after")
			case "missing inventory":
				delete(data, "inventory")
			case "missing module list":
				delete(data["inventory"].(map[string]any)["data"].(map[string]any), "modules")
			case "parent frames":
				record["raw_result"] = []any{}
			}
		}
		e.records[id], _ = json.Marshal(record)
	}
	if fault == "duplicate record field" {
		record := e.records[e.parentID]
		e.records[e.parentID] = append(json.RawMessage(`{"counter":1,"counter":2,`), record[1:]...)
	}
	return e
}

func TestMCPREA_RunREAMock_ConsumesOriginalSourceClosureAndRejectsUnattributedOrIncompleteResults(t *testing.T) {
	cases := []string{"normal", "surrogate pages", "schema", "cursor", "truncated", "wrong page id", "units", "source capture", "source operation", "native identity", "page limit", "false complete", "failed success", "foreign reference", "retained parent changed", "large integer changed", "large integer unchanged", "duplicate record field", "missing sources", "missing before", "missing after", "missing inventory", "missing module list", "source payload", "source connection", "parent frames"}
	for _, field := range []string{"version", "untrusted", "server", "raw_name", "model_name", "call_id", "contract_sha256", "catalog_revision", "instance_generation", "canonical_result_sha256"} {
		cases = append(cases, "envelope "+field)
	}
	for _, fault := range cases {
		t.Run(fault, func(t *testing.T) {
			e := newREAScript(t, fault)
			db := &performerChainQuerier{}
			r, err := RunREAMock(context.Background(), db, &config.Config{TenantID: "lab"}, 41, e, "call_rea", e.metadata, "workspace-a", "instance-a", true)
			if fault == "normal" || fault == "surrogate pages" || fault == "large integer unchanged" {
				if err != nil || r == nil || r.Status != "observed_unverified" || r.NativeVerified || !r.RetainedClosure || r.Coverage != "unknown" || len(r.Records) != 4 || !strings.Contains(string(r.Records[0]), "😀") || db.chainWrites != 0 {
					t.Fatalf("lost quarantined native Evidence: %+v %v", r, err)
				}
				if !r.MatchesObservations(r.Observations) || r.MatchesObservations(nil) {
					t.Fatal("report detached from captured envelopes")
				}
			} else if !errors.Is(err, ErrMCPInvestigation) || r != nil {
				t.Fatalf("invalid %s produced report: status=%v error=%v", fault, r != nil, err)
			}
			if fault == "cursor" && e.calls != 2 {
				t.Fatalf("invalid cursor continued dispatch: %d", e.calls)
			}
			if fault == "schema" && e.calls != 0 || e.calls > 64 {
				t.Fatalf("unbounded or schema-invalid dispatch: %d", e.calls)
			}
		})
	}
}

func TestMCPREA_RunREALab_RequiresMountedLabProfileAndRetainsUnverifiedSources(t *testing.T) {
	for _, profile := range []string{"rea_lab", "rea_mock"} {
		t.Run(profile, func(t *testing.T) {
			e := newREAScript(t, "normal")
			e.profile = profile
			db := &performerChainQuerier{}
			report, err := RunREALab(context.Background(), db, &config.Config{TenantID: "lab"}, 41, e, "call_real_lab", e.metadata, "workspace-a", "instance-a", true)
			if profile != "rea_lab" {
				if !errors.Is(err, ErrMCPInvestigation) || report != nil || e.calls != 0 {
					t.Fatalf("foreign profile dispatched: %+v %v calls=%d", report, err, e.calls)
				}
				return
			}
			if err != nil || report == nil || report.Scope != "rea_lab" || report.Workflow != "rea-lab-observation-v1" || report.Status != "observed_unverified" || report.NativeVerified || !report.RetainedClosure || len(report.Records) != 4 || db.chainWrites != 0 {
				t.Fatalf("real lab report: %+v %v", report, err)
			}
			if strings.Contains(strings.Join(report.Limitations, " "), "mock downstream") {
				t.Fatal("real endpoint labeled mock")
			}
		})
	}
}
