package mcp

import (
	"context"
	"errors"
	"math"
	"regexp"
)

var recoveryReferencePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/-]{0,255}$`)

type RecoveryAction string

const (
	RecoveryResume  RecoveryAction = "resume"
	RecoveryRelease RecoveryAction = "release"
)

type RecoveryRequest struct {
	Action                       RecoveryAction
	RecordID, RecordVersion      uint64
	Owner                        WorkspaceOwner
	Identity                     WorkspaceIdentity
	Config                       ServerConfig
	ReplacementConfig            ServerConfig
	UnknownWork, CleanupRequired bool
	CatalogRevision              string
}

// RecoveryProof must be produced by a trusted operator/adapter after checking
// native work, cleanup and retained Evidence. Tool arguments are never proofs.
type RecoveryProof struct {
	Action                                           RecoveryAction
	ReplacementConfig                                ServerConfig
	RecordID, RecordVersion                          uint64
	Owner                                            WorkspaceOwner
	PreviousIdentity                                 WorkspaceIdentity
	NextGeneration                                   uint64
	WorkResolved, CleanupConfirmed, EvidenceResolved bool
	EvidenceReference                                string
}

type RecoveryVerifier interface {
	Verify(context.Context, RecoveryRequest) (RecoveryProof, error)
}

type RecoveryStatus struct {
	RecordID, RecordVersion, Operation                                               uint64
	Identity                                                                         WorkspaceIdentity
	RestoredOrBlocked, Closed, Pending, UnknownWork, CleanupRequired, LocalCloseDone bool
	LastOutcome                                                                      Outcome
	CatalogRevision, VerificationReference                                           string
}

func (b *BoundWorkspace) RecoveryStatus(caller WorkspaceCaller) (RecoveryStatus, error) {
	if b == nil {
		return RecoveryStatus{}, ErrInvalidWorkspace
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ownerFaultLocked(caller, true); err != nil {
		return RecoveryStatus{}, err
	}
	r := b.record
	return RecoveryStatus{RecordID: r.ID, RecordVersion: r.Version, Operation: r.Operation, Identity: b.identity, RestoredOrBlocked: b.blocked,
		Closed: b.closed, Pending: r.Pending, UnknownWork: r.UnknownWork, CleanupRequired: r.CleanupRequired, LocalCloseDone: r.LocalCloseDone,
		LastOutcome: r.LastOutcome, CatalogRevision: r.CatalogRevision, VerificationReference: r.VerificationRef}, nil
}

func (r *WorkspaceRegistry) Restore(instance string, owner WorkspaceOwner, authority *PolicyAuthority) (*BoundWorkspace, error) {
	if r == nil || r.journal == nil {
		return nil, ErrJournalUnavailable
	}
	records, err := r.journal.records()
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if !record.Released && record.Identity.InstanceID == instance {
			if record.Owner != owner {
				return nil, ErrWorkspaceInUse
			}
			return r.Bind(record.Config, record.Identity, owner, authority)
		}
	}
	return nil, ErrRecoveryRequired
}

// Recover never resets a native target. It requires sealed local work and fresh
// external verification before publishing a new generation or releasing scope.
func (r *WorkspaceRegistry) Recover(ctx context.Context, binding *BoundWorkspace, caller WorkspaceCaller, action RecoveryAction, config ServerConfig, verifier RecoveryVerifier) error {
	if r == nil || r.journal == nil || binding == nil || binding.registry != r || verifier == nil || (action != RecoveryResume && action != RecoveryRelease) {
		return ErrRecoveryRequired
	}
	binding.mu.Lock()
	fault := binding.ownerFaultLocked(caller, true)
	sealed := binding.closed || binding.blocked
	previousConfig := binding.config
	binding.mu.Unlock()
	if fault != nil {
		return fault
	}
	if !sealed || ctx.Err() != nil {
		return denyRecovery("workspace_recovery_not_sealed")
	}
	if action == RecoveryResume {
		if config.Name != previousConfig.Name || !validJournalConfig(config) {
			return ErrInvalidWorkspace
		}
	} else {
		config = ServerConfig{}
	}
	_ = binding.Close(ctx, caller)
	if err := binding.waitIdle(ctx); err != nil {
		return err
	}
	binding.mu.Lock()
	if fault := binding.ownerFaultLocked(caller, true); fault != nil {
		binding.mu.Unlock()
		return fault
	}
	select {
	case <-binding.client.closeDone:
	default:
		binding.mu.Unlock()
		return denyRecovery("workspace_cleanup_pending")
	}
	record := binding.record
	request := RecoveryRequest{Action: action, RecordID: record.ID, RecordVersion: record.Version, Owner: binding.owner, Identity: binding.identity, Config: binding.config, ReplacementConfig: config,
		UnknownWork: record.UnknownWork || record.Pending, CleanupRequired: record.CleanupRequired, CatalogRevision: record.CatalogRevision}
	binding.mu.Unlock()
	proof, err := verifier.Verify(ctx, request)
	if err != nil || ctx.Err() != nil {
		return denyRecovery("workspace_verification_failed")
	}
	if proof.Action != request.Action || proof.ReplacementConfig != request.ReplacementConfig || proof.RecordID != request.RecordID || proof.RecordVersion != request.RecordVersion || proof.Owner != request.Owner || proof.PreviousIdentity != request.Identity ||
		proof.NextGeneration <= request.Identity.Generation || !proof.WorkResolved || !proof.CleanupConfirmed || !proof.EvidenceResolved || !recoveryReferencePattern.MatchString(proof.EvidenceReference) {
		return denyRecovery("workspace_verification_mismatch")
	}
	var replacement *Client
	if action == RecoveryResume {
		replacement, err = NewClient(config)
		if err != nil {
			return err
		}
		defer func() {
			if replacement != nil {
				replacement.cancel()
			}
		}()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	binding.mu.Lock()
	defer binding.mu.Unlock()
	if fault := binding.ownerFaultLocked(caller, true); fault != nil {
		return fault
	}
	if r.shutdown || binding.released || binding.record.Version != request.RecordVersion || binding.record.ID != request.RecordID || ctx.Err() != nil {
		return denyRecovery("workspace_recovery_changed")
	}
	if action == RecoveryResume {
		if other := r.endpoints[config.URL]; other != nil && other != binding {
			return ErrWorkspaceInUse
		}
		binding.authority.mu.Lock()
		defer binding.authority.mu.Unlock()
		if fault := binding.authority.callerFaultLocked(caller.AuthorizationContext); fault != nil {
			return fault
		}
	}
	oldURL := binding.config.URL
	var created journalRecord
	updated, err := r.journal.change(record.ID, request.RecordVersion, func(data *journalData, index int) error {
		old := &data.Records[index]
		old.Pending, old.UnknownWork, old.CleanupRequired, old.Closed, old.LocalCloseDone, old.Released = false, false, false, true, true, true
		old.ReleaseGeneration, old.VerificationRef = proof.NextGeneration, proof.EvidenceReference
		if action == RecoveryResume {
			if len(data.Records) >= 1024 || data.LastID == math.MaxUint64 {
				return ErrJournalUnavailable
			}
			data.LastID++
			identity := binding.identity
			identity.Generation = proof.NextGeneration
			created = journalRecord{ID: data.LastID, Version: data.Revision + 1, Config: config, Owner: binding.owner, Identity: identity, LastOutcome: NotDispatched, VerificationRef: proof.EvidenceReference}
			data.Records = append(data.Records, created)
		}
		return nil
	})
	if err != nil {
		binding.blocked = true
		return journalFault("journal_recovery_unconfirmed", NotDispatched)
	}
	binding.record = updated
	if action == RecoveryRelease {
		binding.released = true
		delete(r.instances, binding.identity.InstanceID)
		delete(r.endpoints, oldURL)
		delete(r.flows, flowKey{tenant: binding.owner.TenantID, flow: binding.owner.FlowID})
		return nil
	}
	identity := binding.identity
	identity.Generation = proof.NextGeneration
	delete(r.endpoints, oldURL)
	binding.record, binding.config, binding.identity = created, config, identity
	binding.client, binding.closed, binding.blocked = replacement, false, false
	replacement.workspace = binding
	r.endpoints[config.URL] = binding
	replacement = nil
	return nil
}

// Shutdown drains local owners before unlocking the journal. A cancelled waiter
// leaves the lock held; another call can await the same owned teardown.
func (r *WorkspaceRegistry) Shutdown(ctx context.Context) error {
	if r == nil {
		return ErrInvalidWorkspace
	}
	if r.shutdownGate == nil {
		return ErrInvalidWorkspace
	}
	select {
	case r.shutdownGate <- struct{}{}:
		defer func() { <-r.shutdownGate }()
	case <-ctx.Done():
		return denyRecovery("workspace_cleanup_pending")
	}
	r.mu.Lock()
	if r.drained {
		err := r.shutdownErr
		r.mu.Unlock()
		return err
	}
	r.shutdown = true
	bindings := make([]*BoundWorkspace, 0, len(r.instances))
	for _, binding := range r.instances {
		bindings = append(bindings, binding)
	}
	r.mu.Unlock()
	var result error
	for _, binding := range bindings {
		binding.mu.Lock()
		caller := WorkspaceCaller{AuthorizationContext: AuthorizationContext{Principal: Principal{TenantID: binding.owner.TenantID, UserID: binding.owner.UserID, AgentRole: "primary_agent"}}, FlowID: binding.owner.FlowID, InstanceGeneration: binding.identity.Generation}
		client := binding.client
		binding.mu.Unlock()
		result = errors.Join(result, binding.Close(ctx, caller))
		if err := binding.waitIdle(ctx); err != nil {
			return err
		}
		select {
		case <-client.closeDone:
		case <-ctx.Done():
			return denyRecovery("workspace_cleanup_pending")
		}
	}
	if r.journal != nil {
		result = errors.Join(result, r.journal.close())
	}
	r.mu.Lock()
	r.drained, r.shutdownErr = true, result
	r.mu.Unlock()
	return result
}

func (b *BoundWorkspace) begin(ctx context.Context, caller WorkspaceCaller, operation string) (context.Context, *workspacePermit, *Client, func(), error) {
	ctx, err := b.context(ctx, caller)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	b.mu.Lock()
	timeout := b.config.CallTimeout
	if operation == "connect" {
		timeout = b.config.ConnectTimeout
	} else if operation == "discover" {
		timeout = b.config.DiscoveryTimeout
	}
	b.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	select {
	case b.operation <- struct{}{}:
	case <-ctx.Done():
		cancel()
		return nil, nil, nil, nil, &RequestError{Operation: "workspace", Kind: "cancelled_or_expired", Outcome: NotDispatched, cause: ctx.Err()}
	}
	release := func() { cancel(); <-b.operation }
	if err := b.check(caller, false); err != nil {
		release()
		return nil, nil, nil, nil, err
	}
	b.mu.Lock()
	client := b.client
	b.mu.Unlock()
	permit := ctx.Value(workspacePermitKey{}).(*workspacePermit)
	return ctx, permit, client, release, nil
}

func (b *BoundWorkspace) waitIdle(ctx context.Context) error {
	select {
	case b.operation <- struct{}{}:
		<-b.operation
		return nil
	case <-ctx.Done():
		return denyRecovery("workspace_cleanup_pending")
	}
}

func (b *BoundWorkspace) updateLocked(edit func(*journalRecord)) error {
	if b.registry.journal == nil {
		return nil
	}
	record, err := b.registry.journal.change(b.record.ID, b.record.Version, func(data *journalData, index int) error { edit(&data.Records[index]); return nil })
	if err != nil {
		b.blocked = true
		return journalFault("journal_unavailable", NotDispatched)
	}
	b.record = record
	return nil
}

func (b *BoundWorkspace) beforeAttemptLocked(scope *requestScope) *RequestError {
	if b.registry.journal == nil {
		return nil
	}
	permit := scope.workspace
	if b.record.Pending && permit.operation == 0 {
		return denyRecovery("workspace_outcome_unresolved")
	}
	if permit.operation == 0 && b.record.Operation == math.MaxUint64 {
		return journalFault("journal_operation_exhausted", NotDispatched)
	}
	err := b.updateLocked(func(record *journalRecord) {
		if permit.operation == 0 && record.Operation != math.MaxUint64 {
			record.Operation++
			permit.operation = record.Operation
		}
		record.Pending, record.UnknownWork, record.CleanupRequired, record.LastOutcome, record.PolicyRevision = true, true, true, Unknown, permit.caller.PolicyRevision
	})
	if err != nil {
		return journalFault("journal_intent_unconfirmed", NotDispatched)
	}
	return nil
}

func (b *BoundWorkspace) finish(permit *workspacePermit, operationErr error, catalogRevision string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.registry.journal == nil || permit.operation == 0 {
		return operationErr
	}
	outcome := ReplyReceived
	var failure *RequestError
	if operationErr != nil {
		outcome = Unknown
		if errors.As(operationErr, &failure) {
			outcome = failure.Outcome
		}
	}
	err := b.updateLocked(func(record *journalRecord) {
		record.Pending, record.UnknownWork, record.LastOutcome = false, outcome == Unknown, outcome
		if catalogRevision != "" {
			record.CatalogRevision = catalogRevision
		}
	})
	if outcome == Unknown {
		b.blocked = true
	}
	if err != nil {
		return errors.Join(operationErr, journalFault("journal_completion_unconfirmed", outcome))
	}
	return operationErr
}

func journalFault(kind string, outcome Outcome) *RequestError {
	return &RequestError{Operation: "journal", Kind: kind, Outcome: outcome, cause: errors.Join(ErrJournalUnavailable, ErrNotApproved)}
}

func denyRecovery(kind string) *RequestError {
	return &RequestError{Operation: "recover", Kind: kind, Outcome: NotDispatched, cause: errors.Join(ErrRecoveryRequired, ErrNotApproved)}
}
