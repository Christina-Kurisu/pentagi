package application

import (
	"context"

	"urca/internal/domain"
	"urca/internal/ports"
)

func (a *App) Visible(ctx context.Context, p Principal) ([]string, error) {
	aliases := []string{}
	err := a.Store.Update(ctx, func(tx ports.Tx) error {
		scope := domain.Map(p.Claims, "scope")
		project := domain.Text(scope, "project_ref")
		if e := a.permit(tx, p, "discover", project, nil); e != nil {
			return e
		}
		for _, item := range catalog() {
			alias := domain.Text(item, "alias")
			right := "read_operation_state"
			switch alias {
			case "runtime_status_observe", "runtime_modules_observe":
				live := domain.Map(scope, "live")
				if live == nil {
					continue
				}
				_, _, e := a.Resolve(tx, p, domain.Object{"capability": identity(alias), "context": live["context"]})
				if e == nil {
					aliases = append(aliases, alias)
				}
				continue
			case "operation_cancel":
				right = "request_operation_cancellation"
			case "evidence_read":
				right = "read_retained_evidence"
				if domain.Map(scope, "effects")["read_retained_evidence"] != true {
					continue
				}
			}
			if a.permit(tx, p, right, project, nil) == nil {
				aliases = append(aliases, alias)
			}
		}
		return nil
	})
	return aliases, err
}
