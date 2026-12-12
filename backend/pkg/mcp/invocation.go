package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
)

var ErrInvocation = errors.New("MCP invocation refused")

var callIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,255}$`)

type InvocationRequest struct {
	CallID, ModelName, ContractSHA256, CatalogRevision string
	Arguments                                          json.RawMessage
	// Capture receives a copied canonical protocol result, never an original wire or Evidence attestation.
	Capture func(json.RawMessage)
}

// InvocationOutcome contains status metadata only. A reply does not attest
// native target identity, analysis success or cleanup. Duplicate deliveries never run.
type InvocationOutcome struct {
	Outcome          Outcome `json:"outcome"`
	Semantic         string  `json:"semantic"`
	JournalConfirmed bool    `json:"journal_confirmed"`
	ToolcallID       int64   `json:"toolcall_id,omitempty"`
	Duplicate        bool    `json:"duplicate,omitempty"`
}

type invocationRecord struct {
	BindingID       uint64  `json:"binding_id"`
	CallID          string  `json:"call_id"`
	Role            string  `json:"role"`
	ModelName       string  `json:"model_name"`
	ContractSHA256  string  `json:"contract_sha256"`
	CatalogRevision string  `json:"catalog_revision"`
	ArgumentsSHA256 string  `json:"arguments_sha256"`
	PolicyRevision  uint64  `json:"policy_revision"`
	ToolcallID      int64   `json:"toolcall_id"`
	Complete        bool    `json:"complete"`
	Outcome         Outcome `json:"outcome"`
	Semantic        string  `json:"semantic"`
	ResultSHA256    string  `json:"result_sha256,omitempty"`
	ResultBytes     int64   `json:"result_bytes,omitempty"`
}

func validInvocations(data journalData) bool {
	if len(data.Invocations) > 4096 {
		return false
	}
	bindings := make(map[uint64]journalRecord, len(data.Records))
	for _, b := range data.Records {
		bindings[b.ID] = b
	}
	seen := make(map[string]bool)
	for _, r := range data.Invocations {
		b, exists := bindings[r.BindingID]
		key := b.Owner.TenantID + "/" + strconv.FormatInt(b.Owner.FlowID, 10) + "/" + r.CallID
		if !exists || seen[key] || !callIDPattern.MatchString(r.CallID) || !validPrincipal(Principal{TenantID: b.Owner.TenantID, UserID: b.Owner.UserID, AgentRole: r.Role}) || !rawToolNamePattern.MatchString(r.ModelName) || !approvalDigestPattern.MatchString(r.ContractSHA256) || !approvalDigestPattern.MatchString(r.CatalogRevision) || !approvalDigestPattern.MatchString(r.ArgumentsSHA256) || r.PolicyRevision == 0 || r.ToolcallID < 0 {
			return false
		}
		if (r.ResultSHA256 == "") != (r.ResultBytes == 0) || r.ResultSHA256 != "" && (!approvalDigestPattern.MatchString(r.ResultSHA256) || r.ResultBytes < 1 || r.ResultBytes > 2097152 || !r.Complete || r.Outcome != ReplyReceived) {
			return false
		}
		seen[key] = true
		if !r.Complete && (r.Outcome != Unknown || r.Semantic != "unresolved") {
			return false
		}
		switch r.Outcome {
		case NotDispatched:
			if !r.Complete || r.Semantic != "not_evaluated" {
				return false
			}
		case Unknown:
			if r.Semantic != "unresolved" {
				return false
			}
		case ReplyReceived:
			if !r.Complete || r.ToolcallID == 0 || (r.Semantic != "reply" && r.Semantic != "tool_error" && r.Semantic != "rpc_error") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (j *bindingJournal) invocation(record journalRecord, callID string) (invocationRecord, bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.failed {
		return invocationRecord{}, false, ErrJournalUnavailable
	}
	for _, r := range j.data.Invocations {
		for _, b := range j.data.Records {
			if b.ID == r.BindingID && b.Owner.TenantID == record.Owner.TenantID && b.Owner.FlowID == record.Owner.FlowID && r.CallID == callID {
				return r, true, nil
			}
		}
	}
	return invocationRecord{}, false, nil
}

func (j *bindingJournal) saveInvocation(r invocationRecord, create bool) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.failed || j.data.Revision == math.MaxUint64 {
		return ErrJournalUnavailable
	}
	next := j.data
	next.Invocations = append([]invocationRecord(nil), next.Invocations...)
	index := -1
	for i, old := range next.Invocations {
		if old.BindingID == r.BindingID && old.CallID == r.CallID {
			index = i
		}
	}
	if create {
		if index >= 0 {
			return ErrInvocation
		}
		if len(next.Invocations) >= 4096 {
			return ErrJournalUnavailable
		}
		next.Invocations = append(next.Invocations, r)
	} else {
		if index < 0 || next.Invocations[index].Complete {
			return ErrInvocation
		}
		next.Invocations[index] = r
	}
	next.Revision++
	if !validJournal(next) {
		return ErrJournalCorrupt
	}
	if err := j.commitLocked(next); err != nil {
		j.failed = true
		return err
	}
	j.data = next
	return nil
}

// InvokeQualificationTool permits only mounted local qualification tools. link returns the native
// tool-call row ID, honor ctx and persist no raw arguments. Intent precedes link
// and HTTP; any duplicate identity, including an incomplete one, cannot dispatch.
func (d *Deployment) InvokeQualificationTool(ctx context.Context, server string, caller WorkspaceCaller, request InvocationRequest, link func(context.Context) (int64, error)) (InvocationOutcome, error) {
	out := InvocationOutcome{Outcome: NotDispatched, Semantic: "not_evaluated"}
	b, err := d.workspace(server, caller, false)
	if err != nil {
		return out, err
	}
	if !callIDPattern.MatchString(request.CallID) || len(request.Arguments) > 1048576 || link == nil {
		return out, ErrInvocation
	}
	b.mu.Lock()
	config, record, journal := b.config, b.record, b.registry.journal
	b.mu.Unlock()
	address, err := url.Parse(config.URL)
	if err != nil {
		return out, ErrInvocation
	}
	ip, err := netip.ParseAddr(address.Hostname())
	if err != nil || !ip.IsLoopback() {
		return out, ErrInvocation
	}
	if journal == nil {
		return out, ErrJournalUnavailable
	}
	request.Arguments = append(json.RawMessage(nil), request.Arguments...)
	digest := sha256.Sum256(request.Arguments)
	intent := invocationRecord{BindingID: record.ID, CallID: request.CallID, Role: caller.Principal.AgentRole, ModelName: request.ModelName, ContractSHA256: request.ContractSHA256, CatalogRevision: request.CatalogRevision, ArgumentsSHA256: hex.EncodeToString(digest[:]), PolicyRevision: caller.PolicyRevision, Outcome: Unknown, Semantic: "unresolved"}
	duplicate := func() (InvocationOutcome, bool, error) {
		old, exists, err := journal.invocation(record, request.CallID)
		if err != nil || !exists {
			return out, false, err
		}
		if old.BindingID != intent.BindingID || old.Role != intent.Role || old.ModelName != intent.ModelName || old.ContractSHA256 != intent.ContractSHA256 || old.CatalogRevision != intent.CatalogRevision || old.ArgumentsSHA256 != intent.ArgumentsSHA256 {
			return out, true, ErrInvocation
		}
		return InvocationOutcome{Outcome: old.Outcome, Semantic: old.Semantic, JournalConfirmed: true, ToolcallID: old.ToolcallID, Duplicate: true}, true, nil
	}
	if previous, exists, err := duplicate(); exists || err != nil {
		return previous, err
	}
	ctx, permit, client, release, err := b.begin(ctx, caller, "call_tool")
	if err != nil {
		return out, err
	}
	defer release()
	if previous, exists, err := duplicate(); exists || err != nil {
		return previous, err
	}
	inventory, err := d.ApprovedTools(server, caller)
	if err != nil {
		return out, err
	}
	if IsREAQualificationProfile(inventory.DisclosureProfile) {
		catalog, current := client.Catalog()
		if !current || !qualificationCatalog(inventory.DisclosureProfile, catalog) || !qualificationLimits(inventory.DisclosureProfile, config.MaxResultBytes) {
			return out, ErrInvocation
		}
	}
	approved := false
	for _, tool := range inventory.Tools {
		if tool.ModelName == request.ModelName && qualificationTool(inventory.DisclosureProfile, tool.RawName) && tool.ContractSHA256 == request.ContractSHA256 && inventory.CatalogRevision == request.CatalogRevision {
			approved = true
		}
	}
	if !approved {
		return out, ErrInvocation
	}
	if err := journal.saveInvocation(intent, true); err != nil {
		return out, err
	}
	out.JournalConfirmed = true
	row, linkErr := link(ctx)
	if linkErr != nil || row <= 0 {
		intent.Complete, intent.Outcome, intent.Semantic = true, NotDispatched, "not_evaluated"
		persistErr := journal.saveInvocation(intent, false)
		out.JournalConfirmed = persistErr == nil
		return out, errors.Join(ErrInvocation, linkErr, persistErr)
	}
	intent.ToolcallID, out.ToolcallID = row, row
	if err := journal.saveInvocation(intent, false); err != nil {
		out.JournalConfirmed = false
		return out, err
	}
	result, callErr := client.CallAuthorizedTool(ctx, b.authority, caller.AuthorizationContext, request.ModelName, request.Arguments)
	if result != nil && request.Capture != nil {
		if raw, err := json.Marshal(result); err == nil && len(raw) <= 16777216 {
			request.Capture(append(json.RawMessage(nil), raw...))
		}
	}
	callErr = b.finish(permit, callErr, "")
	out.Outcome, out.Semantic = ReplyReceived, "reply"
	var fault *RequestError
	if result != nil && result.IsError {
		out.Semantic = "tool_error"
	} else if result == nil && callErr != nil {
		out.Outcome, out.Semantic = Unknown, "unresolved"
		if errors.As(callErr, &fault) {
			out.Outcome = fault.Outcome
		}
		if out.Outcome == NotDispatched {
			out.Semantic = "not_evaluated"
		} else if out.Outcome == ReplyReceived {
			out.Semantic = "rpc_error"
		}
	}
	intent.Complete, intent.Outcome, intent.Semantic = true, out.Outcome, out.Semantic
	persistErr := journal.saveInvocation(intent, false)
	out.JournalConfirmed = persistErr == nil
	if persistErr != nil || out.Outcome == Unknown {
		b.mu.Lock()
		b.blocked = true
		b.mu.Unlock()
	}
	return out, errors.Join(callErr, persistErr)
}

func (d *Deployment) InvokeMockTool(ctx context.Context, server string, caller WorkspaceCaller, request InvocationRequest, link func(context.Context) (int64, error)) (InvocationOutcome, error) {
	b, err := d.workspace(server, caller, false)
	if err != nil {
		return InvocationOutcome{Outcome: NotDispatched}, err
	}
	b.mu.Lock()
	lab := b.disclosure == REALabProfile
	b.mu.Unlock()
	if lab {
		return InvocationOutcome{Outcome: NotDispatched}, ErrInvocation
	}
	return d.InvokeQualificationTool(ctx, server, caller, request, link)
}
