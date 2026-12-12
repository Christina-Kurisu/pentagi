package urca

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestClient_Observe_ChecksCanonicalIdentityAndPreservesOperation(t *testing.T) {
	for _, mode := range []string{"normal", "changed schema", "changed metadata", "missing tool", "wrong context", "failure"} {
		t.Run(mode, func(t *testing.T) {
			raw, e := os.ReadFile("testdata/catalog.json")
			if e != nil {
				t.Fatal(e)
			}
			var envelope struct {
				Result sdk.ListToolsResult `json:"result"`
			}
			if e = json.Unmarshal(raw, &envelope); e != nil {
				t.Fatal(e)
			}
			if mode == "changed schema" {
				envelope.Result.Tools[0].InputSchema = Object{"type": "object"}
			}
			if mode == "changed metadata" {
				envelope.Result.Tools[0].Meta["urca"].(map[string]any)["profile_id"] = "changed"
			}
			if mode == "missing tool" {
				envelope.Result.Tools = envelope.Result.Tools[:4]
			}
			var dispatch atomic.Int32
			server := sdk.NewServer(&sdk.Implementation{Name: "urca-research-domain", Version: "0.1.0"}, nil)
			for _, tool := range envelope.Result.Tools {
				server.AddTool(tool, func(ctx context.Context, request *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
					dispatch.Add(1)
					var args Object
					json.Unmarshal(request.Params.Arguments, &args)
					step := Step{Key: text(args, "client_operation_key"), Tool: request.Params.Name}
					op := known(step)
					op["context"] = Object{"project_ref": "project-a"}
					op["project_ref"] = "project-a"
					op["capability"] = Object{"alias": step.Tool}
					if mode == "wrong context" {
						op["context"] = Object{"project_ref": "other"}
					}
					if mode == "failure" {
						return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: `{"code":"not_authorized","retryable":false}`}}}, nil
					}
					return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(encode(op))}}, StructuredContent: op}, nil
				})
			}
			selected := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{JSONResponse: true})
			httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") == "" {
					t.Error("missing authorization")
				}
				selected.ServeHTTP(w, r)
			}))
			defer httpServer.Close()
			key, e := rsa.GenerateKey(rand.Reader, 2048)
			if e != nil {
				t.Fatal(e)
			}
			b := &Binding{Config: Config{Gateway: httpServer.URL + "/mcp", Claims: Object{"scope": Object{"project_ref": "project-a", "live": Object{"context": Object{"project_ref": "project-a"}}}}}, Key: key}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			value, e := NewClient(b).Observe(ctx, Step{Key: "stable-key", Tool: "runtime_status_observe"})
			if mode == "normal" {
				if e != nil || value["evidence_ref"] != "evidence-42" || dispatch.Load() != 1 {
					t.Fatalf("failed canonical observation: %v %+v", e, value)
				}
			} else {
				if e == nil {
					t.Fatal("changed profile accepted")
				}
				if mode == "failure" && e.Error() != "urca_domain_not_authorized" {
					t.Fatalf("typed failure lost: %v", e)
				}
				if mode != "failure" && !errors.Is(e, ErrDenied) {
					t.Fatalf("wrong error: %v", e)
				}
				if (mode == "changed schema" || mode == "changed metadata" || mode == "missing tool") && dispatch.Load() != 0 {
					t.Fatal("unapproved catalog dispatched")
				}
			}
		})
	}
}
