package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
)

var ErrInvalidDeployment = errors.New("invalid MCP deployment configuration")

type deploymentDocument struct {
	Version    int                   `json:"version"`
	Profile    string                `json:"profile"`
	Servers    json.RawMessage       `json:"servers"`
	Workspaces []deploymentWorkspace `json:"workspaces"`
}

type deploymentWorkspace struct {
	Server      string               `json:"server"`
	TenantID    string               `json:"tenant_id"`
	UserID      int64                `json:"user_id"`
	FlowID      int64                `json:"flow_id"`
	WorkspaceID string               `json:"workspace_id"`
	InstanceID  string               `json:"instance_id"`
	Generation  uint64               `json:"generation"`
	Roles       []string             `json:"roles"`
	Disclosure  string               `json:"disclosure"`
	Approvals   []deploymentApproval `json:"approvals"`
}

type deploymentApproval struct {
	RawName        string `json:"raw_name"`
	ContractSHA256 string `json:"contract_sha256"`
}

type deploymentEntry struct {
	config     ServerConfig
	identity   WorkspaceIdentity
	owner      WorkspaceOwner
	authority  *PolicyAuthority
	binding    *BoundWorkspace
	roles      map[string]bool
	disclosure string
}

// Deployment owns one host-local registry. Startup loads metadata only; trusted
// flow routing must supply caller identity and explicitly connect after admission.
// No deployment method registers tools with an agent or forwards model data.
type Deployment struct {
	mu                    sync.Mutex
	registry              *WorkspaceRegistry
	entries               map[string]*deploymentEntry
	closed                bool
	configPath, statePath string
	protectedRoots        []string
}

