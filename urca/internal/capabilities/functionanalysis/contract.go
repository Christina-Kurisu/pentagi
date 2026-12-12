package functionanalysis

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
	"urca/internal/domain"
)

//go:embed profile.json
var profileBytes []byte

type toolContract struct {
	raw      []byte
	resolved *jsonschema.Resolved
}

// Definitions stay private because callers may mutate schemas returned for advertisement.
var contracts = loadContracts()
var inspectionSchemaDigest = domain.Digest(contracts["artifact_inspect"].raw)

func loadContracts() map[string]toolContract {
	result := make(map[string]toolContract)
	for alias, value := range domain.Map(document(profileBytes), "tool_schemas") {
		raw := domain.JSON(value)
		var schema jsonschema.Schema
		if e := json.Unmarshal(raw, &schema); e != nil {
			panic("invalid_embedded_contract")
		}
		resolved, e := schema.Resolve(nil)
		if e != nil {
			panic("invalid_embedded_contract")
		}
		result[alias] = toolContract{raw: raw, resolved: resolved}
	}
	return result
}

func document(raw []byte) domain.Object {
	var out domain.Object
	if json.Unmarshal(raw, &out) != nil {
		panic("invalid_embedded_contract")
	}
	return out
}

func Schema(alias string) domain.Object {
	return document(contracts[alias].raw)
}

func Identity() domain.Object {
	return domain.Object{"capability_id": "urca.artifact.inspect", "alias": "artifact_inspect", "contract_version": "1.0.0", "schema_sha256": inspectionSchemaDigest}
}

func Validate(alias string, value domain.Object) error {
	var numbers any
	if e := json.Unmarshal(domain.JSON(value), &numbers); e != nil {
		return fmt.Errorf("invalid_request")
	}
	if contracts[alias].resolved.Validate(numbers) != nil {
		return fmt.Errorf("invalid_request")
	}
	return nil
}
