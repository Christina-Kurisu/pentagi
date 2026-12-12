package fileanalysis

import (
	"testing"

	"urca/internal/domain"
)

func TestContract_ParseConfig_RejectsUnboundEffectsAndTransport(t *testing.T) {
	c := configFixture()
	parsed, e := ParseConfig(domain.JSON(c))
	if e != nil || parsed != c {
		t.Fatal(parsed, e)
	}
	for _, test := range []struct {
		name   string
		mutate func(domain.Object)
		code   string
	}{
		{"remote endpoint", func(v domain.Object) { v["endpoint"] = "http://example.com:8765/mcp" }, "endpoint_invalid"},
		{"workspace effect", func(v domain.Object) { v["allow_analysis_workspace"] = false }, "effects_not_authorized"},
		{"process effect", func(v domain.Object) { v["allow_analysis_process"] = false }, "effects_not_authorized"},
		{"missing artifact identity", func(v domain.Object) { v["sha256"] = "" }, "configuration_invalid"},
		{"caller transport secret", func(v domain.Object) { v["token"] = "secret" }, "configuration_invalid"},
		{"missing owner", func(v domain.Object) { delete(v, "owner_ref") }, "configuration_invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := document(domain.JSON(c))
			test.mutate(v)
			_, e := ParseConfig(domain.JSON(v))
			requireCode(t, e, test.code)
		})
	}
}

func TestContract_Schema_ReturnsIndependentDefinitionsAndStableIdentity(t *testing.T) {
	schema := Schema("artifact_inspect")
	schema["additionalProperties"] = true
	domain.Map(domain.Map(schema, "properties"), "arguments")["additionalProperties"] = true
	identity := Identity()
	identity["schema_sha256"] = "caller-mutated"
	fresh := Schema("artifact_inspect")
	if fresh["additionalProperties"] != false || domain.Map(domain.Map(fresh, "properties"), "arguments")["additionalProperties"] != false {
		t.Fatal("caller mutated advertised schema")
	}
	if Identity()["schema_sha256"] != "c79a6b8297e1e8ad04c248f158ad8ddb86333bcdb0b0e86b8367d6db88ce706e" {
		t.Fatal("capability identity changed")
	}
}

func BenchmarkContract_Validate_OperationGet(b *testing.B) {
	r := domain.Object{"context": contextObject(configFixture().Context), "selector": domain.Object{"operation_ref": "fo-benchmark"}}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if e := validate("operation_get", r); e != nil {
			b.Fatal(e)
		}
	}
}
