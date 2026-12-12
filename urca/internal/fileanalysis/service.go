package fileanalysis

import (
	"fmt"
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
	"urca/internal/domain"
	"urca/internal/ports"
	"urca/internal/providers/rea"
)

type Service = core.Service

func New(store ports.Store, provider FileProvider, config Config) (*Service, error) {
	if e := config.Validate(); e != nil {
		return nil, e
	}
	if provider == nil {
		return nil, fmt.Errorf("provider_required")
	}
	binding := core.Binding{Owner: config.Owner, Context: config.Context, Sealed: document(domain.JSON(config))}
	return core.New(store, binding, functionanalysis.Definition(provider, rea.EvidenceFormat, rea.CaptureKind))
}
