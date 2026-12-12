package domain

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"testing"

	"urca/contracts"
)

func TestIntent_Commit_LiteralBytesAndDigests(t *testing.T) {
	b, e := contracts.Files.ReadFile("v0/fixtures/intent-vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var data struct {
		Codec []struct {
			ID      string          `json:"id"`
			Request json.RawMessage `json:"request"`
			Origin  json.RawMessage `json:"origin"`
			Hex     string          `json:"expected_hex"`
			Digest  string          `json:"expected_sha256"`
		} `json:"codec_vectors"`
	}
	if e = json.Unmarshal(b, &data); e != nil {
		t.Fatal(e)
	}
	for _, v := range data.Codec {
		t.Run(v.ID, func(t *testing.T) {
			request, e := Decode(v.Request)
			if e != nil {
				t.Fatal(e)
			}
			origin, e := Decode(v.Origin)
			if e != nil {
				t.Fatal(e)
			}
			raw, digest, e := Commit(request, origin)
			if e != nil {
				t.Fatal(e)
			}
			if hex.EncodeToString(raw) != v.Hex || digest != v.Digest {
				t.Fatalf("literal commitment mismatch: %s %s", hex.EncodeToString(raw), digest)
			}
		})
	}
}

func TestIntent_Encode_LiteralGrammar(t *testing.T) {
	b, e := contracts.Files.ReadFile("v0/fixtures/intent-vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var data struct {
		Cases []struct {
			ID     string          `json:"id"`
			Value  json.RawMessage `json:"value"`
			Hex    string          `json:"expected_hex"`
			Digest string          `json:"expected_sha256"`
			Error  string          `json:"error"`
		} `json:"primitive_vectors"`
	}
	if e = json.Unmarshal(b, &data); e != nil {
		t.Fatal(e)
	}
	for _, v := range data.Cases {
		t.Run(v.ID, func(t *testing.T) {
			decoder := json.NewDecoder(bytes.NewReader(v.Value))
			decoder.UseNumber()
			var value any
			if e := decoder.Decode(&value); e != nil {
				t.Fatal(e)
			}
			raw, e := Encode(value)
			if v.Error != "" {
				if e == nil || e.Error() != "codec_type" && e.Error() != "codec_integer_range" {
					t.Fatalf("expected codec refusal, got %v", e)
				}
				return
			}
			if e != nil || hex.EncodeToString(raw) != v.Hex || Digest(raw) != v.Digest {
				t.Fatalf("literal grammar mismatch: %x %v", raw, e)
			}
		})
	}
}
