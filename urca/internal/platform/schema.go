package platform

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"urca/contracts"
	"urca/internal/domain"
)

type Schemas struct {
	mu    sync.Mutex
	docs  map[string]domain.Object
	ids   map[string]string
	cache map[string]*jsonschema.Resolved
}

func NewSchemas() (*Schemas, error) {
	s := &Schemas{docs: map[string]domain.Object{}, ids: map[string]string{}, cache: map[string]*jsonschema.Resolved{}}
	approved := map[string]bool{}
	for _, file := range []string{"v0/conformance/manifest.json", "v0/u2-profile-manifest.json"} {
		raw, e := contracts.Files.ReadFile(file)
		if e != nil {
			return nil, e
		}
		var m struct{ Artifacts map[string]any }
		if e = json.Unmarshal(raw, &m); e != nil {
			return nil, e
		}
		for name := range m.Artifacts {
			approved[name] = true
		}
	}
	entries, e := fs.ReadDir(contracts.Files, "v0")
	if e != nil {
		return nil, e
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".schema.json") {
			continue
		}
		if !approved[entry.Name()] {
			return nil, fmt.Errorf("unapproved_schema")
		}
		b, e := contracts.Files.ReadFile("v0/" + entry.Name())
		if e != nil {
			return nil, e
		}
		v, e := domain.Strict(b, 65536)
		if e != nil {
			return nil, e
		}
		doc := v.(domain.Object)
		name := strings.TrimSuffix(entry.Name(), ".schema.json")
		s.docs[name] = doc
		if _, exists := s.ids[domain.Text(doc, "$id")]; exists {
			return nil, fmt.Errorf("duplicate_schema_identity")
		}
		s.ids[domain.Text(doc, "$id")] = name
	}
	b, e := contracts.Files.ReadFile("v0/conformance/manifest.json")
	if e != nil {
		return nil, e
	}
	var manifest struct {
		Artifacts map[string]struct {
			SHA string `json:"sha256"`
		}
	}
	if e = json.Unmarshal(b, &manifest); e != nil {
		return nil, e
	}
	for name, entry := range manifest.Artifacts {
		raw, e := contracts.Files.ReadFile("v0/" + name)
		if e != nil || domain.Digest(raw) != entry.SHA {
			return nil, fmt.Errorf("contract_integrity_failed")
		}
	}

	raw, e := contracts.Files.ReadFile("v0/u2-profile-manifest.json")
	if e != nil {
		return nil, e
	}
	if e = json.Unmarshal(raw, &manifest); e != nil {
		return nil, e
	}
	for name, entry := range manifest.Artifacts {
		b, e := contracts.Files.ReadFile("v0/" + name)
		if e != nil || domain.Digest(b) != entry.SHA {
			return nil, fmt.Errorf("contract_profile_integrity_failed")
		}
	}
	return s, nil
}

func (s *Schemas) Valid(component, definition string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scalarStrings(value) {
		return fmt.Errorf("invalid_request")
	}
	key := component + "_" + definition
	resolved := s.cache[key]
	if resolved == nil {
		defs := domain.Object{}
		active := map[string]bool{}
		var include func(string, string) error
		var rewrite func(any, string) (any, error)
		rewrite = func(v any, owner string) (any, error) {
			switch value := v.(type) {
			case map[string]any:
				out := domain.Object{}
				for k, item := range value {
					if k == "$ref" {
						parts := strings.SplitN(item.(string), "#/$defs/", 2)
						if len(parts) != 2 {
							return nil, fmt.Errorf("schema_reference_invalid")
						}
						target := owner
						if parts[0] != "" {
							target = s.ids[parts[0]]
						}
						if e := include(target, parts[1]); e != nil {
							return nil, e
						}
						out[k] = "#/$defs/" + target + "_" + parts[1]
					} else {
						child, e := rewrite(item, owner)
						if e != nil {
							return nil, e
						}
						out[k] = child
					}
				}
				return out, nil
			case []any:
				out := []any{}
				for _, item := range value {
					child, e := rewrite(item, owner)
					if e != nil {
						return nil, e
					}
					out = append(out, child)
				}
				return out, nil
			default:
				return value, nil
			}
		}
		include = func(owner, name string) error {
			label := owner + "_" + name
			if active[label] {
				return fmt.Errorf("schema_cycle")
			}
			if _, ok := defs[label]; ok {
				return nil
			}
			doc := s.docs[owner]
			if doc == nil {
				return fmt.Errorf("schema_reference_invalid")
			}
			value, ok := domain.Map(doc, "$defs")[name]
			if !ok {
				return fmt.Errorf("schema_definition_missing")
			}
			active[label] = true
			child, e := rewrite(value, owner)
			if e != nil {
				return e
			}
			delete(active, label)
			defs[label] = child
			return nil
		}
		if e := include(component, definition); e != nil {
			return e
		}
		b := domain.JSON(domain.Object{"$schema": "https://json-schema.org/draft/2020-12/schema", "$defs": defs, "$ref": "#/$defs/" + key})
		var schema jsonschema.Schema
		if e := json.Unmarshal(b, &schema); e != nil {
			return e
		}
		var e error
		resolved, e = schema.Resolve(nil)
		if e != nil {
			return e
		}
		s.cache[key] = resolved
	}
	if e := resolved.Validate(schemaNumbers(value)); e != nil {
		return fmt.Errorf("invalid_request")
	}
	return nil
}

// The schema engine classifies json.Number as string; strict ingress already bounds integer values.
func schemaNumbers(value any) any {
	switch v := value.(type) {
	case json.Number:
		n, e := v.Int64()
		if e != nil {
			return value
		}
		return n
	case map[string]any:
		o := map[string]any{}
		for k, x := range v {
			o[k] = schemaNumbers(x)
		}
		return o
	case []any:
		o := make([]any, len(v))
		for i, x := range v {
			o[i] = schemaNumbers(x)
		}
		return o
	default:
		return value
	}
}

func scalarStrings(value any) bool {
	switch v := value.(type) {
	case string:
		return utf8.ValidString(v)
	case map[string]any:
		for k, x := range v {
			if !utf8.ValidString(k) || !scalarStrings(x) {
				return false
			}
		}
	case []any:
		for _, x := range v {
			if !scalarStrings(x) {
				return false
			}
		}
	}
	return true
}
