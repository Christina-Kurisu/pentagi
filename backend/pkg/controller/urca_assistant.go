package controller

import (
	"context"
	"os"
	"slices"

	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/urca"
)

type URCAAssistant struct {
	Manual  *urca.Manual
	Runtime *urca.Runtime
	Binding *urca.Binding
	Enabled bool
	Ready   bool
}

func NewURCAAssistant(q database.Querier, cfg *config.Config) *URCAAssistant {
	result := &URCAAssistant{}
	path := os.Getenv("URCA_ASSISTANT_CONFIG")
	manual := os.Getenv("URCA_MANUAL_CONFIG")
	if path == "" && manual == "" {
		return result
	}
	result.Enabled = true
	authorize := func(ctx context.Context, o urca.Owner) error {
		user, e := q.GetUser(ctx, o.User)
		if e != nil || user.Status != "active" || (!slices.Contains(user.Privileges, "flows.view") && !slices.Contains(user.Privileges, "flows.admin")) {
			return urca.ErrDenied
		}
		row, e := q.GetUserFlow(ctx, database.GetUserFlowParams{ID: o.Flow, UserID: o.User})
		if e != nil || o.Tenant != cfg.TenantID || row.UserID != o.User || row.ID != o.Flow || row.DeletedAt.Valid {
			return urca.ErrDenied
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10e9)
	defer cancel()
	if manual != "" {
		if path != "" {
			return result
		}
		edit := func(ctx context.Context, o urca.Owner) error {
			user, e := q.GetUser(ctx, o.User)
			if e != nil || user.Status != "active" || !slices.Contains(user.Privileges, "flows.edit") && !slices.Contains(user.Privileges, "flows.admin") {
				return urca.ErrDenied
			}
			return nil
		}
		result.Manual, _ = urca.OpenManual(ctx, manual, cfg.TenantID, authorize, edit, cfg.DataDir, cfg.StaticDir)
		return result
	}
	binding, e := urca.LoadBinding(ctx, path, cfg.DataDir, cfg.StaticDir)
	if e != nil || binding.Config.Owner.Tenant != cfg.TenantID {
		if binding != nil {
			binding.Close()
		}
		history, e := urca.HistoryConfig(path, cfg.DataDir, cfg.StaticDir)
		if e != nil || history.Owner.Tenant != cfg.TenantID {
			return result
		}
		store, e := urca.OpenStore(history.StateDirectory)
		if e != nil {
			return result
		}
		result.Binding = &urca.Binding{Config: urca.Config{Owner: history.Owner, File: history.File}}
		result.Runtime = urca.NewRuntime(store, result.Binding, nil, nil, authorize)
		result.Runtime.ReadOnly = true
		return result
	}
	store, e := urca.OpenStore(binding.Config.StateDirectory)
	if e != nil {
		binding.Close()
		return result
	}
	current := func(ctx context.Context, o urca.Owner) error {
		if e := authorize(ctx, o); e != nil {
			return e
		}
		user, e := q.GetUser(ctx, o.User)
		if e != nil || (!slices.Contains(user.Privileges, "flows.edit") && !slices.Contains(user.Privileges, "flows.admin")) {
			return urca.ErrDenied
		}
		row, e := q.GetUserFlow(ctx, database.GetUserFlowParams{ID: o.Flow, UserID: o.User})
		if e != nil || row.ModelProviderType != "custom" || row.ModelProviderName != "custom" || row.Model != binding.ModelName {
			return urca.ErrDenied
		}
		return nil
	}
	result.Binding = binding
	result.Runtime = urca.NewRuntime(store, binding, urca.NewClient(binding), func(ctx context.Context) (urca.Model, string, string, error) {
		if e := current(ctx, binding.Config.Owner); e != nil {
			return nil, "", "", e
		}
		return urca.OpenModel(ctx, binding, cfg.DataDir, cfg.StaticDir)
	}, authorize)
	result.Runtime.Current = current
	result.Ready = true
	return result
}
func (a *URCAAssistant) Close() {
	if a.Manual != nil {
		a.Manual.Close()
	}
	if a.Runtime != nil {
		a.Runtime.Close()
		a.Runtime.Store.Close()
	}
	if a.Binding != nil {
		a.Binding.Close()
	}
}
