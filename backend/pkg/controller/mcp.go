package controller

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/graph/subscriptions"
	"pentagi/pkg/mcp"
	"pentagi/pkg/mcp/disclosure"
	"pentagi/pkg/providers"
	"pentagi/pkg/providers/localmodel"
	"pentagi/pkg/tools"

	"github.com/google/uuid"
)

var (
	ErrMCPDenied   = errors.New("MCP flow access denied")
	ErrMCPNotReady = errors.New("MCP qualification runtime is not ready")
	ErrMCPBusy     = errors.New("MCP flow operation in progress")
)

type MCPAction struct {
	RequestID      string `json:"request_id,omitempty" example:"304ca0d5-1d51-4d13-9cc9-10e2ef0baeed"`
	Generation     uint64 `json:"generation,string" swaggertype:"string" example:"1"`
	PolicyRevision uint64 `json:"policy_revision,string" swaggertype:"string" example:"1"`
}
type MCPInvocationState struct {
	mcp.OperatorInvocation
	NativeLog string `json:"native_log"`
}
type MCPState struct {
	mcp.OperatorState
	Running   bool                 `json:"running"`
	LogStates []MCPInvocationState `json:"log_states"`
	Model     *MCPModelState       `json:"model,omitempty"`
}
type mcpOperation struct {
	busy   bool
	cancel context.CancelFunc
}

// MCPRuntime owns explicit flow-scoped qualification work separately from normal agent
// automation. A real debugger requires the explicit mounted local lab profile.
type MCPRuntime struct {
	mu         sync.Mutex
	deployment *mcp.Deployment
	db         database.Querier
	cfg        *config.Config
	subs       subscriptions.SubscriptionsController
	operations map[int64]*mcpOperation
	planner    mcpRequestPlanner
	modelInfo  mcpModelInfo
	localModel *localmodel.Binding
}

func NewMCPRuntime(db database.Querier, cfg *config.Config, subs subscriptions.SubscriptionsController, deployment *mcp.Deployment) *MCPRuntime {
	return &MCPRuntime{db: db, cfg: cfg, subs: subs, deployment: deployment, operations: map[int64]*mcpOperation{}}
}

func (r *MCPRuntime) owner(ctx context.Context, userID, flowID int64) (mcp.WorkspaceOwner, error) {
	if r == nil || r.cfg == nil || r.db == nil || userID <= 0 || flowID <= 0 {
		return mcp.WorkspaceOwner{}, ErrMCPDenied
	}
	flow, err := r.db.GetUserFlow(ctx, database.GetUserFlowParams{ID: flowID, UserID: userID})
	if err != nil || flow.ID != flowID || flow.UserID != userID || flow.DeletedAt.Valid {
		return mcp.WorkspaceOwner{}, ErrMCPDenied
	}
	return mcp.WorkspaceOwner{TenantID: r.cfg.TenantID, UserID: userID, FlowID: flowID}, nil
}

