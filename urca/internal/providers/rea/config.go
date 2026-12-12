package rea

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"urca/internal/core"
	"urca/internal/domain"
)

const AdapterID = "rea-ida-v1"
const EvidenceFormat = "urca-rea-file-source-v1"
const CaptureKind = "SDK tool result serialization; not original HTTP bytes"

type Settings struct {
	Endpoint               string `json:"endpoint"`
	Path                   string `json:"path"`
	SHA256                 string `json:"sha256"`
	ServerStartedAt        string `json:"server_started_at"`
	ServerPath             string `json:"server_path"`
	RegistrationDigest     string `json:"registration_digest"`
	AllowAnalysisProcess   bool   `json:"allow_analysis_process"`
	AllowAnalysisWorkspace bool   `json:"allow_analysis_workspace"`
}

//go:embed tools.json
var reaToolsBytes []byte
var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var artifactPathPattern = regexp.MustCompile(`^[A-Za-z]:\\[^\x00-\x1f]+$`)
var serverPathPattern = regexp.MustCompile(`^[A-Za-z]:\\`)

func (c Settings) Validate() error {
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/mcp" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.String() != c.Endpoint {
		return fmt.Errorf("endpoint_invalid")
	}
	if !artifactPathPattern.MatchString(c.Path) || !hashPattern.MatchString(c.SHA256) || !hashPattern.MatchString(c.RegistrationDigest) || c.ServerStartedAt == "" || !serverPathPattern.MatchString(c.ServerPath) {
		return fmt.Errorf("configuration_invalid")
	}
	if !c.AllowAnalysisProcess || !c.AllowAnalysisWorkspace {
		return fmt.Errorf("effects_not_authorized")
	}
	return nil
}
func ParseSettings(raw []byte) (Settings, error) {
	var c Settings
	if e := core.DecodeConfig(raw, &c); e != nil {
		return c, e
	}
	return c, c.Validate()
}
func document(raw []byte) domain.Object {
	var out domain.Object
	if json.Unmarshal(raw, &out) != nil {
		panic("invalid_embedded_contract")
	}
	return out
}
