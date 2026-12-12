package disclosure

import (
	"context"
	"errors"
)

var ErrDenied = errors.New("MCP disclosure denied")

type Destination string

const (
	Model         Destination = "model"
	ModelMetadata Destination = "model_metadata"
	Operator      Destination = "operator"
	Logs          Destination = "logs"
	Telemetry     Destination = "telemetry"
	Chain         Destination = "chain"
	Summary       Destination = "summary"
	Memory        Destination = "memory"
	Graphiti      Destination = "graphiti"
	Export        Destination = "export"
	NativeTool    Destination = "native_tool"
)

// Policy is immutable. Its zero value permits operator delivery only; model
// access requires a mounted local qualification profile and a result opt-in.
type Policy struct {
	profile string
	results bool
}

func NewPolicy(profile string, shareResults bool) (Policy, error) {
	if profile == "" {
		profile = "operator_only"
	}
	local := profile == "local_mock" || profile == "rea_mock" || profile == "rea_lab"
	if profile != "operator_only" && !local || shareResults && !local {
		return Policy{}, ErrDenied
	}
	return Policy{profile: profile, results: shareResults}, nil
}

func (p Policy) Profile() string { return p.profile }

func (p Policy) Allows(destination Destination) bool {
	switch destination {
	case Operator:
		return true
	case ModelMetadata:
		return p.profile == "local_mock" || p.profile == "rea_mock" || p.profile == "rea_lab"
	case Model:
		return (p.profile == "local_mock" || p.profile == "rea_mock" || p.profile == "rea_lab") && p.results
	default:
		return false
	}
}

type contextKey struct{}
type scope struct{ metadata, results, model bool }

// Restrict cannot widen an inherited scope. Cancellation detachment retains this
// boundary. model marks a trusted provider entry, never a model-supplied argument.
func Restrict(ctx context.Context, policy Policy, model bool) context.Context {
	next := scope{metadata: policy.Allows(ModelMetadata), results: policy.Allows(Model), model: model}
	if previous, ok := ctx.Value(contextKey{}).(scope); ok {
		next.metadata = next.metadata && previous.metadata
		next.results = next.results && previous.results
		next.model = next.model || previous.model
	}
	return context.WithValue(ctx, contextKey{}, next)
}

func Restricted(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	_, ok := ctx.Value(contextKey{}).(scope)
	return ok
}

func ForModel(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	s, ok := ctx.Value(contextKey{}).(scope)
	return ok && s.model && s.results
}

func Allows(ctx context.Context, destination Destination) bool {
	if ctx == nil {
		return true
	}
	s, ok := ctx.Value(contextKey{}).(scope)
	if !ok {
		return true
	}
	switch destination {
	case Operator:
		return true
	case ModelMetadata:
		return s.metadata
	case Model:
		return s.model && s.results
	default:
		return false
	}
}
