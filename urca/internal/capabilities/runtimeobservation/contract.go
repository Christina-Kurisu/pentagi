package runtimeobservation

import (
	"urca/contracts"
	"urca/internal/domain"
)

func Catalog() []domain.Object {
	b, _ := contracts.Files.ReadFile("v0/catalog-u2.json")
	v, _ := domain.Strict(b, 65536)
	out := []domain.Object{}
	for _, item := range v.(domain.Object)["capabilities"].([]any) {
		out = append(out, item.(domain.Object))
	}
	return out
}
func Identity(alias string) domain.Object {
	for _, item := range Catalog() {
		if item["alias"] == alias {
			out := domain.Object{}
			for _, k := range []string{"capability_id", "alias", "contract_version", "schema_sha256"} {
				out[k] = item[k]
			}
			return out
		}
	}
	return nil
}

func Schema(alias string) domain.Object {
	file := alias + ".json"
	if alias == "evidence_read" {
		file = "evidence_read-u2.json"
	}
	raw, e := contracts.Files.ReadFile("v0/compiled/" + file)
	if e != nil {
		panic(e)
	}
	value, e := domain.Strict(raw, 65536)
	if e != nil {
		panic(e)
	}
	input := value.(domain.Object)
	// SDK registration requires an object type beside the selected definition.
	input["type"] = "object"
	return input
}
