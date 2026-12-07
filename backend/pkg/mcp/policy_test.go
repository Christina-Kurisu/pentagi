package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pentagi/internal/mcptest"
)

func TestPolicy_NewApprovalPolicy_ValidatesBoundedOperatorGrants(t *testing.T) {
	valid := ToolApproval{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: strings.Repeat("a", 64)}
	for _, test := range []struct {
		name   string
		change func(*ToolApproval)
	}{
		{"missing server", func(a *ToolApproval) { a.Server = "" }},
		{"invalid server", func(a *ToolApproval) { a.Server = "Fixture" }},
		{"missing tool", func(a *ToolApproval) { a.RawName = "" }},
		{"invalid tool", func(a *ToolApproval) { a.RawName = "raw command" }},
		{"long tool", func(a *ToolApproval) { a.RawName = strings.Repeat("x", 129) }},
		{"missing digest", func(a *ToolApproval) { a.ContractSHA256 = "" }},
		{"short digest", func(a *ToolApproval) { a.ContractSHA256 = strings.Repeat("a", 63) }},
		{"nonhex digest", func(a *ToolApproval) { a.ContractSHA256 = strings.Repeat("z", 64) }},
		{"uppercase digest", func(a *ToolApproval) { a.ContractSHA256 = strings.Repeat("A", 64) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			approval := valid
			test.change(&approval)
			other := valid
			other.RawName = "reviewed_other"
			for _, enabled := range []bool{false, true} {
				policy, err := NewApprovalPolicy(enabled, []ToolApproval{other, approval})
				if policy != nil || !errors.Is(err, ErrInvalidApprovalPolicy) || err.Error() != "invalid MCP approval policy" {
					t.Fatalf("invalid policy = %+v, %v", policy, err)
				}
			}
		})
	}
	for _, digest := range []string{strings.Repeat("a", 64), strings.Repeat("b", 64)} {
		duplicate := valid
		duplicate.ContractSHA256 = digest
		if policy, err := NewApprovalPolicy(true, []ToolApproval{valid, duplicate}); policy != nil || !errors.Is(err, ErrInvalidApprovalPolicy) {
			t.Fatalf("duplicate policy = %+v, %v", policy, err)
		}
	}
	for _, count := range []int{16384, 16385} {
		approvals := make([]ToolApproval, count)
		for index := range approvals {
			approvals[index] = ToolApproval{Server: "fixture", RawName: fmt.Sprintf("tool_%d", index), ContractSHA256: strings.Repeat("a", 64)}
		}
		policy, err := NewApprovalPolicy(true, approvals)
		if count == 16384 {
			if err != nil || policy == nil {
				t.Fatalf("bounded policy rejected: %v", err)
			}
		} else if policy != nil || !errors.Is(err, ErrInvalidApprovalPolicy) {
			t.Fatalf("oversized policy = %+v, %v", policy, err)
		}
	}
}

func TestPolicy_CallApprovedTool_RejectsUnapprovedCallsWithoutDispatch(t *testing.T) {
	for _, test := range []struct{ name, kind string }{
		{"nil policy", "approval_policy_required"},
		{"zero policy", "approval_policy_disabled"},
		{"disabled policy", "approval_policy_disabled"},
		{"empty approvals", "tool_not_approved"},
		{"unapproved read hint", "tool_not_approved"},
		{"unapproved command", "tool_not_approved"},
		{"unknown model name", "tool_not_approved"},
		{"raw name", "tool_not_approved"},
		{"wrong server", "tool_not_approved"},
		{"wrong contract", "contract_not_approved"},
		{"no catalog", "catalog_not_current"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, server := newCatalogMock(t, mcptest.Options{}, nil)
			var tool CatalogTool
			if test.name != "no catalog" {
				catalog, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
				if err != nil {
					t.Fatal(err)
				}
				tool = reviewedPolicyTool(t, catalog, "fixture_metadata")
				if test.name == "unapproved read hint" {
					tool = reviewedPolicyTool(t, catalog, "unapproved_read")
				} else if test.name == "unapproved command" {
					tool = reviewedPolicyTool(t, catalog, "unapproved_command")
				}
			}
			approval := ToolApproval{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: tool.ContractSHA256}
			if test.name == "no catalog" || test.name == "wrong contract" {
				approval.ContractSHA256 = strings.Repeat("0", 64)
			}
			if test.name == "wrong server" {
				approval.Server = "other"
			}
			approvals := []ToolApproval{approval}
			if test.name == "empty approvals" {
				approvals = nil
			}
			policy, err := NewApprovalPolicy(test.name != "disabled policy", approvals)
			if err != nil {
				t.Fatal(err)
			}
			if test.name == "nil policy" {
				policy = nil
			} else if test.name == "zero policy" {
				policy = new(ApprovalPolicy)
			}
			name := tool.ModelName
			if test.name == "unknown model name" || test.name == "no catalog" {
				name = "unknown_tool"
			} else if test.name == "raw name" {
				name = "fixture_metadata"
			}
			before := server.Snapshot().Counters.Received
			result, err := client.CallApprovedTool(context.Background(), policy, name, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			var failure *RequestError
			if result != nil || !errors.Is(err, ErrNotApproved) || !errors.As(err, &failure) || failure.Kind != test.kind || failure.Outcome != "not_dispatched" {
				t.Fatalf("policy denial = %+v, %v", result, err)
			}
			state := server.Snapshot()
			if state.Counters.Received != before || state.Counters.Started != 0 {
				t.Fatalf("denied call reached endpoint: %+v", state.Counters)
			}
			if strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "fixture-secret-token") || strings.Contains(err.Error(), server.URL()) {
				t.Fatal("policy error exposed request or endpoint data")
			}
			if _, connected := client.Info(); !connected {
				t.Fatal("local policy denial retired a healthy connection")
			}
		})
	}
}

