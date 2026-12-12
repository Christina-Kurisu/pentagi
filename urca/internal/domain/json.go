package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type Object = map[string]any

func Strict(raw []byte, limit int) (any, error) {
	if len(raw) > limit {
		return nil, fmt.Errorf("body_budget")
	}
	if !utf8.Valid(raw) || bytes.HasPrefix(raw, []byte{239, 187, 191}) {
		return nil, fmt.Errorf("invalid_utf8")
	}
	quoted := false
	for i := 0; i < len(raw); i++ {
		if raw[i] == '"' {
			quoted = !quoted
			continue
		}
		if !quoted || raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) {
			return nil, fmt.Errorf("syntax")
		}
		if raw[i] != 'u' {
			continue
		}
		if i+4 >= len(raw) {
			return nil, fmt.Errorf("syntax")
		}
		n, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil {
			return nil, fmt.Errorf("syntax")
		}
		i += 4
		if n >= 0xd800 && n <= 0xdbff {
			if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
				return nil, fmt.Errorf("unicode_scalar")
			}
			low, e := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
			if e != nil || low < 0xdc00 || low > 0xdfff || utf16.DecodeRune(rune(n), rune(low)) == utf8.RuneError {
				return nil, fmt.Errorf("unicode_scalar")
			}
			i += 6
		} else if n >= 0xdc00 && n <= 0xdfff {
			return nil, fmt.Errorf("unicode_scalar")
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	nodes := 0
	var read func(int) (any, error)
	read = func(depth int) (any, error) {
		nodes++
		if depth > 32 || nodes > 4096 {
			return nil, fmt.Errorf("json_budget")
		}
		token, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("syntax")
		}
		switch v := token.(type) {
		case json.Delim:
			if v == '{' {
				out := Object{}
				for d.More() {
					key, e := d.Token()
					if e != nil {
						return nil, fmt.Errorf("syntax")
					}
					k, ok := key.(string)
					if !ok {
						return nil, fmt.Errorf("syntax")
					}
					nodes++
					if _, ok := out[k]; ok {
						return nil, fmt.Errorf("duplicate_key")
					}
					value, e := read(depth + 1)
					if e != nil {
						return nil, e
					}
					out[k] = value
				}
				end, e := d.Token()
				if e != nil || end != json.Delim('}') {
					return nil, fmt.Errorf("syntax")
				}
				return out, nil
			}
			if v == '[' {
				out := []any{}
				for d.More() {
					value, e := read(depth + 1)
					if e != nil {
						return nil, e
					}
					out = append(out, value)
				}
				end, e := d.Token()
				if e != nil || end != json.Delim(']') {
					return nil, fmt.Errorf("syntax")
				}
				return out, nil
			}
			return nil, fmt.Errorf("syntax")
		case json.Number:
			s := string(v)
			if strings.ContainsAny(s, ".eE") || s == "-0" {
				return nil, fmt.Errorf("number_lexeme")
			}
			n, e := strconv.ParseInt(s, 10, 64)
			if e != nil || n < -9007199254740991 || n > 9007199254740991 {
				return nil, fmt.Errorf("unsafe_integer")
			}
			return v, nil
		default:
			return v, nil
		}
	}
	value, err := read(0)
	if err != nil {
		return nil, err
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing_json")
	}
	return value, nil
}

func Decode(raw []byte) (Object, error) {
	v, e := Strict(raw, 16384)
	if e != nil {
		return nil, e
	}
	o, ok := v.(Object)
	if !ok {
		return nil, fmt.Errorf("invalid_request")
	}
	return o, nil
}
func JSON(v any) []byte                { b, _ := json.Marshal(v); return b }
func Copy(o Object) Object             { v, _ := Strict(JSON(o), 1048576); return v.(Object) }
func Map(o Object, key string) Object  { v, _ := o[key].(map[string]any); return v }
func Text(o Object, key string) string { s, _ := o[key].(string); return s }
func Number(o Object, key string, fallback int64) int64 {
	var v json.Number
	switch value := o[key].(type) {
	case json.Number:
		v = value
	case int:
		return int64(value)
	case int64:
		return value
	default:
		return fallback
	}
	n, e := v.Int64()
	if e != nil {
		return fallback
	}
	return n
}
func Equal(a, b any) bool { return bytes.Equal(JSON(a), JSON(b)) }
