package fileanalysis

import (
	"strings"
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

func TestContract_Normalize_EnforcesStaticVocabularyAndImmutableIntent(t *testing.T) {
	r := requestFixture("intent-a")
	_, first, e := normalize(r, "operator-a")
	if e != nil {
		t.Fatal(e)
	}
	r["bounds"] = domain.Object{"operation_timeout_ms": 180000, "max_inline_bytes": 8192}
	r["delivery"] = domain.Object{"wait_ms": 20000}
	_, second, e := normalize(r, "operator-a")
	if e != nil || string(first) != string(second) {
		t.Fatal("delivery or explicit defaults changed intent", e)
	}
	for _, field := range []string{"pid", "endpoint", "path", "provider_id"} {
		t.Run(field, func(t *testing.T) {
			v := requestFixture("x")
			domain.Map(v, "arguments")[field] = "selected-by-model"
			_, _, e := normalize(v, "operator-a")
			requireCode(t, e, "invalid_request")
		})
	}
	r = requestFixture("x")
	domain.Map(r, "capability")["schema_sha256"] = strings.Repeat("a", 64)
	_, _, e = normalize(r, "operator-a")
	requireCode(t, e, "unsupported")
	r = requestFixture("x")
	r["bounds"] = domain.Object{"operation_timeout_ms": 180001}
	_, _, e = normalize(r, "operator-a")
	requireCode(t, e, "invalid_request")
}
