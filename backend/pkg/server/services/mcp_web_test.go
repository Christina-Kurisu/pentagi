package services

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"pentagi/pkg/controller"
)

type mcpWebRuntime struct {
	mcpRuntime
	received []controller.MCPWebRequest
}

func (r *mcpWebRuntime) WebRequest(ctx context.Context, _, _ int64, request controller.MCPWebRequest) (controller.MCPWebResponse, error) {
	if err := ctx.Err(); err != nil {
		return controller.MCPWebResponse{}, err
	}
	r.received = append(r.received, request)
	return controller.MCPWebResponse{Generation: "18446744073709551615", Message: "choose a tool"}, nil
}
func TestMCPWeb_WebRequest_ValidatesExactBodyAndRequiresEdit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, body string
		view       bool
		status     int
	}{
		{"exact large generation", `{"generation":"18446744073709551615","policy_revision":"2","instance_id":"instance-current","request_id":"id","mode":"chat","message":"Read status","model_binding":"qualified-revision"}`, false, 200},
		{"unknown field", `{"generation":1,"policy_revision":2,"endpoint":"http://other/"}`, false, 400},
		{"duplicate key", `{"generation":1,"generation":2,"policy_revision":2}`, false, 400},
		{"case alias", `{"Generation":1,"policy_revision":2}`, false, 400},
		{"trailing value", `{"generation":1,"policy_revision":2} {}`, false, 400},
		{"view cannot request", `{"generation":1,"policy_revision":2}`, true, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runtime := &mcpWebRuntime{}
			svc := &MCPService{q: &mcpServiceDB{}, runtime: runtime}
			router := gin.New()
			group := router.Group("")
			group.Use(func(c *gin.Context) {
				c.Set("uid", uint64(7))
				if tc.view {
					c.Set("prm", []string{"flows.view"})
				} else {
					c.Set("prm", []string{"flows.edit"})
				}
			})
			RegisterMCPRoutes(group, svc)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest("POST", "/flows/41/mcp/requests", strings.NewReader(tc.body)))
			if res.Code != tc.status {
				t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
			}
			if tc.status == 200 {
				if len(runtime.received) != 1 || runtime.received[0].Generation != 18446744073709551615 || runtime.received[0].InstanceID != "instance-current" || runtime.received[0].ModelBinding != "qualified-revision" || res.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("request=%+v", runtime.received)
				}
			} else if len(runtime.received) != 0 {
				t.Fatal("invalid body dispatched")
			}
		})
	}
}
