package fileanalysis

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"urca/internal/adapters/sqlite"
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
	"urca/internal/domain"
	"urca/internal/providers"
)

type dedicatedProvider struct{ endpoint string }

func (p dedicatedProvider) Inspect(ctx context.Context, input Inspection) Reply {
	reply := Reply{Execution: "not_started", Cleanup: "not_applicable"}
	client := mcp.NewClient(&mcp.Implementation{Name: "dedicated-test-adapter", Version: "1"}, nil)
	session, e := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: p.endpoint, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if e != nil {
		reply.Code = "provider_unavailable"
		return reply
	}
	defer session.Close()
	if session.InitializeResult().ServerInfo.Name != "dedicated-research-fixture" {
		reply.Code = "provider_identity_changed"
		return reply
	}
	catalog, e := session.ListTools(ctx, nil)
	if e != nil || len(catalog.Tools) != 1 || catalog.Tools[0].Name != "read_function" {
		reply.Code = "provider_schema_changed"
		return reply
	}
	reply.Execution = "unknown"
	result, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "read_function", Arguments: domain.Object{"symbol": input.Procedure}})
	if e != nil {
		reply.Code = "provider_dispatch_unknown"
		return reply
	}
	reply.Execution = "completed"
	reply.Source = domain.JSON(result)
	native := document(domain.JSON(result.StructuredContent))
	reply.Facts = domain.Object{"pseudocode": native["decompilation"], "procedure": domain.Object{"name": native["function_name"]}, "relationship_coverage": domain.Object{"status": "unknown"}}
	return reply
}

