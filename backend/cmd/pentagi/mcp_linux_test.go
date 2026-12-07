package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"pentagi/pkg/config"
	"pentagi/pkg/mcp"
)

func TestMCP_StartMCP_PreservesDisabledStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	deployment, err := startMCP(&config.Config{MCPConfigPath: path, MCPStateDir: path})
	if deployment != nil || err != nil {
		t.Fatalf("disabled startup = %v, %v", deployment, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disabled startup touched state: %v", err)
	}
}

func TestMCP_RunMCPState_RequiresExplicitFreshProvisioning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	var output bytes.Buffer
	if code := runMCPState([]string{"--mcp-init-state", path, "extra"}, &output); code != 2 {
		t.Fatalf("invalid arguments exit = %d", code)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid arguments created state: %v", err)
	}
	if code := runMCPState([]string{"--mcp-init-state", path}, &output); code != 0 {
		t.Fatalf("initialization exit = %d, %s", code, output.String())
	}
	registry, err := mcp.OpenDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if code := runMCPState([]string{"--mcp-init-state", path}, &output); code != 1 {
		t.Fatalf("existing state replaced: %d", code)
	}
	if bytes.Contains(output.Bytes(), []byte(path)) {
		t.Fatal("initializer output disclosed state path")
	}
}

func TestMCP_StartMCP_RejectsPrivatePathsUnderServedOrAgentRoots(t *testing.T) {
	for _, tc := range []struct {
		name, placement string
		symlink         bool
		allowed         bool
	}{
		{"served configuration", "config", false, false}, {"served state", "state", false, false}, {"agent credential", "credential", false, false}, {"symlinked state", "state", true, false}, {"dangling credential alias", "credential", true, false}, {"sibling prefix", "sibling", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			data := filepath.Join(root, "data")
			static := filepath.Join(root, "public")
			for _, dir := range []string{data, static} {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			cfg := &config.Config{MCPEnabled: true, MCPConfigPath: filepath.Join(root, "deployment.json"), MCPStateDir: filepath.Join(root, "state"), DataDir: data, StaticDir: static, TenantID: "lab"}
			token := filepath.Join(root, "missing-token")
			if tc.placement == "config" {
				cfg.MCPConfigPath = filepath.Join(static, "deployment.json")
			}
			if tc.placement == "state" {
				cfg.MCPStateDir = filepath.Join(static, "state")
			}
			if tc.placement == "credential" {
				token = filepath.Join(data, "resources", "missing-token")
			}
			registry, err := mcp.CreateDurableWorkspaceRegistry(cfg.MCPStateDir)
			if err != nil {
				t.Fatal(err)
			}
			if err := registry.Shutdown(context.Background()); err != nil {
				t.Fatal(err)
			}
			if tc.symlink && tc.placement == "state" {
				alias := filepath.Join(root, "alias")
				if err := os.Symlink(static, alias); err != nil {
					t.Fatal(err)
				}
				cfg.MCPStateDir = filepath.Join(alias, "state")
			}
			if tc.symlink && tc.placement == "credential" {
				alias := filepath.Join(root, "credential-alias")
				if err := os.Symlink(token, alias); err != nil {
					t.Fatal(err)
				}
				token = alias
			}
			if tc.placement == "sibling" {
				token = filepath.Join(data+"-private", "missing-token")
			}
			raw := fmt.Sprintf(`{"version":1,"profile":"fixed-owner-v1","servers":[{"name":"fixture","url":"https://example.invalid/mcp","token_file":%q}],"workspaces":[{"server":"fixture","tenant_id":"lab","user_id":7,"flow_id":41,"workspace_id":"workspace","instance_id":"instance","generation":1,"roles":["pentester"],"disclosure":"operator_only","approvals":[]}]}`, token)
			if err := os.WriteFile(cfg.MCPConfigPath, []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			deployment, err := startMCP(cfg)
			if deployment != nil {
				_ = deployment.Shutdown(context.Background())
			}
			if tc.allowed {
				if err != nil || deployment == nil {
					t.Fatalf("disjoint sibling rejected: %v", err)
				}
				return
			}
			if deployment != nil || !errors.Is(err, mcp.ErrInvalidDeployment) {
				t.Fatalf("private paths admitted under exposed root: %v, %v", deployment, err)
			}
		})
	}
}
