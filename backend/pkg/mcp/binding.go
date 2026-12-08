package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"sync"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	ErrInvalidWorkspace = errors.New("invalid MCP workspace binding")
	ErrWorkspaceInUse   = errors.New("MCP workspace is reserved")
	ErrWorkspaceDenied  = errors.New("MCP workspace access denied")
	workspaceIDPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
)

type WorkspaceOwner struct {
	TenantID string
	UserID   int64
	FlowID   int64
}

// WorkspaceIdentity is operator-verified input, not native target attestation.
// Generation identifies the configured instance, never its MCP session id.
type WorkspaceIdentity struct {
	WorkspaceID string
	InstanceID  string
	Generation  uint64
}

type WorkspaceCaller struct {
	AuthorizationContext
	FlowID             int64
	InstanceGeneration uint64
}

// WorkspaceRegistry reserves whole single-context instances and endpoints.
// Share one pointer across callers. Zero values deny; no reservation expires.
type WorkspaceRegistry struct {
	mu           sync.Mutex
	instances    map[string]*BoundWorkspace
	endpoints    map[string]*BoundWorkspace
	flows        map[flowKey]*BoundWorkspace
	journal      *bindingJournal
	shutdown     bool
	drained      bool
	shutdownErr  error
	shutdownGate chan struct{}
}

type flowKey struct {
	tenant string
	flow   int64
}

// BoundWorkspace owns its client without exposing a raw transport handle.
// Closing it retains ownership, catalog history and unresolved cleanup scope.
type BoundWorkspace struct {
	mu         sync.Mutex
	owner      WorkspaceOwner
	identity   WorkspaceIdentity
	config     ServerConfig
	disclosure string
	authority  *PolicyAuthority
	client     *Client
	closed     bool
	blocked    bool
	released   bool
	registry   *WorkspaceRegistry
	record     journalRecord
	operation  chan struct{}
}

type workspacePermitKey struct{}
type workspacePermit struct {
	binding   *BoundWorkspace
	caller    WorkspaceCaller
	operation uint64
}

func NewWorkspaceRegistry() *WorkspaceRegistry {
	return &WorkspaceRegistry{instances: make(map[string]*BoundWorkspace), endpoints: make(map[string]*BoundWorkspace), flows: make(map[flowKey]*BoundWorkspace), shutdownGate: make(chan struct{}, 1)}
}

