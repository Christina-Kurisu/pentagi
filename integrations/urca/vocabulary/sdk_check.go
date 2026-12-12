package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	if len(os.Args) != 2 {
		panic("schema path required")
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil || len(raw) > 65536 {
		panic("bounded schema unavailable")
	}
	tool := mcp.Tool{Name: "vocabulary.literal", InputSchema: json.RawMessage(raw)}
	encoded, err := json.Marshal(tool)
	if err != nil {
		panic(err)
	}
	var decoded mcp.Tool
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		panic(err)
	}
	projected, err := json.Marshal(decoded.InputSchema)
	if err != nil {
		panic(err)
	}
	var original, projection map[string]any
	if json.Unmarshal(raw, &original) != nil || json.Unmarshal(projected, &projection) != nil || !reflect.DeepEqual(original, projection) {
		panic("SDK schema projection changed values")
	}
	var request struct {
		Cases []struct {
			ID         string          `json:"id"`
			Definition string          `json:"definition"`
			Value      json.RawMessage `json:"value"`
		} `json:"cases"`
	}
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 1048576)).Decode(&request); err != nil || len(request.Cases) > 8192 {
		panic("bounded cases unavailable")
	}
	resolved := map[string]*jsonschema.Resolved{}
	decisions := map[string]bool{}
	for _, c := range request.Cases {
		rs := resolved[c.Definition]
		if rs == nil {
			wrapper := map[string]any{}
			for k, v := range projection {
				wrapper[k] = v
			}
			if c.Definition != "__root__" {
				delete(wrapper, "not")
				wrapper["$ref"] = "#/$defs/" + c.Definition
			}
			b, err := json.Marshal(wrapper)
			if err != nil {
				panic(err)
			}
			var s jsonschema.Schema
			if err := json.Unmarshal(b, &s); err != nil {
				panic(err)
			}
			rs, err = s.Resolve(nil)
			if err != nil {
				panic(err)
			}
			resolved[c.Definition] = rs
		}
		var value any
		if json.Unmarshal(c.Value, &value) != nil {
			panic("invalid accepted wire value")
		}
		decisions[c.ID] = rs.Validate(value) == nil
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"schema_values_preserved": true, "raw_artifact_sha256": fmt.Sprintf("%x", sha256.Sum256(raw)), "sdk_projection_sha256": fmt.Sprintf("%x", sha256.Sum256(projected)), "decisions": decisions, "cases": len(request.Cases), "external_schema_loader": "disabled; Resolve(nil)"})
}
