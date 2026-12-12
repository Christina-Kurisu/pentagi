package domain

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"urca/contracts"
)

func TestJson_Strict_FrozenWireProfile(t *testing.T) {
	b, e := contracts.Files.ReadFile("v0/fixtures/vocabulary-vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var data struct {
		Cases []struct {
			ID    string `json:"id"`
			Raw   string `json:"raw_base64"`
			Stage string `json:"stage"`
		} `json:"cases"`
	}
	if e = json.Unmarshal(b, &data); e != nil {
		t.Fatal(e)
	}
	for _, v := range data.Cases {
		t.Run(v.ID, func(t *testing.T) {
			b, e := base64.StdEncoding.DecodeString(v.Raw)
			if e != nil {
				t.Fatal(e)
			}
			_, e = Strict(b, 16384)
			if (e != nil) != (v.Stage == "wire") {
				t.Fatalf("wire decision for %s: %v", v.Stage, e)
			}
		})
	}
	for _, v := range []struct{ raw, code string }{{`{"a":1,"\u0061":2}`, "duplicate_key"}, {`{"a":"\ud800"}`, "unicode_scalar"}, {`{"a":1.0}`, "number_lexeme"}, {`{"a":9007199254740992}`, "unsafe_integer"}, {strings.Repeat(" ", 16385), "body_budget"}} {
		_, e := Strict([]byte(v.raw), 16384)
		if e == nil || !strings.Contains(e.Error(), v.code) {
			t.Fatalf("expected %s, got %v", v.code, e)
		}
	}
}
