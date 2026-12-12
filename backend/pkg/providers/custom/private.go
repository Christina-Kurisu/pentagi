package custom

import (
	"context"
	"github.com/vxcontrol/langchaingo/llms"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/providers/pconfig"
	"pentagi/pkg/providers/provider"
)

// GeneratePrivate uses the owned custom transport without body-bearing telemetry; the caller must bind the model destination and conversation.
func GeneratePrivate(ctx context.Context, model provider.Provider, messages []llms.MessageContent, tools []llms.Tool) (*llms.ContentResponse, error) {
	p, ok := model.(*customProvider)
	if !ok || !disclosure.ForModel(ctx) {
		return nil, disclosure.ErrDenied
	}
	options := append([]llms.CallOption{}, p.providerConfig.GetOptionsForType(pconfig.OptionsTypeAssistant)...)
	options = append(options, llms.WithTools(tools))
	return p.llm.GenerateContent(ctx, messages, options...)
}
