package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"pentagi/pkg/mcp"
	"pentagi/pkg/providers"
	"pentagi/pkg/tools"

	"github.com/google/uuid"
)

type MCPWebTool struct {
	Name            string          `json:"name"`
	Description     string          `json:"description"`
	InputSchema     json.RawMessage `json:"input_schema"`
	ContractSHA256  string          `json:"contract_sha256"`
	CatalogRevision string          `json:"catalog_revision"`
}

type MCPWebRequest struct {
	MCPAction
	ModelBinding    string `json:"model_binding,omitempty"`
	InstanceID      string `json:"instance_id"`
	Mode            string `json:"mode"`
	Message         string `json:"message,omitempty"`
	Tool            string `json:"tool,omitempty"`
	ArgumentsJSON   string `json:"arguments_json,omitempty"`
	ContractSHA256  string `json:"contract_sha256,omitempty"`
	CatalogRevision string `json:"catalog_revision,omitempty"`
}

type MCPWebResponse struct {
	CallID         string      `json:"call_id,omitempty"`
	Generation     string      `json:"generation"`
	Message        string      `json:"message,omitempty"`
	Outcome        mcp.Outcome `json:"outcome,omitempty"`
	Semantic       string      `json:"semantic,omitempty"`
	ResultRetained bool        `json:"result_retained"`
	Duplicate      bool        `json:"duplicate"`
}

type mcpRequestPlanner func(context.Context, int64, int64, string, []mcp.ApprovedTool, string) (providers.MCPPlan, error)

func (r *MCPRuntime) WebTools(ctx context.Context, userID, flowID int64) ([]MCPWebTool, error) {
	owner, err := r.owner(ctx, userID, flowID)
	if err != nil {
		return nil, err
	}
	server, caller, err := r.deployment.OwnerRoute(owner)
	if err != nil {
		return []MCPWebTool{}, nil
	}
	inventory, err := r.deployment.ApprovedTools(server, caller)
	if err != nil {
		return []MCPWebTool{}, nil
	}
	list := make([]MCPWebTool, 0, len(inventory.Tools))
	for _, tool := range inventory.Tools {
		list = append(list, MCPWebTool{tool.RawName, tool.Description, tool.ProviderSchema, tool.ContractSHA256, inventory.CatalogRevision})
	}
	return list, nil
}

