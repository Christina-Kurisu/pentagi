// Package reaqual qualifies a pinned REA host in isolation; it never grants
// application dispatch or treats an unauthenticated host as production-ready.
package reaqual

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var ErrProfile = errors.New("REA qualification source profile refused")

//go:embed testdata/profile.json
var profileJSON []byte

//go:embed testdata/integrated-profile.json
var integratedProfileJSON []byte

//go:embed testdata/x64dbg-profile.json
var x64dbgProfileJSON []byte

//go:embed testdata/semantic-profile.json
var semanticProfileJSON []byte

//go:embed testdata/lifecycle-profile.json
var lifecycleProfileJSON []byte

//go:embed testdata/audit-profile.json
var auditProfileJSON []byte

//go:embed testdata/lab-profile.json
var labProfileJSON []byte

//go:embed testdata/artifact.txt
var fixture []byte

type FilePin struct {
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type TreePin struct {
	Roots  []string `json:"roots"`
	Files  int      `json:"files"`
	Bytes  int64    `json:"bytes"`
	SHA256 string   `json:"sha256"`
}

type Profile struct {
	SourceTree     TreePin            `json:"source_tree"`
	Version        int                `json:"version"`
	Revision       string             `json:"revision"`
	PackageVersion string             `json:"package_version"`
	NodeVersion    string             `json:"node_version"`
	PackageManager string             `json:"package_manager"`
	SDKServer      string             `json:"sdk_server"`
	SDKClient      string             `json:"sdk_client"`
	Protocol       string             `json:"protocol"`
	Families       string             `json:"families"`
	Files          map[string]FilePin `json:"files"`
	Fixture        FilePin            `json:"fixture"`
	Operations     []string           `json:"operations"`
	Activation     string             `json:"activation"`
}

func PinnedProfile() Profile {
	var p Profile
	if json.Unmarshal(profileJSON, &p) != nil {
		panic("invalid embedded REA qualification profile")
	}
	return p
}

func IntegratedProfile() Profile {
	var p Profile
	if json.Unmarshal(integratedProfileJSON, &p) != nil {
		panic("invalid embedded integrated REA qualification profile")
	}
	return p
}

func X64dbgProfile() Profile {
	var p Profile
	if json.Unmarshal(x64dbgProfileJSON, &p) != nil {
		panic("invalid embedded x64dbg qualification profile")
	}
	return p
}

func SemanticProfile() Profile {
	var p Profile
	if json.Unmarshal(semanticProfileJSON, &p) != nil {
		panic("invalid embedded semantic REA qualification profile")
	}
	return p
}

func LifecycleProfile() Profile {
	var p Profile
	if json.Unmarshal(lifecycleProfileJSON, &p) != nil {
		panic("invalid embedded lifecycle REA qualification profile")
	}
	return p
}

func AuditProfile() Profile {
	var p Profile
	if json.Unmarshal(auditProfileJSON, &p) != nil {
		panic("invalid embedded audited REA qualification profile")
	}
	return p
}

func LabProfile() Profile {
	var p Profile
	if json.Unmarshal(labProfileJSON, &p) != nil {
		panic("invalid embedded real lab profile")
	}
	return p
}

// VerifyInputs checks pinned source/build inputs without loading or executing REA.
// root is an explicit operator-selected isolated checkout, not a model input.
func (profile Profile) VerifyInputs(ctx context.Context, root string) error {
	if !filepath.IsAbs(root) {
		return ErrProfile
	}
	files, err := os.OpenRoot(root)
	if err != nil {
		return ErrProfile
	}
	defer files.Close()
	for name, pin := range profile.Files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		info, err := files.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() != pin.Bytes {
			return fmt.Errorf("%w: %s", ErrProfile, name)
		}
		file, err := files.Open(name)
		if err != nil {
			return ErrProfile
		}
		digest := sha256.New()
		_, readErr := io.Copy(digest, io.LimitReader(file, pin.Bytes+1))
		file.Close()
		if readErr != nil || hex.EncodeToString(digest.Sum(nil)) != pin.SHA256 {
			return fmt.Errorf("%w: %s", ErrProfile, name)
		}
	}
	if len(profile.SourceTree.Roots) != 0 {
		if err := verifyTree(ctx, files, profile.SourceTree); err != nil {
			return err
		}
	}
	return nil
}

func verifyTree(ctx context.Context, root *os.Root, pin TreePin) error {
	var entries []string
	var total int64
	for _, directory := range pin.Roots {
		err := fs.WalkDir(root.FS(), directory, func(path string, entry fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				return ErrProfile
			}
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() || len(entries) >= pin.Files || info.Size() > pin.Bytes-total {
				return ErrProfile
			}
			file, err := root.Open(path)
			if err != nil {
				return ErrProfile
			}
			hash := sha256.New()
			count, err := io.Copy(hash, io.LimitReader(file, info.Size()+1))
			file.Close()
			if err != nil || count != info.Size() {
				return ErrProfile
			}
			total += count
			entries = append(entries, fmt.Sprintf("%s\x00%d\x00%s\n", path, count, hex.EncodeToString(hash.Sum(nil))))
			return nil
		})
		if err != nil {
			return err
		}
	}
	sort.Strings(entries)
	sum := sha256.Sum256([]byte(strings.Join(entries, "")))
	if len(entries) != pin.Files || total != pin.Bytes || hex.EncodeToString(sum[:]) != pin.SHA256 {
		return ErrProfile
	}
	return nil
}
