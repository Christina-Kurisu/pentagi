package providers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
	"pentagi/pkg/mcp"
	"pentagi/pkg/providers/pconfig"
	"pentagi/pkg/providers/provider"
)

func TestMCPPlan_PlanMCPRequest_OffersOnlyApprovedToolsAndRejectsExtraCalls(t *testing.T) {
	for _, tc := range []struct {
		name      string
		calls     []llms.ToolCall
		valid     bool
		truncated bool
		stop      string
	}{
		{"approved", []llms.ToolCall{{Type: "function", FunctionCall: &llms.FunctionCall{Name: "mcp_approved", Arguments: `{"address":18446744073709551615}`}}}, true, false, ""},
		{"unapproved", []llms.ToolCall{{Type: "function", FunctionCall: &llms.FunctionCall{Name: "terminal", Arguments: `{}`}}}, false, false, ""},
		{"multiple", []llms.ToolCall{{Type: "function", FunctionCall: &llms.FunctionCall{Name: "mcp_approved", Arguments: `{}`}}, {Type: "function", FunctionCall: &llms.FunctionCall{Name: "mcp_approved", Arguments: `{}`}}}, false, false, ""},
		{"missing function", []llms.ToolCall{{Type: "function"}}, false, false, ""},
		{"truncated", []llms.ToolCall{{Type: "function", FunctionCall: &llms.FunctionCall{Name: "mcp_approved", Arguments: `{}`}}}, false, true, ""},
		{"length stop", []llms.ToolCall{{Type: "function", FunctionCall: &llms.FunctionCall{Name: "mcp_approved", Arguments: `{}`}}}, false, false, "length"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := &mcpPlanProvider{response: &llms.ContentResponse{Choices: []*llms.ContentChoice{{ToolCalls: tc.calls, Truncated: tc.truncated, StopReason: tc.stop}}}}
			plan, err := PlanMCPRequest(context.Background(), model, "Read status", []mcp.ApprovedTool{{RawName: "status", ModelName: "mcp_approved", Description: "Read status", ProviderSchema: json.RawMessage(`{"type":"object"}`)}})
			if tc.valid {
				if err != nil || plan.Tool != "status" || plan.Arguments != `{"address":18446744073709551615}` {
					t.Fatalf("plan=%+v err=%v", plan, err)
				}
			} else if !errors.Is(err, ErrMCPPlan) {
				t.Fatalf("err=%v", err)
			}
			if model.calls != 1 || len(model.messages) != 2 || len(model.definitions) != 1 || model.definitions[0].Function.Name != "mcp_approved" || model.definitions[0].Function.Description != "status: Read status" {
				t.Fatalf("unexpected planner payload: %+v", model)
			}
		})
	}
}

type mcpPlanProvider struct {
	provider.Provider
	response    *llms.ContentResponse
	messages    []llms.MessageContent
	definitions []llms.Tool
	calls       int
}

func (p *mcpPlanProvider) CallWithTools(ctx context.Context, _ pconfig.ProviderOptionsType, messages []llms.MessageContent, definitions []llms.Tool, _ streaming.Callback) (*llms.ContentResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.calls++
	p.messages = messages
	p.definitions = definitions
	return p.response, nil
}
