package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
)

var errWorkspaceUnbound = fmt.Errorf("%w: workspace is not configured", ErrWorkspaceDenied)

type OperatorInvocation struct {
	CallID         string  `json:"call_id"`
	ModelName      string  `json:"model_name"`
	Generation     uint64  `json:"generation,string" swaggertype:"string"`
	ToolcallID     int64   `json:"toolcall_id,string" swaggertype:"string"`
	Complete       bool    `json:"complete"`
	Outcome        Outcome `json:"outcome"`
	Semantic       string  `json:"semantic"`
	ResultRetained bool    `json:"result_retained"`
}

type OperatorState struct {
	Enabled            bool                 `json:"enabled"`
	Bound              bool                 `json:"bound"`
	Server             string               `json:"server,omitempty"`
	WorkspaceID        string               `json:"workspace_id,omitempty"`
	InstanceID         string               `json:"instance_id,omitempty"`
	Generation         uint64               `json:"generation,string" swaggertype:"string"`
	PolicyRevision     uint64               `json:"policy_revision,string" swaggertype:"string"`
	Disclosure         string               `json:"disclosure,omitempty"`
	Readiness          string               `json:"readiness"`
	NativeReadiness    string               `json:"native_readiness"`
	HaltRequested      bool                 `json:"halt_requested"`
	LocalCloseDone     bool                 `json:"local_close_done"`
	CleanupRequired    bool                 `json:"cleanup_required"`
	UnknownWork        bool                 `json:"unknown_work"`
	LiveOperation      bool                 `json:"live_operation"`
	NativeCancellation string               `json:"native_cancellation"`
	TotalInvocations   int                  `json:"total_invocations"`
	StorageAvailable   bool                 `json:"storage_available"`
	HistoryTruncated   bool                 `json:"history_truncated"`
	Invocations        []OperatorInvocation `json:"invocations"`
}

// OwnerRoute derives configured routing, role and current revision from trusted
// ownership. Operator requests cannot choose a server, role or replacement binding.
func (d *Deployment) OwnerRoute(owner WorkspaceOwner) (string, WorkspaceCaller, error) {
	if d == nil {
		return "", WorkspaceCaller{}, ErrNotApproved
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return "", WorkspaceCaller{}, ErrClosed
	}
	for server, entry := range d.entries {
		if entry.owner != owner {
			continue
		}
		if !entry.roles["pentester"] {
			return "", WorkspaceCaller{}, ErrWorkspaceDenied
		}
		b := entry.binding
		b.mu.Lock()
		generation := b.identity.Generation
		b.mu.Unlock()
		return server, WorkspaceCaller{AuthorizationContext: AuthorizationContext{Principal: Principal{TenantID: owner.TenantID, UserID: owner.UserID, AgentRole: "pentester"}, PolicyRevision: entry.authority.Revision()}, FlowID: owner.FlowID, InstanceGeneration: generation}, nil
	}
	return "", WorkspaceCaller{}, errWorkspaceUnbound
}

func (d *Deployment) OperatorState(owner WorkspaceOwner) (OperatorState, error) {
	return d.operatorState(owner, 100)
}

// OperatorHistory is bounded maintenance input; HTTP status uses only the latest page.
func (d *Deployment) OperatorHistory(owner WorkspaceOwner) (OperatorState, error) {
	return d.operatorState(owner, 4096)
}

