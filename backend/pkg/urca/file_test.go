package urca

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func selectedFile() *FileSelection {
	return &FileSelection{Profile: fileProfile, DomainOwner: "selected-operator", Context: Object{"project_ref": "project-a", "artifact_ref": "fixture-a", "environment_ref": "vm-a", "provider_binding_ref": "binding-a", "binding_revision": "1"}, ArtifactLabel: "owned-fixture.exe", ProviderLabel: "REA / headless IDA", Procedure: "FixtureProbe"}
}

func TestFile_HistoryConfig_SealsPrivateStaticBindingAndCredential(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if e := os.Mkdir(state, 0700); e != nil {
		t.Fatal(e)
	}
	model := filepath.Join(root, "model.json")
	token := filepath.Join(root, "token")
	path := filepath.Join(root, "host.json")
	if e := os.WriteFile(model, []byte(`{}`), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(token, []byte(strings.Repeat("s", 40)), 0600); e != nil {
		t.Fatal(e)
	}
	c := Config{Version: 2, Role: "assistant", Owner: Owner{Tenant: "test", User: 7, Flow: 41}, StateDirectory: state, ModelBindingFile: model, AllowModelResults: true, Gateway: "http://127.0.0.1:18750/mcp", ExpectedReturnedModel: "served-model", File: selectedFile()}
	c.File.CredentialFile = token
	for _, mode := range []string{"normal", "wrong profile", "live context", "model permission", "remote endpoint", "unknown field", "public credential", "role", "version", "served credential"} {
		t.Run(mode, func(t *testing.T) {
			value := objectJSON(encode(c))
			f := object(value["file_analysis"])
			switch mode {
			case "wrong profile":
				f["profile_id"] = "urca-u2-first-representation-v1"
			case "live context":
				object(f["context"])["process_id"] = "42"
			case "model permission":
				value["allow_model_results"] = false
			case "remote endpoint":
				value["gateway"] = "http://unapproved:18750/mcp"
			case "unknown field":
				f["endpoint"] = "forged"
			case "role":
				value["role"] = "pentester"
			case "version":
				value["version"] = 1
			}
			if e := os.WriteFile(path, encode(value), 0600); e != nil {
				t.Fatal(e)
			}
			if e := os.Chmod(token, 0600); e != nil {
				t.Fatal(e)
			}
			if mode == "public credential" {
				if e := os.Chmod(token, 0644); e != nil {
					t.Fatal(e)
				}
			}
			roots := []string{}
			if mode == "served credential" {
				roots = []string{root}
			}
			got, e := HistoryConfig(path, roots...)
			if mode != "normal" {
				if !errors.Is(e, ErrDenied) {
					t.Fatal(got, e)
				}
				return
			}
			if e != nil || got.File.ArtifactLabel != "owned-fixture.exe" || len(got.File.Context) != 5 {
				t.Fatal(got, e)
			}
			_, _, snapshots, e := readConfig(path)
			if e != nil || snapshots[token] == "" {
				t.Fatal(e)
			}
			b := &Binding{Config: got, snapshots: snapshots}
			signed, e := b.Token()
			if e != nil || signed != strings.Repeat("s", 40) {
				t.Fatal(e)
			}
			if e = os.WriteFile(token, []byte(strings.Repeat("t", 40)), 0600); e != nil {
				t.Fatal(e)
			}
			if e = b.Check(context.Background()); !errors.Is(e, ErrDenied) {
				t.Fatal("changed credential accepted", e)
			}
			if e = os.WriteFile(token, []byte(strings.Repeat("s", 40)), 0600); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func objectJSON(raw []byte) Object { var v Object; _ = json.Unmarshal(raw, &v); return v }

func TestFile_Client_PinsCanonicalCatalogScopeAndStaticArguments(t *testing.T) {
	for _, mode := range []string{"normal", "schema", "profile", "missing", "owner", "context", "capability", "server"} {
		t.Run(mode, func(t *testing.T) {
			f := selectedFile()
			token := filepath.Join(t.TempDir(), "token")
			os.WriteFile(token, []byte(strings.Repeat("a", 40)), 0600)
			f.CredentialFile = token
			name := "urca-research-domain-file"
			if mode == "server" {
				name = "other"
			}
			server := sdk.NewServer(&sdk.Implementation{Name: name, Version: "1.0.0"}, nil)
			raw, _ := contracts.ReadFile("contracts/file-profile.json")
			schemas := object(objectJSON(raw)["tool_schemas"])
			var calls atomic.Int32
			for alias, schema := range schemas {
				if mode == "missing" && alias == "evidence_read" {
					continue
				}
				if mode == "schema" && alias == "artifact_inspect" {
					schema = Object{"type": "object"}
				}
				profile := fileProfile
				if mode == "profile" {
					profile = "other"
				}
				server.AddTool(&sdk.Tool{Name: alias, InputSchema: schema, Meta: sdk.Meta{"urca": Object{"profile_id": profile, "capability": fileIdentity()}}}, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
					if e := ctx.Err(); e != nil {
						return nil, e
					}
					calls.Add(1)
					var args Object
					json.Unmarshal(req.Params.Arguments, &args)
					if req.Params.Name == "artifact_inspect" && (object(args["arguments"])["procedure"] != "FixtureProbe" || args["intent_codec"] != "urca-file-intent-v1" || args["profile_id"] != "urca-file-analysis-v1") {
						t.Error(args)
					}
					key := text(args, "client_operation_key")
					if key == "" {
						key = text(object(args["selector"]), "client_operation_key")
					}
					op := Object{"profile_id": fileProfile, "owner_ref": f.DomainOwner, "operation_ref": "fo-known", "evidence_ref": "fe-known", "client_operation_key": key, "capability": fileIdentity(), "context": f.Context, "phase": "terminal", "result": Object{"pseudocode": "return a1 ^ 0x51A1u;"}}
					switch mode {
					case "owner":
						op["owner_ref"] = "foreign"
					case "context":
						op["context"] = Object{"artifact_ref": "foreign"}
					case "capability":
						op["capability"] = Object{"alias": "runtime_status_observe"}
					}
					return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(encode(op))}}, StructuredContent: op}, nil
				})
			}
			handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{JSONResponse: true})
			httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 40) {
					t.Error("credential not passed")
				}
				handler.ServeHTTP(w, r)
			}))
			defer httpServer.Close()
			client := NewClient(&Binding{Config: Config{File: f, Gateway: httpServer.URL + "/mcp"}})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			step := Step{Tool: "artifact_inspect", Key: "persisted-file-key"}
			op, e := client.Observe(ctx, step)
			if mode == "normal" {
				if e != nil || op["evidence_ref"] != "fe-known" {
					t.Fatal(op, e)
				}
				op, e = client.Lookup(ctx, step)
				if e != nil || op["operation_ref"] != "fo-known" || calls.Load() != 2 {
					t.Fatal(op, e, calls.Load())
				}
			} else if !errors.Is(e, ErrDenied) {
				t.Fatal(op, e)
			}
			if mode == "schema" || mode == "profile" || mode == "missing" || mode == "server" {
				if calls.Load() != 0 {
					t.Fatal("unapproved catalog dispatched", calls.Load())
				}
			}
		})
	}
}

