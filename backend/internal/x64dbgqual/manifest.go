package x64dbgqual

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/netip"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Artifact struct {
	WindowsPath string `json:"windows_path"`
	SHA256      string `json:"sha256"`
	Bytes       int64  `json:"bytes"`
}
type Endpoint struct {
	URL           string `json:"url"`
	CredentialRef string `json:"credential_ref"`
	Protection    string `json:"protection"`
	ProtectionRef string `json:"protection_ref"`
}
type Manifest struct {
	Version  int    `json:"version"`
	Baseline string `json:"baseline"`
	LabID    string `json:"lab_id"`
	Scope    string `json:"scope"`
	Windows  *struct {
		Product      string  `json:"product"`
		Version      string  `json:"version"`
		Build        string  `json:"build"`
		Revision     *uint32 `json:"revision"`
		Architecture string  `json:"architecture"`
	} `json:"windows"`
	Debugger struct {
		Build  *string   `json:"build"`
		Binary *Artifact `json:"binary"`
	} `json:"debugger"`
	Plugin struct {
		Release string    `json:"release"`
		Binary  *Artifact `json:"binary"`
	} `json:"plugin"`
	Fixture struct {
		ID            string    `json:"id"`
		Binary        *Artifact `json:"binary"`
		ExpectedState string    `json:"expected_state"`
	} `json:"fixture"`
	Owner *struct {
		Tenant     string `json:"tenant_id"`
		User       string `json:"user_id"`
		Flow       string `json:"flow_id"`
		Workspace  string `json:"workspace_id"`
		Instance   string `json:"instance_id"`
		Generation string `json:"generation"`
	} `json:"owner"`
	Topology struct {
		GuestID    *string   `json:"guest_id"`
		GuestBind  *string   `json:"guest_bind"`
		Northbound *Endpoint `json:"northbound"`
		Downstream *Endpoint `json:"downstream"`
	} `json:"topology"`
	RequestedTools []string `json:"requested_tools"`
}

