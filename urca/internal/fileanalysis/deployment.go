package fileanalysis

import (
	"encoding/json"
	"fmt"
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
	"urca/internal/domain"
	"urca/internal/ports"
	"urca/internal/providers"
	"urca/internal/providers/rea"
)

type Deployment struct {
	Profile  string  `json:"profile_id"`
	Owner    string  `json:"owner_ref"`
	Context  Context `json:"context"`
	Provider struct {
		Adapter string          `json:"adapter"`
		Options json.RawMessage `json:"options"`
	} `json:"provider"`
}

func DefaultRegistry() (*providers.Registry, error) {
	return providers.New(providers.FunctionAdapter{ID: rea.AdapterID, EvidenceFormat: rea.EvidenceFormat, CaptureKind: rea.CaptureKind, Open: func(binding core.Binding, raw []byte) (functionanalysis.Provider, error) {
		settings, e := rea.ParseSettings(raw)
		if e != nil {
			return nil, e
		}
		return rea.New(settings, binding.Context.Artifact)
	}})
}

// Open accepts the original flat configuration or one explicitly registered function-analysis adapter.
func Open(store ports.Store, raw []byte, registry *providers.Registry) (*Service, error) {
	value, e := domain.Decode(raw)
	if e != nil {
		return nil, fmt.Errorf("configuration_invalid")
	}
	if registry == nil {
		return nil, fmt.Errorf("provider_registry_required")
	}
	var binding core.Binding
	var id string
	var options []byte
	if _, explicit := value["provider"]; explicit {
		var deployment Deployment
		if e = core.DecodeConfig(raw, &deployment); e != nil {
			return nil, e
		}
		if deployment.Profile != ProfileID {
			return nil, fmt.Errorf("unsupported")
		}
		binding = core.Binding{Owner: deployment.Owner, Context: deployment.Context, Sealed: value}
		id = deployment.Provider.Adapter
		options = deployment.Provider.Options
	} else {
		config, err := ParseConfig(raw)
		if err != nil {
			return nil, err
		}
		binding = core.Binding{Owner: config.Owner, Context: config.Context, Sealed: document(domain.JSON(config))}
		id = rea.AdapterID
		options = domain.JSON(config.native())
	}
	provider, entry, e := registry.Function(id, binding, options)
	if e != nil {
		return nil, e
	}
	return core.New(store, binding, functionanalysis.Definition(provider, entry.EvidenceFormat, entry.CaptureKind))
}