func TestFile_Runtime_UsesRetainedAnalysisAndRequiresRealCitations(t *testing.T) {
	for _, mode := range []string{"retained followup", "reanalysis refused", "missing citation", "forged arguments", "multiple analysis calls"} {
		t.Run(mode, func(t *testing.T) {
			r, m, g, c := runtimeFixture(t)
			r.Binding.Config.File = selectedFile()
			m.fileTools = true
			g.run = func(ctx context.Context, s Step) (Object, error) {
				if e := ctx.Err(); e != nil {
					return nil, e
				}
				op := known(s)
				op["result"] = Object{"pseudocode": "return a1 ^ 0x51A1u;", "relationship_coverage": Object{"status": "unknown"}}
				return op, nil
			}
			m.run = func(ctx context.Context, messages []Message, n int) (Reply, error) {
				if e := ctx.Err(); e != nil {
					return Reply{}, e
				}
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) < 400*time.Second {
					t.Error("file turn budget does not cover its provider and two model rounds")
				}
				if !strings.Contains(messages[0].Text, "owned-fixture.exe") || strings.Contains(messages[0].Text, "0x51A1") {
					t.Error("prompt must select artifact without inventing source facts")
				}
				if n == 1 {
					args := "{}"
					if mode == "forged arguments" {
						args = `{"path":"C:\\other.exe"}`
					}
					reply := Reply{Calls: []ToolCall{{ID: "file-call", Name: "artifact_inspect", Arguments: args}}}
					if mode == "multiple analysis calls" {
						reply.Calls = append(reply.Calls, ToolCall{ID: "another-file-call", Name: "artifact_inspect", Arguments: "{}"})
					}
					return reply, nil
				}
				if mode == "reanalysis refused" && n == 3 {
					return Reply{Calls: []ToolCall{{ID: "repeat-call", Name: "artifact_inspect", Arguments: "{}"}}}, nil
				}
				if mode == "missing citation" {
					return Reply{Text: "It XORs with 0x51A1."}, nil
				}
				if n >= 2 {
					found := false
					for _, msg := range messages {
						if msg.Role == "tool" && strings.Contains(msg.Text, "return a1 ^ 0x51A1u;") {
							found = true
						}
					}
					if !found {
						t.Error("known source missing from continuation")
					}
				}
				return Reply{Text: "Returns argument XOR 0x51A1; coverage unknown. operation-42 evidence-42"}, nil
			}
			c.Profile = fileProfile
			c.Artifact = "owned-fixture.exe"
			_, e := r.Submit(context.Background(), c.Owner, c.ID, Submit{Key: "file-turn-key", ExpectedRevision: c.Revision, Message: "Analyze the selected function"})
			if e != nil {
				t.Fatal(e)
			}
			done := waitTurn(t, r, c)
			if mode == "forged arguments" || mode == "multiple analysis calls" {
				if done.Turns[0].State != "failed" || g.calls != 0 {
					t.Fatal(done)
				}
				return
			}
			if g.calls != 1 {
				t.Fatal(g.calls)
			}
			if mode == "missing citation" {
				if done.Turns[0].State != "failed" || done.Turns[0].Steps[0].Operation["evidence_ref"] != "evidence-42" {
					t.Fatal(done)
				}
				return
			}
			if done.Turns[0].State != "completed" {
				t.Fatal(done)
			}
			if len(r.tools(done)) != 0 {
				t.Fatal("retained conversation still offered execution")
			}
			_, e = r.Submit(context.Background(), c.Owner, c.ID, Submit{Key: "file-follow-up", ExpectedRevision: done.Revision, Message: "Explain only the retained result"})
			if e != nil {
				t.Fatal(e)
			}
			done = waitTurn(t, r, c)
			if g.calls != 1 || len(done.Turns[1].Steps) != 0 {
				t.Fatal("followup repeated analysis", done)
			}
			want := "completed"
			if mode == "reanalysis refused" {
				want = "failed"
			}
			if done.Turns[1].State != want {
				t.Fatal(done)
			}
		})
	}
}