func TestPolicy_CallApprovedTool_DispatchesReviewedMappingsWithOwnedOutcomes(t *testing.T) {
	for _, test := range []struct {
		name, kind, outcome string
		options             mcptest.Options
		written             int
	}{
		{"json metadata", "", "", mcptest.Options{Framing: "json"}, 1},
		{"sse metadata", "", "", mcptest.Options{Framing: "sse"}, 1},
		{"tool error", "tool_error", "reply_received", mcptest.Options{Result: "tool-error"}, 1},
		{"lost response", "protocol_or_transport", "unknown", mcptest.Options{Fault: "disconnect"}, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, server := newCatalogMock(t, test.options, nil)
			catalog, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
			if err != nil {
				t.Fatal(err)
			}
			tool := reviewedPolicyTool(t, catalog, "fixture_metadata")
			approvals := []ToolApproval{{Server: "fixture", RawName: "fixture_metadata", ContractSHA256: tool.ContractSHA256}}
			policy, err := NewApprovalPolicy(true, approvals)
			if err != nil {
				t.Fatal(err)
			}
			approvals[0] = ToolApproval{Server: "other", RawName: "unapproved_command", ContractSHA256: strings.Repeat("0", 64)}
			catalog.Tools = nil
			before := server.Snapshot().Counters.Received
			result, err := client.CallApprovedTool(context.Background(), policy, tool.ModelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			if test.kind == "" {
				if err != nil || result == nil || result.IsError {
					t.Fatalf("approved call = %+v, %v", result, err)
				}
				structured := result.StructuredContent.(map[string]any)
				fixture := structured["fixture"].(map[string]any)
				if structured["origin"] != "pentagi-mcp-mock" || structured["synthetic"] != true || fixture["bytes"] != json.Number("61") || fixture["sha256"] != "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" {
					t.Fatalf("approved observation changed: %+v", structured)
				}
			} else {
				var failure *RequestError
				if !errors.As(err, &failure) || failure.Kind != test.kind || failure.Outcome != Outcome(test.outcome) {
					t.Fatalf("approved call outcome = %+v, %v", result, err)
				}
				if test.kind == "tool_error" && (result == nil || !result.IsError) {
					t.Fatalf("tool failure lost: %+v", result)
				}
				if test.kind == "protocol_or_transport" {
					if result != nil {
						t.Fatal("unknown call returned successful content")
					}
					_, err = client.CallApprovedTool(context.Background(), policy, tool.ModelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
					if !errors.Is(err, ErrUnusable) {
						t.Fatalf("uncertain call admitted dependent work: %v", err)
					}
				}
			}
			state := waitMockState(t, server, func(s mcptest.Snapshot) bool { return s.Active == 0 && s.Counters.CleanupSettled == 1 })
			if state.Counters.Received != before+1 || state.Counters.Started != 1 || state.Counters.Written != test.written {
				t.Fatalf("approved dispatch = %+v", state.Counters)
			}
		})
	}
}

func TestPolicy_CallApprovedTool_RejectsNoncurrentAndChangedContracts(t *testing.T) {
	var revision atomic.Int32
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "tools/list" {
			return false
		}
		if revision.Load() == 1 {
			writeWireResult(w, m, `{"tools":[{"name":"inspect","inputSchema":{"type":"object","$ref":"https://example.invalid/schema"}}]}`)
		} else {
			writeWireResult(w, m, fmt.Sprintf(`{"tools":[{"name":"inspect","description":"review %d","inputSchema":{"type":"object"}}]}`, revision.Load()))
		}
		return true
	})
	client := newTestClient(t, fixture.server.URL, nil)
	connectTestClient(t, client)
	catalog, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	tool := reviewedPolicyTool(t, catalog, "inspect")
	policy, err := NewApprovalPolicy(true, []ToolApproval{{Server: "fixture", RawName: "inspect", ContractSHA256: tool.ContractSHA256}})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		revision int32
		kind     string
	}{{1, "catalog_not_current"}, {2, "contract_not_approved"}} {
		revision.Store(test.revision)
		_, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
		if test.revision == 1 && !errors.Is(err, ErrUnsupportedSchema) || test.revision == 2 && err != nil {
			t.Fatalf("refresh %d = %v", test.revision, err)
		}
		before := len(fixture.snapshot())
		result, err := client.CallApprovedTool(context.Background(), policy, tool.ModelName, json.RawMessage(`{}`))
		var failure *RequestError
		if result != nil || !errors.Is(err, ErrNotApproved) || !errors.As(err, &failure) || failure.Kind != test.kind || failure.Outcome != "not_dispatched" || len(fixture.snapshot()) != before {
			t.Fatalf("retained approval reused after refresh: %+v, %v", result, err)
		}
	}
}

