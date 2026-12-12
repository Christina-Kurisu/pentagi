package fileanalysis

import (
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
	"urca/internal/providers/rea"
)

const ProfileID = functionanalysis.ProfileID

type Context = core.Context
type Inspection = functionanalysis.Inspection
type Reply = functionanalysis.Reply
type FileProvider = functionanalysis.Provider

// Config preserves the original flat REA deployment format; explicit providers use Open.
type Config struct {
	Owner                  string  `json:"owner_ref"`
	Context                Context `json:"context"`
	Endpoint               string  `json:"endpoint"`
	Path                   string  `json:"path"`
	SHA256                 string  `json:"sha256"`
	ServerStartedAt        string  `json:"server_started_at"`
	ServerPath             string  `json:"server_path"`
	RegistrationDigest     string  `json:"registration_digest"`
	AllowAnalysisProcess   bool    `json:"allow_analysis_process"`
	AllowAnalysisWorkspace bool    `json:"allow_analysis_workspace"`
}

func (c Config) native() rea.Settings {
	return rea.Settings{Endpoint: c.Endpoint, Path: c.Path, SHA256: c.SHA256, ServerStartedAt: c.ServerStartedAt, ServerPath: c.ServerPath, RegistrationDigest: c.RegistrationDigest, AllowAnalysisProcess: c.AllowAnalysisProcess, AllowAnalysisWorkspace: c.AllowAnalysisWorkspace}
}
func (c Config) Validate() error {
	if e := (core.Binding{Owner: c.Owner, Context: c.Context}).Validate(); e != nil {
		return e
	}
	return c.native().Validate()
}
