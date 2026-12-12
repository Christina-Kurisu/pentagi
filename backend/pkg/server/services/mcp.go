package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"pentagi/pkg/config"
	"pentagi/pkg/controller"
	"pentagi/pkg/database"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/server/auth"
	"pentagi/pkg/server/response"

	"github.com/gin-gonic/gin"
)

type mcpRuntime interface {
	WebTools(context.Context, int64, int64) ([]controller.MCPWebTool, error)
	WebRequest(context.Context, int64, int64, controller.MCPWebRequest) (controller.MCPWebResponse, error)
	State(context.Context, int64, int64) (controller.MCPState, error)
	Prepare(context.Context, int64, int64, controller.MCPAction) error
	Run(context.Context, int64, int64, controller.MCPAction) error
	Investigate(context.Context, int64, int64, controller.MCPAction) error
	Halt(context.Context, int64, int64, uint64) error
	Reconcile(context.Context, int64, int64, controller.MCPAction) error
	Result(context.Context, int64, int64, string, uint64) (json.RawMessage, error)
}

type MCPService struct {
	q       database.Querier
	runtime mcpRuntime
}

func NewMCPService(q database.Querier, cfg *config.Config, fc controller.FlowController) *MCPService {
	var runtime *controller.MCPRuntime
	if mounted, ok := fc.(interface{ MCPRuntime() *controller.MCPRuntime }); ok {
		runtime = mounted.MCPRuntime()
	}
	if runtime == nil {
		runtime = controller.NewMCPRuntime(q, cfg, nil, nil)
	}
	return &MCPService{q: q, runtime: runtime}
}

func (s *MCPService) owner(c *gin.Context, edit bool) (int64, int64, bool) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	user := c.GetUint64("uid")
	flow, err := strconv.ParseInt(c.Param("flowID"), 10, 64)
	if user == 0 || user > 9223372036854775807 {
		c.AbortWithStatusJSON(401, gin.H{"status": "error", "msg": "Authentication required"})
		return 0, 0, false
	}
	privilege := "flows.view"
	if edit {
		privilege = "flows.edit"
	}
	permissions := c.GetStringSlice("prm")
	if !slices.Contains(permissions, privilege) && !slices.Contains(permissions, "flows.admin") {
		c.AbortWithStatusJSON(403, gin.H{"status": "error", "msg": "MCP access denied"})
		return 0, 0, false
	}
	if err != nil || flow <= 0 {
		c.AbortWithStatusJSON(400, gin.H{"status": "error", "msg": "Invalid flow"})
		return 0, 0, false
	}
	row, err := s.q.GetUserFlow(c.Request.Context(), database.GetUserFlowParams{ID: flow, UserID: int64(user)})
	if err != nil || row.ID != flow || row.UserID != int64(user) || row.DeletedAt.Valid {
		c.AbortWithStatusJSON(404, gin.H{"status": "error", "msg": "Flow unavailable"})
		return 0, 0, false
	}
	return int64(user), flow, true
}

func mcpAction(c *gin.Context) (controller.MCPAction, bool) {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1024))
	seen := map[string]bool{}
	var action controller.MCPAction
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return action, false
	}
	for decoder.More() {
		key, err := decoder.Token()
		name, ok := key.(string)
		if err != nil || !ok || seen[name] {
			return action, false
		}
		seen[name] = true
		switch name {
		case "generation":
			var number json.Number
			err = decoder.Decode(&number)
			if err == nil {
				action.Generation, err = strconv.ParseUint(number.String(), 10, 64)
			}
		case "request_id":
			err = decoder.Decode(&action.RequestID)
		case "policy_revision":
			var number json.Number
			err = decoder.Decode(&number)
			if err == nil {
				action.PolicyRevision, err = strconv.ParseUint(number.String(), 10, 64)
			}
		default:
			return action, false
		}
		if err != nil {
			return action, false
		}
	}
	if _, err = decoder.Token(); err != nil {
		return action, false
	}
	if decoder.Decode(new(any)) != io.EOF || action.Generation == 0 || action.PolicyRevision == 0 {
		return action, false
	}
	return action, true
}

func mcpFailure(c *gin.Context, err error) {
	status := http.StatusConflict
	if errors.Is(err, controller.ErrMCPDenied) {
		status = http.StatusForbidden
	}
	c.JSON(status, gin.H{"status": "error", "msg": "MCP operation refused; refresh owned workspace status"})
}

// GetState exposes owned metadata only; it never proves native readiness.
// @Summary Get owned MCP workspace status
// @Tags MCP
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "Flow ID"
// @Success 200 {object} response.successResp{data=controller.MCPState}
// @Failure 403 {object} response.errorResp
// @Failure 404 {object} response.errorResp
// @Router /flows/{flowID}/mcp [get]
func (s *MCPService) GetState(c *gin.Context) {
	user, flow, ok := s.owner(c, false)
	if !ok {
		return
	}
	state, err := s.runtime.State(c.Request.Context(), user, flow)
	if err != nil {
		mcpFailure(c, err)
		return
	}
	response.Success(c, http.StatusOK, state)
}

