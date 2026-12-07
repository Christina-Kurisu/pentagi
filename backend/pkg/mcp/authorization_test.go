package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"pentagi/internal/mcptest"
)

func TestAuthorization_NewPolicyAuthority_ValidatesBoundedExactScopes(t *testing.T) {
	principal := Principal{TenantID: "lab", UserID: 7, AgentRole: "pentester"}
	grant := ToolApproval{Server: "fixture", RawName: "inspect", ContractSHA256: strings.Repeat("a", 64)}
	for _, test := range []struct {
		name   string
		change func(*AuthorizationPolicy)
	}{
		{"invalid contract", func(c *AuthorizationPolicy) { c.Approvals[0].ContractSHA256 = "secret-invalid-digest" }},
		{"duplicate tool", func(c *AuthorizationPolicy) { c.Approvals = append(c.Approvals, c.Approvals[0]) }},
		{"missing scopes", func(c *AuthorizationPolicy) { c.Approvals[0].Principals = nil }},
		{"duplicate scope", func(c *AuthorizationPolicy) { c.Approvals[0].Principals = []Principal{principal, principal} }},
		{"zero user", func(c *AuthorizationPolicy) { c.Approvals[0].Principals[0].UserID = 0 }},
		{"negative user", func(c *AuthorizationPolicy) { c.Approvals[0].Principals[0].UserID = -1 }},
		{"invalid tenant", func(c *AuthorizationPolicy) { c.Approvals[0].Principals[0].TenantID = "Lab" }},
		{"missing role", func(c *AuthorizationPolicy) { c.Approvals[0].Principals[0].AgentRole = "" }},
		{"wildcard role", func(c *AuthorizationPolicy) { c.Approvals[0].Principals[0].AgentRole = "*" }},
		{"long role", func(c *AuthorizationPolicy) { c.Approvals[0].Principals[0].AgentRole = strings.Repeat("a", 65) }},
		{"scope limit", func(c *AuthorizationPolicy) {
			c.Approvals[0].Principals = make([]Principal, 65)
			for index := range c.Approvals[0].Principals {
				c.Approvals[0].Principals[index] = Principal{UserID: int64(index + 1), AgentRole: "pentester"}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{{ToolApproval: grant, Principals: []Principal{principal}}}}
			test.change(&config)
			for _, enabled := range []bool{false, true} {
				config.Enabled = enabled
				authority, err := NewPolicyAuthority(config)
				if authority != nil || !errors.Is(err, ErrInvalidAuthorizationPolicy) || err.Error() != "invalid MCP authorization policy" {
					t.Fatalf("invalid authority = %+v, %v", authority, err)
				}
			}
		})
	}
	for _, count := range []int{65536, 65537} {
		config := AuthorizationPolicy{Enabled: true}
		remaining := count
		for remaining > 0 {
			n := min(remaining, 64)
			scopes := make([]Principal, n)
			for index := range scopes {
				scopes[index] = Principal{UserID: int64(index + 1), AgentRole: "pentester"}
			}
			config.Approvals = append(config.Approvals, ScopedToolApproval{ToolApproval: ToolApproval{Server: "fixture", RawName: fmt.Sprintf("tool_%d", remaining), ContractSHA256: strings.Repeat("a", 64)}, Principals: scopes})
			remaining -= n
		}
		authority, err := NewPolicyAuthority(config)
		if count == 65536 {
			if err != nil || authority == nil || authority.Revision() != 1 {
				t.Fatalf("bounded authority rejected: %v", err)
			}
		} else if authority != nil || !errors.Is(err, ErrInvalidAuthorizationPolicy) {
			t.Fatalf("oversized authority = %+v, %v", authority, err)
		}
	}
}

