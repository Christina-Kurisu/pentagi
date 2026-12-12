package registration

import (
	"context"
	"encoding/base64"
	"fmt"
	"urca/internal/domain"
	"urca/internal/ports"
)

type Adapter struct {
	reference string
	provider  ports.Provider
}

func New(reference string, provider ports.Provider) *Adapter {
	return &Adapter{reference: reference, provider: provider}
}
func (a *Adapter) Qualification() ports.Qualification {
	q := a.provider.Qualification()
	q.Effects = domain.Copy(q.Effects)
	q.NativeIdentity = domain.Copy(q.NativeIdentity)
	return q
}
func (a *Adapter) Observe(ctx context.Context, request ports.Observation) (ports.Result, error) {
	result, e := a.provider.Observe(ctx, request)
	if result.Facts == nil {
		return result, e
	}
	value, err := domain.Strict(domain.JSON(result.Facts), 1048576)
	facts, ok := value.(domain.Object)
	if err != nil || !ok || domain.Text(domain.Map(facts, "source"), "realization_ref") == "" {
		result.Facts = nil
		return result, fmt.Errorf("provider_result_invalid")
	}
	original := domain.Copy(domain.Map(facts, "source"))
	domain.Map(facts, "source")["realization_ref"] = a.reference
	result.Raw = domain.JSON(domain.Object{"format": "urca-registration-v1", "realization_ref": a.reference, "original_source": original, "captured_context": request.Context, "original_capsule_base64": base64.StdEncoding.EncodeToString(result.Raw), "original_capsule_sha256": domain.Digest(result.Raw), "original_capsule_bytes": len(result.Raw)})
	result.Facts = facts
	return result, e
}