func TestDeployment_Open_UsesRegisteredMCPProviderAndRetainsCanonicalHistory(t *testing.T) {
	for _, mode := range []string{"normal", "invalid-output"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			native := mcp.NewServer(&mcp.Implementation{Name: "dedicated-research-fixture", Version: "1"}, nil)
			native.AddTool(&mcp.Tool{Name: "read_function", InputSchema: domain.Object{"type": "object", "properties": domain.Object{"symbol": domain.Object{"type": "string"}}, "required": []string{"symbol"}, "additionalProperties": false}}, func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				if e := ctx.Err(); e != nil {
					return nil, e
				}
				args, e := domain.Decode(request.Params.Arguments)
				if e != nil {
					return nil, e
				}
				if args["symbol"] != "FixtureProbe" {
					return nil, fmt.Errorf("unexpected symbol")
				}
				calls.Add(1)
				var code any = "return 7;"
				if mode == "invalid-output" {
					code = true
				}
				return &mcp.CallToolResult{StructuredContent: domain.Object{"function_name": "FixtureProbe", "decompilation": code}}, nil
			})
			remote := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return native }, &mcp.StreamableHTTPOptions{JSONResponse: true}))
			defer remote.Close()
			registry, e := providers.New(providers.FunctionAdapter{ID: "dedicated-test-v1", EvidenceFormat: "dedicated-test-source-v1", CaptureKind: "SDK tool result serialization; not original HTTP bytes", Open: func(binding core.Binding, raw []byte) (functionanalysis.Provider, error) {
				var options struct {
					Endpoint string `json:"endpoint"`
					Artifact string `json:"artifact_path"`
				}
				if e := core.DecodeConfig(raw, &options); e != nil {
					return nil, e
				}
				if options.Artifact != "/samples/example.bin" {
					return nil, fmt.Errorf("unexpected artifact")
				}
				return dedicatedProvider{endpoint: options.Endpoint}, nil
			}})
			if e != nil {
				t.Fatal(e)
			}
			config := domain.Object{"profile_id": ProfileID, "owner_ref": "operator-a", "context": contextObject(configFixture().Context), "provider": domain.Object{"adapter": "dedicated-test-v1", "options": domain.Object{"endpoint": remote.URL + "/mcp", "artifact_path": "/samples/example.bin"}}}
			store, e := sqlite.Open(filepath.Join(t.TempDir(), "state"))
			if e != nil {
				t.Fatal(e)
			}
			defer store.Close()
			app, e := Open(store, domain.JSON(config), registry)
			if e != nil {
				t.Fatal(e)
			}
			defer app.Close()
			token := strings.Repeat("q", 40)
			handler, e := Handler(app, token)
			if e != nil {
				t.Fatal(e)
			}
			serving := httptest.NewServer(handler)
			defer serving.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			session, e := mcp.NewClient(&mcp.Implementation{Name: "canonical-extension-test", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: serving.URL + "/mcp", HTTPClient: &http.Client{Transport: credentialTransport{token}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
			if e != nil {
				t.Fatal(e)
			}
			defer session.Close()
			catalog, e := session.ListTools(ctx, nil)
			if e != nil || len(catalog.Tools) != 3 {
				t.Fatal(catalog, e)
			}
			for _, tool := range catalog.Tools {
				if !domain.Equal(tool.InputSchema, Schema(tool.Name)) {
					t.Fatal("changed canonical schema", tool.Name)
				}
			}
			request := requestFixture("dedicated-analysis")
			request["delivery"] = domain.Object{"wait_ms": 20000}
			result, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "artifact_inspect", Arguments: request})
			if e != nil || result.IsError {
				t.Fatal(result, e)
			}
			op := document(domain.JSON(result.StructuredContent))
			ref := domain.Text(op, "operation_ref")
			if op["phase"] != "terminal" || domain.Map(op, "outcomes")["execution"] != "completed" || domain.Map(op, "outcomes")["retention"] != "saved" {
				t.Fatal(op)
			}
			if mode == "normal" {
				if domain.Map(op, "outcomes")["semantic"] != "succeeded" || domain.Map(op, "result")["pseudocode"] != "return 7;" || domain.Map(domain.Map(op, "result"), "relationship_coverage")["status"] != "unknown" {
					t.Fatal(op)
				}
			} else if op["error"] != "provider_result_invalid" || op["result"] != nil || op["quarantined"] != true || domain.Map(op, "outcomes")["semantic"] != "failed" {
				t.Fatal(op)
			}
			duplicate, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "artifact_inspect", Arguments: request})
			if e != nil || duplicate.IsError || document(domain.JSON(duplicate.StructuredContent))["operation_ref"] != ref || calls.Load() != 1 {
				t.Fatal(duplicate, e, calls.Load())
			}
			evidence := domain.Text(op, "evidence_ref")
			read := domain.Object{"context": request["context"], "evidence_ref": evidence, "offset": 0, "limit": 16384, "expected_sha256": strings.TrimPrefix(evidence, "fe-")}
			page, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "evidence_read", Arguments: read})
			if e != nil || page.IsError {
				t.Fatal(page, e)
			}
			raw, e := base64.StdEncoding.DecodeString(domain.Text(document(domain.JSON(page.StructuredContent)), "data_base64"))
			if e != nil || domain.Digest(raw) != strings.TrimPrefix(evidence, "fe-") || document(raw)["format"] != "dedicated-test-source-v1" {
				t.Fatal(string(raw), e)
			}
			app.Close()
			restarted, e := Open(store, domain.JSON(config), registry)
			if e != nil {
				t.Fatal(e)
			}
			retained, e := restarted.Submit(ctx, "operator-a", request)
			if e != nil || retained["operation_ref"] != ref || calls.Load() != 1 {
				t.Fatal(retained, e, calls.Load())
			}
			restarted.Close()
			changed := domain.Copy(config)
			domain.Map(changed, "provider")["adapter"] = "unregistered"
			_, e = Open(store, domain.JSON(changed), registry)
			requireCode(t, e, "provider_unsupported")
			changed = domain.Copy(config)
			domain.Map(domain.Map(changed, "provider"), "options")["endpoint"] = "http://127.0.0.1:1/mcp"
			_, e = Open(store, domain.JSON(changed), registry)
			requireCode(t, e, "binding_changed")
			changed = domain.Copy(config)
			changed["profile_id"] = "unknown-profile"
			_, e = Open(store, domain.JSON(changed), registry)
			requireCode(t, e, "unsupported")
			remote.Close()
			history, e := OpenHistory(store)
			if e != nil {
				t.Fatal(e)
			}
			defer history.Close()
			retained, e = history.Get(ctx, "operator-a", domain.Object{"context": request["context"], "selector": domain.Object{"operation_ref": ref}})
			if e != nil || retained["evidence_ref"] != evidence {
				t.Fatal(retained, e)
			}
			_, e = history.Read(ctx, "operator-a", read)
			if e != nil {
				t.Fatal(e)
			}
			_, e = history.Submit(ctx, "operator-a", requestFixture("history-new"))
			requireCode(t, e, "history_only")
			if calls.Load() != 1 {
				t.Fatal("history replayed provider", calls.Load())
			}
		})
	}
}

func TestDeployment_Open_PreservesREAConfigurationFormats(t *testing.T) {
	for _, format := range []string{"flat", "explicit"} {
		t.Run(format, func(t *testing.T) {
			p := remoteFixture(t, "normal")
			registry, e := DefaultRegistry()
			if e != nil {
				t.Fatal(e)
			}
			store, e := sqlite.Open(filepath.Join(t.TempDir(), "state"))
			if e != nil {
				t.Fatal(e)
			}
			defer store.Close()
			raw := domain.JSON(p.config)
			if format == "explicit" {
				raw = domain.JSON(domain.Object{"profile_id": ProfileID, "owner_ref": p.config.Owner, "context": contextObject(p.config.Context), "provider": domain.Object{"adapter": "rea-ida-v1", "options": p.config.native()}})
			}
			app, e := Open(store, raw, registry)
			if e != nil {
				t.Fatal(e)
			}
			defer app.Close()
			op, e := app.Submit(context.Background(), "operator-a", requestFixture("configuration-format"))
			if e != nil {
				t.Fatal(e)
			}
			op = terminal(t, app, domain.Text(op, "operation_ref"))
			if domain.Map(op, "outcomes")["semantic"] != "succeeded" || p.count("analyze_function") != 1 || p.count("close_binary") != 1 {
				t.Fatal(op)
			}
			app.Close()
			if format == "flat" {
				original, e := New(store, &providerFixture{}, p.config)
				if e != nil {
					t.Fatal(e)
				}
				defer original.Close()
				retained, e := original.Submit(context.Background(), "operator-a", requestFixture("configuration-format"))
				if e != nil || retained["operation_ref"] != op["operation_ref"] || p.count("analyze_function") != 1 {
					t.Fatal(retained, e)
				}
			}
		})
	}
}

