package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"pentagi/pkg/mcp/disclosure"
	"strings"
	"testing"

	"pentagi/pkg/config"
	"pentagi/pkg/controller"
	"pentagi/pkg/database"

	"github.com/gin-gonic/gin"
)

type mcpServiceDB struct {
	database.Querier
	queries int
	foreign bool
}

func (q *mcpServiceDB) GetUserFlow(ctx context.Context, p database.GetUserFlowParams) (database.Flow, error) {
	if err := ctx.Err(); err != nil {
		return database.Flow{}, err
	}
	q.queries++
	if p.ID != 41 || p.UserID != 7 {
		return database.Flow{}, sql.ErrNoRows
	}
	user := int64(7)
	if q.foreign {
		user = 8
	}
	return database.Flow{ID: 41, UserID: user}, nil
}

func TestMCP_GetState_AndControlsRequirePrivilegesAndExactFlowOwner(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name                     string
		uid                      uint64
		privileges               []string
		flow, method, path, body string
		status                   int
		foreign                  bool
	}{
		{name: "owned disabled status", uid: 7, privileges: []string{"flows.view"}, flow: "41", method: "GET", status: 200},
		{name: "anonymous", privileges: []string{"flows.view"}, flow: "41", method: "GET", status: 401},
		{name: "missing privilege", uid: 7, flow: "41", method: "GET", status: 403},
		{name: "foreign user", uid: 8, privileges: []string{"flows.view"}, flow: "41", method: "GET", status: 404},
		{name: "admin cannot take foreign workspace", uid: 8, privileges: []string{"flows.view", "flows.edit", "flows.admin"}, flow: "41", method: "POST", path: "/halt", body: `{"generation":"1","policy_revision":"1"}`, status: 404},
		{name: "foreign flow", uid: 7, privileges: []string{"flows.view"}, flow: "42", method: "GET", status: 404},
		{name: "row identity checked", uid: 7, privileges: []string{"flows.view"}, flow: "41", method: "GET", foreign: true, status: 404},
		{name: "view cannot halt", uid: 7, privileges: []string{"flows.view"}, flow: "41", method: "POST", path: "/halt", body: `{"generation":"1","policy_revision":"1"}`, status: 403},
		{name: "arbitrary server rejected", uid: 7, privileges: []string{"flows.edit"}, flow: "41", method: "POST", path: "/run", body: `{"generation":1,"policy_revision":1,"server":"other"}`, status: 400},
		{name: "duplicate generation rejected", uid: 7, privileges: []string{"flows.edit"}, flow: "41", method: "POST", path: "/halt", body: `{"generation":1,"generation":2,"policy_revision":1}`, status: 400},
		{name: "case alias rejected", uid: 7, privileges: []string{"flows.edit"}, flow: "41", method: "POST", path: "/prepare", body: `{"Generation":1,"policy_revision":1}`, status: 400},
		{name: "disabled control does not start", uid: 7, privileges: []string{"flows.edit"}, flow: "41", method: "POST", path: "/prepare", body: `{"generation":"18446744073709551615","policy_revision":"1"}`, status: 409},
		{name: "foreign result", uid: 8, privileges: []string{"flows.view"}, flow: "41", method: "GET", path: "/results/call?generation=1", status: 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := &mcpServiceDB{foreign: tc.foreign}
			svc := NewMCPService(q, &config.Config{TenantID: "lab"}, nil)
			router := gin.New()
			group := router.Group("")
			group.Use(func(c *gin.Context) { c.Set("uid", tc.uid); c.Set("prm", tc.privileges) })
			RegisterMCPRoutes(group, svc)
			request := httptest.NewRequest(tc.method, "/flows/"+tc.flow+"/mcp"+tc.path, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if response.Code == http.StatusOK && (!strings.Contains(response.Body.String(), `"enabled":false`) || response.Header().Get("Cache-Control") != "no-store") {
				t.Fatalf("disabled metadata is not truthful/private: %s", response.Body.String())
			}
			if (tc.uid == 0 || len(tc.privileges) == 0 || tc.name == "view cannot halt") && q.queries != 0 {
				t.Fatal("authorization performed data access")
			}
		})
	}
}

type mcpResultRuntime struct {
	mcpRuntime
	private bool
}

func (r *mcpResultRuntime) Result(ctx context.Context, user, flow int64, call string, generation uint64) (json.RawMessage, error) {
	r.private = disclosure.Restricted(ctx) && user == 7 && flow == 41 && call == "owned-call" && generation == 1
	return json.RawMessage(`{"version":1,"untrusted":true,"address":18446744073709551615,"text":"<img src=x>"}`), nil
}
func TestMCP_Result_ServesExactPrivateBytesWithoutAJSONNumberRoundTrip(t *testing.T) {
	gin.SetMode(gin.TestMode)
	runtime := &mcpResultRuntime{}
	svc := &MCPService{q: &mcpServiceDB{}, runtime: runtime}
	router := gin.New()
	group := router.Group("")
	group.Use(func(c *gin.Context) { c.Set("uid", uint64(7)); c.Set("prm", []string{"flows.view"}) })
	RegisterMCPRoutes(group, svc)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "/flows/41/mcp/results/owned-call?generation=1", nil))
	if response.Code != 200 || response.Body.String() != `{"version":1,"untrusted":true,"address":18446744073709551615,"text":"<img src=x>"}` || !runtime.private || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("result response=%s private=%v", response.Body.String(), runtime.private)
	}
}

type mcpInvestigationRuntime struct {
	mcpRuntime
	called bool
}

func (r *mcpInvestigationRuntime) Investigate(ctx context.Context, user, flow int64, action controller.MCPAction) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r.called = user == 7 && flow == 41 && action.Generation == 18446744073709551615 && action.PolicyRevision == 2 && action.RequestID == "304ca0d5-1d51-4d13-9cc9-10e2ef0baeed"
	return nil
}
func (r *mcpInvestigationRuntime) State(ctx context.Context, user, flow int64) (controller.MCPState, error) {
	return controller.MCPState{}, ctx.Err()
}
func TestMCP_Investigate_RoutesOnlyAuthorizedOwnedRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name        string
		user        uint64
		permissions []string
		status      int
		called      bool
	}{{"owned", 7, []string{"flows.edit"}, 200, true}, {"read only", 7, []string{"flows.view"}, 403, false}, {"foreign owner", 8, []string{"flows.edit", "flows.admin"}, 404, false}} {
		t.Run(tc.name, func(t *testing.T) {
			runtime := &mcpInvestigationRuntime{}
			svc := &MCPService{q: &mcpServiceDB{}, runtime: runtime}
			router := gin.New()
			group := router.Group("")
			group.Use(func(c *gin.Context) { c.Set("uid", tc.user); c.Set("prm", tc.permissions) })
			RegisterMCPRoutes(group, svc)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest("POST", "/flows/41/mcp/investigate", strings.NewReader(`{"generation":"18446744073709551615","policy_revision":"2","request_id":"304ca0d5-1d51-4d13-9cc9-10e2ef0baeed"}`)))
			if response.Code != tc.status || runtime.called != tc.called {
				t.Fatalf("status=%d called=%v body=%s", response.Code, runtime.called, response.Body.String())
			}
		})
	}
}
