package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"pentagi/pkg/controller"
	"pentagi/pkg/server/response"

	"github.com/gin-gonic/gin"
)

func decodeMCPWebRequest(c *gin.Context) (controller.MCPWebRequest, bool) {
	var request controller.MCPWebRequest
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 24576))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return request, false
	}
	seen := map[string]bool{}
	for decoder.More() {
		key, err := decoder.Token()
		name, ok := key.(string)
		if err != nil || !ok || seen[name] {
			return request, false
		}
		seen[name] = true
		switch name {
		case "generation", "policy_revision":
			var number json.Number
			err = decoder.Decode(&number)
			if err == nil {
				var value uint64
				value, err = strconv.ParseUint(number.String(), 10, 64)
				if name == "generation" {
					request.Generation = value
				} else {
					request.PolicyRevision = value
				}
			}
		case "request_id":
			err = decoder.Decode(&request.RequestID)
		case "instance_id":
			err = decoder.Decode(&request.InstanceID)
		case "model_binding":
			err = decoder.Decode(&request.ModelBinding)
		case "mode":
			err = decoder.Decode(&request.Mode)
		case "message":
			err = decoder.Decode(&request.Message)
		case "tool":
			err = decoder.Decode(&request.Tool)
		case "arguments_json":
			err = decoder.Decode(&request.ArgumentsJSON)
		case "contract_sha256":
			err = decoder.Decode(&request.ContractSHA256)
		case "catalog_revision":
			err = decoder.Decode(&request.CatalogRevision)
		default:
			return request, false
		}
		if err != nil {
			return request, false
		}
	}
	if _, err = decoder.Token(); err != nil {
		return request, false
	}
	return request, decoder.Decode(new(any)) == io.EOF && request.Generation > 0 && request.PolicyRevision > 0
}

// @Summary List approved tools for the owned MCP workspace
// @Tags MCP
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "Flow ID"
// @Success 200 {object} response.successResp{data=[]controller.MCPWebTool}
// @Failure 403 {object} response.errorResp
// @Router /flows/{flowID}/mcp/tools [get]
func (s *MCPService) WebTools(c *gin.Context) {
	user, flow, ok := s.owner(c, false)
	if !ok {
		return
	}
	list, err := s.runtime.WebTools(c.Request.Context(), user, flow)
	if err != nil {
		mcpFailure(c, err)
		return
	}
	response.Success(c, http.StatusOK, list)
}

// @Summary Submit one chat-planned or direct approved MCP request
// @Tags MCP
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "Flow ID"
// @Param request body controller.MCPWebRequest true "Request and expected workspace version"
// @Success 200 {object} response.successResp{data=controller.MCPWebResponse}
// @Failure 400 {object} response.errorResp
// @Failure 403 {object} response.errorResp
// @Failure 409 {object} response.errorResp
// @Router /flows/{flowID}/mcp/requests [post]
func (s *MCPService) WebRequest(c *gin.Context) {
	user, flow, ok := s.owner(c, true)
	if !ok {
		return
	}
	request, ok := decodeMCPWebRequest(c)
	if !ok {
		c.JSON(400, gin.H{"status": "error", "msg": "Invalid MCP web request"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 90*time.Second)
	defer cancel()
	reply, err := s.runtime.WebRequest(ctx, user, flow, request)
	if err != nil {
		mcpFailure(c, err)
		return
	}
	response.Success(c, http.StatusOK, reply)
}
