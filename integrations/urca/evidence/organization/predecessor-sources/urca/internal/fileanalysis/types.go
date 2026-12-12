package fileanalysis

import (
	"context"
	"urca/internal/domain"
)

const ProfileID = "urca-file-analysis-v1"

type Context struct {
	Project     string `json:"project_ref"`
	Artifact    string `json:"artifact_ref"`
	Environment string `json:"environment_ref"`
	Binding     string `json:"provider_binding_ref"`
	Revision    string `json:"binding_revision"`
}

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

type Inspection struct {
	Procedure string
}

// Reply distinguishes an acknowledged provider failure from an ambiguous dispatch.
type Reply struct {
	Execution   string
	Code        string
	Facts       domain.Object
	Source      []byte
	Cleanup     string
	Quarantined bool
}

type FileProvider interface {
	Inspect(context.Context, Inspection) Reply
}
