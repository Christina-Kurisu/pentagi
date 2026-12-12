package rea

import (
	"testing"
	"urca/internal/domain"
)

func TestConfig_ParseSettings_RejectsUnreviewedNativeSettings(t *testing.T) {
	settings := Settings{Endpoint: "http://127.0.0.1:8765/mcp", Path: `C:\samples\fixture.exe`, SHA256: "623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1", ServerStartedAt: "instance-a", ServerPath: `C:\tools\rea.mjs`, RegistrationDigest: "48e59214b1b03202306da93d8358e00104912e5e2292904cdae8640ef0ee5796", AllowAnalysisProcess: true, AllowAnalysisWorkspace: true}
	parsed, e := ParseSettings(domain.JSON(settings))
	if e != nil || parsed != settings {
		t.Fatal(parsed, e)
	}
	for _, test := range []struct {
		name, field string
		value       any
		code        string
	}{
		{"endpoint", "endpoint", "http://example.com/mcp", "endpoint_invalid"},
		{"nonlocal artifact", "path", "/samples/fixture.exe", "configuration_invalid"},
		{"invalid hash", "sha256", "unknown", "configuration_invalid"},
		{"process effect", "allow_analysis_process", false, "effects_not_authorized"},
		{"workspace effect", "allow_analysis_workspace", false, "effects_not_authorized"},
		{"unknown option", "owner_ref", "caller-selected", "configuration_invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := document(domain.JSON(settings))
			raw[test.field] = test.value
			_, e := ParseSettings(domain.JSON(raw))
			if e == nil || e.Error() != test.code {
				t.Fatal(e)
			}
		})
	}
}
