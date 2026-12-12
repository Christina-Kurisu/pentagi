package fileanalysis

import (
	"strings"
	"testing"

	"urca/internal/domain"
)

func TestIntent_Normalize_EnforcesStaticVocabularyAndImmutableIntent(t *testing.T) {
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

func BenchmarkIntent_Normalize(b *testing.B) {
	r := requestFixture("benchmark")
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, _, e := normalize(r, "operator-a"); e != nil {
			b.Fatal(e)
		}
	}
}
