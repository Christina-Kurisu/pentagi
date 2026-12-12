package urca

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/vxcontrol/langchaingo/llms"
)

type explanationDouble struct {
	calls  int
	reply  Reply
	err    error
	cancel context.CancelFunc
}

func (d *explanationDouble) Next(ctx context.Context, msg []Message, tools []llms.Tool) (Reply, error) {
	if ctx.Err() != nil {
		return Reply{}, ctx.Err()
	}
	d.calls++
	if len(tools) != 0 || len(msg) != 2 || len(msg[1].Text) > 8192 || !strings.Contains(msg[1].Text, "Fixture observation") || strings.Contains(msg[1].Text, "private-source") {
		return Reply{}, ErrDenied
	}
	if d.cancel != nil {
		d.cancel()
		return Reply{}, ctx.Err()
	}
	return d.reply, d.err
}

func TestAssisted_Assist_StopsAtOneHistoricalAnswer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Second)
	defer cancel()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, raw []byte) string {
		path := filepath.Join(dir, name)
		if e := os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	owner := Owner{"fixture", 7, 41}
	f := &FileSelection{Profile: "urca-file-analysis-v1", DomainOwner: "selected-operator", Context: Object{"project_ref": "project-a", "artifact_ref": "fixture-a", "environment_ref": "vm-a", "provider_binding_ref": "binding-a", "binding_revision": "1"}, ArtifactLabel: "fixture", ProviderLabel: "local", Procedure: "FixtureProbe", CredentialFile: write("token", []byte(strings.Repeat("q", 40)))}
	source := []byte("private-source")
	facts := Object{"pseudocode": "Fixture observation", "limitations": []string{"Synthetic only"}}
	wide := os.Getenv("URCA_D7_WIDE") == "1" && os.Getenv("URCA_D7_PROBE_DIR") != ""
	if wide {
		facts["pseudocode"] = "Fixture observation. " + strings.Repeat("Archived sample. ", 18800)
	}
	raw := encode(Object{"operation_ref": "fo-known", "context": f.Context, "provider_binding": f.Context, "facts": facts, "source_base64": source, "source_bytes": len(source), "source_sha256": fmt.Sprintf("%x", sha256.Sum256(source))})
	hash := fmt.Sprintf("%x", sha256.Sum256(raw))
	evidence := "fe-" + hash
	var inspections atomic.Int32
	var key atomic.Value
	server := sdk.NewServer(&sdk.Implementation{Name: "urca-research-domain-file", Version: "1.0.0"}, nil)
	catalog, e := contracts.ReadFile("contracts/file-profile.json")
	if e != nil {
		t.Fatal(e)
	}
	var profile Object
	if e = json.Unmarshal(catalog, &profile); e != nil {
		t.Fatal(e)
	}
	for alias, schema := range object(profile["tool_schemas"]) {
		server.AddTool(&sdk.Tool{Name: alias, InputSchema: schema, Meta: sdk.Meta{"urca": Object{"profile_id": "urca-file-analysis-v1", "capability": fileIdentity()}}}, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			var args Object
			if e := json.Unmarshal(req.Params.Arguments, &args); e != nil {
				return nil, e
			}
			if req.Params.Name == "artifact_inspect" {
				inspections.Add(1)
				key.Store(args["client_operation_key"])
			}
			out := Object{"profile_id": "urca-file-analysis-v1", "owner_ref": f.DomainOwner, "operation_ref": "fo-known", "evidence_ref": evidence, "client_operation_key": key.Load(), "capability": fileIdentity(), "context": f.Context, "phase": "terminal", "intent_sha256": "fixture", "outcomes": Object{"retention": "saved"}, "result": facts}
			if wide {
				delete(out, "result")
			}
			if req.Params.Name == "evidence_read" {
				offset := int(args["offset"].(float64))
				end := min(offset+16384, len(raw))
				out = Object{"sha256": hash, "evidence_ref": evidence, "offset": offset, "total_bytes": len(raw), "data_base64": raw[offset:end]}
				if end < len(raw) {
					out["next_offset"] = end
				}
			}
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(encode(out))}}, StructuredContent: out}, nil
		})
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{JSONResponse: true}))
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"history":"available","admission":"available","provider":"unchecked"}`)
	})
	host := httptest.NewServer(mux)
	defer host.Close()
	cfg := Config{Version: 2, Role: "assistant", Owner: owner, StateDirectory: dir, Gateway: host.URL + "/mcp", File: f, ModelBindingFile: write("model", encode(Object{"max_output_tokens": 768, "version": 1, "owner": Object{"tenant_id": "fixture", "user_id": 7, "flow_id": 41, "provider": "custom"}, "credential_file": write("credential", []byte("synthetic")), "qualification_file": write("proof", []byte("{}"))})), ExpectedReturnedModel: "local", AllowModelResults: true}
	live := os.Getenv("URCA_D7_PROBE_DIR")
	if live != "" {
		cfg.ExpectedReturnedModel = "urca-q4"
		cfg.ModelBindingFile = write("live-model", encode(Object{"max_output_tokens": 768, "version": 1, "owner": Object{"tenant_id": "fixture", "user_id": 7, "flow_id": 41, "provider": "custom"}, "credential_file": filepath.Join(live, "key"), "qualification_file": filepath.Join(live, "proof"), "endpoint": "http://127.0.0.1:18757/v1", "model": "urca-q4", "preserve_reasoning": true, "timeout_seconds": 60}))
	}
	if wide {
		cfg.ExpectedReturnedModel = "qwen-reasoning"
		cfg.ModelBindingFile = write("wide-model", encode(Object{"max_output_tokens": 4096, "version": 1, "owner": Object{"tenant_id": "fixture", "user_id": 7, "flow_id": 41, "provider": "custom"}, "credential_file": filepath.Join(live, "key"), "qualification_file": filepath.Join(live, "proof"), "endpoint": "http://127.0.0.1:8080/v1", "model": "qwen-reasoning", "preserve_reasoning": true, "timeout_seconds": 240}))
	}
	path := write("assist", encode(cfg))
	manual := ManualConfig{Version: 3, Role: "manual", Owner: owner, StateDirectory: dir, Gateway: cfg.Gateway, Readiness: host.URL + "/ready", File: f, AssistanceFile: path}
	if wide {
		manual.Workstation = &WorkstationBudget{Context: 65536, Input: 16384, Maximum: 57344, Output: 4096, Timeout: 240}
	}
	allow := func(c context.Context, _ Owner) error { return c.Err() }
	m, e := OpenManual(ctx, write("manual", encode(manual)), owner.Tenant, allow, allow)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	actual := m.assistance
	m.assistance = &assistance{pins: actual.pins}
	m.assistance.count = func(ctx context.Context, _ []byte) (int, error) { return 3328, ctx.Err() }
	double := &explanationDouble{}
	opened := 0
	m.assistance.open = func(ctx context.Context) (Model, func(), error) { opened++; return double, func() {}, ctx.Err() }
	review, e := m.Review(ctx, owner)
	if e != nil || review.Assistance != "configured" {
		t.Fatal(review, e)
	}
	id, e := m.Run(ctx, owner, review.Review)
	if e != nil {
		t.Fatal(e)
	}
	record, e := m.Lookup(ctx, owner, id)
	if e != nil || record.Ref.Evidence != evidence || opened != 0 || inspections.Load() != 1 {
		t.Fatal(record, e)
	}
	input := AssistRequest{Mode: "ask", Question: "What was observed?", Run: id, Scope: record.Ref.Scope, Operation: "fo-known", Evidence: evidence}
	if live != "" {
		m.assistance = actual
		counter := actual.count
		checkedBusy := false
		actual.count = func(ctx context.Context, b []byte) (int, error) {
			if !checkedBusy {
				checkedBusy = true
				second := &Manual{project: m.project, client: m.client, ready: m.ready, assistance: &assistance{budget: actual.budget, pins: actual.pins, open: actual.open, count: counter}}
				done := make(chan error, 1)
				go func() { _, err := second.Assist(ctx, owner, input); done <- err }()
				select {
				case err := <-done:
					if !errors.Is(err, ErrConflict) {
						t.Fatal("overlap", err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("overlap stalled")
				}
				t.Log("overlap rejected before second generation")
			}
			n, e := counter(ctx, b)
			t.Log("rendered tokens", n)
			return n, e
		}
		if wide {
			checkedCount := actual.count
			request, stop := context.WithCancel(ctx)
			defer stop()
			started := make(chan struct{})
			actual.count = func(ctx context.Context, b []byte) (int, error) {
				n, e := counter(ctx, b)
				if n > 0 && n <= 16384 {
					select {
					case <-started:
					default:
						close(started)
					}
				}
				return n, e
			}
			cancelled := make(chan error, 1)
			go func() { _, err := m.Assist(request, owner, input); cancelled <- err }()
			select {
			case <-started:
			case <-time.After(30 * time.Second):
				t.Fatal("count stalled")
			}
			slot := func() bool {
				client := http.Client{Timeout: 2 * time.Second}
				response, err := client.Get("http://127.0.0.1:8080/slots")
				if err != nil {
					t.Fatal(err)
				}
				defer response.Body.Close()
				var slots []struct {
					Busy bool `json:"is_processing"`
				}
				if json.NewDecoder(response.Body).Decode(&slots) != nil || len(slots) != 1 {
					t.Fatal("slot unavailable")
				}
				return slots[0].Busy
			}
			deadline := time.Now().Add(10 * time.Second)
			for !slot() {
				if time.Now().After(deadline) {
					t.Fatal("no active generation")
				}
				time.Sleep(100 * time.Millisecond)
			}
			then := time.Now()
			stop()
			select {
			case err := <-cancelled:
				if !errors.Is(err, ErrUnavailable) {
					t.Fatal("cancel response", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("cancel stalled")
			}
			for slot() {
				if time.Since(then) > 30*time.Second {
					t.Fatal("slot not released")
				}
				time.Sleep(100 * time.Millisecond)
			}
			t.Log("cancel to idle", time.Since(then))
			actual.count = checkedCount
			if recovered, err := m.Lookup(ctx, owner, id); err != nil || recovered.Ref != record.Ref || inspections.Load() != 1 {
				t.Fatal("post-cancel recovery", err)
			}
			for _, extended := range []bool{false, true} {
				input.Question = "Quote only the first two words of the observation. Preserve capitalization."
				input.Extended = extended
				start := time.Now()
				answer, err := m.Assist(ctx, owner, input)
				t.Log("extended", extended, "elapsed", time.Since(start), "tokens", answer.InputTokens, "partial", answer.Partial, "cited", answer.Citation == evidence, "error", err)
				if err != nil || answer.Citation != evidence || !strings.Contains(answer.Answer, "Fixture observation") || answer.Partial == extended || answer.InputTokens <= 0 || answer.InputTokens > 57344 || (answer.InputTokens > 16384) != extended || inspections.Load() != 1 {
					t.Fatal("wide context failed")
				}
			}
			return
		}
		for _, q := range []string{"Quote the observation exactly.", strings.Repeat("Use the historical record only. ", 26) + "Quote the observation exactly.", "Quote the observation exactly."} {
			input.Question = q
			start := time.Now()
			answer, err := m.Assist(ctx, owner, input)
			t.Log("duration", time.Since(start), "answer", answer.Answer, "citation matched", answer.Citation == evidence, "error", err)
			if err != nil || answer.Citation != evidence || !strings.Contains(answer.Answer, "Fixture observation") || inspections.Load() != 1 {
				t.Error("live answer did not qualify")
			}
		}
		return
	}
	input.Extended = true
	if _, err := m.Assist(ctx, owner, input); !errors.Is(err, ErrDenied) || opened != 0 {
		t.Fatal("unconfigured extension", err)
	}
	input.Extended = false
	m.assistance.count = func(ctx context.Context, _ []byte) (int, error) { return 3329, ctx.Err() }
	if result, err := m.Assist(ctx, owner, input); err != nil || result.Citation != "" || double.calls != 0 || opened != 1 {
		t.Fatal("over budget", result, err)
	}
	opened = 0
	m.assistance.count = func(ctx context.Context, _ []byte) (int, error) { return 3328, ctx.Err() }
	workstation.Lock()
	_, busy := m.Assist(ctx, owner, input)
	v, viewErr := m.View(ctx, owner, 0)
	workstation.Unlock()
	if !errors.Is(busy, ErrConflict) || viewErr != nil || v.CanRun || v.Admission != "resource_busy" || opened != 0 {
		t.Fatal("busy", busy, v, viewErr)
	}
	good := Reply{Text: `{"answer":"Historical fixture","citation":"` + evidence + `","suggest_review":true}`}
	for _, tc := range []struct {
		name          string
		reply         Reply
		failure, want error
	}{
		{"cited proposal", good, nil, nil},
		{"incomplete", Reply{Text: `{"answer":"","citation":""}`}, nil, nil},
		{"fabrication", Reply{Text: `{"answer":"claim","citation":"fe-invented"}`}, nil, ErrDenied},
		{"embedded citation", Reply{Text: strings.Replace(good.Text, "Historical", "[2]", 1)}, nil, ErrDenied},
		{"unexpected action", Reply{Text: good.Text, Calls: []ToolCall{{Name: "artifact_inspect"}}}, nil, ErrDenied},
		{"truncation", Reply{Text: good.Text, Truncated: true}, nil, ErrDenied},
		{"extra arguments", Reply{Text: strings.Replace(good.Text, "{", `{"endpoint":"bad",`, 1)}, nil, ErrDenied},
		{"timeout", Reply{}, context.DeadlineExceeded, ErrUnavailable},
		{"cancel", Reply{}, nil, ErrUnavailable},
		{"outage", Reply{}, ErrUnavailable, ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request, stop := context.WithCancel(ctx)
			defer stop()
			double.reply, double.err, double.cancel = tc.reply, tc.failure, nil
			if tc.name == "outage" {
				input.Mode, input.Question = "explain", ""
			}
			if tc.name == "cancel" {
				double.cancel = stop
			}
			before := double.calls
			answer, err := m.Assist(request, owner, input)
			if !errors.Is(err, tc.want) || double.calls != before+1 || opened != double.calls || inspections.Load() != 1 {
				t.Fatal(answer, err, double.calls, opened)
			}
			if tc.want != nil && answer != (AssistanceResult{}) {
				t.Fatal(answer)
			}
			if tc.name == "cited proposal" && (answer.Citation != evidence || answer.Answer != "Historical fixture" || !answer.Proposal) {
				t.Fatal(answer)
			}
			if tc.name == "incomplete" && (!strings.Contains(answer.Answer, "cannot establish") || answer.Citation != "") {
				t.Fatal(answer)
			}
		})
	}
	input.Mode, input.Question = "current", ""
	answer, e := m.Assist(ctx, owner, input)
	if e != nil || !answer.Proposal || !strings.Contains(answer.Answer, "cannot establish") || opened != 10 {
		t.Fatal(answer, e, opened)
	}
	input.Mode, input.Question = "ask", "What is the current state?"
	if answer, e = m.Assist(ctx, owner, input); e != nil || answer.Citation != "" || opened != 10 {
		t.Fatal(answer, e, opened)
	}
	input.Mode, input.Question = "explain", ""
	if _, e = m.Assist(ctx, Owner{"fixture", 8, 41}, input); !errors.Is(e, ErrDenied) {
		t.Fatal(e)
	}
	input.Evidence = "fe-incorrect"
	if _, e = m.Assist(ctx, owner, input); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	input.Evidence = evidence
	m.assistance.budget = &WorkstationBudget{Context: 65536, Input: 16384, Maximum: 57344, Output: 4096, Timeout: 240}
	m.assistance.count = func(ctx context.Context, _ []byte) (int, error) { return 0, ErrConflict }
	if _, err := m.Assist(ctx, owner, input); !errors.Is(err, ErrConflict) || double.calls != 10 {
		t.Fatal("occupied model slot", err)
	}
	cfg.AllowModelResults = false
	write("assist", encode(cfg))
	if _, e = m.Assist(ctx, owner, input); !errors.Is(e, ErrDenied) || opened != 11 {
		t.Fatal(e, opened)
	}
	again, e := m.Lookup(ctx, owner, id)
	if e != nil || again.Ref != record.Ref || inspections.Load() != 1 || double.calls != 10 {
		t.Fatal(again, e)
	}
	t.Log("one confirmed inspection, ten explicit generations, zero follow-up submissions")
}
