package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	ErrInvalidApprovalPolicy = errors.New("invalid MCP approval policy")
	ErrNotApproved           = errors.New("MCP tool contract is not approved")
	approvalDigestPattern    = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

type ToolApproval struct {
	Server         string
	RawName        string
	ContractSHA256 string
}

// ApprovalPolicy is an immutable operator-supplied contract allowlist. Nil and
// zero values deny calls. It does not grant role, flow or workspace authority.
type ApprovalPolicy struct {
	enabled   bool
	approvals map[approvalKey]string
}

type approvalKey struct{ server, tool string }

// NewApprovalPolicy copies validated approvals without I/O. At most 16,384
// approvals cover the configuration's maximum of 16 servers with 1,024 tools each.
func NewApprovalPolicy(enabled bool, approvals []ToolApproval) (*ApprovalPolicy, error) {
	if len(approvals) > 16384 {
		return nil, ErrInvalidApprovalPolicy
	}
	policy := &ApprovalPolicy{enabled: enabled, approvals: make(map[approvalKey]string, len(approvals))}
	for _, approval := range approvals {
		if !serverNamePattern.MatchString(approval.Server) || !rawToolNamePattern.MatchString(approval.RawName) || !approvalDigestPattern.MatchString(approval.ContractSHA256) {
			return nil, ErrInvalidApprovalPolicy
		}
		key := approvalKey{server: approval.Server, tool: approval.RawName}
		if _, exists := policy.approvals[key]; exists {
			return nil, ErrInvalidApprovalPolicy
		}
		policy.approvals[key] = approval.ContractSHA256
	}
	return policy, nil
}

// CallApprovedTool accepts only a reviewed model name from this client's current
// catalog. The policy is trusted caller configuration, never model-selected data.
// This contract gate needs role and workspace admission before production use.
func (c *Client) CallApprovedTool(ctx context.Context, policy *ApprovalPolicy, modelName string, arguments json.RawMessage) (*protocol.CallToolResult, error) {
	return c.callTool(ctx, modelName, arguments, func(*requestScope) (string, error) {
		return c.approvedTool(policy, modelName)
	})
}

func (c *Client) approvedTool(policy *ApprovalPolicy, modelName string) (string, error) {
	if policy == nil {
		return "", denyApproval("approval_policy_required")
	}
	if !policy.enabled {
		return "", denyApproval("approval_policy_disabled")
	}
	tool, err := c.currentTool(modelName)
	if err != nil {
		return "", err
	}
	digest, approved := policy.approvals[approvalKey{server: c.config.Name, tool: tool.RawName}]
	if !approved {
		return "", denyApproval("tool_not_approved")
	}
	if digest != tool.ContractSHA256 {
		return "", denyApproval("contract_not_approved")
	}
	return tool.RawName, nil
}

func (c *Client) currentTool(modelName string) (CatalogTool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.catalog == nil || !c.catalogCurrent || c.broken || c.closing {
		return CatalogTool{}, denyApproval("catalog_not_current")
	}
	for _, tool := range c.catalog.Tools {
		if tool.ModelName == modelName {
			return tool, nil
		}
	}
	return CatalogTool{}, denyApproval("tool_not_approved")
}

func denyApproval(kind string) *RequestError {
	return &RequestError{Operation: "call_tool", Kind: kind, Outcome: NotDispatched, cause: ErrNotApproved}
}
