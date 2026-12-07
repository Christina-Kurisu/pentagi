package mcptest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	client "pentagi/pkg/mcp"
)

func startMock(t *testing.T, options Options) *Server {
	t.Helper()
	if options.Token == "" {
		options.Token = "synthetic-test-token"
	}
	server, err := Start(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Close(ctx); err != nil {
			t.Errorf("close mock: %v", err)
		}
	})
	return server
}

func mockClient(t *testing.T, server *Server) *client.Client {
	t.Helper()
	c := newMockClient(t, server)
	if err := c.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c
}

func newMockClient(t *testing.T, server *Server) *client.Client {
	t.Helper()
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("synthetic-test-token"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := client.NewClient(client.ServerConfig{Name: "mock", URL: server.URL(), TokenFile: token,
		ConnectTimeout: 5 * time.Second, DiscoveryTimeout: 5 * time.Second, CallTimeout: 20 * time.Second,
		MaxCatalogBytes: 32768, MaxResultBytes: 32768, MaxTools: 128, MaxPages: 32})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = c.Close(ctx)
	})
	return c
}

func waitState(t *testing.T, server *Server, predicate func(Snapshot) bool) Snapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	state, err := server.Wait(ctx, predicate)
	if err != nil {
		t.Fatalf("mock state did not settle: %v, %+v", err, state)
	}
	return state
}

func waitGate(t *testing.T, gate *Gate) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := gate.WaitEntered(ctx); err != nil {
		t.Fatalf("phase gate not entered: %v", err)
	}
}

func rawRequest(t *testing.T, server *Server, method, token, session, body string) (int, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, method, server.URL(), bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("Mcp-Session-Id", session)
	r.Header.Set("MCP-Protocol-Version", "2025-11-25")
	r.Header.Set("Content-Type", "application/json")
	httpClient := &http.Client{Timeout: 5 * time.Second}
	response, err := httpClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 65536))
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, data
}

func awaitCall(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("client call did not settle")
		return nil
	}
}

func fixtureArguments() json.RawMessage { return json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`) }

func copyCorpus(t *testing.T) fstest.MapFS {
	t.Helper()
	source := fstest.MapFS{}
	err := fs.WalkDir(embedded, "testdata", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := embedded.ReadFile(path)
		if err != nil {
			return err
		}
		source[path[len("testdata/"):]] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return source
}
