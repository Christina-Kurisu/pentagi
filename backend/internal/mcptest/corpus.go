// Package mcptest provides synthetic, loopback-only MCP integration fixtures.
package mcptest

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"slices"
)

//go:embed testdata
var embedded embed.FS

var ErrCorpus = errors.New("invalid synthetic MCP corpus")

type Identity struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Protocol  string `json:"protocol"`
	Instance  string `json:"instance"`
	Workspace string `json:"workspace"`
}

type Source struct {
	Repository string `json:"repository"`
	Path       string `json:"path"`
	Blob       string `json:"blob"`
}

type Fixture struct {
	ID          string `json:"id"`
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Bytes       int    `json:"bytes"`
	SHA256      string `json:"sha256"`
	Expectation string `json:"expectation"`
	NativeTool  string `json:"native_tool"`
}

type Manifest struct {
	Version         int       `json:"version"`
	Mock            Identity  `json:"mock"`
	FixtureID       string    `json:"fixture_id"`
	ApprovedTools   []string  `json:"approved_tools"`
	UnapprovedTools []string  `json:"unapproved_tools"`
	Sources         []Source  `json:"sources"`
	Fixtures        []Fixture `json:"fixtures"`
}

type Corpus struct {
	manifest Manifest
	data     map[string][]byte
}

func DefaultCorpus() (*Corpus, error) {
	root, err := fs.Sub(embedded, "testdata")
	if err != nil {
		return nil, ErrCorpus
	}
	return LoadCorpus(root)
}

// LoadCorpus checks recorded byte counts and digests before serving any fixture.
// Returned data and manifest values are copies; callers cannot mutate the corpus.
func LoadCorpus(source fs.FS) (*Corpus, error) {
	raw, err := readBounded(source, "manifest.json", 262144)
	if err != nil {
		return nil, ErrCorpus
	}
	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&manifest) != nil || decoder.Decode(new(any)) != io.EOF || manifest.Version != 1 ||
		manifest.Mock.Name != "pentagi-mcp-mock" || manifest.Mock.Version != "1.0.0" || manifest.Mock.Protocol != "2025-11-25" ||
		manifest.Mock.Instance != "mock-instance-001" || manifest.Mock.Workspace != "mock-workspace-001" || manifest.FixtureID != "synthetic-x64-001" ||
		!slices.Equal(manifest.ApprovedTools, []string{"fixture_metadata"}) || !slices.Equal(manifest.UnapprovedTools, []string{"unapproved_read", "unapproved_command"}) ||
		len(manifest.Fixtures) == 0 || len(manifest.Fixtures) > 32 {
		return nil, ErrCorpus
	}
	corpus := &Corpus{manifest: manifest, data: make(map[string][]byte)}
	paths := make(map[string]bool)
	for _, fixture := range manifest.Fixtures {
		if fixture.ID == "" || !fs.ValidPath(fixture.Path) || fixture.Path == "manifest.json" || fixture.Bytes <= 0 || fixture.Bytes > 1048576 ||
			paths[fixture.Path] || corpus.data[fixture.ID] != nil || fixture.Expectation == "" ||
			!slices.Contains([]string{"artifact", "catalog", "northbound_result", "downstream_result", "downstream_invalid"}, fixture.Kind) {
			return nil, ErrCorpus
		}
		data, err := readBounded(source, fixture.Path, fixture.Bytes)
		if err != nil || len(data) != fixture.Bytes {
			return nil, ErrCorpus
		}
		digest := sha256.Sum256(data)
		if hex.EncodeToString(digest[:]) != fixture.SHA256 {
			return nil, ErrCorpus
		}
		paths[fixture.Path] = true
		corpus.data[fixture.ID] = data
	}
	for _, id := range []string{"artifact", "metadata", "summary", "tool-error", "catalog", "page-one", "page-two", "cycle", "duplicate", "invalid-schema"} {
		if corpus.data[id] == nil {
			return nil, ErrCorpus
		}
	}
	return corpus, nil
}

func (c *Corpus) Manifest() Manifest {
	manifest := c.manifest
	manifest.ApprovedTools = slices.Clone(manifest.ApprovedTools)
	manifest.UnapprovedTools = slices.Clone(manifest.UnapprovedTools)
	manifest.Sources = slices.Clone(manifest.Sources)
	manifest.Fixtures = slices.Clone(manifest.Fixtures)
	return manifest
}

func (c *Corpus) Read(id string) ([]byte, error) {
	data, ok := c.data[id]
	if !ok {
		return nil, ErrCorpus
	}
	return bytes.Clone(data), nil
}

func readBounded(source fs.FS, path string, maximum int) ([]byte, error) {
	file, err := source.Open(path)
	if err != nil {
		return nil, ErrCorpus
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > int64(maximum) {
		return nil, ErrCorpus
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(maximum)+1))
	if err != nil || len(data) > maximum {
		return nil, ErrCorpus
	}
	return data, nil
}
