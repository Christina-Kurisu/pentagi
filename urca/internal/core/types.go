package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	"urca/internal/domain"
)

type Context struct {
	Project     string `json:"project_ref"`
	Artifact    string `json:"artifact_ref"`
	Environment string `json:"environment_ref"`
	Binding     string `json:"provider_binding_ref"`
	Revision    string `json:"binding_revision"`
}

type Binding struct {
	Owner   string
	Context Context
	// Sealed retains the complete reviewed configuration, including private provider settings.
	Sealed domain.Object
}

type Reply struct {
	Execution   string
	Code        string
	Facts       domain.Object
	Source      []byte
	Cleanup     string
	Quarantined bool
}

type Limits struct {
	Operations    int
	ResultBytes   int
	EvidenceBytes int
	StoreBytes    int64
	TimeoutMS     int64
	InlineBytes   int64
}

// Definition connects canonical capability logic to durable operations; native calls stay in typed adapters.
type Definition struct {
	Namespace      string
	Profile        string
	Completeness   string
	EvidenceFormat string
	CaptureKind    string
	Limits         Limits
	Identity       func() domain.Object
	Effects        func() domain.Object
	Normalize      func(domain.Object, string) (domain.Object, []byte, error)
	Validate       func(string, domain.Object) error
	Invoke         func(context.Context, domain.Object) Reply
}

var labelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

func (b Binding) Validate() error {
	for _, value := range []string{b.Owner, b.Context.Project, b.Context.Artifact, b.Context.Environment, b.Context.Binding, b.Context.Revision} {
		if !labelPattern.MatchString(value) {
			return fmt.Errorf("configuration_invalid")
		}
	}
	if b.Sealed != nil && (b.Sealed["owner_ref"] != b.Owner || !domain.Equal(b.Sealed["context"], contextObject(b.Context))) {
		return fmt.Errorf("configuration_invalid")
	}
	return nil
}

func (d Definition) valid() error {
	if !labelPattern.MatchString(d.Namespace) || d.Profile == "" || d.EvidenceFormat == "" || d.CaptureKind == "" || d.Completeness == "" || d.Identity == nil || d.Effects == nil || d.Normalize == nil || d.Validate == nil || d.Invoke == nil || d.Limits.Operations < 1 || d.Limits.ResultBytes < 1 || d.Limits.EvidenceBytes < 1 || d.Limits.StoreBytes < 1 || d.Limits.TimeoutMS < 1 || d.Limits.InlineBytes < 1 {
		return fmt.Errorf("capability_invalid")
	}
	return nil
}

func DecodeConfig(raw []byte, out any) error {
	if _, e := domain.Strict(raw, 16384); e != nil {
		return fmt.Errorf("configuration_invalid")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil {
		return fmt.Errorf("configuration_invalid")
	}
	return nil
}

func document(raw []byte) domain.Object {
	var out domain.Object
	if json.Unmarshal(raw, &out) != nil {
		panic("invalid_document")
	}
	return out
}
func contextObject(c Context) domain.Object { return document(domain.JSON(c)) }
