package providers

import (
	"context"
	"sync"
	"sync/atomic"

	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/providers/pconfig"
	"pentagi/pkg/providers/provider"
	"pentagi/pkg/providers/tester/mock"
	"pentagi/pkg/templates"
	"pentagi/pkg/tools"

	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
)

type mcpRuntimeModel struct {
	*mock.Provider
	callID, name string
	called       bool
}

func (m *mcpRuntimeModel) CallWithTools(ctx context.Context, _ pconfig.ProviderOptionsType, _ []llms.MessageContent, _ []llms.Tool, _ streaming.Callback) (*llms.ContentResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if m.called {
		return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: "Controlled mock step completed"}}}, nil
	}
	m.called = true
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{ToolCalls: []llms.ToolCall{{ID: m.callID, Type: "function", FunctionCall: &llms.FunctionCall{Name: m.name, Arguments: `{"fixture_id":"synthetic-x64-001"}`}}}}}}, nil
}

// RunMCPMock uses the production performer/executor path with a local scripted
// provider. It never selects an installed provider, loads a transcript or reports
// free-form output. The executor must retain its disclosure capability.
func RunMCPMock(ctx context.Context, db database.Querier, cfg *config.Config, flowID int64, executor tools.ContextToolsExecutor, callID, modelName string) error {
	model := &mcpRuntimeModel{Provider: mock.NewProvider(provider.ProviderOpenAI, "mcp-local-mock", "gpt-5.6-sol"), callID: callID, name: modelName}
	return performMCPMock(ctx, db, cfg, flowID, executor, model)
}

func performMCPMock(ctx context.Context, db database.Querier, cfg *config.Config, flowID int64, executor tools.ContextToolsExecutor, model provider.Provider) error {
	return performMCPControlled(ctx, db, cfg, flowID, executor, model, 6)
}

func performMCPControlled(ctx context.Context, db database.Querier, cfg *config.Config, flowID int64, executor tools.ContextToolsExecutor, model provider.Provider, calls int) error {
	fp := &flowProvider{mx: &sync.RWMutex{}, Provider: model, db: db, cfg: cfg, flowID: flowID, callCounter: &atomic.Int64{}, prompter: templates.NewDefaultPrompter(), summarizerCache: newSummarizerCache(), maxGACallsLimit: calls, maxLACallsLimit: calls, buildMonitor: func() *executionMonitor { return &executionMonitor{enabled: false} }}
	return fp.performAgentChain(ctx, pconfig.OptionsTypePentester, 0, nil, nil, nil, executor, nil)
}
