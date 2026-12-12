package fileanalysis

import (
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
	"urca/internal/ports"
)

func OpenHistory(store ports.Store) (*Service, error) {
	return core.OpenHistory(store, functionanalysis.Definition(nil, "urca-provider-source-v1", "SDK tool result serialization; not original HTTP bytes"))
}
