//go:build rea && linux

package controller

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/graph/subscriptions"
	"pentagi/pkg/mcp"
)

func TestMCP_Investigate_QualifiesCompiledREAWithOwnedMockDownstream(t *testing.T) {
	qualifyREAWorkflow(t, "rea_mock")
}

func TestMCP_Investigate_QualifiesRealLabWithUnverifiedIdentity(t *testing.T) {
	qualifyREAWorkflow(t, "rea_lab")
}

func qualifyREAWorkflow(t *testing.T, profile string) {
	t.Helper()
	endpoint, credential, scenario := os.Getenv("PENTAGI_REA_WORKFLOW_ENDPOINT"), os.Getenv("PENTAGI_REA_WORKFLOW_TOKEN_FILE"), os.Getenv("PENTAGI_REA_WORKFLOW_SCENARIO")
	if endpoint == "" || credential == "" || scenario == "" {
		t.Fatal("REA workflow tier requires an owned endpoint, credential file and scenario")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	workspace, instance := os.Getenv("PENTAGI_REA_WORKFLOW_WORKSPACE"), os.Getenv("PENTAGI_REA_WORKFLOW_INSTANCE")
	if workspace == "" {
		workspace = "workspace-a"
	}
	if instance == "" {
		instance = "instance-a"
	}
	root := t.TempDir()
	path, state := filepath.Join(root, "deployment.json"), filepath.Join(root, "state")
	raw, _ := json.Marshal(map[string]any{"version": 1, "profile": "fixed-owner-v1", "servers": []any{map[string]any{"name": "rea", "url": endpoint, "token_file": credential, "max_result_bytes": 16777216, "call_timeout_seconds": 5}}, "workspaces": []any{map[string]any{"server": "rea", "tenant_id": "lab", "user_id": 7, "flow_id": 41, "workspace_id": workspace, "instance_id": instance, "generation": 1, "roles": []string{"pentester"}, "disclosure": profile, "approvals": []any{}}}})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	registry, err := mcp.CreateDurableWorkspaceRegistry(state)
	if err != nil {
		t.Fatal(err)
	}
	if err = registry.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	deployment, err := mcp.OpenDeployment(true, path, state, "lab")
	if err != nil {
		t.Fatal(err)
	}
	defer deployment.Shutdown(context.Background())
	db := &mcpRuntimeDB{rows: map[int64]database.Toolcall{}}
	runtime := NewMCPRuntime(db, &config.Config{TenantID: "lab"}, subscriptions.NewSubscriptionsController(), deployment)
	action := MCPAction{Generation: 1, PolicyRevision: 1, RequestID: "304ca0d5-1d51-4d13-9cc9-10e2ef0baeed"}
	if err = runtime.Prepare(ctx, 7, 41, action); err != nil {
		t.Fatal(err)
	}
	initial, err := runtime.State(ctx, 7, 41)
	if err != nil || initial.Readiness != "approval_required" || initial.NativeReadiness != "unverified" {
		t.Fatalf("initial readiness: %+v, %v", initial, err)
	}
	if err = runtime.Investigate(ctx, 7, 41, action); !errors.Is(err, ErrMCPNotReady) {
		t.Fatalf("unapproved workflow admitted: %v", err)
	}
	for _, who := range []struct{ user, flow int64 }{{8, 41}, {7, 42}} {
		if _, err = runtime.State(ctx, who.user, who.flow); !errors.Is(err, ErrMCPDenied) {
			t.Fatalf("foreign owner admitted: %v", err)
		}
	}
	owner := mcp.WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: 41}
	server, caller, err := deployment.OwnerRoute(owner)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := deployment.RefreshCatalog(ctx, server, caller, mcp.CatalogOptions{Profile: mcp.PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	policy := mcp.AuthorizationPolicy{Enabled: true}
	for _, tool := range catalog.Tools {
		policy.Approvals = append(policy.Approvals, mcp.ScopedToolApproval{ToolApproval: mcp.ToolApproval{Server: server, RawName: tool.RawName, ContractSHA256: tool.ContractSHA256}, Principals: []mcp.Principal{caller.Principal}})
	}
	partial := mcp.AuthorizationPolicy{Enabled: true}
	for _, approval := range policy.Approvals {
		if approval.RawName == "observe_debugger_status" {
			partial.Approvals = append(partial.Approvals, approval)
		}
	}
	if _, err = deployment.ReplacePolicy(server, 1, partial); err != nil {
		t.Fatal(err)
	}
	action.PolicyRevision = 2
	partialState, err := runtime.State(ctx, 7, 41)
	if err != nil || partialState.Readiness != "approval_required" {
		t.Fatalf("partial approvals admitted modules: %+v %v", partialState, err)
	}
	if err = runtime.Investigate(ctx, 7, 41, action); !errors.Is(err, ErrMCPNotReady) {
		t.Fatalf("missing reader/module approval admitted: %v", err)
	}
	if _, err = deployment.ReplacePolicy(server, 2, policy); err != nil {
		t.Fatal(err)
	}
	action.PolicyRevision = 3
	ready, err := runtime.State(ctx, 7, 41)
	if err != nil || ready.Readiness != profile+"_ready" || ready.NativeReadiness != "unverified" {
		t.Fatalf("prepared: %+v %v", ready, err)
	}
	stale := action
	stale.Generation = 2
	if err = runtime.Investigate(ctx, 7, 41, stale); !errors.Is(err, ErrMCPDenied) {
		t.Fatalf("stale generation: %v", err)
	}
	stale = action
	stale.PolicyRevision = 1
	if err = runtime.Investigate(ctx, 7, 41, stale); !errors.Is(err, ErrMCPDenied) {
		t.Fatalf("stale policy: %v", err)
	}
	if scenario == "cancelled" {
		db.afterFinish = cancel
	}
	workflow := runtime.Investigate
	if scenario == "status" {
		workflow = runtime.Run
	}
	err = workflow(ctx, 7, 41, action)
	if scenario == "cancelled" {
		if !errors.Is(err, ErrMCPNotReady) {
			t.Fatalf("cancelled workflow: %v", err)
		}
	} else if err != nil {
		t.Fatalf("workflow %s: %v", scenario, err)
	}
	readCtx, readCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer readCancel()
	finished, err := runtime.State(readCtx, 7, 41)
	if err != nil {
		t.Fatal(err)
	}
	if finished.TotalInvocations < 1 || finished.NativeReadiness != "unverified" {
		t.Fatalf("missing durable invocation: %+v", finished)
	}
	var primary string
	for _, inv := range finished.Invocations {
		if strings.Contains(inv.ModelName, "observe_debu") {
			primary = inv.CallID
		}
		if inv.Outcome != mcp.ReplyReceived || !inv.Complete || !inv.ResultRetained {
			t.Fatalf("incomplete known result: %+v", inv)
		}
	}
	artifact, err := runtime.Result(readCtx, 7, 41, primary, 1)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		RawName string `json:"raw_name"`
		Report  struct {
			Scope        string            `json:"scope"`
			Workflow     string            `json:"workflow"`
			Status       string            `json:"status"`
			Native       bool              `json:"native_verified"`
			Closure      bool              `json:"retained_source_closure"`
			Coverage     string            `json:"inventory_coverage"`
			Records      []json.RawMessage `json:"original_records"`
			Observations []json.RawMessage `json:"observations"`
			Disposition  string            `json:"disposition"`
		} `json:"workflow_report"`
	}
	if json.Unmarshal(artifact, &envelope) != nil || envelope.RawName != map[bool]string{true: "observe_debugger_status", false: "observe_debugger_modules"}[scenario == "status"] || envelope.Report.Native {
		t.Fatalf("artifact: %s", artifact)
	}
	if scenario != "cancelled" && (envelope.Report.Scope != profile || (profile == "rea_lab" && envelope.Report.Workflow != "rea-lab-observation-v1")) {
		t.Fatalf("workflow profile attribution: %s", artifact)
	}
	if scenario == "cancelled" {
		if envelope.Report.Status != "" || !finished.HaltRequested {
			t.Fatalf("cancelled result falsely completed: %s %+v", artifact, finished)
		}
	} else {
		wantStatus, wantCoverage, wantRecords := "observed_unverified", "unknown", 4
		switch scenario {
		case "status":
			wantRecords = 1
		case "partial":
			wantStatus, wantCoverage = "partial_or_changed", "partial"
		case "changed":
			wantStatus = "partial_or_changed"
		case "blocked":
			wantStatus, wantRecords = "partial_or_changed", 2
		case "tool_error", "disconnected":
			wantStatus, wantRecords = "tool_error", 1
		}
		if envelope.Report.Status != wantStatus || envelope.Report.Coverage != wantCoverage || !envelope.Report.Closure || len(envelope.Report.Records) != wantRecords || len(envelope.Report.Observations) != finished.TotalInvocations {
			t.Fatalf("report %s: %s", scenario, artifact)
		}
		if scenario == "changed" && envelope.Report.Disposition != "changed" {
			t.Fatalf("changed snapshot relabeled: %s", artifact)
		}
	}
	before := finished.TotalInvocations
	if err = workflow(readCtx, 7, 41, action); !errors.Is(err, ErrMCPNotReady) {
		t.Fatalf("duplicate workflow: %v", err)
	}
	after, err := runtime.State(readCtx, 7, 41)
	if err != nil || after.TotalInvocations != before {
		t.Fatalf("duplicate redispatched: %+v %v", after, err)
	}
	db.mu.Lock()
	for _, row := range db.rows {
		if string(row.Args) != "{}" || strings.Contains(row.Result, "synthetic.exe") || strings.Contains(row.Result, "evidence_id") {
			t.Errorf("raw observation leaked into native row: %+v", row)
		}
	}
	db.mu.Unlock()
	if err = runtime.Halt(readCtx, 7, 41, 1); err != nil {
		t.Fatal(err)
	}
	halted, err := runtime.State(readCtx, 7, 41)
	if err != nil || !halted.LocalCloseDone || !halted.HaltRequested {
		t.Fatalf("cleanup: %+v %v", halted, err)
	}
	if err = deployment.Shutdown(readCtx); err != nil {
		t.Fatal(err)
	}
	reopened, err := mcp.OpenDeployment(true, path, state, "lab")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Shutdown(context.Background())
	retained, err := reopened.ReadOperatorResult(readCtx, owner, primary, 1)
	if err != nil || string(retained) != string(artifact) {
		t.Fatalf("restart lost immutable artifact: %v", err)
	}
	if report := os.Getenv("PENTAGI_REA_WORKFLOW_GO_REPORT"); report != "" {
		data, _ := json.MarshalIndent(map[string]any{"scenario": scenario, "state": halted, "artifact": json.RawMessage(artifact), "catalog": catalog, "database": "context-aware-double", "native_readiness": "unverified"}, "", "  ")
		if err = os.WriteFile(report, append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
