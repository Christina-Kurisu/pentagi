package controller

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pentagi/internal/mcptest"
	"pentagi/pkg/mcp"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/providers"
)

func TestMCPWeb_WebRequest_PreservesPrivateReplyAndDeduplicates(t *testing.T) {
	rig := newMCPRuntimeRig(t, mcptest.Options{Result: "disclosure"})
	ctx := context.Background()
	list, err := rig.runtime.WebTools(ctx, 7, 41)
	if err != nil || len(list) != 1 || list[0].Name != "fixture_metadata" {
		t.Fatalf("tools=%+v err=%v", list, err)
	}
	request := MCPWebRequest{MCPAction: rig.action, InstanceID: "mock-instance-001", Mode: "tool", Tool: list[0].Name, ArgumentsJSON: `{"fixture_id":"synthetic-x64-001"}`, ContractSHA256: list[0].ContractSHA256, CatalogRevision: list[0].CatalogRevision}
	for i := 0; i < 2; i++ {
		reply, err := rig.runtime.WebRequest(ctx, 7, 41, request)
		if err != nil || reply.Outcome != mcp.ReplyReceived || !reply.ResultRetained || reply.Duplicate != (i == 1) {
			t.Fatalf("reply=%+v err=%v", reply, err)
		}
		raw, err := rig.runtime.Result(ctx, 7, 41, reply.CallID, 1)
		if err != nil || !strings.Contains(string(raw), "18446744073709551615") || !strings.Contains(string(raw), "MCP_PRIVATE_RESULT_9F31") {
			t.Fatalf("raw=%s err=%v", raw, err)
		}
	}
	if rig.server.Snapshot().Counters.Started != 1 {
		t.Fatal("duplicate dispatched")
	}
	for _, row := range rig.db.rows {
		if strings.Contains(row.Result, "MCP_PRIVATE_") {
			t.Fatal("response leaked into native log")
		}
	}
}

func TestMCPWeb_WebRequest_RejectsForeignStaleAndUnapprovedInputs(t *testing.T) {
	for _, change := range []string{"foreign", "instance", "generation", "policy", "fingerprint", "revision", "tool", "arguments", "duplicate keys"} {
		t.Run(change, func(t *testing.T) {
			rig := newMCPRuntimeRig(t, mcptest.Options{})
			list, _ := rig.runtime.WebTools(context.Background(), 7, 41)
			req := MCPWebRequest{MCPAction: rig.action, InstanceID: "mock-instance-001", Mode: "tool", Tool: list[0].Name, ArgumentsJSON: `{"fixture_id":"synthetic-x64-001"}`, ContractSHA256: list[0].ContractSHA256, CatalogRevision: list[0].CatalogRevision}
			user := int64(7)
			switch change {
			case "foreign":
				user = 8
			case "instance":
				req.InstanceID = "old-instance"
			case "generation":
				req.Generation = 2
			case "policy":
				req.PolicyRevision = 99
			case "fingerprint":
				req.ContractSHA256 = "wrong"
			case "revision":
				req.CatalogRevision = "wrong"
			case "tool":
				req.Tool = "unapproved_command"
			case "arguments":
				req.ArgumentsJSON = `[]`
			case "duplicate keys":
				req.ArgumentsJSON = `{"fixture_id":"synthetic-x64-001","fixture_id":"other"}`
			}
			before := rig.server.Snapshot().Counters.Started
			if _, err := rig.runtime.WebRequest(context.Background(), user, 41, req); !errors.Is(err, ErrMCPDenied) {
				t.Fatalf("err=%v", err)
			}
			if rig.server.Snapshot().Counters.Started != before {
				t.Fatal("denied request dispatched")
			}
		})
	}
}

func TestMCPWeb_WebRequest_ChatPlansWithoutResultsAndRestrictsExecution(t *testing.T) {
	for _, revision := range []string{"", "old-binding", "model-revision"} {
		t.Run("binding "+revision, func(t *testing.T) {
			rig := newMCPRuntimeRig(t, mcptest.Options{Result: "disclosure"})
			calls := 0
			rig.runtime.modelInfo = func(context.Context, int64, int64) (MCPModelState, error) {
				return MCPModelState{Status: "ready", BindingRevision: "model-revision"}, nil
			}
			rig.runtime.planner = func(ctx context.Context, user, flow int64, message string, approved []mcp.ApprovedTool, binding string) (providers.MCPPlan, error) {
				calls++
				if disclosure.Restricted(ctx) || user != 7 || flow != 41 || message != "Show fixture metadata" || len(approved) != 1 || binding != "model-revision" {
					t.Fatal("invalid planner context")
				}
				return providers.MCPPlan{Tool: "fixture_metadata", Arguments: `{"fixture_id":"synthetic-x64-001"}`}, nil
			}
			reply, err := rig.runtime.WebRequest(context.Background(), 7, 41, MCPWebRequest{MCPAction: rig.action, InstanceID: "mock-instance-001", Mode: "chat", ModelBinding: revision, Message: "Show fixture metadata"})
			if revision != "model-revision" {
				if !errors.Is(err, ErrMCPDenied) || calls != 0 || rig.server.Snapshot().Counters.Started != 0 {
					t.Fatalf("stale binding reply=%+v calls=%d err=%v", reply, calls, err)
				}
			} else if err != nil || !reply.ResultRetained || calls != 1 {
				t.Fatalf("reply=%+v calls=%d err=%v", reply, calls, err)
			}
		})
	}
}
