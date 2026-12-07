package main

import (
	"context"
	"fmt"
	"io"
	"pentagi/pkg/config"
	"pentagi/pkg/mcp"
)

func startMCP(cfg *config.Config) (*mcp.Deployment, error) {
	return mcp.OpenDeployment(cfg.MCPEnabled, cfg.MCPConfigPath, cfg.MCPStateDir, cfg.TenantID, cfg.DataDir, cfg.StaticDir)
}

func runMCPState(args []string, output io.Writer) int {
	if len(args) != 2 || args[0] != "--mcp-init-state" {
		return 2
	}
	registry, err := mcp.CreateDurableWorkspaceRegistry(args[1])
	if err != nil {
		fmt.Fprintln(output, "MCP state initialization refused")
		return 1
	}
	if registry.Shutdown(context.Background()) != nil {
		fmt.Fprintln(output, "MCP state initialization unconfirmed")
		return 1
	}
	fmt.Fprintln(output, "Initialized private MCP state; keep this directory across restarts")
	return 0
}
