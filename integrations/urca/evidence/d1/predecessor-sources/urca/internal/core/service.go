package core

import (
	"context"
	"fmt"
	"sync"

	"urca/internal/domain"
	"urca/internal/ports"
)

type Service struct {
	store      ports.Store
	binding    Binding
	definition Definition
	ctx        context.Context
	cancel     context.CancelFunc
	mu         sync.Mutex
	closing    bool
	wg         sync.WaitGroup
	failures   sync.Map
	readOnly   bool
}

func New(store ports.Store, binding Binding, definition Definition) (*Service, error) {
	if store == nil || binding.Sealed == nil {
		return nil, fmt.Errorf("configuration_invalid")
	}
	if e := binding.Validate(); e != nil {
		return nil, e
	}
	if e := definition.valid(); e != nil {
		return nil, e
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{store: store, binding: binding, definition: definition, ctx: ctx, cancel: cancel}
	e := store.Update(ctx, func(tx ports.Tx) error {
		old, e := tx.Get(s.kind("config"), "binding")
		if e != nil {
			return e
		}
		current := document(domain.JSON(binding.Sealed))
		if old != nil && !domain.Equal(old, current) {
			return fmt.Errorf("binding_changed")
		}
		if e = tx.Put(s.kind("config"), "binding", current); e != nil {
			return e
		}
		ops, e := tx.List(s.kind("operation"))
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
			if e = tx.Put(s.kind("operation"), domain.Text(op, "operation_ref"), op); e != nil {
				return e
			}
			if e = tx.Put(s.kind("group"), "provider", domain.Object{"active": "", "quarantined": unknown}); e != nil {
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
	if owner != s.binding.Owner {
		return fmt.Errorf("not_authorized")
	}
	if !domain.Equal(c, contextObject(s.binding.Context)) {
		return fmt.Errorf("stale_context")
	}
	return nil
}

func (s *Service) kind(name string) string { return s.definition.Namespace + "." + name }

func (s *Service) Owner() string { return s.binding.Owner }
