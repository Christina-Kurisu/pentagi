package reaqual

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHost_StartHost_RejectsInvalidStartupAndClosesOwnedProcess(t *testing.T) {
	for _, name := range []string{"ready", "foreign endpoint", "early exit", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			node := filepath.Join(root, "node-fixture")
			body := "#!/bin/sh\nprintf '%s\\n' '{\"msg\":\"MCP transport listening\",\"url\":\"http://127.0.0.1:19001/mcp\"}' >&2\nexec sleep 60\n"
			if name == "foreign endpoint" {
				body = "#!/bin/sh\nprintf '%s\\n' '{\"msg\":\"MCP transport listening\",\"url\":\"http://203.0.113.1:19001/mcp\"}' >&2\nexec sleep 60\n"
			}
			if name == "early exit" {
				body = "#!/bin/sh\nexit 9\n"
			}
			if err := os.WriteFile(node, []byte(body), 0700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if name == "cancelled" {
				cancel()
			}
			host, err := StartHost(ctx, node, root, root)
			if host != nil {
				t.Cleanup(func() {
					cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
					defer stop()
					_ = host.Close(cleanup)
				})
			}
			if name != "ready" {
				if host != nil || err == nil || (!errors.Is(err, ErrHost) && !errors.Is(err, context.Canceled)) {
					t.Fatalf("startup=%+v, %v", host, err)
				}
				return
			}
			if err != nil || host.Endpoint() != "http://127.0.0.1:19001/mcp" || host.Exited() {
				t.Fatalf("host=%+v, %v", host, err)
			}
			cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			if err := host.Close(cleanup); err != nil || !host.Exited() {
				t.Fatalf("owned cleanup=%v exited=%v", err, host.Exited())
			}
			if err := host.Close(cleanup); err != nil {
				t.Fatalf("repeated cleanup=%v", err)
			}
		})
	}
}

func TestHost_StartIntegratedHost_RefusesRelativeConfigurationBeforeLaunch(t *testing.T) {
	root := t.TempDir()
	node := filepath.Join(root, "node-fixture")
	body := "#!/bin/sh\nprintf '%s\\n' '{\"msg\":\"MCP transport listening\",\"url\":\"http://127.0.0.1:19001/mcp\"}' >&2\nexec sleep 60\n"
	if err := os.WriteFile(node, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	host, err := StartIntegratedHost(ctx, node, root, root, "owner.json")
	if host != nil {
		t.Cleanup(func() {
			cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_ = host.Close(cleanup)
		})
	}
	if host != nil || !errors.Is(err, ErrHost) {
		t.Fatalf("relative configuration: host=%v err=%v", host, err)
	}
}
