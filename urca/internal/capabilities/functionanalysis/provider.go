package functionanalysis

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/google/jsonschema-go/jsonschema"
	"urca/internal/core"
	"urca/internal/domain"
)

const ProfileID = "urca-file-analysis-v1"
const CapabilityID = "urca.artifact.inspect"

type Inspection struct{ Procedure string }
type Reply = core.Reply

type Provider interface {
	Inspect(context.Context, Inspection) Reply
}

//go:embed result.json
var resultBytes []byte
var resultContract = compileResult()

func compileResult() *jsonschema.Resolved {
	var schema jsonschema.Schema
	if json.Unmarshal(resultBytes, &schema) != nil {
		panic("invalid_embedded_contract")
	}
	resolved, e := schema.Resolve(nil)
	if e != nil {
		panic("invalid_embedded_contract")
	}
	return resolved
}
func ResultSchema() domain.Object { return document(resultBytes) }
func ValidateResult(facts domain.Object) error {
	var value any
	if json.Unmarshal(domain.JSON(facts), &value) != nil || resultContract.Validate(value) != nil {
		return fmt.Errorf("provider_result_invalid")
	}
	return nil
}

func Definition(provider Provider, format, capture string) core.Definition {
	return core.Definition{Namespace: "file", Profile: ProfileID, Completeness: "selected_function_only", EvidenceFormat: format, CaptureKind: capture,
		Limits:   core.Limits{Operations: 64, ResultBytes: 32768, EvidenceBytes: 2097152, StoreBytes: 33554432, TimeoutMS: 180000, InlineBytes: 8192},
		Identity: Identity, Effects: func() domain.Object { return domain.Map(document(profileBytes), "declared_effects") }, Normalize: Normalize, Validate: Validate,
		Invoke: func(ctx context.Context, request domain.Object) Reply {
			if provider == nil {
				return Reply{Execution: "not_started", Code: "history_only", Cleanup: "not_applicable"}
			}
			reply := provider.Inspect(ctx, Inspection{Procedure: domain.Text(domain.Map(request, "arguments"), "procedure")})
			missing := reply.Execution == "completed" && reply.Code == "" && reply.Facts == nil
			foreign := reply.Facts["artifact_ref"] != nil && reply.Facts["artifact_ref"] != domain.Map(request, "context")["artifact_ref"]
			if missing || foreign || reply.Facts != nil && ValidateResult(reply.Facts) != nil {
				reply.Facts = nil
				reply.Code = "provider_result_invalid"
				reply.Quarantined = true
			}
			return reply
		}}
}
