package fileanalysis

import (
	"context"
	"fmt"
	"sync"

	"urca/internal/domain"
	"urca/internal/ports"
)

type Service struct {
	store    ports.Store
	provider FileProvider
	config   Config
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	closing  bool
	wg       sync.WaitGroup
	failures sync.Map
	readOnly bool
}

func New(store ports.Store, provider FileProvider, config Config) (*Service, error) {
	if e := config.Validate(); e != nil {
		return nil, e
	}
	if provider == nil {
		return nil, fmt.Errorf("provider_required")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{store: store, provider: provider, config: config, ctx: ctx, cancel: cancel}
	e := store.Update(ctx, func(tx ports.Tx) error {
		old, e := tx.Get("file.config", "binding")
		if e != nil {
			return e
		}
		current := document(domain.JSON(config))
		if old != nil && !domain.Equal(old, current) {
			return fmt.Errorf("binding_changed")
		}
		if e = tx.Put("file.config", "binding", current); e != nil {
			return e
		}
		ops, e := tx.List("file.operation")
		if e != nil {
			return e
		}
		for _, op := range ops {
			if op["phase"] == "terminal" {
				continue
			}
			out := domain.Map(op, "outcomes")
			if out == nil {
				return fmt.Errorf("stored_operation_invalid")
			}
			unknown := op["phase"] == "fenced"
			op["phase"] = "terminal"
			op["quarantined"] = unknown
			out["execution"] = "not_started"
			out["retention"] = "not_applicable"
			if unknown {
				out["execution"] = "unknown"
				out["retention"] = "failed"
				op["cleanup"] = "unverified"
			}
			op["error"] = "continuity_failed"
			if e = tx.Put("file.operation", domain.Text(op, "operation_ref"), op); e != nil {
				return e
			}
			if e = tx.Put("file.group", "provider", domain.Object{"active": "", "quarantined": unknown}); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		cancel()
		return nil, e
	}
	return s, nil
}

func (s *Service) Close() {
	s.mu.Lock()
	s.closing = true
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Service) authorize(owner string, c domain.Object) error {
	if owner != s.config.Owner {
		return fmt.Errorf("not_authorized")
	}
	if !domain.Equal(c, contextObject(s.config.Context)) {
		return fmt.Errorf("stale_context")
	}
	return nil
}
