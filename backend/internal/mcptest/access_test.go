package mcptest

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAccess_Start_RejectsInvalidWorkspacePolicies(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*WorkspaceAccess)
	}{
		{"missing user", func(a *WorkspaceAccess) { a.Owner.UserID = 0 }},
		{"missing flow", func(a *WorkspaceAccess) { a.Owner.FlowID = 0 }},
		{"invalid tenant", func(a *WorkspaceAccess) { a.Owner.TenantID = "Lab" }},
		{"wrong workspace", func(a *WorkspaceAccess) { a.WorkspaceID = "other" }},
		{"wrong instance", func(a *WorkspaceAccess) { a.InstanceID = "other" }},
		{"missing generation", func(a *WorkspaceAccess) { a.Generation = 0 }},
		{"duplicate owner token", func(a *WorkspaceAccess) { a.OtherCredentials[0].Token = "synthetic-test-token" }},
		{"duplicate principal owner", func(a *WorkspaceAccess) { a.OtherCredentials[0].Principal = a.Owner }},
		{"invalid other principal", func(a *WorkspaceAccess) { a.OtherCredentials[0].Principal.FlowID = 0 }},
		{"empty token", func(a *WorkspaceAccess) { a.OtherCredentials[0].Token = "" }},
		{"invalid token", func(a *WorkspaceAccess) { a.OtherCredentials[0].Token = "two tokens" }},
		{"long token", func(a *WorkspaceAccess) { a.OtherCredentials[0].Token = strings.Repeat("a", 8193) }},
		{"credential limit", func(a *WorkspaceAccess) {
			a.OtherCredentials = make([]AccessCredential, 17)
			for index := range a.OtherCredentials {
				a.OtherCredentials[index] = AccessCredential{Token: "token-" + strconv.Itoa(index), Principal: AccessPrincipal{TenantID: "lab", UserID: 7, FlowID: int64(index + 42)}}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			profile := accessFixturePolicy()
			test.edit(&profile)
			server, err := Start(Options{Token: "synthetic-test-token", Access: &profile})
			if server != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = server.Close(ctx)
			}
			if server != nil || !errors.Is(err, ErrOptions) {
				t.Fatalf("invalid access policy = %+v, %v", server, err)
			}
		})
	}
}

func TestAccess_Handle_RejectsOtherCredentialsBeforeEveryRoute(t *testing.T) {
	profile := accessFixturePolicy()
	server := startMock(t, Options{Access: &profile})
	profile.Owner.FlowID = 99
	profile.OtherCredentials[0].Principal = AccessPrincipal{TenantID: "lab", UserID: 7, FlowID: 41}
	status, _, headers := scopedAccessRequest(t, server, "POST", "/mcp", "synthetic-test-token", "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`, accessOwnerHeaders())
	if status != 200 || headers.Get("Mcp-Session-Id") != "bound-session-1" || headers.Get("X-Pentagi-Workspace-Profile") != "fixed-owner-v1" || headers.Get("X-Pentagi-Flow") != "41" {
		t.Fatalf("owned initialize = %d, %+v", status, headers)
	}
	session := headers.Get("Mcp-Session-Id")
	for _, test := range []struct{ name, method, path, body string }{
		{"initialize replacement", "POST", "/mcp", `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{}}`},
		{"initialized notification", "POST", "/mcp", `{"jsonrpc":"2.0","method":"notifications/initialized"}`},
		{"catalog page", "POST", "/mcp", `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"cursor":"page-two"}}`},
		{"call", "POST", "/mcp", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"fixture_metadata","arguments":{"fixture_id":"synthetic-x64-001","flow_id":41}}}`},
		{"evidence id", "GET", "/evidence/known-owner-id", ""},
		{"plain route", "GET", "/status", ""},
		{"session delete", "DELETE", "/mcp", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, credential := range []struct {
				token  string
				status int
			}{{"synthetic-other-token", 403}, {"unrecognized-token", 401}} {
				status, body, headers := scopedAccessRequest(t, server, test.method, test.path, credential.token, session, test.body, accessOwnerHeaders())
				if status != credential.status || len(body) != 0 || headers.Get("X-Pentagi-Workspace-Profile") != "" {
					t.Fatalf("other credential accessed %s: status %d, body %q, headers %+v", test.name, status, body, headers)
				}
			}
		})
	}
	if state := server.Snapshot(); state.Counters.Started != 0 || state.Counters.SessionDeletes != 0 {
		t.Fatalf("denied route changed owner state: %+v", state.Counters)
	}
	status, body, _ := scopedAccessRequest(t, server, "POST", "/mcp", "synthetic-test-token", session, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"fixture_metadata","arguments":{"fixture_id":"synthetic-x64-001"}}}`, accessOwnerHeaders())
	if status != 200 || !strings.Contains(string(body), "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6") {
		t.Fatalf("owner lost session after denied requests: %d %s", status, body)
	}
}

