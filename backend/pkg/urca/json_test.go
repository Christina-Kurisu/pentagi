package urca

import (
	"errors"
	"testing"
)

func TestJSON_DecodeRequest_RequiresExactVocabularyAndCanonicalNumbers(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		ok        bool
	}{{"exact", `{"key":"stable-key","expected_revision":"18446744073709551615","message":"observe"}`, true}, {"alias", `{"Key":"stable-key"}`, false}, {"duplicate", `{"key":"first","key":"second"}`, false}, {"null field", `{"message":null}`, true}, {"bad unicode", `{"message":"\ud800"}`, false}, {"bad low unicode", `{"message":"\udc00"}`, false},
		{"fraction", `{"key":1.0}`, false}, {"exponent", `{"key":1e2}`, false}, {"trailing", `{} {}`, false}, {"unknown", `{"scope":"other"}`, false}} {
		t.Run(tc.name, func(t *testing.T) {
			var value Submit
			e := DecodeRequest([]byte(tc.raw), &value)
			if tc.ok {
				if e != nil {
					t.Fatal(e)
				}
			} else if !errors.Is(e, ErrDenied) {
				t.Fatalf("invalid vocabulary accepted: %v", e)
			}
		})
	}
	var canonical Object
	if e := decode([]byte(`{"error":null,"scope":{"record_ref":null},"result":{"native_identity":{"process_generation":null}}}`), &canonical); e != nil {
		t.Fatalf("canonical nulls rejected: %v", e)
	}
}
