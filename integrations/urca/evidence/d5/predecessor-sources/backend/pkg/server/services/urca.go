package services

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	"pentagi/pkg/config"
	"pentagi/pkg/controller"
	"pentagi/pkg/database"

	"pentagi/pkg/server/response"
	"pentagi/pkg/urca"
)

type URCAService struct {
	q         database.Querier
	tenant    string
	assistant *controller.URCAAssistant
}

func NewURCAService(q database.Querier, cfg *config.Config) *URCAService {
	return &URCAService{q: q, tenant: cfg.TenantID, assistant: controller.NewURCAAssistant(q, cfg)}
}
func RegisterURCARoutes(group *gin.RouterGroup, s *URCAService) {
	group.GET("/flows/:flowID/urca", s.Status)
	group.GET("/flows/:flowID/urca/conversations", s.List)
	group.POST("/flows/:flowID/urca/conversations", s.Create)
	group.GET("/flows/:flowID/urca/conversations/:conversationID", s.Read)
	group.POST("/flows/:flowID/urca/conversations/:conversationID/turns", s.Submit)
	group.POST("/flows/:flowID/urca/conversations/:conversationID/turns/:turnID/cancel", s.Cancel)
	group.POST("/flows/:flowID/urca/conversations/:conversationID/recover", s.Recover)
}
func (s *URCAService) owner(c *gin.Context, edit bool) (urca.Owner, bool) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	uid := c.GetUint64("uid")
	flow, e := strconv.ParseInt(c.Param("flowID"), 10, 64)
	if uid == 0 || uid > 9223372036854775807 {
		c.AbortWithStatus(401)
		return urca.Owner{}, false
	}
	permission := "flows.view"
	if edit {
		permission = "flows.edit"
	}
	permissions := c.GetStringSlice("prm")
	if !slices.Contains(permissions, permission) && !slices.Contains(permissions, "flows.admin") {
		c.AbortWithStatus(403)
		return urca.Owner{}, false
	}
	if e != nil || flow <= 0 {
		c.AbortWithStatus(400)
		return urca.Owner{}, false
	}
	row, e := s.q.GetUserFlow(c.Request.Context(), database.GetUserFlowParams{ID: flow, UserID: int64(uid)})
	if e != nil || row.ID != flow || row.UserID != int64(uid) || row.DeletedAt.Valid {
		c.AbortWithStatus(404)
		return urca.Owner{}, false
	}
	return urca.Owner{Tenant: s.tenant, User: int64(uid), Flow: flow}, true
}
func (s *URCAService) available(c *gin.Context) bool {
	if s.assistant.Runtime == nil {
		c.JSON(503, gin.H{"status": "error", "msg": "URCA research is unavailable"})
		return false
	}
	return true
}
func (s *URCAService) Status(c *gin.Context) {
	o, ok := s.owner(c, false)
	if !ok {
		return
	}
	status := gin.H{"enabled": s.assistant.Enabled, "ready": false, "target": "urca", "role": "assistant"}
	if s.assistant.Ready && s.assistant.Binding.Config.Owner == o {
		status["ready"] = s.assistant.Runtime.Ready(c.Request.Context(), o)
		status["model"] = s.assistant.Binding.ModelName
		status["binding"] = s.assistant.Binding.Revision
		status["context"] = s.assistant.Binding.ResearchContext()
		if f := s.assistant.Binding.Config.File; f != nil {
			status["profile_id"] = f.Profile
			status["artifact"] = f.ArtifactLabel
			status["provider"] = f.ProviderLabel
			status["procedure"] = f.Procedure
		}
	}
	response.Success(c, 200, status)
}
func (s *URCAService) Create(c *gin.Context) {
	o, ok := s.owner(c, true)
	if !ok || !s.available(c) {
		return
	}
	var empty struct{}
	if !urcaBody(c, &empty) {
		return
	}
	v, e := s.assistant.Runtime.Create(c.Request.Context(), o)
	urcaResponse(c, urca.Public(v), e, 201)
}
func (s *URCAService) List(c *gin.Context) {
	o, ok := s.owner(c, false)
	if !ok || !s.available(c) {
		return
	}
	v, e := s.assistant.Runtime.List(c.Request.Context(), o)
	for i := range v {
		v[i] = urca.Public(v[i])
	}
	urcaResponse(c, v, e, 200)
}
func (s *URCAService) Read(c *gin.Context) {
	o, ok := s.owner(c, false)
	if !ok || !s.available(c) {
		return
	}
	v, e := s.assistant.Runtime.Read(c.Request.Context(), o, c.Param("conversationID"))
	urcaResponse(c, urca.Public(v), e, 200)
}
func (s *URCAService) Submit(c *gin.Context) {
	o, ok := s.owner(c, true)
	if !ok || !s.available(c) {
		return
	}
	var input urca.Submit
	if !urcaBody(c, &input) {
		return
	}
	v, e := s.assistant.Runtime.Submit(c.Request.Context(), o, c.Param("conversationID"), input)
	urcaResponse(c, urca.Public(v), e, 202)
}
func (s *URCAService) Cancel(c *gin.Context) {
	o, ok := s.owner(c, true)
	if !ok || !s.available(c) {
		return
	}
	var empty struct{}
	if !urcaBody(c, &empty) {
		return
	}
	v, e := s.assistant.Runtime.Cancel(c.Request.Context(), o, c.Param("conversationID"), c.Param("turnID"))
	urcaResponse(c, urca.Public(v), e, 202)
}
func (s *URCAService) Recover(c *gin.Context) {
	o, ok := s.owner(c, true)
	if !ok || !s.available(c) {
		return
	}
	var empty struct{}
	if !urcaBody(c, &empty) {
		return
	}
	v, e := s.assistant.Runtime.Recover(c.Request.Context(), o, c.Param("conversationID"))
	urcaResponse(c, urca.Public(v), e, 200)
}
func urcaResponse(c *gin.Context, value any, e error, status int) {
	if e != nil {
		code := 503
		if errors.Is(e, urca.ErrDenied) {
			code = 403
		}
		if errors.Is(e, urca.ErrConflict) {
			code = 409
		}
		c.JSON(code, gin.H{"status": "error", "msg": "URCA request refused; refresh the conversation and inspect known operations"})
		return
	}
	response.Success(c, status, value)
}
func urcaBody(c *gin.Context, target any) bool {
	raw, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	if e != nil {
		c.AbortWithStatus(400)
		return false
	}
	if urca.DecodeRequest(raw, target) != nil {
		c.AbortWithStatus(400)
		return false
	}
	return true
}