func (r *MCPRuntime) acquire(ctx context.Context, userID, flowID int64, action MCPAction) (context.Context, mcp.WorkspaceOwner, func(), error) {
	ctx = disclosure.Restrict(ctx, disclosure.Policy{}, false)
	owner, err := r.owner(ctx, userID, flowID)
	if err != nil {
		return ctx, owner, nil, err
	}
	_, caller, err := r.deployment.OwnerRoute(owner)
	if err != nil {
		return ctx, owner, nil, ErrMCPNotReady
	}
	if action.Generation != caller.InstanceGeneration || action.PolicyRevision != caller.PolicyRevision {
		return ctx, owner, nil, ErrMCPDenied
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	operation := r.operations[flowID]
	if operation == nil {
		operation = &mcpOperation{}
		r.operations[flowID] = operation
	}
	if operation.busy {
		return ctx, owner, nil, ErrMCPBusy
	}
	ctx, cancel := context.WithCancel(ctx)
	operation.busy, operation.cancel = true, cancel
	release := func() { cancel(); r.mu.Lock(); operation.busy, operation.cancel = false, nil; r.mu.Unlock() }
	return ctx, owner, release, nil
}

func (r *MCPRuntime) State(ctx context.Context, userID, flowID int64) (MCPState, error) {
	ctx = disclosure.Restrict(ctx, disclosure.Policy{}, false)
	owner, err := r.owner(ctx, userID, flowID)
	if err != nil {
		return MCPState{}, err
	}
	state, err := r.deployment.OperatorState(owner)
	if err != nil {
		return MCPState{}, ErrMCPNotReady
	}
	result := MCPState{OperatorState: state, LogStates: []MCPInvocationState{}}
	if r.modelInfo != nil {
		model, err := r.modelInfo(ctx, userID, flowID)
		if err != nil {
			return MCPState{}, err
		}
		result.Model = &model
	}
	r.mu.Lock()
	if operation := r.operations[flowID]; operation != nil {
		result.Running = operation.busy
	}
	r.mu.Unlock()
	for _, inv := range state.Invocations {
		row, err := r.nativeRow(ctx, flowID, inv)
		status := "missing"
		if err == nil {
			status = nativeProjection(row, inv)
		} else if !errors.Is(err, sql.ErrNoRows) {
			status = "unavailable"
		}
		result.LogStates = append(result.LogStates, MCPInvocationState{inv, status})
	}
	return result, nil
}

func (r *MCPRuntime) Prepare(ctx context.Context, userID, flowID int64, action MCPAction) error {
	ctx, owner, release, err := r.acquire(ctx, userID, flowID, action)
	if err != nil {
		return err
	}
	defer release()
	if err := r.deployment.PrepareQualification(ctx, owner, action.Generation, action.PolicyRevision); err != nil {
		return ErrMCPNotReady
	}
	return nil
}

func (r *MCPRuntime) Run(ctx context.Context, userID, flowID int64, action MCPAction) error {
	return r.run(ctx, userID, flowID, action, false)
}

func (r *MCPRuntime) Investigate(ctx context.Context, userID, flowID int64, action MCPAction) error {
	return r.run(ctx, userID, flowID, action, true)
}

func (r *MCPRuntime) run(ctx context.Context, userID, flowID int64, action MCPAction, investigate bool) error {
	requestID, parseErr := uuid.Parse(action.RequestID)
	if parseErr != nil || requestID == uuid.Nil {
		return ErrMCPDenied
	}
	parent := ctx
	ctx, owner, release, err := r.acquire(ctx, userID, flowID, action)
	if err != nil {
		return err
	}
	defer release()
	state, err := r.deployment.OperatorState(owner)
	if err != nil || (state.Readiness != "mock_ready" && state.Readiness != "rea_mock_ready" && state.Readiness != "rea_lab_ready") || r.subs == nil {
		return ErrMCPNotReady
	}
	server, caller, err := r.deployment.OwnerRoute(owner)
	if err != nil || caller.PolicyRevision != action.PolicyRevision || caller.InstanceGeneration != action.Generation {
		return ErrMCPDenied
	}
	inventory, err := r.deployment.ApprovedTools(server, caller)
	if err != nil {
		return ErrMCPNotReady
	}
	rea := mcp.IsREAQualificationProfile(state.Disclosure)
	lab := state.Disclosure == mcp.REALabProfile
	primary := "fixture_metadata"
	if rea {
		primary = "observe_debugger_status"
		if investigate {
			primary = "observe_debugger_modules"
		}
	}
	name := ""
	for _, tool := range inventory.Tools {
		if tool.RawName == primary {
			name = tool.ModelName
		}
	}
	if name == "" {
		return ErrMCPNotReady
	}
	factory, err := tools.NewFlowToolsExecutor(r.db, r.cfg, nil, nil, userID, flowID)
	if err != nil {
		return ErrMCPNotReady
	}
	factory.SetToolCallLogProvider(NewFlowToolCallLogWorker(r.db, flowID, r.subs.NewFlowPublisher(userID, flowID)))
	intent, _ := json.Marshal([]any{owner, requestID.String()})
	if investigate {
		intent, _ = json.Marshal([]any{owner, requestID.String(), "mock-investigation-v1"})
	}
	if rea {
		workflowID := "rea-mock-observation-v1"
		if lab {
			workflowID = "rea-lab-observation-v1"
		}
		intent, _ = json.Marshal([]any{owner, requestID.String(), workflowID, primary})
	}
	digest := sha256.Sum256(intent)
	callID := "call_mcp_" + hex.EncodeToString(digest[:])
	var publicationErr error
	var captured json.RawMessage
	var reaCaptured []json.RawMessage
	executor, err := factory.GetCustomExecutor(tools.CustomExecutorConfig{MCPPreview: &tools.MCPPreviewConfig{Deployment: r.deployment, Server: server, Caller: caller, MockExecution: !lab, LabExecution: lab, ShareResults: true, OperatorResult: func(publication context.Context, raw json.RawMessage) error {
		if rea {
			reaCaptured = append(reaCaptured, append(json.RawMessage(nil), raw...))
			return publication.Err()
		}
		if investigate {
			captured = append(json.RawMessage(nil), raw...)
			return publication.Err()
		}
		publicationErr = r.deployment.StoreOperatorResult(publication, owner, callID, caller.InstanceGeneration, raw)
		return publicationErr
	}}})
	if err != nil {
		return ErrMCPNotReady
	}
	// The executor applies the mounted model ceiling; this outer scope prevents
	// reads/setup from reaching ambient sinks before performer admission.
	policy, _ := executor.(interface {
		MCPDisclosure() (disclosure.Policy, bool)
	}).MCPDisclosure()
	modelCtx, cancel := context.WithCancel(disclosure.Restrict(parent, policy, true))
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()

	var runErr error
	incompleteReport := false
	if rea {
		runner := providers.RunREAMock
		if lab {
			runner = providers.RunREALab
		}
		report, err := runner(modelCtx, r.db, r.cfg, flowID, executor, callID, executor.(tools.MCPPreviewExecutor).MCPTools(), state.WorkspaceID, state.InstanceID, investigate)
		runErr = err
		matched := runErr == nil && report.MatchesObservations(reaCaptured)
		if len(reaCaptured) != 0 {
			incompleteReport = !matched
		}
		for i, raw := range reaCaptured {
			var artifact map[string]json.RawMessage
			if json.Unmarshal(raw, &artifact) != nil {
				publicationErr = mcp.ErrResultUnavailable
				break
			}
			var invocationID string
			if json.Unmarshal(artifact["call_id"], &invocationID) != nil {
				publicationErr = mcp.ErrResultUnavailable
				break
			}
			if i == 0 && matched {
				artifact["workflow_report"], err = json.Marshal(report)
				if err != nil {
					publicationErr = err
					break
				}
				raw, err = json.Marshal(artifact)
				if err != nil {
					publicationErr = err
					break
				}
			}
			publication, cancel := context.WithTimeout(context.WithoutCancel(modelCtx), 2*time.Second)
			publicationErr = r.deployment.StoreOperatorResult(publication, owner, invocationID, caller.InstanceGeneration, raw)
			cancel()
			if publicationErr != nil {
				break
			}
		}
	} else if investigate {
		var metadata tools.MCPToolMetadata
		for _, tool := range executor.(tools.MCPPreviewExecutor).MCPTools() {
			if tool.ModelName == name {
				metadata = tool
			}
		}
		report, err := providers.RunMCPInvestigation(modelCtx, r.db, r.cfg, flowID, executor, callID, metadata, state.WorkspaceID, state.InstanceID)
		runErr = err
		if len(captured) != 0 {
			raw := captured
			incompleteReport = true
			if runErr == nil && report.MatchesObservation(captured) {
				var artifact map[string]json.RawMessage
				if json.Unmarshal(captured, &artifact) == nil {
					artifact["workflow_report"], err = json.Marshal(report)
					if err == nil {
						if encoded, marshalErr := json.Marshal(artifact); marshalErr == nil {
							raw = encoded
							incompleteReport = false
						}
					}
				}
			}
			// A received observation survives cancellation before report completion.
			publication, cancel := context.WithTimeout(context.WithoutCancel(modelCtx), 2*time.Second)
			publicationErr = r.deployment.StoreOperatorResult(publication, owner, callID, caller.InstanceGeneration, raw)
			cancel()
		}
	} else {
		runErr = providers.RunMCPMock(modelCtx, r.db, r.cfg, flowID, executor, callID, name)
	}
	if publicationErr != nil || incompleteReport {
		closeCtx, closeCancel := context.WithTimeout(context.WithoutCancel(parent), 2*time.Second)
		defer closeCancel()
		_ = r.deployment.HaltOwner(closeCtx, owner, caller.InstanceGeneration)
		return ErrMCPNotReady
	}
	if runErr != nil {
		return ErrMCPNotReady
	}
	return nil
}

func (r *MCPRuntime) Halt(ctx context.Context, userID, flowID int64, generation uint64) error {
	ctx = disclosure.Restrict(ctx, disclosure.Policy{}, false)
	owner, err := r.owner(ctx, userID, flowID)
	if err != nil {
		return err
	}
	// Close durably seals admission before cancellation of the local run.
	err = r.deployment.HaltOwner(ctx, owner, generation)
	if errors.Is(err, mcp.ErrWorkspaceDenied) {
		return ErrMCPDenied
	}
	server, caller, routeErr := r.deployment.OwnerRoute(owner)
	if routeErr == nil && caller.InstanceGeneration == generation {
		status, statusErr := r.deployment.RecoveryStatus(server, caller)
		if statusErr == nil && status.Closed {
			r.mu.Lock()
			if op := r.operations[flowID]; op != nil && op.cancel != nil {
				op.cancel()
			}
			r.mu.Unlock()
			return nil
		}
	}
	return ErrMCPNotReady
}

func (r *MCPRuntime) Result(ctx context.Context, userID, flowID int64, callID string, generation uint64) (json.RawMessage, error) {
	ctx = disclosure.Restrict(ctx, disclosure.Policy{}, false)
	owner, err := r.owner(ctx, userID, flowID)
	if err != nil {
		return nil, err
	}
	raw, err := r.deployment.ReadOperatorResult(ctx, owner, callID, generation)
	if err != nil {
		return nil, ErrMCPNotReady
	}
	return raw, nil
}

func (r *MCPRuntime) nativeRow(ctx context.Context, flowID int64, inv mcp.OperatorInvocation) (database.Toolcall, error) {
	if inv.ToolcallID > 0 {
		row, err := r.db.GetFlowToolcall(ctx, database.GetFlowToolcallParams{ID: inv.ToolcallID, FlowID: flowID})
		if err != nil {
			return row, err
		}
		if row.FlowID != flowID {
			return database.Toolcall{}, ErrMCPDenied
		}
		return row, nil
	}
	row, err := r.db.GetCallToolcall(ctx, inv.CallID)
	if err != nil {
		return row, err
	}
	if row.FlowID != flowID {
		return database.Toolcall{}, ErrMCPDenied
	}
	return row, nil
}

func nativeProjection(row database.Toolcall, inv mcp.OperatorInvocation) string {
	if row.CallID != inv.CallID || row.Name != inv.ModelName || string(row.Args) != "{}" {
		return "conflict"
	}
	if row.Status == database.ToolcallStatusRunning {
		return "running"
	}
	var outcome mcp.InvocationOutcome
	if json.Unmarshal([]byte(row.Result), &outcome) != nil || outcome.Outcome != inv.Outcome || outcome.Semantic != inv.Semantic || outcome.ToolcallID != row.ID {
		return "conflict"
	}
	want := database.ToolcallStatusFailed
	if inv.Complete && inv.Outcome == mcp.ReplyReceived && inv.Semantic == "reply" {
		want = database.ToolcallStatusFinished
	}
	if row.Status != want {
		return "conflict"
	}
	return "consistent"
}

func (r *MCPRuntime) Reconcile(ctx context.Context, userID, flowID int64, action MCPAction) error {
	ctx, owner, release, err := r.acquire(ctx, userID, flowID, action)
	if err != nil {
		return err
	}
	defer release()
	state, err := r.deployment.OperatorHistory(owner)
	if err != nil || !state.HaltRequested || !state.LocalCloseDone || state.LiveOperation || r.subs == nil {
		return ErrMCPNotReady
	}
	worker := NewFlowToolCallLogWorker(r.db, flowID, r.subs.NewFlowPublisher(userID, flowID))
	repairs := 0
	for _, inv := range state.Invocations {
		if repairs >= 100 {
			break
		}
		row, err := r.nativeRow(ctx, flowID, inv)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return ErrMCPNotReady
		}
		if row.FlowID != flowID || nativeProjection(row, inv) == "conflict" {
			continue
		}
		if inv.ToolcallID == 0 {
			if err := r.deployment.LinkOperatorInvocation(owner, inv.CallID, inv.Generation, row.ID); err != nil {
				return ErrMCPNotReady
			}
			inv.ToolcallID = row.ID
		}
		if row.Status != database.ToolcallStatusRunning {
			continue
		}
		outcome := mcp.InvocationOutcome{Outcome: inv.Outcome, Semantic: inv.Semantic, JournalConfirmed: true, ToolcallID: row.ID}
		raw, _ := json.Marshal(outcome)
		if inv.Complete && inv.Outcome == mcp.ReplyReceived && inv.Semantic == "reply" {
			err = worker.UpdateLogSuccess(ctx, row.ID, string(raw), 0)
		} else {
			err = worker.UpdateLogFailed(ctx, row.ID, string(raw), 0)
		}
		if err != nil {
			return ErrMCPNotReady
		}
		repairs++
	}
	return nil
}

type FlowControllerOption func(*flowController)

func WithMCPDeployment(deployment *mcp.Deployment, models ...*localmodel.Binding) FlowControllerOption {
	return func(fc *flowController) {
		fc.mcp = NewMCPRuntime(fc.db, fc.cfg, fc.subs, deployment)
		if len(models) > 0 {
			fc.mcp.localModel = models[0]
		}
		fc.mcp.modelInfo = fc.mcp.localModelState
		fc.mcp.planner = func(ctx context.Context, userID, flowID int64, message string, approved []mcp.ApprovedTool, revision string) (providers.MCPPlan, error) {
			state, err := fc.mcp.localModelState(ctx, userID, flowID)
			if err != nil || state.Status != "ready" || state.BindingRevision != revision {
				return providers.MCPPlan{}, ErrMCPNotReady
			}
			selected, err := fc.mcp.localModel.Provider(ctx, fc.mcp.localModel.Scope(), revision)
			if err != nil {
				return providers.MCPPlan{}, ErrMCPNotReady
			}
			return providers.PlanMCPRequest(ctx, selected, message, approved)
		}
	}
}
func (fc *flowController) MCPRuntime() *MCPRuntime { return fc.mcp }
