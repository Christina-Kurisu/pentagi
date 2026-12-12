package component

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"urca/internal/domain"
)

//go:embed profile.json
var profileBytes []byte

type sourceProfile struct {
	ID     string            `json:"id"`
	Node   string            `json:"node_sha256"`
	Worker string            `json:"worker_sha256"`
	Files  map[string]string `json:"files"`
}

func verifySource(ctx context.Context, c Config) (*sourceProfile, error) {
	var p sourceProfile
	if json.Unmarshal(profileBytes, &p) != nil || p.ID != c.Profile {
		return nil, fmt.Errorf("component_source_profile_invalid")
	}
	for path, expected := range map[string]string{c.Node: p.Node, c.Worker: p.Worker} {
		raw, e := os.ReadFile(path)
		if e != nil || domain.Digest(raw) != expected {
			return nil, fmt.Errorf("component_executable_changed")
		}
	}
	if e := p.check(ctx, c.RuntimeRoot); e != nil {
		return nil, e
	}
	return &p, nil
}
func (p *sourceProfile) check(ctx context.Context, root string) error {
	for name, expected := range p.Files {
		if e := ctx.Err(); e != nil {
			return e
		}
		path := filepath.Join(root, name)
		relative, e := filepath.Rel(root, path)
		if e != nil || relative != name || filepath.IsAbs(name) {
			return fmt.Errorf("component_source_path_invalid")
		}
		raw, e := os.ReadFile(path)
		if e != nil || domain.Digest(raw) != expected {
			return fmt.Errorf("component_source_changed")
		}
	}
	return nil
}
