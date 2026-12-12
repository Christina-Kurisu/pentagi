package localmodel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"pentagi/pkg/mcp"
	"pentagi/pkg/providers/provider"
)

type BindingScope struct {
	TenantID string `json:"tenant_id"`
	UserID   int64  `json:"user_id"`
	FlowID   int64  `json:"flow_id"`
	Provider string `json:"provider"`
}

type BindingConfig struct {
	Version           int          `json:"version"`
	Owner             BindingScope `json:"owner"`
	Endpoint          string       `json:"endpoint"`
	Model             string       `json:"model"`
	CredentialFile    string       `json:"credential_file"`
	QualificationFile string       `json:"qualification_file"`
	PreserveReasoning bool         `json:"preserve_reasoning"`
	TimeoutSeconds    int          `json:"timeout_seconds"`
	MaxOutputTokens   int          `json:"max_output_tokens"`
}

type Binding struct {
	connection     *Connection
	config         BindingConfig
	revision       string
	snapshots      map[string][32]byte
	protectedRoots []string
}

func decodeBindingJSON(raw []byte, target any) error {
	if _, err := mcp.OperatorArguments(string(raw)); err != nil {
		return ErrConfiguration
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		return ErrConfiguration
	}
	return nil
}

// LoadBinding opens an operator-owned qualification snapshot; it grants no native result-delivery authority.
func LoadBinding(ctx context.Context, path string, protectedRoots ...string) (*Binding, error) {
	raw, err := readPrivateBindingFile(path, 16384)
	if err != nil {
		return nil, ErrConfiguration
	}
	var config BindingConfig
	if decodeBindingJSON(raw, &config) != nil || config.Version != 1 || config.Owner.UserID <= 0 || config.Owner.FlowID <= 0 || config.TimeoutSeconds < 1 || config.TimeoutSeconds > 240 || config.Owner.Provider == "" || len(config.Owner.Provider) > 50 || len(config.Owner.TenantID) > 32 {
		return nil, ErrConfiguration
	}
	paths := []string{path, config.CredentialFile, config.QualificationFile}
	if !bindingPathsOutsideRoots(paths, protectedRoots) {
		return nil, ErrConfiguration
	}
	credential, err := readPrivateBindingFile(config.CredentialFile, 4096)
	if err != nil {
		return nil, ErrConfiguration
	}
	token := strings.TrimSuffix(strings.TrimSuffix(string(credential), "\n"), "\r")
	proof, err := readPrivateBindingFile(config.QualificationFile, 16384)
	if err != nil {
		return nil, ErrConfiguration
	}
	var report ProbeReport
	if decodeBindingJSON(proof, &report) != nil || report.Status != "qualified" || report.Failure != "" || !report.FinalAnswerVerified || report.ModelCalls != 2 || report.FixtureCalls != 1 || report.MCPDispatched || report.ModelHTTPRequests < 2 {
		return nil, ErrProtocol
	}
	connection, err := Open(ctx, Config{Endpoint: config.Endpoint, Model: config.Model, Credential: token, CredentialReference: config.CredentialFile, PreserveReasoning: config.PreserveReasoning, Timeout: time.Duration(config.TimeoutSeconds) * time.Second, MaxTokens: config.MaxOutputTokens})
	if err != nil {
		return nil, err
	}
	descriptor := connection.Descriptor()
	if report.Connection.ConfigSHA256 != descriptor.ConfigSHA256 || report.Connection.Endpoint != descriptor.Endpoint || report.Connection.RequestedModel != descriptor.RequestedModel || report.Connection.PreserveReasoning != descriptor.PreserveReasoning || report.Connection.Status != "connected" || report.Connection.ToolProtocol != "qualified" || !slices.Equal(report.Connection.AdvertisedModels, descriptor.AdvertisedModels) {
		connection.Close()
		return nil, ErrProtocol
	}
	connection.mu.Lock()
	connection.descriptor.ToolProtocol = "qualified"
	connection.mu.Unlock()
	snapshots := map[string][32]byte{path: sha256.Sum256(raw), config.CredentialFile: sha256.Sum256(credential), config.QualificationFile: sha256.Sum256(proof)}
	bindingBytes, _ := json.Marshal([]any{"local-model-binding-v1", config, snapshots[path], snapshots[config.CredentialFile], snapshots[config.QualificationFile]})
	digest := sha256.Sum256(bindingBytes)
	return &Binding{connection: connection, config: config, revision: hex.EncodeToString(digest[:]), snapshots: snapshots, protectedRoots: append([]string{}, protectedRoots...)}, nil
}

func (b *Binding) Check(ctx context.Context, scope BindingScope, revision string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if scope != b.config.Owner || revision != b.revision || b.connection.transport.closed.Load() {
		return ErrConfiguration
	}
	paths := make([]string, 0, len(b.snapshots))
	for path := range b.snapshots {
		paths = append(paths, path)
	}
	if !bindingPathsOutsideRoots(paths, b.protectedRoots) {
		return ErrConfiguration
	}
	for path, digest := range b.snapshots {
		raw, err := readPrivateBindingFile(path, 16384)
		if err != nil || sha256.Sum256(raw) != digest {
			return ErrConfiguration
		}
	}
	return nil
}

func (b *Binding) Descriptor() Descriptor { return b.connection.Descriptor() }
func (b *Binding) Scope() BindingScope    { return b.config.Owner }
func (b *Binding) Revision() string       { return b.revision }

// Provider returns the pinned client only after scope and snapshot validation; its ordinary disclosure guard remains active.
func (b *Binding) Provider(ctx context.Context, scope BindingScope, revision string) (provider.Provider, error) {
	if err := b.Check(ctx, scope, revision); err != nil {
		return nil, err
	}
	return b.connection.model, nil
}
func (b *Binding) Close() { b.connection.Close() }

func bindingPathsOutsideRoots(paths, roots []string) bool {
	for _, root := range roots {
		if root == "" {
			continue
		}
		rootPath, err := filepath.Abs(root)
		if err != nil {
			return false
		}
		resolvedRoot, err := filepath.EvalSymlinks(rootPath)
		if err != nil {
			return false
		}
		for _, path := range paths {
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				return false
			}
			rel, err := filepath.Rel(resolvedRoot, resolved)
			if err != nil || rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return false
			}
		}
	}
	return true
}
