package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/vxcontrol/langchaingo/llms"
	"github.com/xeipuuv/gojsonschema"
)

func TestSchema_ProjectSchema_PreservesPortableConstraints(t *testing.T) {
	for _, dialect := range []string{"", "https://json-schema.org/draft/2020-12/schema", "http://json-schema.org/draft-07/schema#"} {
		t.Run(dialect, func(t *testing.T) {
			raw := `{"type":"object","properties":{"mode":{"type":"string","enum":["inspect","summary"]},"entries":{"type":"array","items":{"type":"object","properties":{"enabled":{"type":"boolean"},"address":{"type":"integer"}},"required":["enabled"],"additionalProperties":false}}},"required":["mode"],"additionalProperties":false}`
			if dialect != "" {
				raw = `{"$schema":"` + dialect + `",` + raw[1:]
			}
			projection, chosen, err := ProjectSchema(json.RawMessage(raw), PortableObjectV1)
			if err != nil {
				t.Fatal(err)
			}
			wantDialect := dialect
			if wantDialect == "" {
				wantDialect = "https://json-schema.org/draft/2020-12/schema"
			}
			if chosen != wantDialect || strings.Contains(string(projection), `"$schema"`) {
				t.Fatalf("dialect=%q projection=%s", chosen, projection)
			}
			definition := llms.FunctionDefinition{Name: "fixture", Parameters: projection, Strict: false}
			encoded, err := json.Marshal(definition)
			if err != nil {
				t.Fatal(err)
			}
			var transport struct {
				Parameters json.RawMessage `json:"parameters"`
				Strict     bool            `json:"strict"`
			}
			if err := json.Unmarshal(encoded, &transport); err != nil || transport.Strict {
				t.Fatalf("provider DTO=%s,%v", encoded, err)
			}
			for _, schema := range []string{raw, string(transport.Parameters)} {
				loader := gojsonschema.NewSchemaLoader()
				loader.AutoDetect = false
				loader.Draft = gojsonschema.Draft7
				validator, err := loader.Compile(gojsonschema.NewStringLoader(schema))
				if err != nil {
					t.Fatal(err)
				}
				for _, test := range []struct {
					input string
					valid bool
				}{
					{`{"mode":"inspect"}`, true},
					{`{"mode":"summary","entries":[{"enabled":false,"address":42}]}`, true},
					{`{}`, false}, {`{"mode":"run"}`, false}, {`{"mode":"inspect","extra":true}`, false},
					{`{"mode":"inspect","entries":[{}]}`, false}, {`{"mode":"inspect","entries":[{"enabled":false,"extra":1}]}`, false},
					{`{"mode":"inspect","entries":[{"enabled":"false"}]}`, false}, {`{"mode":"inspect","entries":[{"enabled":false,"address":0.5}]}`, false},
				} {
					result, err := validator.Validate(gojsonschema.NewStringLoader(test.input))
					if err != nil || result.Valid() != test.valid {
						t.Fatalf("constraint changed for %s: %v,%v", test.input, result, err)
					}
				}
			}
		})
	}
	for _, raw := range []string{`{"type":"object"}`, `{"type":"object","additionalProperties":true}`, `{"type":"object","properties":{"x":{"type":"number"}}}`} {
		projection, _, err := ProjectSchema(json.RawMessage(raw), PortableObjectV1)
		if err != nil {
			t.Fatal(err)
		}
		var before, after any
		_ = json.Unmarshal([]byte(raw), &before)
		_ = json.Unmarshal(projection, &after)
		b, _ := json.Marshal(before)
		a, _ := json.Marshal(after)
		if string(a) != string(b) {
			t.Fatalf("open/optional semantics changed: %s -> %s", raw, projection)
		}
	}
}

func TestSchema_ProjectSchema_RejectsUnsupportedAndAmbiguousContracts(t *testing.T) {
	for _, raw := range []string{
		`null`, `true`, `{"type":"string"}`, `{"type":["object","null"]}`,
		`{"$schema":"https://example.invalid/schema","type":"object"}`,
		`{"type":"object","$ref":"https://example.invalid/schema"}`,
		`{"type":"object","$defs":{}}`, `{"type":"object","allOf":[]}`,
		`{"type":"object","properties":{"x":{"type":"string","format":"uuid"}}}`,
		`{"type":"object","properties":{"x":{"type":"integer","minimum":0}}}`,
		`{"type":"object","properties":{"x":{"type":"string","pattern":".*"}}}`,
		`{"type":"object","properties":{"x":{"type":"string","default":"value"}}}`,
		`{"type":"object","properties":{"x":{"type":"string","x-mcp-header":"Token"}}}`,
		`{"type":"object","properties":{"x":{"type":"null"}}}`,
		`{"type":"object","additionalProperties":{"type":"string"}}`,
		`{"type":"object","additionalProperties":null}`, `{"type":"object","required":["missing"]}`,
		`{"type":"object","properties":{"x":{"type":"string"}},"required":["x","x"]}`,
		`{"type":"object","properties":{"x":{"type":"array"}}}`,
		`{"type":"object","properties":{"x":{"type":"string","enum":[]}}}`,
		`{"type":"object","properties":{"x":{"type":"string","enum":["x","x"]}}}`,
		`{"type":"object","properties":{"x":{"type":"string","enum":[1]}}}`,
		`{"type":"object","description":42}`, `{"type":"array","type":"object"}`,
		`{"type":"object","description":"a","description":"b"}`, `{"type":"object"} {}`,
		`{"type":"object","description":"\ud800"}`,
		`{"type":"object","description":"` + string([]byte{0xff}) + `"}`,
		`{"type":"object","description":"` + strings.Repeat("x", 65536) + `"}`,
	} {
		projection, _, err := ProjectSchema(json.RawMessage(raw), PortableObjectV1)
		if projection != nil || !errors.Is(err, ErrUnsupportedSchema) {
			t.Fatalf("unsupported contract accepted: length=%d error=%v", len(raw), err)
		}
	}
	for _, profile := range []SchemaProfile{"", "strict", "unknown"} {
		if _, _, err := ProjectSchema(json.RawMessage(`{"type":"object"}`), profile); !errors.Is(err, ErrUnsupportedSchema) {
			t.Fatalf("profile %q silently selected: %v", profile, err)
		}
	}
}

func TestSchema_ProjectSchema_BoundsStructuralComplexity(t *testing.T) {
	nested := `{"type":"string"}`
	for range 17 {
		nested = `{"type":"array","items":` + nested + `}`
	}
	if _, _, err := ProjectSchema(json.RawMessage(`{"type":"object","properties":{"x":`+nested+`}}`), PortableObjectV1); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("schema depth unbounded=%v", err)
	}
	properties := make([]string, 1025)
	for index := range properties {
		properties[index] = fmt.Sprintf(`"n%04d":{"type":"integer"}`, index)
	}
	raw := `{"type":"object","properties":{` + strings.Join(properties, ",") + `}}`
	if _, _, err := ProjectSchema(json.RawMessage(raw), PortableObjectV1); !errors.Is(err, ErrUnsupportedSchema) {
		t.Fatalf("schema node count unbounded=%v", err)
	}
}
