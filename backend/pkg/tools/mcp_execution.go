package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"pentagi/pkg/mcp"
	"pentagi/pkg/mcp/disclosure"
)

// MCPExecutionError is a terminal disposition, including known replies. It must
// never enter native argument repair or automatic retry. Response discloses a body
// only through an explicit local-model grant; Error always contains status only.
type MCPExecutionError struct {
	Disposition        mcp.InvocationOutcome
	NativeLogConfirmed bool
	operatorConfirmed  *bool
	modelResult        json.RawMessage
}

func (e *MCPExecutionError) Error() string {
	return "terminal MCP invocation: " + string(e.Disposition.Outcome)
}

func (e *MCPExecutionError) Response() string {
	data := struct {
		Status string `json:"status"`
		mcp.InvocationOutcome
		NativeLogConfirmed      bool            `json:"native_log_confirmed"`
		OperatorResultConfirmed *bool           `json:"operator_result_confirmed,omitempty"`
		Result                  json.RawMessage `json:"observation,omitempty"`
	}{"withheld", e.Disposition, e.NativeLogConfirmed, e.operatorConfirmed, e.modelResult}
	if len(e.modelResult) != 0 {
		data.Status = "disclosed_untrusted"
	}
	raw, _ := json.Marshal(data)
	return string(raw)
}

func (ce *customExecutor) executeMCP(ctx context.Context, id, name string, args json.RawMessage, metadata MCPToolMetadata) (string, error) {
	start := time.Now()
	cfg := ce.mcpConfig
	var captured json.RawMessage
	outcome, _ := cfg.Deployment.InvokeQualificationTool(ctx, cfg.Server, cfg.Caller, mcp.InvocationRequest{CallID: id, ModelName: name, Arguments: args, ContractSHA256: metadata.ContractSHA256, CatalogRevision: metadata.CatalogRevision, Capture: func(raw json.RawMessage) { captured = append(json.RawMessage(nil), raw...) }}, func(linkCtx context.Context) (int64, error) {
		if ce.tclp == nil {
			return 0, mcp.ErrInvocation
		}
		return ce.tclp.PutLog(linkCtx, id, name, json.RawMessage(`{}`), ce.taskID, ce.subtaskID)
	})
	terminal := &MCPExecutionError{Disposition: outcome}
	if outcome.ToolcallID > 0 && !outcome.Duplicate && ce.tclp != nil {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), closingWriteTimeout)
		defer cancel()
		// The native status means local processing ended; semantic truth remains
		// in the separate invocation disposition, including unknown remote work.
		stored, _ := json.Marshal(outcome)
		if outcome.Outcome == mcp.ReplyReceived && outcome.Semantic == "reply" && outcome.JournalConfirmed {
			terminal.NativeLogConfirmed = ce.tclp.UpdateLogSuccess(closing, outcome.ToolcallID, string(stored), time.Since(start).Seconds()) == nil
		} else {
			terminal.NativeLogConfirmed = ce.tclp.UpdateLogFailed(closing, outcome.ToolcallID, string(stored), time.Since(start).Seconds()) == nil
		}
	}
	if len(captured) != 0 {
		envelope := ce.mcpResultEnvelope(id, metadata, captured)
		if cfg.ShareResults && disclosure.ForModel(ctx) {
			terminal.modelResult = append(json.RawMessage(nil), envelope...)
		}
		if cfg.OperatorResult != nil && ce.mcpPolicy.Allows(disclosure.Operator) {
			publication, cancel := context.WithTimeout(context.WithoutCancel(ctx), closingWriteTimeout)
			confirmed := cfg.OperatorResult(publication, append(json.RawMessage(nil), envelope...)) == nil
			cancel()
			terminal.operatorConfirmed = &confirmed
		}
	}
	return terminal.Response(), terminal
}

func (ce *customExecutor) mcpResultEnvelope(callID string, metadata MCPToolMetadata, result json.RawMessage) json.RawMessage {
	digest := sha256.Sum256(result)
	envelope := struct {
		Version      int             `json:"version"`
		Untrusted    bool            `json:"untrusted"`
		Server       string          `json:"server"`
		RawName      string          `json:"raw_name"`
		ModelName    string          `json:"model_name"`
		CallID       string          `json:"call_id"`
		Catalog      string          `json:"catalog_revision"`
		Contract     string          `json:"contract_sha256"`
		Generation   uint64          `json:"instance_generation"`
		ResultSHA256 string          `json:"canonical_result_sha256"`
		Omissions    []string        `json:"omissions"`
		Result       json.RawMessage `json:"result"`
	}{1, true, metadata.Server, metadata.RawName, metadata.ModelName, callID, metadata.CatalogRevision, metadata.ContractSHA256, metadata.InstanceGeneration, hex.EncodeToString(digest[:]), []string{"wire_only_fields_not_projected", "native_identity_unverified"}, result}
	raw, _ := json.Marshal(envelope)
	return raw
}
