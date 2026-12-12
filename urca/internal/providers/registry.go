package providers

import (
	"fmt"
	"regexp"
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
)

type FunctionAdapter struct {
	ID             string
	EvidenceFormat string
	CaptureKind    string
	// Open constructs an adapter without network calls or native side effects.
	Open func(core.Binding, []byte) (functionanalysis.Provider, error)
}

type Registry struct{ functions map[string]FunctionAdapter }

var adapterPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

func New(entries ...FunctionAdapter) (*Registry, error) {
	registry := &Registry{functions: make(map[string]FunctionAdapter)}
	for _, entry := range entries {
		if !adapterPattern.MatchString(entry.ID) || entry.Open == nil || entry.EvidenceFormat == "" || entry.CaptureKind == "" {
			return nil, fmt.Errorf("provider_registration_invalid")
		}
		if _, exists := registry.functions[entry.ID]; exists {
			return nil, fmt.Errorf("provider_registration_duplicate")
		}
		registry.functions[entry.ID] = entry
	}
	return registry, nil
}

func (r *Registry) Function(id string, binding core.Binding, options []byte) (functionanalysis.Provider, FunctionAdapter, error) {
	if e := binding.Validate(); e != nil {
		return nil, FunctionAdapter{}, e
	}
	entry, ok := r.functions[id]
	if !ok {
		return nil, FunctionAdapter{}, fmt.Errorf("provider_unsupported")
	}
	provider, e := entry.Open(binding, options)
	if e != nil {
		return nil, FunctionAdapter{}, e
	}
	if provider == nil {
		return nil, FunctionAdapter{}, fmt.Errorf("provider_required")
	}
	return provider, entry, nil
}
