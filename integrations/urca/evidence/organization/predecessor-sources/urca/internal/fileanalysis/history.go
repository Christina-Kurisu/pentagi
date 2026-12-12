package fileanalysis

import (
	"context"
	"fmt"

	"urca/internal/domain"
	"urca/internal/ports"
)

type historyProvider struct{}

func (historyProvider) Inspect(context.Context, Inspection) Reply {
	return Reply{Execution: "not_started", Code: "history_only", Cleanup: "not_applicable"}
}

// OpenHistory recovers interrupted metadata but never opens a provider connection.
func OpenHistory(store ports.Store) (*Service, error) {
	var config Config
	e := store.Update(context.Background(), func(tx ports.Tx) error {
		sealed, e := tx.Get("file.config", "binding")
		if e != nil {
			return e
		}
		if sealed == nil {
			return fmt.Errorf("history_missing")
		}
		config, e = ParseConfig(domain.JSON(sealed))
		return e
	})
	if e != nil {
		return nil, e
	}
	s, e := New(store, historyProvider{}, config)
	if e != nil {
		return nil, e
	}
	s.readOnly = true
	return s, nil
}