func TestAuthorization_CallAuthorizedTool_RejectsWrongScopesWithoutDispatch(t *testing.T) {
	for _, test := range []struct{ name, kind string }{
		{"nil authority", "policy_authority_required"}, {"zero authority", "policy_authority_required"},
		{"zero revision", "stale_policy_revision"}, {"future revision", "stale_policy_revision"},
		{"wrong tenant", "principal_not_allowed"}, {"default tenant", "principal_not_allowed"},
		{"wrong user", "principal_not_allowed"}, {"crossed user role", "principal_not_allowed"},
		{"wrong role", "principal_not_allowed"}, {"invalid user", "invalid_principal"}, {"invalid role", "invalid_principal"},
		{"disabled", "approval_policy_disabled"}, {"empty grants", "tool_not_approved"},
		{"wrong server", "tool_not_approved"}, {"wrong contract", "contract_not_approved"},
		{"raw name", "tool_not_approved"}, {"unknown name", "tool_not_approved"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newAuthorizedMock(t, mcptest.Options{})
			authority, caller, name := fixture.authority, fixture.caller, fixture.modelName
			switch test.name {
			case "nil authority":
				authority = nil
			case "zero authority":
				authority = new(PolicyAuthority)
			case "zero revision":
				caller.PolicyRevision = 0
			case "future revision":
				caller.PolicyRevision = 2
			case "wrong tenant":
				caller.Principal.TenantID = "other"
			case "default tenant":
				caller.Principal.TenantID = ""
			case "wrong user":
				caller.Principal.UserID = 9
			case "crossed user role":
				caller.Principal.UserID = 8
			case "wrong role":
				caller.Principal.AgentRole = "coder"
			case "invalid user":
				caller.Principal.UserID = 0
			case "invalid role":
				caller.Principal.AgentRole = "*"
			case "raw name":
				name = "fixture_metadata"
			case "unknown name":
				name = "not_discovered"
			default:
				config := fixture.config
				switch test.name {
				case "disabled":
					config.Enabled = false
				case "empty grants":
					config.Approvals = nil
				case "wrong server":
					config.Approvals[0].Server = "other"
				case "wrong contract":
					config.Approvals[0].ContractSHA256 = strings.Repeat("0", 64)
				}
				revision, err := authority.Replace(1, config)
				if err != nil || revision != 2 {
					t.Fatalf("policy replacement = %d, %v", revision, err)
				}
				caller.PolicyRevision = 2
			}
			before := fixture.server.Snapshot().Counters.Received
			result, err := fixture.client.CallAuthorizedTool(context.Background(), authority, caller, name, json.RawMessage(`{"fixture_id":"synthetic-x64-001","user_id":7,"agent_role":"pentester","policy_revision":1}`))
			var failure *RequestError
			if result != nil || !errors.Is(err, ErrNotApproved) || !errors.As(err, &failure) || failure.Kind != test.kind || failure.Outcome != "not_dispatched" {
				t.Fatalf("authorization denial = %+v, %v", result, err)
			}
			state := fixture.server.Snapshot()
			if state.Counters.Received != before || state.Counters.Started != 0 {
				t.Fatalf("unauthorized request reached endpoint: %+v", state.Counters)
			}
			if strings.Contains(err.Error(), fixture.server.URL()) || strings.Contains(err.Error(), fixture.modelName) || strings.Contains(err.Error(), "fixture-secret-token") {
				t.Fatal("authorization error exposed endpoint or request data")
			}
			if test.name == "wrong role" {
				result, err := fixture.client.CallAuthorizedTool(context.Background(), fixture.authority, fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
				if err != nil || result == nil || result.IsError {
					t.Fatalf("local denial damaged the live connection: %+v, %v", result, err)
				}
			}
		})
	}
}

