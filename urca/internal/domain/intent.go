package domain

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

func Digest(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }
func Ref() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b[:])
}
func Encode(value any) ([]byte, error) {
	var b bytes.Buffer
	var write func(any) error
	write = func(value any) error {
		switch v := value.(type) {
		case nil:
			b.WriteByte('n')
		case bool:
			if v {
				b.WriteByte('t')
			} else {
				b.WriteByte('f')
			}
		case json.Number:
			n, e := strconv.ParseInt(string(v), 10, 64)
			if e != nil || n < -9007199254740991 || n > 9007199254740991 || string(v) != strconv.FormatInt(n, 10) {
				return fmt.Errorf("codec_integer_range")
			}
			fmt.Fprintf(&b, "i%d;", n)
		case string:
			fmt.Fprintf(&b, "s%d:", len([]byte(v)))
			b.WriteString(v)
		case map[string]any:
			keys := make([]string, 0, len(v))
			for key := range v {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			fmt.Fprintf(&b, "o%d:", len(keys))
			for _, key := range keys {
				if e := write(key); e != nil {
					return e
				}
				if e := write(v[key]); e != nil {
					return e
				}
			}
		default:
			return fmt.Errorf("codec_type")
		}
		return nil
	}
	if e := write(value); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}

func Commit(request, origin Object) ([]byte, string, error) {
	request = Copy(request)
	args := Object{}
	if a := Map(request, "arguments"); a != nil {
		args = Copy(a)
	}
	if Text(Map(request, "capability"), "capability_id") == "urca.runtime.modules" {
		if _, ok := args["max_items"]; !ok {
			args["max_items"] = json.Number("128")
		}
	}
	bounds := Object{"operation_timeout_ms": json.Number("5000"), "max_inline_bytes": json.Number("16384")}
	for key, value := range Map(request, "bounds") {
		bounds[key] = value
	}
	doc := Object{"codec": "urca-intent-v1", "origin": Copy(origin), "capability": Copy(Map(request, "capability")), "context": Copy(Map(request, "context")), "arguments": args, "bounds": bounds}
	b, e := Encode(doc)
	if e != nil {
		return nil, "", e
	}
	b = append([]byte("URCA-INTENT\x00v1\x00"), b...)
	if len(b) > 65536 {
		return nil, "", fmt.Errorf("commitment_budget")
	}
	return b, Digest(b), nil
}
