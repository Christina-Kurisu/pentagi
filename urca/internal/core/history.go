package core

import (
	"context"
	"fmt"
	"urca/internal/domain"
	"urca/internal/ports"
)

// OpenHistory recovers interrupted metadata without consulting a provider registry or endpoint.
func OpenHistory(store ports.Store, definition Definition) (*Service, error) {
	if e := definition.valid(); e != nil {
		return nil, e
	}
	var binding Binding
	e := store.Update(context.Background(), func(tx ports.Tx) error {
		sealed, e := tx.Get(definition.Namespace+".config", "binding")
		if e != nil {
			return e
		}
		if sealed == nil {
			return fmt.Errorf("history_missing")
		}
		binding.Owner = domain.Text(sealed, "owner_ref")
		if e = DecodeConfig(domain.JSON(sealed["context"]), &binding.Context); e != nil {
			return e
		}
		binding.Sealed = sealed
		return binding.Validate()
	})
	if e != nil {
		return nil, e
	}
	s, e := New(store, binding, definition)
	if e != nil {
		return nil, e
	}
	s.readOnly = true
	return s, nil
}
