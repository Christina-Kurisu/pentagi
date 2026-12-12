package functionanalysis

import (
	"os"
	"testing"
	"urca/internal/domain"
)

func TestIntent_Normalize_PreservesQualifiedIntentBytes(t *testing.T) {
	raw, e := os.ReadFile("../../../../integrations/urca/evidence/r2/initial/request.json")
	if e != nil {
		t.Fatal(e)
	}
	request, e := domain.Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	_, encoded, e := Normalize(request, "r2-local-operator")
	if e != nil {
		t.Fatal(e)
	}
	if got := domain.Digest(encoded); got != "ff958904ee59eaa9069c0806ce5f45276971a86416c251ace0aafaa8cbcc3dfe" {
		t.Fatal("qualified intent changed", got)
	}
}
