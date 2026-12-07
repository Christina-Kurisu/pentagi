package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

type SchemaProfile string

// PortableObjectV1 is an explicit non-strict function-parameter profile. It does
// not establish conformance with a live model provider or strict-output mode.
const PortableObjectV1 SchemaProfile = "portable_object_v1"

var ErrUnsupportedSchema = errors.New("MCP schema or provider profile is unsupported")

// ProjectSchema preserves all supported constraints and removes only the root
// dialect declaration. Input and output roots must be object schemas.
func ProjectSchema(raw json.RawMessage, profile SchemaProfile) (json.RawMessage, string, error) {
	if profile != PortableObjectV1 || len(raw) > 65536 {
		return nil, "", ErrUnsupportedSchema
	}
	value, err := parseCatalogJSON(raw)
	if err != nil {
		return nil, "", ErrUnsupportedSchema
	}
	root, ok := value.(map[string]any)
	if !ok || root["type"] != "object" {
		return nil, "", ErrUnsupportedSchema
	}
	dialect := "https://json-schema.org/draft/2020-12/schema"
	if declaration, exists := root["$schema"]; exists {
		var valid bool
		dialect, valid = declaration.(string)
		if !valid || !slices.Contains([]string{"https://json-schema.org/draft/2020-12/schema", "http://json-schema.org/draft-07/schema#"}, dialect) {
			return nil, "", ErrUnsupportedSchema
		}
		delete(root, "$schema")
	}
	nodes := 0
	if !portableSchema(root, 0, &nodes) {
		return nil, "", ErrUnsupportedSchema
	}
	projection, err := json.Marshal(root)
	if err != nil {
		return nil, "", ErrUnsupportedSchema
	}
	return projection, dialect, nil
}

func portableSchema(value any, depth int, nodes *int) bool {
	*nodes++
	if depth > 16 || *nodes > 1024 {
		return false
	}
	schema, ok := value.(map[string]any)
	if !ok {
		return false
	}
	kind, ok := schema["type"].(string)
	if !ok || !slices.Contains([]string{"object", "array", "string", "integer", "number", "boolean"}, kind) {
		return false
	}
	for key, value := range schema {
		switch key {
		case "type":
		case "title", "description":
			text, ok := value.(string)
			if !ok || len(text) > 8192 {
				return false
			}
		case "properties":
			properties, ok := value.(map[string]any)
			if kind != "object" || !ok {
				return false
			}
			for name, child := range properties {
				if len(name) == 0 || len(name) > 128 || !portableSchema(child, depth+1, nodes) {
					return false
				}
			}
		case "required":
			required, ok := value.([]any)
			if kind != "object" || !ok {
				return false
			}
			properties, _ := schema["properties"].(map[string]any)
			seen := make(map[string]bool)
			for _, item := range required {
				name, ok := item.(string)
				if !ok || seen[name] || properties[name] == nil {
					return false
				}
				seen[name] = true
			}
		case "additionalProperties":
			if _, ok := value.(bool); kind != "object" || !ok {
				return false
			}
		case "items":
			if kind != "array" || !portableSchema(value, depth+1, nodes) {
				return false
			}
		case "enum":
			values, ok := value.([]any)
			if kind != "string" || !ok || len(values) == 0 || len(values) > 1024 {
				return false
			}
			seen := make(map[string]bool)
			for _, item := range values {
				text, ok := item.(string)
				if !ok || seen[text] {
					return false
				}
				seen[text] = true
			}
		default:
			return false
		}
	}
	return kind != "array" || schema["items"] != nil
}

func parseCatalogJSON(raw []byte) (any, error) {
	return parseBoundedJSON(raw, true)
}

func parseBoundedJSON(raw []byte, rejectReplacement bool) (any, error) {
	if len(raw) > 16777216 || !utf8.Valid(raw) {
		return nil, ErrUnsupportedSchema
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	nodes := 0
	value, err := catalogJSONValue(decoder, 0, &nodes, rejectReplacement)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrUnsupportedSchema
	}
	return value, nil
}

func catalogJSONValue(decoder *json.Decoder, depth int, nodes *int, rejectReplacement bool) (any, error) {
	*nodes++
	if depth > 32 || *nodes > 65536 {
		return nil, ErrUnsupportedSchema
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, ErrUnsupportedSchema
	}
	if text, ok := token.(string); ok && rejectReplacement && strings.ContainsRune(text, '\ufffd') {
		return nil, ErrUnsupportedSchema
	}
	delimiter, container := token.(json.Delim)
	if !container {
		return token, nil
	}
	if delimiter == '{' {
		object := make(map[string]any)
		for decoder.More() {
			key, err := decoder.Token()
			name, ok := key.(string)
			if err != nil || !ok || (rejectReplacement && strings.ContainsRune(name, '\ufffd')) {
				return nil, ErrUnsupportedSchema
			}
			if _, duplicate := object[name]; duplicate {
				return nil, ErrUnsupportedSchema
			}
			value, err := catalogJSONValue(decoder, depth+1, nodes, rejectReplacement)
			if err != nil {
				return nil, err
			}
			object[name] = value
		}
		if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
			return nil, ErrUnsupportedSchema
		}
		return object, nil
	}
	if delimiter != '[' {
		return nil, ErrUnsupportedSchema
	}
	array := make([]any, 0)
	for decoder.More() {
		value, err := catalogJSONValue(decoder, depth+1, nodes, rejectReplacement)
		if err != nil {
			return nil, err
		}
		array = append(array, value)
	}
	if end, err := decoder.Token(); err != nil || end != json.Delim(']') {
		return nil, ErrUnsupportedSchema
	}
	return array, nil
}