// OpenDeployment does no filesystem work when disabled. Enabled startup only
// opens pre-provisioned state; it never creates a fallback journal or connects.
func OpenDeployment(enabled bool, configPath, statePath, tenant string, protectedRoots ...string) (*Deployment, error) {
	if !enabled {
		return nil, nil
	}
	entries, err := loadDeployment(configPath, tenant)
	if err != nil {
		return nil, err
	}
	if !isolatedDeploymentPaths(configPath, statePath, entries, protectedRoots) {
		return nil, ErrInvalidDeployment
	}
	registry, err := OpenDurableWorkspaceRegistry(statePath)
	if err != nil {
		return nil, err
	}
	deployment := &Deployment{registry: registry, entries: entries, configPath: configPath, statePath: statePath, protectedRoots: append([]string(nil), protectedRoots...)}
	fail := func(err error) (*Deployment, error) {
		_ = registry.Shutdown(context.Background())
		return nil, err
	}
	records, err := registry.journal.records()
	if err != nil {
		return fail(err)
	}
	for _, record := range records {
		if record.Owner.TenantID != tenant {
			return fail(ErrInvalidDeployment)
		}
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	planned := append([]journalRecord{}, records...)
	for _, name := range names {
		entry := entries[name]
		if !validJournalConfig(entry.config) {
			return fail(ErrInvalidDeployment)
		}
		_, restored, err := checkJournalClaim(planned, entry.config, entry.identity, entry.owner)
		if err != nil {
			return fail(err)
		}
		if !restored {
			planned = append(planned, journalRecord{Config: entry.config, Identity: entry.identity, Owner: entry.owner})
		}
	}
	for _, name := range names {
		entry := entries[name]
		entry.binding, err = registry.Bind(entry.config, entry.identity, entry.owner, entry.authority)
		if err != nil {
			return fail(err)
		}
		entry.binding.disclosure = entry.disclosure
	}
	return deployment, nil
}

func loadDeployment(path, tenant string) (map[string]*deploymentEntry, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || len(path) > 4096 {
		return nil, ErrInvalidDeployment
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrInvalidDeployment
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, ErrInvalidDeployment
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil || len(raw) > maxConfigBytes || checkJSONValue(json.NewDecoder(bytes.NewReader(raw)), 0) != nil {
		return nil, ErrInvalidDeployment
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var document deploymentDocument
	if decoder.Decode(&document) != nil || decoder.Decode(new(any)) != io.EOF || document.Version != 1 || document.Profile != "fixed-owner-v1" || !exactJSONFields(raw, reflect.TypeOf(document)) {
		return nil, ErrInvalidDeployment
	}
	serverRaw, err := json.Marshal(map[string]any{"version": 1, "servers": document.Servers})
	if err != nil {
		return nil, ErrInvalidDeployment
	}
	config, err := ParseConfig(serverRaw)
	if err != nil || len(document.Workspaces) != len(config.Servers) {
		return nil, ErrInvalidDeployment
	}
	servers := make(map[string]ServerConfig, len(config.Servers))
	for _, server := range config.Servers {
		servers[server.Name] = server
	}
	entries := make(map[string]*deploymentEntry, len(config.Servers))
	instances, endpoints, flows := map[string]bool{}, map[string]bool{}, map[int64]bool{}
	for _, workspace := range document.Workspaces {
		server, exists := servers[workspace.Server]
		owner := WorkspaceOwner{TenantID: workspace.TenantID, UserID: workspace.UserID, FlowID: workspace.FlowID}
		identity := WorkspaceIdentity{WorkspaceID: workspace.WorkspaceID, InstanceID: workspace.InstanceID, Generation: workspace.Generation}
		if !exists || entries[workspace.Server] != nil || owner.TenantID != tenant || !validBindingMetadata(identity, owner) ||
			(workspace.Disclosure != "operator_only" && workspace.Disclosure != "local_mock" && !IsREAQualificationProfile(workspace.Disclosure)) || len(workspace.Roles) == 0 || len(workspace.Roles) > 32 || workspace.Approvals == nil || len(workspace.Approvals) > 1024 ||
			instances[identity.InstanceID] || endpoints[server.URL] || flows[owner.FlowID] {
			return nil, ErrInvalidDeployment
		}
		principals := make([]Principal, 0, len(workspace.Roles))
		roles := map[string]bool{}
		for _, role := range workspace.Roles {
			principal := Principal{TenantID: tenant, UserID: owner.UserID, AgentRole: role}
			if !validPrincipal(principal) || roles[role] {
				return nil, ErrInvalidDeployment
			}
			roles[role] = true
			principals = append(principals, principal)
		}
		approvals := make([]ScopedToolApproval, 0, len(workspace.Approvals))
		for _, approval := range workspace.Approvals {
			approvals = append(approvals, ScopedToolApproval{ToolApproval: ToolApproval{Server: server.Name, RawName: approval.RawName, ContractSHA256: approval.ContractSHA256}, Principals: principals})
		}
		authority, err := NewPolicyAuthority(AuthorizationPolicy{Enabled: true, Approvals: approvals})
		if err != nil {
			return nil, ErrInvalidDeployment
		}
		entries[workspace.Server] = &deploymentEntry{config: server, identity: identity, owner: owner, authority: authority, roles: roles, disclosure: workspace.Disclosure}
		instances[identity.InstanceID], endpoints[server.URL], flows[owner.FlowID] = true, true, true
	}
	return entries, nil
}

func (d *Deployment) workspace(server string, caller WorkspaceCaller, cleanup bool) (*BoundWorkspace, error) {
	if d == nil {
		return nil, ErrNotApproved
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	entry := d.entries[server]
	if d.closed || entry == nil || !entry.roles[caller.Principal.AgentRole] {
		return nil, ErrNotApproved
	}
	if cleanup {
		entry.binding.mu.Lock()
		fault := entry.binding.ownerFaultLocked(caller, true)
		entry.binding.mu.Unlock()
		if fault != nil {
			return nil, fault
		}
	} else if err := entry.binding.check(caller, true); err != nil {
		return nil, err
	}
	return entry.binding, nil
}

// Shutdown retains the deployment and its writer ownership when local draining
// expires. It may be called again; it never releases workspace reservations.
func (d *Deployment) Shutdown(ctx context.Context) error {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
	return d.registry.Shutdown(ctx)
}

func (d *Deployment) Connect(ctx context.Context, server string, caller WorkspaceCaller) error {
	binding, err := d.workspace(server, caller, false)
	if err != nil {
		return err
	}
	return binding.Connect(ctx, caller)
}

func (d *Deployment) RefreshCatalog(ctx context.Context, server string, caller WorkspaceCaller, options CatalogOptions) (*CatalogSnapshot, error) {
	binding, err := d.workspace(server, caller, false)
	if err != nil {
		return nil, err
	}
	return binding.RefreshCatalog(ctx, caller, options)
}

func (d *Deployment) CallTool(ctx context.Context, server string, caller WorkspaceCaller, modelName string, arguments json.RawMessage) (*protocol.CallToolResult, error) {
	binding, err := d.workspace(server, caller, false)
	if err != nil {
		return nil, err
	}
	return binding.CallTool(ctx, caller, modelName, arguments)
}

func (d *Deployment) RecoveryStatus(server string, caller WorkspaceCaller) (RecoveryStatus, error) {
	binding, err := d.workspace(server, caller, true)
	if err != nil {
		return RecoveryStatus{}, err
	}
	return binding.RecoveryStatus(caller)
}

// Recover is a trusted maintenance entry, never an agent tool. Its verifier and
// replacement configuration require operator/adapter authority outside tool input.
func (d *Deployment) Recover(ctx context.Context, server string, caller WorkspaceCaller, action RecoveryAction, replacement ServerConfig, verifier RecoveryVerifier) error {
	binding, err := d.workspace(server, caller, action == RecoveryRelease)
	if err != nil {
		return err
	}
	if action == RecoveryResume && !isolatedDeploymentPaths(d.configPath, d.statePath, map[string]*deploymentEntry{server: {config: replacement}}, d.protectedRoots) {
		return ErrInvalidDeployment
	}
	return d.registry.Recover(ctx, binding, caller, action, replacement, verifier)
}

func isolatedDeploymentPaths(configPath, statePath string, entries map[string]*deploymentEntry, roots []string) bool {
	if len(roots) == 0 {
		return true
	}
	paths := []string{configPath, statePath}
	for _, entry := range entries {
		paths = append(paths, entry.config.TokenFile)
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		protected, err := resolveDeploymentPath(root, 40)
		if err != nil {
			return false
		}
		for _, path := range paths {
			private, err := resolveDeploymentPath(path, 40)
			if err != nil {
				return false
			}
			if pathWithin(private, protected) || path == statePath && pathWithin(protected, private) {
				return false
			}
		}
	}
	return true
}

func pathWithin(path, root string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func resolveDeploymentPath(path string, remaining int) (string, error) {
	if remaining == 0 {
		return "", ErrInvalidDeployment
	}
	prefix, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var suffix []string
	for {
		info, err := os.Lstat(prefix)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				target, err := os.Readlink(prefix)
				if err != nil {
					return "", err
				}
				if !filepath.IsAbs(target) {
					target = filepath.Join(filepath.Dir(prefix), target)
				}
				return resolveDeploymentPath(filepath.Join(append([]string{target}, suffix...)...), remaining-1)
			}
			base, err := filepath.EvalSymlinks(prefix)
			if err != nil {
				return "", err
			}
			return filepath.Join(append([]string{base}, suffix...)...), nil
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(prefix) == prefix {
			return "", err
		}
		suffix = append([]string{filepath.Base(prefix)}, suffix...)
		prefix = filepath.Dir(prefix)
	}
}

// Close keeps owner cleanup available after tool-policy revocation. It never
// releases the workspace or establishes native cleanup completion.
func (d *Deployment) Close(ctx context.Context, server string, caller WorkspaceCaller) error {
	binding, err := d.workspace(server, caller, true)
	if err != nil {
		return err
	}
	return binding.Close(ctx, caller)
}

// ReplacePolicy is trusted operator maintenance. Grants stay inside the mounted
// server/owner/role ceiling; cached caller revisions must explicitly adopt updates.
func (d *Deployment) ReplacePolicy(server string, expectedRevision uint64, policy AuthorizationPolicy) (uint64, error) {
	if d == nil {
		return 0, ErrNotApproved
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	entry := d.entries[server]
	if d.closed || entry == nil {
		return 0, ErrNotApproved
	}
	if len(policy.Approvals) > 1024 {
		return 0, ErrInvalidAuthorizationPolicy
	}
	for _, approval := range policy.Approvals {
		if approval.Server != entry.config.Name {
			return 0, ErrInvalidAuthorizationPolicy
		}
		for _, principal := range approval.Principals {
			if principal.TenantID != entry.owner.TenantID || principal.UserID != entry.owner.UserID || !entry.roles[principal.AgentRole] {
				return 0, ErrInvalidAuthorizationPolicy
			}
		}
	}
	return entry.authority.Replace(expectedRevision, policy)
}
