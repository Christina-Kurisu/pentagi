package tools

import (
	"context"
	"encoding/json"
	"errors"
	"maps"

	"pentagi/pkg/database"
	"pentagi/pkg/mcp"
	"pentagi/pkg/mcp/disclosure"

	"github.com/vxcontrol/langchaingo/llms"
)

var ErrMCPPreview = errors.New("MCP executor preview configuration refused")

// MCPPreviewConfig is trusted constructor input. Construction performs no
// connection/discovery; execution requires an explicit mounted qualification profile.
type MCPPreviewConfig struct {
	Deployment *mcp.Deployment
	Server     string
	Caller     mcp.WorkspaceCaller
	// MockExecution enables only the loopback synthetic fixture path.
	MockExecution bool
	LabExecution  bool
	ShareResults  bool
	// OperatorResult is a trusted in-memory destination; it must honor the context.
	OperatorResult func(context.Context, json.RawMessage) error
}

type MCPPreviewExecutor interface {
	ContextToolsExecutor
	GetToolType(string) ToolType
	MCPTools() []MCPToolMetadata
}

type MCPToolMetadata struct {
	Server, RawName, ModelName, ContractSHA256, CatalogRevision string
	PolicyRevision, InstanceGeneration                          uint64
}

const mcpPreviewBlocked = `{"status":"blocked","outcome":"not_dispatched","reason":"mcp_execution_not_enabled"}`

func (fte *flowToolsExecutor) prepareMCPPreview(ce *customExecutor, cfg *MCPPreviewConfig) (*customExecutor, error) {
	if cfg == nil {
		return ce, nil
	}
	caller := cfg.Caller
	if fte.cfg == nil || cfg.Deployment == nil || caller.Principal.TenantID != fte.cfg.TenantID || caller.Principal.UserID != fte.userID || caller.FlowID != fte.flowID || caller.Principal.AgentRole != string(database.MsgchainTypePentester) {
		return nil, ErrMCPPreview
	}
	inventory, err := cfg.Deployment.ApprovedTools(cfg.Server, caller)
	if err != nil {
		return nil, err
	}
	policy, err := disclosure.NewPolicy(inventory.DisclosureProfile, cfg.ShareResults)
	if err != nil || cfg.MockExecution && cfg.LabExecution || cfg.LabExecution && inventory.DisclosureProfile != mcp.REALabProfile || cfg.MockExecution && inventory.DisclosureProfile == mcp.REALabProfile || cfg.ShareResults && !cfg.MockExecution && !cfg.LabExecution {
		return nil, disclosure.ErrDenied
	}
	definitions := append([]llms.FunctionDefinition(nil), ce.definitions...)
	handlers := maps.Clone(ce.handlers)
	if handlers == nil {
		handlers = make(map[string]ExecutorHandler)
	}
	metadata := make(map[string]MCPToolMetadata, len(inventory.Tools))
	for _, tool := range inventory.Tools {
		if _, exists := registryDefinitions[tool.ModelName]; exists {
			return nil, ErrMCPPreview
		}
		if _, exists := toolsTypeMapping[tool.ModelName]; exists {
			return nil, ErrMCPPreview
		}
		if _, exists := fte.definitions[tool.ModelName]; exists {
			return nil, ErrMCPPreview
		}
		if _, exists := fte.handlers[tool.ModelName]; exists {
			return nil, ErrMCPPreview
		}
		if _, exists := handlers[tool.ModelName]; exists {
			return nil, ErrMCPPreview
		}
		for _, definition := range definitions {
			if definition.Name == tool.ModelName {
				return nil, ErrMCPPreview
			}
		}
		definitions = append(definitions, llms.FunctionDefinition{Name: tool.ModelName, Description: tool.Description, Parameters: append(json.RawMessage(nil), tool.ProviderSchema...)})
		handlers[tool.ModelName] = func(context.Context, string, json.RawMessage) (string, error) { return mcpPreviewBlocked, nil }
		metadata[tool.ModelName] = MCPToolMetadata{Server: inventory.Server, RawName: tool.RawName, ModelName: tool.ModelName, ContractSHA256: tool.ContractSHA256, CatalogRevision: inventory.CatalogRevision, PolicyRevision: inventory.PolicyRevision, InstanceGeneration: inventory.InstanceGeneration}
	}
	ce.definitions, ce.handlers, ce.mcpTools = definitions, handlers, metadata
	owned := *cfg
	ce.mcpConfig = &owned
	ce.mcpPolicy = policy
	return ce, nil
}

// MCP classification is local to registered descriptors. Native classification
// uses the static registry; name prefixes never grant MCP classification.
func (ce *customExecutor) GetToolType(name string) ToolType {
	if _, exists := ce.mcpTools[name]; exists {
		return MCPToolType
	}
	return GetToolType(name)
}

func (ce *customExecutor) MCPTools() []MCPToolMetadata {
	result := make([]MCPToolMetadata, 0, len(ce.mcpTools))
	for _, definition := range ce.definitions {
		if metadata, exists := ce.mcpTools[definition.Name]; exists {
			result = append(result, metadata)
		}
	}
	return result
}

func (ce *customExecutor) MCPDisclosure() (disclosure.Policy, bool) {
	return ce.mcpPolicy, ce.mcpConfig != nil
}