func TestPolicy_CallApprovedTool_RespectsOperationSlotAndRefresh(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var page atomic.Int32
	fixture := newWireFixture(t, func(w http.ResponseWriter, r *http.Request, m wireRequest) bool {
		if m.Method != "tools/list" {
			return false
		}
		current := page.Add(1)
		if current == 2 {
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
				return true
			case <-time.After(5 * time.Second):
				t.Error("catalog reply gate was not released")
				return true
			}
		}
		writeWireResult(w, m, fmt.Sprintf(`{"tools":[{"name":"inspect","description":"review %d","inputSchema":{"type":"object"}}]}`, current))
		return true
	})
	client := newTestClient(t, fixture.server.URL, func(c *ServerConfig) { c.DiscoveryTimeout = 5 * time.Second })
	connectTestClient(t, client)
	catalog, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		t.Fatal(err)
	}
	tool := reviewedPolicyTool(t, catalog, "inspect")
	policy, err := NewApprovalPolicy(true, []ToolApproval{{Server: "fixture", RawName: "inspect", ContractSHA256: tool.ContractSHA256}})
	if err != nil {
		t.Fatal(err)
	}
	refresh := make(chan catalogRefreshResult, 1)
	go func() {
		snapshot, err := client.RefreshCatalog(context.Background(), CatalogOptions{Profile: PortableObjectV1})
		refresh <- catalogRefreshResult{snapshot: snapshot, err: err}
	}()
	awaitSignal(t, entered, "active catalog refresh")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.CallApprovedTool(ctx, policy, tool.ModelName, json.RawMessage(`{}`))
	var failure *RequestError
	if !errors.Is(err, context.Canceled) || !errors.As(err, &failure) || failure.Outcome != "not_dispatched" {
		t.Fatalf("queued call escaped operation ownership: %v", err)
	}
	close(release)
	if refreshed := awaitCatalog(t, refresh); refreshed.err != nil {
		t.Fatal(refreshed.err)
	}
	before := len(fixture.snapshot())
	_, err = client.CallApprovedTool(context.Background(), policy, tool.ModelName, json.RawMessage(`{}`))
	if !errors.Is(err, ErrNotApproved) || !errors.As(err, &failure) || failure.Kind != "contract_not_approved" || len(fixture.snapshot()) != before {
		t.Fatalf("changed contract dispatched after queued refresh: %v", err)
	}
}

func reviewedPolicyTool(t *testing.T, catalog *CatalogSnapshot, rawName string) CatalogTool {
	t.Helper()
	for _, tool := range catalog.Tools {
		if tool.RawName == rawName {
			return tool
		}
	}
	t.Fatalf("fixture lacks %s", rawName)
	return CatalogTool{}
}