func (d *Deployment) operatorState(owner WorkspaceOwner, limit int) (OperatorState, error) {
	state := OperatorState{Enabled: d != nil, Readiness: "disabled", NativeReadiness: "unverified", NativeCancellation: "unconfirmed", Invocations: []OperatorInvocation{}}
	if d == nil {
		return state, nil
	}
	state.Readiness = "unbound"
	server, caller, err := d.OwnerRoute(owner)
	if errors.Is(err, errWorkspaceUnbound) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	b, err := d.workspace(server, caller, true)
	if err != nil {
		return state, err
	}
	b.mu.Lock()
	state.Bound, state.Server, state.WorkspaceID, state.InstanceID, state.Generation, state.PolicyRevision, state.Disclosure = true, server, b.identity.WorkspaceID, b.identity.InstanceID, b.identity.Generation, caller.PolicyRevision, b.disclosure
	state.HaltRequested, state.LocalCloseDone, state.CleanupRequired, state.UnknownWork, state.LiveOperation = b.closed, b.record.LocalCloseDone, b.record.CleanupRequired, b.record.UnknownWork || b.record.Pending, len(b.operation) > 0
	blocked := b.blocked
	client, journal := b.client, b.registry.journal
	resultLimit := b.config.MaxResultBytes
	currentRecordID := b.record.ID
	b.mu.Unlock()
	state.Readiness = "not_prepared"
	if state.HaltRequested {
		state.Readiness = "halted"
	} else if blocked {
		state.Readiness = "recovery_required"
	} else if catalog, current := client.Catalog(); current && qualificationCatalog(state.Disclosure, catalog) && qualificationLimits(state.Disclosure, resultLimit) {
		state.Readiness = "approval_required"
		inventory, err := d.ApprovedTools(server, caller)
		if err == nil {
			approved := map[string]bool{}
			for _, tool := range inventory.Tools {
				approved[tool.RawName] = true
			}
			if state.Disclosure == "local_mock" && approved["fixture_metadata"] {
				state.Readiness = "mock_ready"
			} else if IsREAQualificationProfile(state.Disclosure) && approved["observe_debugger_status"] && approved["observe_debugger_modules"] && approved["read_debugger_evidence"] {
				state.Readiness = "rea_mock_ready"
				if state.Disclosure == REALabProfile {
					state.Readiness = "rea_lab_ready"
				}
			}
		}
	}
	if journal == nil {
		return state, ErrJournalUnavailable
	}
	journal.mu.Lock()
	defer journal.mu.Unlock()
	state.StorageAvailable = !journal.closed && !journal.failed && resultCapacity(journal)
	if !state.StorageAvailable {
		state.Readiness = "storage_unavailable"
	}
	owned := map[uint64]uint64{}
	for _, r := range journal.data.Records {
		if r.Owner == owner {
			owned[r.ID] = r.Identity.Generation
		}
	}
	for _, inv := range journal.data.Invocations {
		if inv.BindingID == currentRecordID && (!inv.Complete || inv.Outcome == Unknown) {
			state.UnknownWork = true
		}
		if _, ok := owned[inv.BindingID]; ok {
			state.TotalInvocations++
		}
	}
	for i := len(journal.data.Invocations) - 1; i >= 0 && len(state.Invocations) < limit; i-- {
		inv := journal.data.Invocations[i]
		generation, ok := owned[inv.BindingID]
		if !ok {
			continue
		}
		state.Invocations = append(state.Invocations, OperatorInvocation{inv.CallID, inv.ModelName, generation, inv.ToolcallID, inv.Complete, inv.Outcome, inv.Semantic, inv.ResultSHA256 != ""})
	}
	state.HistoryTruncated = state.TotalInvocations > len(state.Invocations)
	if state.StorageAvailable && !state.HaltRequested {
		if state.LiveOperation {
			state.Readiness = "busy"
		} else if state.UnknownWork {
			state.Readiness = "recovery_required"
		}
	}
	return state, nil
}

func (d *Deployment) PrepareQualification(ctx context.Context, owner WorkspaceOwner, generation, revision uint64) error {
	server, caller, err := d.OwnerRoute(owner)
	if err != nil {
		return err
	}
	if generation != caller.InstanceGeneration || revision != caller.PolicyRevision {
		return ErrWorkspaceDenied
	}
	b, err := d.workspace(server, caller, false)
	if err != nil {
		return err
	}
	b.mu.Lock()
	address, profile, resultLimit := b.config.URL, b.disclosure, b.config.MaxResultBytes
	b.mu.Unlock()
	u, err := url.Parse(address)
	if err != nil {
		return ErrNotApproved
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil || !ip.IsLoopback() || (profile != "local_mock" && !IsREAQualificationProfile(profile)) || !qualificationLimits(profile, resultLimit) {
		return ErrNotApproved
	}
	if _, current := b.client.Info(); !current {
		if err := d.Connect(ctx, server, caller); err != nil {
			return err
		}
	}
	catalog, err := d.RefreshCatalog(ctx, server, caller, CatalogOptions{Profile: PortableObjectV1})
	if err != nil {
		return err
	}
	if !qualificationCatalog(profile, catalog) {
		_ = d.Close(ctx, server, caller)
		return ErrNotApproved
	}
	return nil
}

func (d *Deployment) HaltOwner(ctx context.Context, owner WorkspaceOwner, generation uint64) error {
	server, caller, err := d.OwnerRoute(owner)
	if err != nil {
		return err
	}
	if generation != caller.InstanceGeneration {
		return ErrWorkspaceDenied
	}
	return d.Close(ctx, server, caller)
}

// PrepareMock preserves the fixture-only entry for callers that explicitly select it.
func (d *Deployment) PrepareMock(ctx context.Context, owner WorkspaceOwner, generation, revision uint64) error {
	state, err := d.OperatorState(owner)
	if err != nil || state.Disclosure != "local_mock" {
		return ErrNotApproved
	}
	return d.PrepareQualification(ctx, owner, generation, revision)
}
