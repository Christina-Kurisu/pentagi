package fileanalysis

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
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
	"urca/internal/ports"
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
	if session.InitializeResult().ServerInfo.Name != "dedicated-research-fixture" || session.InitializeResult().ServerInfo.Version != "1" {
		reply.Code = "provider_identity_changed"
		return reply
	}
	catalog, e := session.ListTools(ctx, nil)
	expected := domain.Object{"type": "object", "properties": domain.Object{"symbol": domain.Object{"type": "string"}}, "required": []string{"symbol"}, "additionalProperties": false}
	if e != nil || catalog.NextCursor != "" || len(catalog.Tools) != 1 || catalog.Tools[0].Name != "read_function" || !domain.Equal(catalog.Tools[0].InputSchema, expected) {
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
	for _, mode := range []string{"normal", "invalid-output", "schema-drift", "version-drift"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			version := "1"
			if mode == "version-drift" {
				version = "2"
			}
			native := mcp.NewServer(&mcp.Implementation{Name: "dedicated-research-fixture", Version: version}, nil)
			native.AddTool(&mcp.Tool{Name: "read_function", InputSchema: domain.Object{"type": "object", "properties": domain.Object{"symbol": domain.Object{"type": "string"}}, "required": []string{"symbol"}, "additionalProperties": mode == "schema-drift"}}, func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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
				if !domain.Equal(tool.InputSchema, Schema(tool.Name)) || !domain.Equal(tool.Meta["urca"], domain.Object{"profile_id": "urca-file-analysis-v1", "capability": Identity()}) {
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
			if mode == "schema-drift" || mode == "version-drift" {
				expected := "provider_schema_changed"
				if mode == "version-drift" {
					expected = "provider_identity_changed"
				}
				if op["error"] != expected || domain.Map(op, "outcomes")["execution"] != "not_started" || calls.Load() != 0 {
					t.Fatal("unqualified invocation", op["error"], calls.Load())
				}
				return
			}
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

func TestDeployment_Open_StandaloneGatewayContinuity(t *testing.T) {
	binary, gateway := os.Getenv("URCA_D1_BINARY"), os.Getenv("URCA_D1_GATEWAY")
	if binary == "" && gateway == "" {
		t.Skip("standalone executable and agentgateway required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	dir := t.TempDir()
	p := remoteFixture(t, "normal")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func(name string, raw []byte) string {
		path := filepath.Join(dir, name)
		check(os.WriteFile(path, raw, 0600))
		return path
	}
	reserve := func() net.Listener {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		check(err)
		t.Cleanup(func() { l.Close() })
		return l
	}
	d, g := reserve(), reserve()
	address, edge := d.Addr().String(), g.Addr().String()
	template, err := os.ReadFile("../../../integrations/urca/standalone/gateway.json")
	check(err)
	route := strings.NewReplacer(`"GATEWAY_PORT"`, fmt.Sprint(g.Addr().(*net.TCPAddr).Port), "DOMAIN_PORT", fmt.Sprint(d.Addr().(*net.TCPAddr).Port)).Replace(string(template))
	token := rand.Text() + rand.Text()
	args := []string{"--state", filepath.Join(dir, "state"), "--listen", address, "--token-file", write("token", []byte(token))}
	start := func(address, executable string, args ...string) func() {
		t.Helper()
		cmd := exec.CommandContext(ctx, executable, args...)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "SESSION_KEY=" + fmt.Sprintf("%x", sha256.Sum256([]byte(rand.Text())))}
		cmd.Stderr = os.Stderr
		check(cmd.Start())
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		stopped := false
		stop := func() {
			if stopped {
				return
			}
			stopped = true
			_ = cmd.Process.Signal(os.Interrupt)
			select {
			case err := <-done:
				if err != nil && executable == binary {
					t.Errorf("domain exit: %v", err)
				}
			case <-time.After(8 * time.Second):
				cmd.Process.Kill()
				t.Error("owned process shutdown timed out")
			}
		}
		t.Cleanup(stop)
		for {
			conn, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
			if err == nil {
				conn.Close()
				return stop
			}
			select {
			case e := <-done:
				stopped = true
				t.Fatalf("early exit %s: %v", executable, e)
			case <-time.After(25 * time.Millisecond):
			case <-ctx.Done():
				t.Fatal("listener startup timed out")
			}
		}
	}
	check(d.Close())
	stop := start(address, binary, append(args, "--config", write("binding.json", domain.JSON(p.config)))...)
	check(g.Close())
	stopGateway := start(edge, gateway, "-f", write("route.json", []byte(route)))
	client := &http.Client{Transport: credentialTransport{token}, Timeout: 10 * time.Second}
	ready := func(want string) {
		t.Helper()
		resp, err := client.Get("http://" + address + "/ready")
		check(err)
		defer resp.Body.Close()
		var v domain.Object
		check(json.NewDecoder(resp.Body).Decode(&v))
		if resp.StatusCode != 200 || v["history"] != "available" || v["admission"] != want || v["provider"] != "unchecked" {
			t.Fatalf("readiness %v, want %s", v, want)
		}
	}
	for _, url := range []string{"http://" + address + "/ready", "http://" + edge + "/mcp"} {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		check(err)
		if strings.HasSuffix(url, "/mcp") {
			req.Method = "POST"
			req.Body = io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","method":"tools/list","id":1}`))
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Authorization", "Bearer "+rand.Text())
		resp, err := http.DefaultClient.Do(req)
		check(err)
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("wrong credential returned %d", resp.StatusCode)
		}
	}
	connect := func() *mcp.ClientSession {
		t.Helper()
		s, err := mcp.NewClient(&mcp.Implementation{Name: "standalone-client", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: "http://" + edge + "/mcp", HTTPClient: client, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
		check(err)
		t.Cleanup(func() { s.Close() })
		list, err := s.ListTools(ctx, nil)
		check(err)
		want := map[string]bool{"artifact_inspect": true, "operation_get": true, "evidence_read": true}
		if len(list.Tools) != 3 || list.NextCursor != "" || s.InitializeResult().ServerInfo.Name != "urca-research-domain-file" || s.InitializeResult().ServerInfo.Version != "1.0.0" || s.InitializeResult().ProtocolVersion != "2025-11-25" {
			t.Fatal("unexpected discovery")
		}
		for _, tool := range list.Tools {
			if !want[tool.Name] || !domain.Equal(tool.InputSchema, Schema(tool.Name)) || !domain.Equal(tool.Meta["urca"], domain.Object{"profile_id": "urca-file-analysis-v1", "capability": Identity()}) {
				t.Fatalf("wrong tool %s", tool.Name)
			}
			delete(want, tool.Name)
		}
		return s
	}
	ready("available")
	s := connect()
	call := func(name string, req domain.Object, code string) domain.Object {
		t.Helper()
		res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: req})
		check(err)
		if code != "" {
			if !res.IsError || len(res.Content) != 1 || document([]byte(res.Content[0].(*mcp.TextContent).Text))["code"] != code {
				t.Fatalf("expected %s, got %v", code, res.Content)
			}
			return nil
		}
		if res.IsError {
			t.Fatal(res.Content[0].(*mcp.TextContent).Text)
		}
		value, err := domain.Decode(domain.JSON(res.StructuredContent))
		check(err)
		return value
	}
	req := requestFixture("standalone-a")
	req["delivery"] = domain.Object{"wait_ms": 5000}
	stale := requestFixture("standalone-stale")
	domain.Map(stale, "context")["binding_revision"] = "2"
	call("artifact_inspect", stale, "stale_context")
	if p.count("binary_session") != 0 {
		t.Fatal("provider touched before admission")
	}
	op := call("artifact_inspect", req, "")
	if op["phase"] != "terminal" || op["cleanup"] != "confirmed" || !strings.Contains(domain.Text(domain.Map(op, "result"), "pseudocode"), "return a1 ^ 0x51A1u;") || domain.Map(op, "outcomes")["retention"] != "saved" {
		t.Fatal("unexpected outcome", op["error"])
	}
	if !domain.Equal(op, call("artifact_inspect", req, "")) {
		t.Fatal("duplicate changed operation")
	}
	changed := requestFixture("standalone-a")
	domain.Map(changed, "arguments")["procedure"] = "Different"
	call("artifact_inspect", changed, "intent_conflict")
	ref := domain.Text(op, "operation_ref")
	ev := domain.Text(op, "evidence_ref")
	read := func() int {
		t.Helper()
		lookup := domain.Object{"context": req["context"], "selector": domain.Object{"operation_ref": ref}}
		if ref == "" || !domain.Equal(op, call("operation_get", lookup, "")) {
			t.Fatal("lookup changed operation")
		}
		var raw []byte
		for i := 1; i <= 2048; i++ {
			page := call("evidence_read", domain.Object{"context": req["context"], "evidence_ref": ev, "expected_sha256": strings.TrimPrefix(ev, "fe-"), "offset": len(raw), "limit": 1024}, "")
			part, err := base64.StdEncoding.DecodeString(domain.Text(page, "data_base64"))
			check(err)
			if len(part) == 0 || len(part) > 1024 || domain.Number(page, "offset", -1) != int64(len(raw)) {
				t.Fatal("bad page")
			}
			raw = append(raw, part...)
			if page["next_offset"] == nil {
				if i < 2 || fmt.Sprintf("fe-%x", sha256.Sum256(raw)) != ev || document(raw)["operation_ref"] != ref {
					t.Fatal("bad retained evidence")
				}
				return i
			}
			if domain.Number(page, "next_offset", -1) != int64(len(raw)) {
				t.Fatal("bad continuation")
			}
		}
		t.Fatal("paging did not terminate")
		return 0
	}
	pages := read()
	s.Close()
	stop()
	p.server.Close()
	stopHistory := start(address, binary, append(args, "--history-only")...)
	ready("history_only")
	s = connect()
	call("artifact_inspect", requestFixture("fresh-offline"), "history_only")
	if read() != pages {
		t.Fatal("history paging changed")
	}
	s.Close()
	stopHistory()
	stopGateway()
	if p.count("open_binary") != 1 || p.count("analyze_function") != 1 || p.count("close_binary") != 1 {
		t.Fatal("unexpected lifecycle count")
	}
	db, err := sqlite.Open(filepath.Join(dir, "state"))
	check(err)
	defer db.Close()
	check(db.Update(ctx, func(tx ports.Tx) error {
		rows, err := tx.List("file.operation")
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0]["operation_ref"] != ref {
			return fmt.Errorf("expected exactly one retained operation")
		}
		return nil
	}))
	t.Logf("D1 receipt %s", domain.JSON(domain.Object{"operations": 1, "operation": ref, "evidence": ev, "pages_per_pass": pages, "native_calls": p.names, "history": "history_only", "rejections": []string{"wrong_credential", "stale_context", "intent_conflict", "history_only"}}))
}