// Bind reserves metadata without network or credential I/O. Durable reservations
// commit before publication. Identical live claims return the same handle;
// conflicting claims never replace it. At most 16 active bindings are retained.
func (r *WorkspaceRegistry) Bind(config ServerConfig, identity WorkspaceIdentity, owner WorkspaceOwner, authority *PolicyAuthority) (*BoundWorkspace, error) {
	if r == nil || authority == nil || authority.Revision() == 0 || !validBindingMetadata(identity, owner) {
		return nil, ErrInvalidWorkspace
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.shutdown || r.journal != nil && !r.journal.usable() {
		return nil, ErrJournalUnavailable
	}
	if r.instances == nil || r.endpoints == nil || r.flows == nil {
		return nil, ErrInvalidWorkspace
	}
	flow := flowKey{tenant: owner.TenantID, flow: owner.FlowID}
	for _, existing := range []*BoundWorkspace{r.instances[identity.InstanceID], r.endpoints[config.URL], r.flows[flow]} {
		if existing == nil {
			continue
		}
		existing.mu.Lock()
		same := !existing.closed && existing.owner == owner && existing.identity == identity && existing.config == config && existing.authority == authority
		existing.mu.Unlock()
		if same {
			return existing, nil
		}
		return nil, &RequestError{Operation: "bind", Kind: "workspace_in_use", Outcome: NotDispatched, cause: ErrWorkspaceInUse}
	}
	if len(r.instances) >= 16 {
		return nil, &RequestError{Operation: "bind", Kind: "workspace_limit", Outcome: NotDispatched, cause: ErrWorkspaceInUse}
	}
	client, err := NewClient(config)
	if err != nil {
		return nil, err
	}
	binding := &BoundWorkspace{owner: owner, identity: identity, config: config, authority: authority, client: client}
	binding.registry, binding.operation = r, make(chan struct{}, 1)
	if r.journal != nil {
		record, restored, err := r.journal.bind(config, identity, owner)
		if err != nil {
			client.cancel()
			return nil, err
		}
		binding.record, binding.blocked, binding.closed = record, restored, record.Closed
	}
	client.workspace = binding
	r.instances[identity.InstanceID], r.endpoints[config.URL], r.flows[flow] = binding, binding, binding
	return binding, nil
}

func (b *BoundWorkspace) Connect(ctx context.Context, caller WorkspaceCaller) error {
	ctx, permit, client, release, err := b.begin(ctx, caller, "connect")
	if err != nil {
		return err
	}
	defer release()
	err = client.Connect(ctx)
	return b.finish(permit, err, "")
}

func (b *BoundWorkspace) RefreshCatalog(ctx context.Context, caller WorkspaceCaller, options CatalogOptions) (*CatalogSnapshot, error) {
	ctx, permit, client, release, err := b.begin(ctx, caller, "discover")
	if err != nil {
		return nil, err
	}
	defer release()
	snapshot, err := client.RefreshCatalog(ctx, options)
	revision := ""
	if snapshot != nil {
		revision = snapshot.Revision
	}
	return snapshot, b.finish(permit, err, revision)
}

func (b *BoundWorkspace) CallTool(ctx context.Context, caller WorkspaceCaller, modelName string, arguments json.RawMessage) (*protocol.CallToolResult, error) {
	ctx, permit, client, release, err := b.begin(ctx, caller, "call_tool")
	if err != nil {
		return nil, err
	}
	defer release()
	result, err := client.CallAuthorizedTool(ctx, b.authority, caller.AuthorizationContext, modelName, arguments)
	return result, b.finish(permit, err, "")
}

// Catalog permits the owner to read copied history after Close, subject to the
// current policy revision. It does not establish current native readiness.
func (b *BoundWorkspace) Catalog(caller WorkspaceCaller) (*CatalogSnapshot, bool, error) {
	if err := b.check(caller, true); err != nil {
		return nil, false, err
	}
	b.mu.Lock()
	client := b.client
	b.mu.Unlock()
	snapshot, current := client.Catalog()
	return snapshot, current, nil
}

// Close requires the bound owner/generation even after policy revocation. It
// seals local admission without releasing the reservation or native resources.
func (b *BoundWorkspace) Close(ctx context.Context, caller WorkspaceCaller) error {
	if b == nil {
		return denyWorkspace("workspace_context_required")
	}
	b.mu.Lock()
	err := b.ownerFaultLocked(caller, true)
	var journalErr error
	if err == nil {
		b.closed = true
		journalErr = b.updateLocked(func(record *journalRecord) {
			record.Closed, record.CleanupRequired, record.LocalCloseDone = true, true, false
		})
	}
	client := b.client
	b.mu.Unlock()
	if err != nil {
		return err
	}
	closeErr := client.Close(ctx)
	select {
	case <-client.closeDone:
		b.mu.Lock()
		persistErr := b.updateLocked(func(record *journalRecord) { record.LocalCloseDone = true })
		b.mu.Unlock()
		journalErr = errors.Join(journalErr, persistErr)
	default:
	}
	return errors.Join(closeErr, journalErr)
}

func (b *BoundWorkspace) context(ctx context.Context, caller WorkspaceCaller) (context.Context, error) {
	if err := b.check(caller, false); err != nil {
		return nil, err
	}
	return context.WithValue(ctx, workspacePermitKey{}, &workspacePermit{binding: b, caller: caller}), nil
}

func (b *BoundWorkspace) check(caller WorkspaceCaller, allowClosed bool) *RequestError {
	if b == nil {
		return denyWorkspace("workspace_context_required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if fault := b.ownerFaultLocked(caller, allowClosed); fault != nil {
		return fault
	}
	b.authority.mu.Lock()
	defer b.authority.mu.Unlock()
	return b.authority.callerFaultLocked(caller.AuthorizationContext)
}

func (b *BoundWorkspace) ownerFaultLocked(caller WorkspaceCaller, allowClosed bool) *RequestError {
	principal := caller.Principal
	if !validPrincipal(principal) || caller.FlowID <= 0 || principal.TenantID != b.owner.TenantID || principal.UserID != b.owner.UserID || caller.FlowID != b.owner.FlowID {
		return denyWorkspace("workspace_owner_mismatch")
	}
	if caller.InstanceGeneration == 0 || caller.InstanceGeneration != b.identity.Generation {
		return denyWorkspace("workspace_generation_mismatch")
	}
	if b.released {
		return denyRecovery("workspace_released")
	}
	if !allowClosed && b.registry.journal != nil && !b.registry.journal.usable() {
		return journalFault("journal_unavailable", NotDispatched)
	}
	if b.blocked && !allowClosed {
		return denyRecovery("workspace_revalidation_required")
	}
	if b.closed && !allowClosed {
		return denyWorkspace("workspace_closed")
	}
	return nil
}

func (b *BoundWorkspace) admit(scope *requestScope) *RequestError {
	permit := scope.workspace
	if permit == nil || permit.binding != b {
		return denyWorkspace("workspace_context_required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if fault := b.ownerFaultLocked(permit.caller, false); fault != nil {
		return fault
	}
	if scope.admit != nil {
		if scope.authority != b.authority || scope.authorizationCaller != permit.caller.AuthorizationContext {
			return denyWorkspace("workspace_policy_mismatch")
		}
		if fault := b.beforeAttemptLocked(scope); fault != nil {
			return fault
		}
		return scope.admit()
	}
	if fault := b.beforeAttemptLocked(scope); fault != nil {
		return fault
	}
	b.authority.mu.Lock()
	defer b.authority.mu.Unlock()
	if fault := b.authority.callerFaultLocked(permit.caller.AuthorizationContext); fault != nil {
		return fault
	}
	scope.dispatched.Store(true)
	return nil
}

func (b *BoundWorkspace) headers(headers http.Header) {
	for name, value := range b.expectedHeaders() {
		headers.Set(name, value)
	}
}

func (b *BoundWorkspace) verified(headers http.Header) bool {
	if headers.Get("X-Pentagi-Workspace-Profile") != "fixed-owner-v1" {
		return false
	}
	for name, value := range b.expectedHeaders() {
		if headers.Get(name) != value {
			return false
		}
	}
	return true
}

func (b *BoundWorkspace) expectedHeaders() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return map[string]string{
		"X-Pentagi-Tenant": b.owner.TenantID, "X-Pentagi-User": strconv.FormatInt(b.owner.UserID, 10),
		"X-Pentagi-Flow": strconv.FormatInt(b.owner.FlowID, 10), "X-Pentagi-Workspace": b.identity.WorkspaceID,
		"X-Pentagi-Instance": b.identity.InstanceID, "X-Pentagi-Generation": strconv.FormatUint(b.identity.Generation, 10),
	}
}

func validBindingMetadata(identity WorkspaceIdentity, owner WorkspaceOwner) bool {
	return owner.UserID > 0 && owner.FlowID > 0 && (owner.TenantID == "" || serverNamePattern.MatchString(owner.TenantID)) && identity.Generation != 0 && workspaceIDPattern.MatchString(identity.WorkspaceID) && workspaceIDPattern.MatchString(identity.InstanceID)
}

func denyWorkspace(kind string) *RequestError {
	return &RequestError{Operation: "workspace", Kind: kind, Outcome: NotDispatched, cause: errors.Join(ErrWorkspaceDenied, ErrNotApproved)}
}
