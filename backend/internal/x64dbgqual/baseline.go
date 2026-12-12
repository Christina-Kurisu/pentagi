// Package x64dbgqual checks offline qualification inputs without activating MCP.
package x64dbgqual

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var (
	ErrManifest  = errors.New("invalid x64dbg lab manifest")
	ErrSource    = errors.New("x64dbg source commitment mismatch")
	ErrBlocked   = errors.New("x64dbg offline inputs incomplete")
	ErrArtifacts = errors.New("x64dbg artifact verification failed")
)

//go:embed testdata/baseline.json
var baselineJSON []byte

type FilePin struct {
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
	GitBlob string `json:"git_blob,omitempty"`
}
type ArtifactPin struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type Profile struct {
	Version    int    `json:"version"`
	ID         string `json:"id"`
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Commit     string `json:"commit"`
	SourceTree struct {
		Files  int    `json:"files"`
		Bytes  int64  `json:"bytes"`
		SHA256 string `json:"sha256"`
	} `json:"source_tree"`
	Files   map[string]FilePin `json:"files"`
	Release struct {
		URL    string `json:"url"`
		Bytes  int64  `json:"bytes"`
		SHA256 string `json:"sha256"`
	} `json:"release"`
	Plugin  ArtifactPin `json:"plugin"`
	Fixture struct {
		ArtifactPin
		ID            string `json:"id"`
		Machine       string `json:"machine"`
		EntryRVA      uint32 `json:"entry_rva"`
		PreferredBase string `json:"preferred_base"`
		ImageBytes    uint32 `json:"image_bytes"`
	} `json:"fixture"`
	Server    struct{ Name, Version, Protocol string } `json:"server"`
	ReadTools []string                                 `json:"read_tools"`
}

// Baseline returns independent copies of the reviewed candidate pins, not lab attestation.
func Baseline() Profile {
	var p Profile
	if json.Unmarshal(baselineJSON, &p) != nil {
		panic("invalid embedded x64dbg baseline")
	}
	return p
}

func VerifySource(ctx context.Context, path string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return ErrSource
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return ErrSource
	}
	defer root.Close()
	p := Baseline()
	entries := []string{}
	var total int64
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, failure error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if failure != nil {
			return ErrSource
		}
		if entry.IsDir() {
			return nil
		}
		pin, known := p.Files[name]
		if !known || !entry.Type().IsRegular() {
			return ErrSource
		}
		digest, size, err := hashFile(ctx, root, name, pin.Bytes)
		if err != nil || size != pin.Bytes || digest != pin.SHA256 {
			return ErrSource
		}
		total += size
		entries = append(entries, fmt.Sprintf("%s\x00%d\x00%s\n", name, size, digest))
		return nil
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrSource
	}
	sort.Strings(entries)
	sum := sha256.Sum256([]byte(strings.Join(entries, "")))
	if len(entries) != p.SourceTree.Files || total != p.SourceTree.Bytes || hex.EncodeToString(sum[:]) != p.SourceTree.SHA256 {
		return ErrSource
	}
	return nil
}