func TestDeployment_Open_RetainsReleasedBinaryJournalWithoutReplay(t *testing.T) {
	binary := os.Getenv("URCA_PREDECESSOR_FILE_BINARY")
	if binary == "" {
		t.Skip("set URCA_PREDECESSOR_FILE_BINARY to the verified prior release for binary compatibility")
	}
	p := remoteFixture(t, "normal")
	directory := t.TempDir()
	state := filepath.Join(directory, "state")
	config := filepath.Join(directory, "provider.json")
	tokenFile := filepath.Join(directory, "token")
	token := strings.Repeat("r", 40)
	for path, raw := range map[string][]byte{config: domain.JSON(p.config), tokenFile: []byte(token)} {
		if e := os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	reservation, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	address := reservation.Addr().String()
	reservation.Close()
	log, e := os.Create(filepath.Join(directory, "predecessor.log"))
	if e != nil {
		t.Fatal(e)
	}
	defer log.Close()
	command := exec.Command(binary, "--state", state, "--config", config, "--token-file", tokenFile, "--listen", address)
	command.Stdout = log
	command.Stderr = log
	if e = command.Start(); e != nil {
		t.Fatal(e)
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		_ = command.Process.Signal(os.Interrupt)
		select {
		case <-exited:
			return
		case <-time.After(5 * time.Second):
			_ = command.Process.Kill()
		}
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			t.Error("owned predecessor did not stop")
		}
	}
	t.Cleanup(stop)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for {
		connection, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
		if err == nil {
			connection.Close()
			break
		}
		select {
		case err := <-exited:
			stopped = true
			t.Fatal("predecessor exited before readiness", err)
		case <-ctx.Done():
			t.Fatal("predecessor readiness timed out")
		case <-time.After(20 * time.Millisecond):
		}
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "prior-journal-compatibility", Version: "1"}, nil)
	session, e := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: "http://" + address + "/mcp", HTTPClient: &http.Client{Transport: credentialTransport{token}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if e != nil {
		t.Fatal(e)
	}
	request := requestFixture("prior-binary-intent")
	request["delivery"] = domain.Object{"wait_ms": 20000}
	reply, e := session.CallTool(ctx, &mcp.CallToolParams{Name: "artifact_inspect", Arguments: request})
	if e != nil || reply.IsError {
		session.Close()
		t.Fatal(reply, e)
	}
	original := document(domain.JSON(reply.StructuredContent))
	session.Close()
	stop()
	if domain.Map(original, "outcomes")["semantic"] != "succeeded" || p.count("analyze_function") != 1 {
		t.Fatal(original)
	}
	store, e := sqlite.Open(state)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	registry, e := DefaultRegistry()
	if e != nil {
		t.Fatal(e)
	}
	current, e := Open(store, domain.JSON(p.config), registry)
	if e != nil {
		t.Fatal(e)
	}
	retained, e := current.Submit(ctx, "operator-a", request)
	if e != nil || !domain.Equal(retained, original) || p.count("analyze_function") != 1 {
		current.Close()
		t.Fatal("prior operation changed or replayed", retained, e)
	}
	current.Close()
	p.server.Close()
	history, e := OpenHistory(store)
	if e != nil {
		t.Fatal(e)
	}
	defer history.Close()
	evidence := domain.Text(original, "evidence_ref")
	read := domain.Object{"context": request["context"], "evidence_ref": evidence, "offset": 0, "limit": 16384, "expected_sha256": strings.TrimPrefix(evidence, "fe-")}
	var raw []byte
	for page := 0; page < 256; page++ {
		part, e := history.Read(ctx, "operator-a", read)
		if e != nil {
			t.Fatal(e)
		}
		data, e := base64.StdEncoding.DecodeString(domain.Text(part, "data_base64"))
		if e != nil {
			t.Fatal(e)
		}
		raw = append(raw, data...)
		if part["next_offset"] == nil {
			break
		}
		read["offset"] = part["next_offset"]
	}
	if domain.Digest(raw) != strings.TrimPrefix(evidence, "fe-") || document(raw)["format"] != "urca-rea-file-source-v1" {
		t.Fatal("prior evidence changed")
	}
}
