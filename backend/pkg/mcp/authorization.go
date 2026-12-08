package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"sync"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	ErrInvalidAuthorizationPolicy = errors.New("invalid MCP authorization policy")
	ErrPolicyRevisionConflict     = errors.New("MCP policy revision conflict")
	agentRolePattern              = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

// Principal must come from authenticated server/executor state, never tool input.
// Empty TenantID selects the application's single-instance namespace.
type Principal struct {
	TenantID  string
	UserID    int64
	AgentRole string
}

type ScopedToolApproval struct {
	ToolApproval
	Principals []Principal
}

type AuthorizationPolicy struct {
	Enabled   bool
	Approvals []ScopedToolApproval
}

// AuthorizationContext pins the revision reviewed by a caller's tool definition.
// Zero and stale revisions deny; callers must explicitly adopt a replacement.
type AuthorizationContext struct {
	Principal      Principal
	PolicyRevision uint64
}

// PolicyAuthority owns one in-memory policy generation. Its zero value denies.
// Replacement and local dispatch-attempt admission share the same mutex.
type PolicyAuthority struct {
	mu       sync.Mutex
	revision uint64
	policy   *authorizationSnapshot
}

type authorizationSnapshot struct {
	contracts  *ApprovalPolicy
	principals map[approvalKey]map[Principal]struct{}
}

// NewPolicyAuthority validates and copies policy input without I/O, starting at
// revision 1. Its owner must outlive cached callers and all uses of that policy.
func NewPolicyAuthority(config AuthorizationPolicy) (*PolicyAuthority, error) {
	policy, err := compileAuthorizationPolicy(config)
	if err != nil {
		return nil, err
	}
	return &PolicyAuthority{revision: 1, policy: policy}, nil
}

func (a *PolicyAuthority) Revision() uint64 {
	if a == nil {
		return 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.revision
}

// Replace atomically publishes a fully validated copy only at expectedRevision.
// It returns 0 on error, leaves the current policy intact and performs no I/O.
func (a *PolicyAuthority) Replace(expectedRevision uint64, config AuthorizationPolicy) (uint64, error) {
	if a == nil {
		return 0, ErrInvalidAuthorizationPolicy
	}
	policy, err := compileAuthorizationPolicy(config)
	if err != nil {
		return 0, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.revision == 0 || a.revision != expectedRevision || a.revision == math.MaxUint64 {
		return 0, ErrPolicyRevisionConflict
	}
	a.policy = policy
	a.revision++
	return a.revision, nil
}

// CallAuthorizedTool checks current exact principal/contract grants at the local
// HTTP attempt boundary. An already attempted call is not cancelled by revocation.
// Workspace ownership and authenticated production routing remain separate gates.
func (c *Client) CallAuthorizedTool(ctx context.Context, authority *PolicyAuthority, caller AuthorizationContext, modelName string, arguments json.RawMessage) (*protocol.CallToolResult, error) {
	return c.callTool(ctx, modelName, arguments, func(scope *requestScope) (string, error) {
		tool, err := c.currentTool(modelName)
		if err != nil {
			return "", err
		}
		scope.authorizedTool = tool.RawName
		scope.authority, scope.authorizationCaller = authority, caller
		scope.admit = func() *RequestError {
			return authority.admit(scope, caller, c.config.Name, tool.RawName, tool.ContractSHA256)
		}
		return tool.RawName, nil
	})
}

func (a *PolicyAuthority) admit(scope *requestScope, caller AuthorizationContext, server, name, digest string) *RequestError {
	if a == nil {
		return denyApproval("policy_authority_required")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if fault := a.callerFaultLocked(caller); fault != nil {
		return fault
	}
	if fault := a.toolFaultLocked(caller, server, name, digest); fault != nil {
		return fault
	}
	if scope.dispatched.Load() {
		return denyApproval("dispatch_already_attempted")
	}
	scope.dispatched.Store(true)
	return nil
}

func (a *PolicyAuthority) callerFaultLocked(caller AuthorizationContext) *RequestError {
	if a.policy == nil || a.revision == 0 {
		return denyApproval("policy_authority_required")
	}
	if caller.PolicyRevision == 0 || caller.PolicyRevision != a.revision {
		return denyApproval("stale_policy_revision")
	}
	if !validPrincipal(caller.Principal) {
		return denyApproval("invalid_principal")
	}
	if !a.policy.contracts.enabled {
		return denyApproval("approval_policy_disabled")
	}
	return nil
}

func compileAuthorizationPolicy(config AuthorizationPolicy) (*authorizationSnapshot, error) {
	if len(config.Approvals) > 16384 {
		return nil, ErrInvalidAuthorizationPolicy
	}
	contracts := make([]ToolApproval, len(config.Approvals))
	principals := make(map[approvalKey]map[Principal]struct{}, len(config.Approvals))
	total := 0
	for index, approval := range config.Approvals {
		total += len(approval.Principals)
		if len(approval.Principals) == 0 || len(approval.Principals) > 64 || total > 65536 {
			return nil, ErrInvalidAuthorizationPolicy
		}
		contracts[index] = approval.ToolApproval
		allowed := make(map[Principal]struct{}, len(approval.Principals))
		for _, principal := range approval.Principals {
			if !validPrincipal(principal) {
				return nil, ErrInvalidAuthorizationPolicy
			}
			if _, duplicate := allowed[principal]; duplicate {
				return nil, ErrInvalidAuthorizationPolicy
			}
			allowed[principal] = struct{}{}
		}
		principals[approvalKey{server: approval.Server, tool: approval.RawName}] = allowed
	}
	policy, err := NewApprovalPolicy(config.Enabled, contracts)
	if err != nil {
		return nil, ErrInvalidAuthorizationPolicy
	}
	return &authorizationSnapshot{contracts: policy, principals: principals}, nil
}

func validPrincipal(principal Principal) bool {
	return principal.UserID > 0 && (principal.TenantID == "" || serverNamePattern.MatchString(principal.TenantID)) && agentRolePattern.MatchString(principal.AgentRole)
}

func (a *PolicyAuthority) toolFaultLocked(caller AuthorizationContext, server, name, digest string) *RequestError {
	key := approvalKey{server: server, tool: name}
	expected, approved := a.policy.contracts.approvals[key]
	if !approved {
		return denyApproval("tool_not_approved")
	}
	if expected != digest {
		return denyApproval("contract_not_approved")
	}
	if _, permitted := a.policy.principals[key][caller.Principal]; !permitted {
		return denyApproval("principal_not_allowed")
	}
	return nil
}