type Inputs struct{ SourceRoot, ArtifactRoot string }
type Report struct {
	Version           int             `json:"version"`
	Baseline          string          `json:"baseline"`
	ManifestSHA256    string          `json:"manifest_sha256"`
	Status            string          `json:"status"`
	SourceVerified    bool            `json:"source_verified"`
	ManifestComplete  bool            `json:"manifest_complete"`
	ArtifactsVerified bool            `json:"artifacts_verified"`
	Runtime           string          `json:"runtime"`
	NativeIdentity    string          `json:"native_identity"`
	Activation        string          `json:"activation"`
	Missing           []string        `json:"missing"`
	Artifacts         []ArtifactCheck `json:"artifacts"`
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
var tenant = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var decimal = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

// Inspect reports offline input agreement only; it never connects, loads a PE or grants dispatch.
func Inspect(ctx context.Context, raw []byte, inputs Inputs) (Report, error) {
	p := Baseline()
	sum := sha256.Sum256(raw)
	r := Report{Version: 1, Baseline: p.ID, ManifestSHA256: hex.EncodeToString(sum[:]), Status: "blocked", Runtime: "not_probed", NativeIdentity: "unverified", Activation: "disabled", Missing: []string{}, Artifacts: []ArtifactCheck{}}
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	m, err := decodeManifest(raw)
	if err != nil {
		return r, ErrManifest
	}
	missing, err := validateManifest(m, p)
	if err != nil {
		return r, ErrManifest
	}
	r.ManifestComplete = len(missing) == 0
	r.Missing = append(r.Missing, missing...)
	if inputs.SourceRoot == "" {
		r.Missing = append(r.Missing, "source_not_verified")
	} else {
		if err := VerifySource(ctx, inputs.SourceRoot); err != nil {
			return r, err
		}
		r.SourceVerified = true
	}
	if inputs.ArtifactRoot != "" && (!filepath.IsAbs(inputs.ArtifactRoot) || filepath.Clean(inputs.ArtifactRoot) != inputs.ArtifactRoot) {
		return r, ErrArtifacts
	}
	r.Artifacts, r.ArtifactsVerified, err = verifyArtifacts(ctx, inputs.ArtifactRoot, m)
	if err != nil {
		return r, err
	}
	if !r.ArtifactsVerified {
		r.Missing = append(r.Missing, "artifacts_not_verified")
	}
	if !r.ManifestComplete || !r.SourceVerified || !r.ArtifactsVerified {
		return r, ErrBlocked
	}
	r.Status = "offline_inputs_verified"
	return r, nil
}

func validateManifest(m Manifest, p Profile) ([]string, error) {
	missing := []string{}
	if m.Version != 1 || m.Baseline != p.ID || !identifier.MatchString(m.LabID) || m.Scope != "owned-benign-x64dbg-observation-v1" || m.Plugin.Release != p.Tag || m.Fixture.ID != p.Fixture.ID || m.Fixture.ExpectedState != "paused" {
		return nil, ErrManifest
	}
	if len(m.RequestedTools) != 2 || m.RequestedTools[0] == m.RequestedTools[1] {
		return nil, ErrManifest
	}
	for _, tool := range m.RequestedTools {
		if tool != "GetDebugState" && tool != "ListModules" {
			return nil, ErrManifest
		}
	}
	if m.Windows == nil {
		missing = append(missing, "windows")
	} else {
		w := m.Windows
		if !label(w.Product) || !label(w.Version) || !regexp.MustCompile(`^[0-9]{4,6}$`).MatchString(w.Build) || w.Architecture != "x64" {
			return nil, ErrManifest
		}
		if w.Revision == nil {
			missing = append(missing, "windows.revision")
		}
	}
	if m.Debugger.Build == nil {
		missing = append(missing, "debugger.build")
	} else if !label(*m.Debugger.Build) {
		return nil, ErrManifest
	}
	for i, a := range []*Artifact{m.Plugin.Binary, m.Debugger.Binary, m.Fixture.Binary} {
		key := []string{"plugin.binary", "debugger.binary", "fixture.binary"}[i]
		if a == nil {
			missing = append(missing, key)
			continue
		}
		name := []string{"x64dbg-MCP-Server.dp64", "x64dbg.exe", p.Fixture.Name}[i]
		if !windowsPath(a.WindowsPath, name) || !digestPattern.MatchString(a.SHA256) || a.Bytes < 264 || a.Bytes > 67108864 {
			return nil, ErrManifest
		}
		if i == 0 && (a.SHA256 != p.Plugin.SHA256 || a.Bytes != p.Plugin.Bytes) {
			return nil, ErrManifest
		}
		if i == 2 && (a.SHA256 != p.Fixture.SHA256 || a.Bytes != p.Fixture.Bytes) {
			return nil, ErrManifest
		}
	}
	if m.Owner == nil {
		missing = append(missing, "owner")
	} else {
		o := m.Owner
		if (o.Tenant != "" && !tenant.MatchString(o.Tenant)) || !ownerID(o.User) || !ownerID(o.Flow) || !generationID(o.Generation) || !identifier.MatchString(o.Workspace) || !identifier.MatchString(o.Instance) {
			return nil, ErrManifest
		}
	}
	if m.Topology.GuestID == nil {
		missing = append(missing, "topology.guest_id")
	} else if !identifier.MatchString(*m.Topology.GuestID) {
		return nil, ErrManifest
	}
	if m.Topology.GuestBind == nil {
		missing = append(missing, "topology.guest_bind")
	} else if *m.Topology.GuestBind != "127.0.0.1" {
		return nil, ErrManifest
	}
	for i, e := range []*Endpoint{m.Topology.Northbound, m.Topology.Downstream} {
		if e == nil {
			missing = append(missing, []string{"topology.northbound", "topology.downstream"}[i])
			continue
		}
		if !endpoint(e, []string{"/mcp", "/"}[i]) {
			return nil, ErrManifest
		}
	}
	return missing, nil
}

func ownerID(value string) bool {
	if !decimal.MatchString(value) {
		return false
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	return err == nil && parsed > 0
}
func generationID(value string) bool {
	for _, r := range value {
		if r < 32 || r == 127 {
			return false
		}
	}
	if len(value) < 1 || len(value) > 20 || value[0] == '0' {
		return false
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	return err == nil && parsed > 0
}

func label(value string) bool {
	if len(value) < 1 || len(value) > 128 || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\x00\r\n") {
		return false
	}
	switch strings.ToLower(value) {
	case "latest", "unknown", "pending", "tbd":
		return false
	}
	return true
}
func endpoint(e *Endpoint, expectedPath string) bool {
	u, err := url.Parse(e.URL)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.String() != e.URL || u.Path != expectedPath || u.RawPath != "" || u.Port() == "" {
		return false
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != u.Port() {
		return false
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil || !ip.IsLoopback() || ip.Zone() != "" {
		return false
	}
	return e.Protection == "encrypted_tunnel" && identifier.MatchString(e.ProtectionRef) && filepath.IsAbs(e.CredentialRef) && filepath.Dir(e.CredentialRef) != e.CredentialRef && filepath.Clean(e.CredentialRef) == e.CredentialRef && !strings.ContainsAny(e.CredentialRef, "\x00\r\n")
}
func windowsPath(path, name string) bool {
	for _, r := range path {
		if r < 32 || r == 127 {
			return false
		}
	}
	if len(path) < 4 || len(path) > 1024 || !((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) || path[1:3] != ":\\" || strings.ContainsAny(path[3:], "/:*?\"<>|\x00\r\n") {
		return false
	}
	parts := strings.Split(path[3:], "\\")
	for _, part := range parts {
		device := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if device == "CON" || device == "PRN" || device == "AUX" || device == "NUL" || len(device) == 4 && (strings.HasPrefix(device, "COM") || strings.HasPrefix(device, "LPT")) && device[3] >= '1' && device[3] <= '9' {
			return false
		}
		if part == "" || part == "." || part == ".." || strings.TrimRight(part, ". ") != part {
			return false
		}
	}
	return strings.EqualFold(parts[len(parts)-1], name)
}

func decodeManifest(raw []byte) (Manifest, error) {
	var m Manifest
	if len(raw) < 1 || len(raw) > 65536 || !utf8.Valid(raw) {
		return m, ErrManifest
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	nodes := 0
	var check func(reflect.Type, int) error
	check = func(kind reflect.Type, depth int) error {
		nodes++
		if depth > 24 || nodes > 4096 {
			return ErrManifest
		}
		token, err := decoder.Token()
		if err != nil {
			return ErrManifest
		}
		pointer := kind.Kind() == reflect.Pointer
		if pointer {
			kind = kind.Elem()
		}
		if token == nil {
			if pointer || kind.Kind() == reflect.Slice {
				return nil
			}
			return ErrManifest
		}
		if delimiter, ok := token.(json.Delim); ok {
			if delimiter == '{' && kind.Kind() == reflect.Struct {
				fields := map[string]reflect.Type{}
				for i := 0; i < kind.NumField(); i++ {
					field := kind.Field(i)
					fields[strings.Split(field.Tag.Get("json"), ",")[0]] = field.Type
				}
				seen := map[string]bool{}
				for decoder.More() {
					key, err := decoder.Token()
					if err != nil {
						return ErrManifest
					}
					name, ok := key.(string)
					field, exists := fields[name]
					if !ok || !exists || seen[name] {
						return ErrManifest
					}
					seen[name] = true
					if err := check(field, depth+1); err != nil {
						return err
					}
				}
				end, err := decoder.Token()
				if err != nil || end != json.Delim('}') {
					return ErrManifest
				}
				return nil
			}
			if delimiter == '[' && kind.Kind() == reflect.Slice {
				for decoder.More() {
					if err := check(kind.Elem(), depth+1); err != nil {
						return err
					}
				}
				end, err := decoder.Token()
				if err != nil || end != json.Delim(']') {
					return ErrManifest
				}
				return nil
			}
			return ErrManifest
		}
		if kind.Kind() == reflect.Struct || kind.Kind() == reflect.Slice {
			return ErrManifest
		}
		return nil
	}
	if check(reflect.TypeOf(m), 0) != nil {
		return m, ErrManifest
	}
	if _, err := decoder.Token(); err != io.EOF {
		return m, ErrManifest
	}
	if json.Unmarshal(raw, &m) != nil {
		return m, ErrManifest
	}
	return m, nil
}
