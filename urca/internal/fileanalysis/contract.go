package fileanalysis

import (
	"encoding/json"
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
	"urca/internal/domain"
)

func Schema(alias string) domain.Object { return functionanalysis.Schema(alias) }
func Identity() domain.Object           { return functionanalysis.Identity() }
func validate(alias string, value domain.Object) error {
	return functionanalysis.Validate(alias, value)
}
func ParseConfig(raw []byte) (Config, error) {
	var c Config
	if e := core.DecodeConfig(raw, &c); e != nil {
		return c, e
	}
	return c, c.Validate()
}
func document(raw []byte) domain.Object {
	var out domain.Object
	if json.Unmarshal(raw, &out) != nil {
		panic("invalid_document")
	}
	return out
}
func contextObject(c Context) domain.Object { return document(domain.JSON(c)) }
