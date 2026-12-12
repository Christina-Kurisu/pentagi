package registration

import (
	"context"
	"encoding/base64"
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
	facts := domain.Copy(result.Facts)
	original := domain.Copy(domain.Map(facts, "source"))
	domain.Map(facts, "source")["realization_ref"] = a.reference
	result.Raw = domain.JSON(domain.Object{"format": "urca-registration-v1", "realization_ref": a.reference, "original_source": original, "captured_context": request.Context, "original_capsule_base64": base64.StdEncoding.EncodeToString(result.Raw), "original_capsule_sha256": domain.Digest(result.Raw), "original_capsule_bytes": len(result.Raw)})
	result.Facts = facts
	return result, e
}
