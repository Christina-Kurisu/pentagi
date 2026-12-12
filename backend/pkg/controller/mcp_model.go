package controller

import (
	"context"

	"pentagi/pkg/database"
)

type MCPModelState struct {
	Status            string   `json:"status"`
	Mode              string   `json:"mode"`
	Provider          string   `json:"provider,omitempty"`
	Endpoint          string   `json:"endpoint,omitempty"`
	RequestedModel    string   `json:"requested_model,omitempty"`
	AdvertisedModels  []string `json:"advertised_models"`
	PreserveReasoning bool     `json:"preserve_reasoning"`
	BindingRevision   string   `json:"binding_revision,omitempty"`
	ToolProtocol      string   `json:"tool_protocol,omitempty"`
	ResultReasoning   bool     `json:"result_reasoning"`
}

type mcpModelInfo func(context.Context, int64, int64) (MCPModelState, error)

func (r *MCPRuntime) localModelState(ctx context.Context, userID, flowID int64) (MCPModelState, error) {
	state := MCPModelState{Status: "disabled", Mode: "tool_selection_preview", AdvertisedModels: []string{}}
	if _, err := r.owner(ctx, userID, flowID); err != nil {
		return state, err
	}
	if r.localModel == nil {
		return state, nil
	}
	scope := r.localModel.Scope()
	if scope.TenantID != r.cfg.TenantID || scope.UserID != userID || scope.FlowID != flowID {
		state.Status = "unbound"
		return state, nil
	}
	descriptor := r.localModel.Descriptor()
	state.Provider = scope.Provider
	state.Endpoint = descriptor.Endpoint
	state.RequestedModel = descriptor.RequestedModel
	state.AdvertisedModels = descriptor.AdvertisedModels
	state.PreserveReasoning = descriptor.PreserveReasoning
	state.ToolProtocol = descriptor.ToolProtocol
	row, err := r.db.GetUserFlow(ctx, database.GetUserFlowParams{ID: flowID, UserID: userID})
	if err != nil || row.ID != flowID || row.UserID != userID || row.DeletedAt.Valid {
		return state, ErrMCPDenied
	}
	if row.ModelProviderType != database.ProviderTypeCustom || row.ModelProviderName != scope.Provider || row.Model != descriptor.RequestedModel {
		state.Status = "selection_mismatch"
		return state, nil
	}
	if err := r.localModel.Check(ctx, scope, r.localModel.Revision()); err != nil {
		state.Status = "changed"
		return state, nil
	}
	state.Status = "ready"
	state.BindingRevision = r.localModel.Revision()
	return state, nil
}
