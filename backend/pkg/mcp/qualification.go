package mcp

import "encoding/json"

const (
	REAMockProfile = "rea_mock"
	REALabProfile  = "rea_lab"
)

func IsREAQualificationProfile(profile string) bool {
	return profile == REAMockProfile || profile == REALabProfile
}

func qualificationTool(profile, raw string) bool {
	switch profile {
	case "", "operator_only", "local_mock":
		return raw == "fixture_metadata"
	case REAMockProfile, REALabProfile:
		return raw == "observe_debugger_status" || raw == "observe_debugger_modules" || raw == "read_debugger_evidence"
	default:
		return false
	}
}

func qualificationCatalog(profile string, catalog *CatalogSnapshot) bool {
	if catalog == nil {
		return false
	}
	if profile == "local_mock" {
		return catalog.Info.Name == "pentagi-mcp-mock" && catalog.Info.Version == "1.0.0"
	}
	if !IsREAQualificationProfile(profile) || catalog.Info.Name != "rea" || catalog.Info.Version != "7.0.0" || catalog.Info.ProtocolVersion != "2025-11-25" || len(catalog.Tools) != 3 {
		return false
	}
	seen := map[string]bool{}
	for _, tool := range catalog.Tools {
		if !qualificationTool(profile, tool.RawName) || seen[tool.RawName] || !ValidateREAQualificationSchema(tool.RawName, tool.ProviderSchema) {
			return false
		}
		seen[tool.RawName] = true
	}
	return true
}

func qualificationLimits(profile string, resultBytes int64) bool {
	return !IsREAQualificationProfile(profile) || resultBytes >= 10485760
}

// ValidateREAQualificationSchema admits only the three pinned workflow input shapes.
func ValidateREAQualificationSchema(raw string, schema json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(schema, &fields) != nil || len(fields) < 3 || len(fields) > 4 {
		return false
	}
	for key := range fields {
		if key != "type" && key != "properties" && key != "additionalProperties" && key != "required" {
			return false
		}
	}
	var kind string
	var additional bool
	var properties map[string]map[string]string
	var required []string
	if json.Unmarshal(fields["type"], &kind) != nil || kind != "object" || string(fields["additionalProperties"]) != "false" || json.Unmarshal(fields["additionalProperties"], &additional) != nil || json.Unmarshal(fields["properties"], &properties) != nil || properties == nil {
		return false
	}
	if value, exists := fields["required"]; exists {
		if json.Unmarshal(value, &required) != nil || required == nil {
			return false
		}
	}
	switch raw {
	case "observe_debugger_status", "observe_debugger_modules":
		return len(properties) == 0 && len(required) == 0
	case "read_debugger_evidence":
		if len(properties) != 3 || len(required) != 3 {
			return false
		}
		seen := map[string]bool{}
		for _, key := range required {
			if seen[key] {
				return false
			}
			seen[key] = true
		}
		for key, kind := range map[string]string{"evidence_id": "string", "offset": "number", "limit": "number"} {
			if !seen[key] || len(properties[key]) != 1 || properties[key]["type"] != kind {
				return false
			}
		}
		return true
	default:
		return false
	}
}