func (r *MCPRuntime) WebRequest(ctx context.Context, userID, flowID int64, request MCPWebRequest) (MCPWebResponse, error) {
	var reply MCPWebResponse
	id, err := uuid.Parse(request.RequestID)
	if err != nil || id == uuid.Nil || request.InstanceID == "" || len(request.Message) > 4096 || len(request.ArgumentsJSON) > 16384 {
		return reply, ErrMCPDenied
	}
	if request.Mode != "chat" && request.Mode != "tool" {
		return reply, ErrMCPDenied
	}
	if request.Mode == "chat" && (strings.TrimSpace(request.Message) == "" || request.Tool != "" || request.ArgumentsJSON != "" || request.ContractSHA256 != "") {
		return reply, ErrMCPDenied
	}
	if request.Mode == "tool" && (request.Message != "" || request.ModelBinding != "" || request.Tool == "" || request.ContractSHA256 == "" || request.CatalogRevision == "") {
		return reply, ErrMCPDenied
	}
	parent := ctx
	ctx, owner, release, err := r.acquire(ctx, userID, flowID, request.MCPAction)
	if err != nil {
		return reply, err
	}
	defer release()
	state, err := r.deployment.OperatorState(owner)
	if err != nil || !state.StorageAvailable || (state.Readiness != "rea_lab_ready" && state.Readiness != "rea_mock_ready" && state.Readiness != "mock_ready") {
		return reply, ErrMCPNotReady
	}
	if request.InstanceID != state.InstanceID {
		return reply, ErrMCPDenied
	}
	server, caller, err := r.deployment.OwnerRoute(owner)
	if err != nil {
		return reply, ErrMCPDenied
	}
	inventory, err := r.deployment.ApprovedTools(server, caller)
	if err != nil {
		return reply, ErrMCPNotReady
	}
	if request.CatalogRevision != "" && request.CatalogRevision != inventory.CatalogRevision {
		return reply, ErrMCPDenied
	}
	reply.Generation = strconv.FormatUint(caller.InstanceGeneration, 10)
	if request.Mode == "chat" {
		if r.planner == nil || r.modelInfo == nil {
			return reply, ErrMCPNotReady
		}
		model, modelErr := r.modelInfo(parent, userID, flowID)
		if modelErr != nil || model.Status != "ready" {
			return reply, ErrMCPNotReady
		}
		if request.ModelBinding == "" || request.ModelBinding != model.BindingRevision {
			return reply, ErrMCPDenied
		}
		planning, cancel := context.WithCancel(parent)
		stop := context.AfterFunc(ctx, cancel)
		plan, planErr := r.planner(planning, userID, flowID, request.Message, inventory.Tools, request.ModelBinding)
		stop()
		cancel()
		if planErr != nil {
			return reply, ErrMCPNotReady
		}
		if plan.Tool == "" {
			reply.Message = plan.Message
			return reply, nil
		}
		request.Tool, request.ArgumentsJSON = plan.Tool, plan.Arguments
	}
	var selected *mcp.ApprovedTool
	for i := range inventory.Tools {
		if inventory.Tools[i].RawName == request.Tool {
			selected = &inventory.Tools[i]
			break
		}
	}
	if selected == nil || (request.Mode == "tool" && selected.ContractSHA256 != request.ContractSHA256) {
		return reply, ErrMCPDenied
	}
	arguments, err := mcp.OperatorArguments(request.ArgumentsJSON)
	if err != nil {
		return reply, ErrMCPDenied
	}
	factory, err := tools.NewFlowToolsExecutor(r.db, r.cfg, nil, nil, userID, flowID)
	if err != nil || r.subs == nil {
		return reply, ErrMCPNotReady
	}
	factory.SetToolCallLogProvider(NewFlowToolCallLogWorker(r.db, flowID, r.subs.NewFlowPublisher(userID, flowID)))
	intent, _ := json.Marshal([]any{owner, id.String(), "mcp-web-request-v1"})
	digest := sha256.Sum256(intent)
	callID := "call_mcp_" + hex.EncodeToString(digest[:])
	lab := state.Disclosure == mcp.REALabProfile
	var publicationErr error
	executor, err := factory.GetCustomExecutor(tools.CustomExecutorConfig{MCPPreview: &tools.MCPPreviewConfig{Deployment: r.deployment, Server: server, Caller: caller, MockExecution: !lab, LabExecution: lab, ShareResults: false, OperatorResult: func(publication context.Context, raw json.RawMessage) error {
		publicationErr = r.deployment.StoreOperatorResult(publication, owner, callID, caller.InstanceGeneration, raw)
		return publicationErr
	}}})
	if err != nil {
		return reply, ErrMCPNotReady
	}
	_, executeErr := executor.Execute(ctx, 0, callID, selected.ModelName, "", "", arguments)
	var terminal *tools.MCPExecutionError
	if !errors.As(executeErr, &terminal) {
		return reply, ErrMCPNotReady
	}
	disposition := terminal.Disposition
	if disposition.Outcome == mcp.ReplyReceived && publicationErr == nil {
		_, publicationErr = r.deployment.ReadOperatorResult(ctx, owner, callID, caller.InstanceGeneration)
	}
	reply.CallID, reply.Outcome, reply.Semantic, reply.Duplicate = callID, disposition.Outcome, disposition.Semantic, disposition.Duplicate
	reply.ResultRetained = publicationErr == nil && disposition.Outcome == mcp.ReplyReceived
	if !disposition.JournalConfirmed || (!disposition.Duplicate && !terminal.NativeLogConfirmed) || publicationErr != nil || disposition.Outcome == mcp.Unknown {
		_ = r.deployment.HaltOwner(context.WithoutCancel(ctx), owner, caller.InstanceGeneration)
		return reply, ErrMCPNotReady
	}
	if disposition.Outcome == mcp.NotDispatched {
		return reply, ErrMCPDenied
	}
	return reply, nil
}
