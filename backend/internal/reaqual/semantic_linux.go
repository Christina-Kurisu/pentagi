package reaqual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"pentagi/pkg/mcp"
)

type SemanticReport struct {
	Read                  json.RawMessage      `json:"read_evidence_page"`
	Catalog               *mcp.CatalogSnapshot `json:"catalog"`
	Status                json.RawMessage      `json:"status"`
	Modules               json.RawMessage      `json:"modules"`
	Denied                []string             `json:"denied_without_dispatch"`
	ApplicationActivation string               `json:"application_activation"`
	NativeReadiness       string               `json:"native_readiness"`
}

// QualifySemantic uses explicit lab approvals against an already-owned mock-backed
// listener. It grants no deployment, flow-executor or real-debugger authorization.
func QualifySemantic(ctx context.Context, endpoint, tokenFile string) (report SemanticReport, returned error) {
	report.ApplicationActivation, report.NativeReadiness = "disabled", "unverified"
	authority, err := mcp.NewPolicyAuthority(mcp.AuthorizationPolicy{Enabled: true})
	if err != nil {
		return report, err
	}
	principal := mcp.Principal{TenantID: "lab", UserID: 7, AgentRole: "pentester"}
	caller := mcp.WorkspaceCaller{AuthorizationContext: mcp.AuthorizationContext{Principal: principal, PolicyRevision: 1}, FlowID: 41, InstanceGeneration: 1}
	binding, err := mcp.NewWorkspaceRegistry().Bind(mcp.ServerConfig{Name: "rea", URL: endpoint, TokenFile: tokenFile, ConnectTimeout: 10 * time.Second, DiscoveryTimeout: 10 * time.Second, CallTimeout: 10 * time.Second, MaxCatalogBytes: 1048576, MaxResultBytes: 1048576, MaxTools: 8, MaxPages: 8}, mcp.WorkspaceIdentity{WorkspaceID: "workspace-a", InstanceID: "instance-a", Generation: 1}, mcp.WorkspaceOwner{TenantID: "lab", UserID: 7, FlowID: 41}, authority)
	if err != nil {
		return report, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		returned = errors.Join(returned, binding.Close(cleanup, caller))
	}()
	if err = binding.Connect(ctx, caller); err != nil {
		return report, err
	}
	catalog, err := binding.RefreshCatalog(ctx, caller, mcp.CatalogOptions{Profile: mcp.PortableObjectV1})
	if err != nil {
		return report, err
	}
	report.Catalog = catalog
	tools := map[string]mcp.CatalogTool{}
	for _, t := range catalog.Tools {
		tools[t.RawName] = t
	}
	if len(tools) != 3 || tools["observe_debugger_status"].ModelName == "" || tools["observe_debugger_modules"].ModelName == "" || tools["read_debugger_evidence"].ModelName == "" {
		return report, ErrQualification
	}
	deny := func(label string, who mcp.WorkspaceCaller, name string) error {
		result, failure := binding.CallTool(ctx, who, name, json.RawMessage(`{}`))
		var request *mcp.RequestError
		if result != nil || !errors.As(failure, &request) || request.Outcome != mcp.NotDispatched || request.Kind != map[string]string{"unapproved status": "tool_not_approved", "unapproved modules": "tool_not_approved", "unapproved Evidence reader": "tool_not_approved", "foreign flow": "workspace_owner_mismatch", "foreign role": "principal_not_allowed", "stale policy": "stale_policy_revision", "stale generation": "workspace_generation_mismatch"}[label] {
			return fmt.Errorf("%w: %s was not denied locally: %v", ErrQualification, label, failure)
		}
		report.Denied = append(report.Denied, label)
		return nil
	}
	status, modules := tools["observe_debugger_status"], tools["observe_debugger_modules"]
	if err = deny("unapproved status", caller, status.ModelName); err != nil {
		return report, err
	}
	approve := func(entries ...mcp.CatalogTool) error {
		policy := mcp.AuthorizationPolicy{Enabled: true}
		for _, t := range entries {
			policy.Approvals = append(policy.Approvals, mcp.ScopedToolApproval{ToolApproval: mcp.ToolApproval{Server: "rea", RawName: t.RawName, ContractSHA256: t.ContractSHA256}, Principals: []mcp.Principal{principal}})
		}
		revision, e := authority.Replace(caller.PolicyRevision, policy)
		if e == nil {
			caller.PolicyRevision = revision
		}
		return e
	}
	if err = approve(status); err != nil {
		return report, err
	}
	if err = deny("unapproved modules", caller, modules.ModelName); err != nil {
		return report, err
	}
	for _, label := range []string{"foreign flow", "foreign role", "stale policy", "stale generation"} {
		who := caller
		switch label {
		case "foreign flow":
			who.FlowID = 42
		case "foreign role":
			who.Principal.AgentRole = "coder"
		case "stale policy":
			who.PolicyRevision = 1
		case "stale generation":
			who.InstanceGeneration = 2
		}
		if err = deny(label, who, status.ModelName); err != nil {
			return report, err
		}
	}
	call := func(tool mcp.CatalogTool) (json.RawMessage, error) {
		result, e := binding.CallTool(ctx, caller, tool.ModelName, json.RawMessage(`{}`))
		if e != nil {
			return nil, e
		}
		if result == nil || result.IsError {
			return nil, ErrQualification
		}
		raw, e := json.Marshal(result)
		if e != nil {
			return nil, e
		}
		var envelope struct {
			Meta struct {
				Provenance struct {
					Untrusted bool `json:"untrusted_content"`
				} `json:"provenance"`
			} `json:"_meta"`
			Structured struct {
				Operation string          `json:"operation"`
				Raw       json.RawMessage `json:"raw_result"`
				Subject   struct {
					Identity struct {
						Kind string `json:"kind"`
					} `json:"identity"`
				} `json:"subject"`
			} `json:"structuredContent"`
		}
		if json.Unmarshal(raw, &envelope) != nil || !envelope.Meta.Provenance.Untrusted || envelope.Structured.Operation != tool.RawName || envelope.Structured.Subject.Identity.Kind != "unknown" || len(envelope.Structured.Raw) == 0 || string(envelope.Structured.Raw) == "null" {
			return nil, ErrQualification
		}
		return raw, nil
	}
	if report.Status, err = call(status); err != nil {
		return report, err
	}
	if err = approve(status, modules); err != nil {
		return report, err
	}
	if report.Modules, err = call(modules); err != nil {
		return report, err
	}
	reader := tools["read_debugger_evidence"]
	if err = deny("unapproved Evidence reader", caller, reader.ModelName); err != nil {
		return report, err
	}
	if err = approve(status, modules, reader); err != nil {
		return report, err
	}
	var parent struct {
		Structured struct {
			ID string `json:"evidence_id"`
		} `json:"structuredContent"`
	}
	if json.Unmarshal(report.Modules, &parent) != nil || parent.Structured.ID == "" {
		return report, ErrQualification
	}
	args, _ := json.Marshal(map[string]any{"evidence_id": parent.Structured.ID, "offset": 0, "limit": 16384})
	page, err := binding.CallTool(ctx, caller, reader.ModelName, args)
	if err != nil {
		return report, err
	}
	if page == nil || page.IsError {
		return report, ErrQualification
	}
	report.Read, err = json.Marshal(page)
	if err != nil {
		return report, err
	}
	return report, nil
}
