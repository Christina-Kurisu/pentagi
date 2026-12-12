package urca

import (
	"context"
	"strings"

	"github.com/vxcontrol/langchaingo/llms"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/providers/localmodel"
)

type LocalModel struct {
	binding  *localmodel.Binding
	scope    localmodel.BindingScope
	revision string
}

func OpenModel(ctx context.Context, b *Binding, roots ...string) (Model, string, string, error) {
	selected, e := localmodel.LoadBinding(ctx, b.Config.ModelBindingFile, roots...)
	if e != nil {
		return nil, "", "", e
	}
	if selected.Revision() != b.ModelRevision || selected.GuardReturnedModel(b.Config.ExpectedReturnedModel) != nil {
		selected.Close()
		return nil, "", "", ErrDenied
	}
	return &LocalModel{binding: selected, scope: selected.Scope(), revision: selected.Revision()}, selected.Revision(), selected.Descriptor().RequestedModel, nil
}
func (m *LocalModel) Close() { m.binding.Close() }
func (m *LocalModel) Next(ctx context.Context, messages []Message, tools []llms.Tool) (Reply, error) {
	chain := []llms.MessageContent{}
	for _, message := range messages {
		parts := []llms.ContentPart{}
		if message.Role == "tool" {
			parts = append(parts, llms.ToolCallResponse{ToolCallID: message.CallID, Name: message.Name, Content: message.Text})
		} else {
			if message.Text != "" || message.Reasoning != nil {
				parts = append(parts, llms.TextPartWithReasoning(message.Text, message.Reasoning))
			}
			for _, call := range message.Calls {
				parts = append(parts, llms.ToolCall{ID: call.ID, Type: "function", FunctionCall: &llms.FunctionCall{Name: call.Name, Arguments: call.Arguments}, Reasoning: call.Reasoning})
			}
		}
		role := llms.ChatMessageTypeHuman
		switch message.Role {
		case "system":
			role = llms.ChatMessageTypeSystem
		case "assistant":
			role = llms.ChatMessageTypeAI
		case "tool":
			role = llms.ChatMessageTypeTool
		}
		chain = append(chain, llms.MessageContent{Role: role, Parts: parts})
	}
	policy, e := disclosure.NewPolicy("rea_lab", true)
	if e != nil {
		return Reply{}, e
	}
	ctx = disclosure.Restrict(ctx, policy, true)
	response, e := m.binding.GeneratePrivate(ctx, m.scope, m.revision, chain, tools)
	if e != nil || response == nil || len(response.Choices) != 1 || response.Choices[0] == nil {
		return Reply{}, ErrUnavailable
	}
	choice := response.Choices[0]
	reply := Reply{Text: strings.TrimSpace(choice.Content), Reasoning: choice.Reasoning, Truncated: choice.Truncated || choice.StopReason == "length"}
	for _, call := range choice.ToolCalls {
		if call.Type != "function" || call.FunctionCall == nil {
			return Reply{}, ErrDenied
		}
		reply.Calls = append(reply.Calls, ToolCall{ID: call.ID, Name: call.FunctionCall.Name, Arguments: call.FunctionCall.Arguments, Reasoning: call.Reasoning})
	}
	return reply, nil
}
