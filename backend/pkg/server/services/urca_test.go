package services

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"pentagi/pkg/controller"
	"pentagi/pkg/urca"
)

func TestURCA_Status_RequiresOwnedAuthenticatedFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name        string
		uid         uint64
		permissions []string
		foreign     bool
		code        int
	}{{"owner", 7, []string{"flows.view"}, false, 200}, {"no identity", 0, []string{"flows.view"}, false, 401}, {"no privilege", 7, nil, false, 403}, {"foreign row", 7, []string{"flows.view"}, true, 404}} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &URCAService{q: &mcpServiceDB{foreign: tc.foreign}, tenant: "test", assistant: &controller.URCAAssistant{}}
			router := gin.New()
			group := router.Group("")
			group.Use(func(c *gin.Context) { c.Set("uid", tc.uid); c.Set("prm", tc.permissions) })
			RegisterURCARoutes(group, svc)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", "/flows/41/urca", nil))
			if w.Code != tc.code || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if tc.code == 200 && !strings.Contains(w.Body.String(), `"enabled":false`) {
				t.Fatal("disabled feature not represented")
			}
		})
	}
}
func TestURCA_Submit_ValidatesBodyAndSeparatesViewFromEdit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, body string
		view       bool
		code       int
	}{{"unknown", `{"endpoint":"forged"}`, false, 400}, {"duplicate", `{"key":"first","key":"second"}`, false, 400}, {"trailing", `{} {}`, false, 400}, {"view only", `{}`, true, 403}, {"strict input", `{"key":"turn-key","expected_revision":"1","message":"observe"}`, false, 403}} {
		t.Run(tc.name, func(t *testing.T) {
			runtime := urca.NewRuntime(nil, &urca.Binding{Config: urca.Config{Owner: urca.Owner{Tenant: "other", User: 8, Flow: 42}}}, nil, nil, func(context.Context, urca.Owner) error { return urca.ErrDenied })
			svc := &URCAService{q: &mcpServiceDB{}, tenant: "test", assistant: &controller.URCAAssistant{Runtime: runtime}}
			router := gin.New()
			group := router.Group("")
			group.Use(func(c *gin.Context) {
				c.Set("uid", uint64(7))
				permission := "flows.edit"
				if tc.view {
					permission = "flows.view"
				}
				c.Set("prm", []string{permission})
			})
			RegisterURCARoutes(group, svc)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("POST", "/flows/41/urca/conversations/conv/turns", strings.NewReader(tc.body)))
			if w.Code != tc.code {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}
