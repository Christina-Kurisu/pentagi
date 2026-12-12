package functionanalysis

import (
	"testing"
	"urca/internal/domain"
)

func TestProvider_ValidateResult_RejectsMalformedFactsAndKeepsUnavailableFacets(t *testing.T) {
	for _, test := range []struct {
		name  string
		facts domain.Object
		valid bool
	}{
		{"minimal", domain.Object{"pseudocode": "return 7;"}, true},
		{"unavailable facet", domain.Object{"pseudocode": "return 7;", "facet_availability": domain.Object{"callers": domain.Object{"available": false}}, "relationship_coverage": domain.Object{"status": "unknown"}}, true},
		{"no pseudocode", domain.Object{"procedure": domain.Object{"name": "f"}}, false},
		{"wrong pseudocode", domain.Object{"pseudocode": true}, false},
		{"empty pseudocode", domain.Object{"pseudocode": ""}, false},
		{"unnamed procedure", domain.Object{"pseudocode": "return 7;", "procedure": domain.Object{}}, false},
		{"bad assembly", domain.Object{"pseudocode": "return 7;", "assembly": []any{7}}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := ValidateResult(test.facts)
			if test.valid && e != nil {
				t.Fatal(e)
			}
			if !test.valid && (e == nil || e.Error() != "provider_result_invalid") {
				t.Fatal(e)
			}
		})
	}
}