func TestAccess_Handle_RejectsForgedScopeAndStaleSessions(t *testing.T) {
	profile := accessFixturePolicy()
	server := startMock(t, Options{Access: &profile})
	status, _, headers := scopedAccessRequest(t, server, "POST", "/mcp", "synthetic-test-token", "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`, accessOwnerHeaders())
	if status != 200 {
		t.Fatalf("initialize = %d", status)
	}
	session := headers.Get("Mcp-Session-Id")
	for _, header := range []string{"X-Pentagi-Tenant", "X-Pentagi-User", "X-Pentagi-Flow", "X-Pentagi-Workspace", "X-Pentagi-Instance", "X-Pentagi-Generation"} {
		t.Run(header, func(t *testing.T) {
			for _, wrong := range []string{"", "other"} {
				fields := accessOwnerHeaders()
				fields[header] = wrong
				status, body, _ := scopedAccessRequest(t, server, "POST", "/mcp", "synthetic-test-token", session, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`, fields)
				if status != 403 || len(body) != 0 {
					t.Fatalf("forged scope %s = %d %s", header, status, body)
				}
			}
		})
	}
	status, _, headers = scopedAccessRequest(t, server, "DELETE", "/mcp", "synthetic-test-token", session, "", accessOwnerHeaders())
	if status != 204 || headers.Get("X-Pentagi-Workspace-Profile") != "fixed-owner-v1" {
		t.Fatalf("owner delete = %d", status)
	}
	status, _, headers = scopedAccessRequest(t, server, "POST", "/mcp", "synthetic-test-token", "", `{"jsonrpc":"2.0","id":3,"method":"initialize","params":{}}`, accessOwnerHeaders())
	if status != 200 || headers.Get("Mcp-Session-Id") != "bound-session-2" {
		t.Fatalf("new owned session = %d %+v", status, headers)
	}
	status, body, _ := scopedAccessRequest(t, server, "POST", "/mcp", "synthetic-test-token", session, `{"jsonrpc":"2.0","id":4,"method":"tools/list","params":{}}`, accessOwnerHeaders())
	if status != 404 {
		t.Fatalf("stale session survived replacement: %d %s", status, body)
	}
	status, _, _ = scopedAccessRequest(t, server, "DELETE", "/mcp", "synthetic-test-token", session, "", accessOwnerHeaders())
	if status != 404 {
		t.Fatalf("stale cleanup deleted replacement: %d", status)
	}
	status, _, _ = scopedAccessRequest(t, server, "POST", "/mcp", "synthetic-test-token", headers.Get("Mcp-Session-Id"), `{"jsonrpc":"2.0","id":5,"method":"tools/list","params":{}}`, accessOwnerHeaders())
	if status != 200 || server.Snapshot().Counters.SessionDeletes != 1 {
		t.Fatalf("stale cleanup damaged new session: status %d, counters %+v", status, server.Snapshot().Counters)
	}
}

func accessFixturePolicy() WorkspaceAccess {
	return WorkspaceAccess{Owner: AccessPrincipal{TenantID: "lab", UserID: 7, FlowID: 41}, WorkspaceID: "mock-workspace-001", InstanceID: "mock-instance-001", Generation: 1,
		OtherCredentials: []AccessCredential{{Token: "synthetic-other-token", Principal: AccessPrincipal{TenantID: "lab", UserID: 7, FlowID: 42}}}}
}

func accessOwnerHeaders() map[string]string {
	return map[string]string{"X-Pentagi-Tenant": "lab", "X-Pentagi-User": "7", "X-Pentagi-Flow": "41", "X-Pentagi-Workspace": "mock-workspace-001", "X-Pentagi-Instance": "mock-instance-001", "X-Pentagi-Generation": "1"}
}

func scopedAccessRequest(t *testing.T, server *Server, method, path, token, session, body string, fields map[string]string) (int, []byte, http.Header) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := strings.TrimSuffix(server.URL(), "/mcp") + path
	request, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Mcp-Session-Id", session)
	request.Header.Set("MCP-Protocol-Version", "2025-11-25")
	request.Header.Set("Content-Type", "application/json")
	for name, value := range fields {
		request.Header.Set(name, value)
	}
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil || len(data) > 65536 {
		t.Fatalf("bounded response read = %d, %v", len(data), err)
	}
	return response.StatusCode, data, response.Header.Clone()
}