// @Summary Prepare the owned synthetic MCP endpoint
// @Tags MCP
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "Flow ID"
// @Param request body controller.MCPAction true "Expected generation and policy revision"
// @Success 200 {object} response.successResp{data=controller.MCPState}
// @Failure 409 {object} response.errorResp
// @Router /flows/{flowID}/mcp/prepare [post]
func (s *MCPService) Prepare(c *gin.Context) { s.act(c, "prepare") }

// @Summary Run one owned local-mock MCP step
// @Tags MCP
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "Flow ID"
// @Param request body controller.MCPAction true "Expected generation and policy revision"
// @Success 200 {object} response.successResp{data=controller.MCPState}
// @Failure 409 {object} response.errorResp
// @Router /flows/{flowID}/mcp/run [post]
func (s *MCPService) Run(c *gin.Context) { s.act(c, "run") }

// @Summary Run one owned synthetic investigation and retain its report
// @Tags MCP
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "Flow ID"
// @Param request body controller.MCPAction true "Expected generation, revision and idempotency UUID"
// @Success 200 {object} response.successResp{data=controller.MCPState}
// @Failure 409 {object} response.errorResp
// @Router /flows/{flowID}/mcp/investigate [post]
func (s *MCPService) Investigate(c *gin.Context) { s.act(c, "investigate") }

// @Summary Halt owned MCP admission without asserting remote cancellation
// @Tags MCP
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "Flow ID"
// @Param request body controller.MCPAction true "Expected generation; policy revision does not gate cleanup"
// @Success 200 {object} response.successResp{data=controller.MCPState}
// @Failure 409 {object} response.errorResp
// @Router /flows/{flowID}/mcp/halt [post]
func (s *MCPService) Halt(c *gin.Context) { s.act(c, "halt") }

// @Summary Reconcile sealed MCP invocation metadata with native logs
// @Tags MCP
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "Flow ID"
// @Param request body controller.MCPAction true "Expected generation and policy revision"
// @Success 200 {object} response.successResp{data=controller.MCPState}
// @Failure 409 {object} response.errorResp
// @Router /flows/{flowID}/mcp/reconcile [post]
func (s *MCPService) Reconcile(c *gin.Context) { s.act(c, "reconcile") }

func (s *MCPService) act(c *gin.Context, operation string) {
	user, flow, ok := s.owner(c, true)
	if !ok {
		return
	}
	action, ok := mcpAction(c)
	if !ok {
		c.JSON(400, gin.H{"status": "error", "msg": "Invalid MCP control request"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	var err error
	switch operation {
	case "prepare":
		err = s.runtime.Prepare(ctx, user, flow, action)
	case "investigate":
		err = s.runtime.Investigate(ctx, user, flow, action)
	case "run":
		err = s.runtime.Run(ctx, user, flow, action)
	case "halt":
		err = s.runtime.Halt(ctx, user, flow, action.Generation)
	case "reconcile":
		err = s.runtime.Reconcile(ctx, user, flow, action)
	}
	if err != nil {
		mcpFailure(c, err)
		return
	}
	state, err := s.runtime.State(c.Request.Context(), user, flow)
	if err != nil {
		mcpFailure(c, err)
		return
	}
	response.Success(c, http.StatusOK, state)
}

// @Summary Read an owned retained untrusted MCP observation
// @Tags MCP
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "Flow ID"
// @Param callID path string true "Invocation ID"
// @Param generation query int true "Original invocation generation"
// @Success 200 {object} object
// @Failure 409 {object} response.errorResp
// @Router /flows/{flowID}/mcp/results/{callID} [get]
func (s *MCPService) Result(c *gin.Context) {
	user, flow, ok := s.owner(c, false)
	if !ok {
		return
	}
	generation, err := strconv.ParseUint(c.Query("generation"), 10, 64)
	if err != nil || generation == 0 {
		c.JSON(400, gin.H{"status": "error", "msg": "Invalid result generation"})
		return
	}
	ctx := disclosure.Restrict(c.Request.Context(), disclosure.Policy{}, false)
	raw, err := s.runtime.Result(ctx, user, flow, c.Param("callID"), generation)
	if err != nil {
		mcpFailure(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", raw)
}

func RegisterMCPRoutes(parent *gin.RouterGroup, svc *MCPService) {
	group := parent.Group("/flows/:flowID/mcp")
	group.GET("", auth.PrivilegesRequired("flows.view"), svc.GetState)
	group.GET("/tools", auth.PrivilegesRequired("flows.view"), svc.WebTools)
	group.POST("/requests", auth.PrivilegesRequired("flows.edit"), svc.WebRequest)
	group.GET("/results/:callID", auth.PrivilegesRequired("flows.view"), svc.Result)
	group.POST("/prepare", auth.PrivilegesRequired("flows.edit"), svc.Prepare)
	group.POST("/investigate", auth.PrivilegesRequired("flows.edit"), svc.Investigate)
	group.POST("/run", auth.PrivilegesRequired("flows.edit"), svc.Run)
	group.POST("/halt", auth.PrivilegesRequired("flows.edit"), svc.Halt)
	group.POST("/reconcile", auth.PrivilegesRequired("flows.edit"), svc.Reconcile)
}