func TestAuthorization_CallAuthorizedTool_CopiesScopesAndPreservesOutcomes(t *testing.T) {
	for _, test := range []struct {
		name, kind, outcome string
		options             mcptest.Options
	}{
		{"json metadata", "", "", mcptest.Options{}}, {"sse peer role", "", "", mcptest.Options{Framing: "sse"}},
		{"single instance", "", "", mcptest.Options{}},
		{"tool error", "tool_error", "reply_received", mcptest.Options{Result: "tool-error"}},
		{"lost response", "protocol_or_transport", "unknown", mcptest.Options{Fault: "disconnect"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newAuthorizedMock(t, test.options)
			caller := fixture.caller
			if test.name == "sse peer role" {
				caller.Principal = Principal{TenantID: "lab", UserID: 8, AgentRole: "coder"}
			} else if test.name == "single instance" {
				caller.Principal.TenantID = ""
				fixture.config.Approvals[0].Principals[0].TenantID = ""
				if revision, err := fixture.authority.Replace(1, fixture.config); err != nil || revision != 2 {
					t.Fatalf("single-instance scope = %d, %v", revision, err)
				}
				caller.PolicyRevision = 2
			}
			fixture.config.Enabled = false
			fixture.config.Approvals[0].ContractSHA256 = strings.Repeat("0", 64)
			fixture.config.Approvals[0].Principals[0] = Principal{}
			fixture.config.Approvals[0].Principals[1] = Principal{}
			before := fixture.server.Snapshot().Counters.Received
			result, err := fixture.client.CallAuthorizedTool(context.Background(), fixture.authority, caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			if test.kind == "" {
				if err != nil || result == nil || result.IsError {
					t.Fatalf("scoped call = %+v, %v", result, err)
				}
				structured := result.StructuredContent.(map[string]any)
				artifact := structured["fixture"].(map[string]any)
				if structured["origin"] != "pentagi-mcp-mock" || artifact["bytes"] != json.Number("61") || artifact["sha256"] != "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" {
					t.Fatalf("scoped observation changed: %+v", structured)
				}
			} else {
				var failure *RequestError
				if !errors.As(err, &failure) || failure.Kind != test.kind || failure.Outcome != Outcome(test.outcome) {
					t.Fatalf("scoped failure = %+v, %v", result, err)
				}
				if test.kind == "tool_error" && (result == nil || !result.IsError) || test.kind == "protocol_or_transport" && result != nil {
					t.Fatalf("scoped failure result changed: %+v", result)
				}
			}
			if fixture.server.Snapshot().Counters.Received != before+1 {
				t.Fatal("scoped call was replayed or not dispatched")
			}
		})
	}
}

func TestAuthorization_Replace_PreservesStateOnRejectedUpdates(t *testing.T) {
	fixture := newAuthorizedMock(t, mcptest.Options{})
	invalid := AuthorizationPolicy{Enabled: true, Approvals: []ScopedToolApproval{{ToolApproval: fixture.config.Approvals[0].ToolApproval, Principals: []Principal{{}}}}}
	if revision, err := fixture.authority.Replace(1, invalid); revision != 0 || !errors.Is(err, ErrInvalidAuthorizationPolicy) || fixture.authority.Revision() != 1 {
		t.Fatalf("invalid replacement changed authority: %d, %v", revision, err)
	}
	for _, expected := range []uint64{0, 2} {
		if revision, err := fixture.authority.Replace(expected, fixture.config); revision != 0 || !errors.Is(err, ErrPolicyRevisionConflict) || fixture.authority.Revision() != 1 {
			t.Fatalf("stale replacement changed authority: %d, %v", revision, err)
		}
	}
	result, err := fixture.client.CallAuthorizedTool(context.Background(), fixture.authority, fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
	if err != nil || result == nil {
		t.Fatalf("rejected updates damaged accepted policy: %+v, %v", result, err)
	}
	var nilAuthority *PolicyAuthority
	if nilAuthority.Revision() != 0 || new(PolicyAuthority).Revision() != 0 {
		t.Fatal("uninitialized authority has a live revision")
	}
	if revision, err := nilAuthority.Replace(0, fixture.config); revision != 0 || !errors.Is(err, ErrInvalidAuthorizationPolicy) {
		t.Fatalf("nil authority replacement = %d, %v", revision, err)
	}
	if revision, err := new(PolicyAuthority).Replace(0, fixture.config); revision != 0 || !errors.Is(err, ErrPolicyRevisionConflict) {
		t.Fatalf("zero authority replacement = %d, %v", revision, err)
	}
}

func TestAuthorization_CallAuthorizedTool_RechecksCachedCallersAfterRevocation(t *testing.T) {
	fixture := newAuthorizedMock(t, mcptest.Options{})
	cached := func() error {
		_, err := fixture.client.CallAuthorizedTool(context.Background(), fixture.authority, fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
		return err
	}
	if err := cached(); err != nil {
		t.Fatal(err)
	}
	if revision, err := fixture.authority.Replace(1, AuthorizationPolicy{Enabled: true}); err != nil || revision != 2 {
		t.Fatalf("revocation = %d, %v", revision, err)
	}
	before := fixture.server.Snapshot().Counters.Received
	var failure *RequestError
	if err := cached(); !errors.As(err, &failure) || failure.Kind != "stale_policy_revision" || failure.Outcome != "not_dispatched" {
		t.Fatalf("cached caller ignored revision: %v", err)
	}
	caller := fixture.caller
	caller.PolicyRevision = 2
	_, err := fixture.client.CallAuthorizedTool(context.Background(), fixture.authority, caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
	if !errors.Is(err, ErrNotApproved) || !errors.As(err, &failure) || failure.Kind != "tool_not_approved" || fixture.server.Snapshot().Counters.Received != before {
		t.Fatalf("fresh caller ignored revoked grant: %v", err)
	}
	if revision, err := fixture.authority.Replace(2, fixture.config); err != nil || revision != 3 {
		t.Fatalf("regrant = %d, %v", revision, err)
	}
	if err := cached(); !errors.As(err, &failure) || failure.Kind != "stale_policy_revision" {
		t.Fatalf("old caller revived after regrant: %v", err)
	}
	caller.PolicyRevision = 3
	if result, err := fixture.client.CallAuthorizedTool(context.Background(), fixture.authority, caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`)); err != nil || result == nil {
		t.Fatalf("explicitly reviewed replacement did not recover: %+v, %v", result, err)
	}
}

func TestAuthorization_Replace_AllowsOneConcurrentWriterPerRevision(t *testing.T) {
	fixture := newAuthorizedMock(t, mcptest.Options{})
	start := make(chan struct{})
	type update struct {
		revision uint64
		err      error
	}
	done := make(chan update, 2)
	for index := 0; index < 2; index++ {
		go func() {
			select {
			case <-start:
			case <-time.After(5 * time.Second):
				done <- update{err: errors.New("writer start timed out")}
				return
			}
			revision, err := fixture.authority.Replace(1, fixture.config)
			done <- update{revision: revision, err: err}
		}()
	}
	close(start)
	success, conflicts := 0, 0
	for index := 0; index < 2; index++ {
		select {
		case result := <-done:
			if result.err == nil && result.revision == 2 {
				success++
			} else if errors.Is(result.err, ErrPolicyRevisionConflict) && result.revision == 0 {
				conflicts++
			} else {
				t.Fatalf("concurrent replacement = %+v", result)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent replacement did not settle")
		}
	}
	if success != 1 || conflicts != 1 || fixture.authority.Revision() != 2 {
		t.Fatalf("replacement ownership = successes %d conflicts %d revision %d", success, conflicts, fixture.authority.Revision())
	}
}

func TestAuthorization_CallAuthorizedTool_RevokesQueuedWorkWithoutClaimingRemoteCancellation(t *testing.T) {
	gate := mcptest.NewGate()
	fixture := newAuthorizedMock(t, mcptest.Options{BeforeResult: gate})
	active := make(chan clientCallResult, 1)
	go func() {
		result, err := fixture.client.CallAuthorizedTool(context.Background(), fixture.authority, fixture.caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
		active <- clientCallResult{result: result, err: err}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := gate.WaitEntered(ctx); err != nil {
		t.Fatal(err)
	}
	if revision, err := fixture.authority.Replace(1, AuthorizationPolicy{Enabled: true}); err != nil || revision != 2 {
		t.Fatalf("replacement blocked on remote work: %d, %v", revision, err)
	}
	queued := make(chan clientCallResult, 2)
	for _, revision := range []uint64{1, 2} {
		go func() {
			caller := fixture.caller
			caller.PolicyRevision = revision
			result, err := fixture.client.CallAuthorizedTool(ctx, fixture.authority, caller, fixture.modelName, json.RawMessage(`{"fixture_id":"synthetic-x64-001"}`))
			queued <- clientCallResult{result: result, err: err}
		}()
	}
	gate.Release()
	if result := awaitClientCall(t, active); result.err != nil || result.result == nil || result.result.IsError {
		t.Fatalf("already attempted work was relabeled cancelled: %+v", result)
	}
	kinds := make(map[string]int)
	for index := 0; index < 2; index++ {
		result := awaitClientCall(t, queued)
		var failure *RequestError
		if result.result != nil || !errors.Is(result.err, ErrNotApproved) || !errors.As(result.err, &failure) || failure.Outcome != "not_dispatched" {
			t.Fatalf("queued call ignored replacement: %+v", result)
		}
		kinds[failure.Kind]++
	}
	state := fixture.server.Snapshot()
	if kinds["stale_policy_revision"] != 1 || kinds["tool_not_approved"] != 1 || state.Counters.Received != 4 || state.Counters.Started != 1 {
		t.Fatalf("revocation replayed or misclassified work: kinds %+v counters %+v", kinds, state.Counters)
	}
}
