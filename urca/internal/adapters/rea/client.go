package rea

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sys/unix"
	"urca/internal/domain"
	"urca/internal/ports"
)

//go:embed profile.json
var profileBytes []byte

type Config struct {
	DiagnosticsDirectory string            `json:"-"`
	AddressSpaceRef      string            `json:"address_space_ref"`
	Endpoint             string            `json:"endpoint"`
	CredentialFile       string            `json:"credential_file"`
	Headers              map[string]string `json:"headers"`
	Context              domain.Object     `json:"context"`
	NativeEndpoint       string            `json:"native_endpoint"`
	ExpectedPID          string            `json:"expected_pid"`
}
type Adapter struct {
	mu      sync.Mutex
	config  Config
	profile domain.Object
	session *mcp.ClientSession
	wire    *wire
	sealed  bool
	closed  bool
}
type wire struct {
	mu         sync.Mutex
	base       *http.Transport
	config     Config
	token      string
	expected   string
	dispatched bool
	receipts   []any
	bytes      int
}

func PrivateFile(path string) ([]byte, error) {
	fd, e := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if e != nil {
		return nil, fmt.Errorf("private_file_unavailable")
	}
	f := os.NewFile(uintptr(fd), "private-input")
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Uid != uint32(os.Getuid()) || st.Mode&0077 != 0 || st.Size > 16384 {
		return nil, fmt.Errorf("private_file_required")
	}
	b, e := io.ReadAll(io.LimitReader(f, 16385))
	if e != nil || len(b) > 16384 {
		return nil, fmt.Errorf("private_file_invalid")
	}
	return b, nil
}
func New(ctx context.Context, c Config) (*Adapter, error) {
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/mcp" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("rea_endpoint_invalid")
	}
	n, e := url.Parse(c.NativeEndpoint)
	if e != nil || n.Scheme != "http" || n.Hostname() != "127.0.0.1" || n.Port() == "" || n.Path != "/" || n.User != nil || n.RawQuery != "" || n.Fragment != "" || !regexp.MustCompile(`^[1-9][0-9]{0,9}$`).MatchString(c.ExpectedPID) {
		return nil, fmt.Errorf("rea_native_selection_invalid")
	}
	allowed := []string{"X-Pentagi-Tenant", "X-Pentagi-User", "X-Pentagi-Flow", "X-Pentagi-Workspace", "X-Pentagi-Instance", "X-Pentagi-Generation"}
	if len(c.Headers) != len(allowed) {
		return nil, fmt.Errorf("rea_owner_invalid")
	}
	for _, k := range allowed {
		if _, ok := c.Headers[k]; !ok {
			return nil, fmt.Errorf("rea_owner_invalid")
		}
	}
	scope, e := domain.Strict(domain.JSON(c.Context), 16384)
	contextCopy, ok := scope.(domain.Object)
	if e != nil || !ok || len(contextCopy) != 7 {
		return nil, fmt.Errorf("rea_context_invalid")
	}
	c.Context = contextCopy
	headersCopy := map[string]string{}
	for k, v := range c.Headers {
		headersCopy[k] = v
	}
	c.Headers = headersCopy
	token, e := PrivateFile(c.CredentialFile)
	if e != nil {
		return nil, e
	}
	credential := strings.TrimSuffix(strings.TrimSuffix(string(token), "\n"), "\r")
	if len(credential) < 32 || len(credential) > 4096 || !regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`).MatchString(credential) {
		return nil, fmt.Errorf("rea_credential_invalid")
	}
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`).MatchString(c.AddressSpaceRef) {
		return nil, fmt.Errorf("rea_address_space_invalid")
	}
	if c.DiagnosticsDirectory != "" {
		if e = privateDirectory(c.DiagnosticsDirectory); e != nil {
			return nil, e
		}
	}
	p, e := domain.Decode(profileBytes)
	if e != nil {
		return nil, e
	}
	w := &wire{base: &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 8192}, config: c, token: credential}
	a := &Adapter{config: c, profile: p, wire: w}
	session, e := mcp.NewClient(&mcp.Implementation{Name: "urca-rea-adapter", Version: "1.0.0"}, &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}}).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: c.Endpoint, HTTPClient: &http.Client{Transport: w, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, DisableStandaloneSSE: true, MaxRetries: -1, MaxEventSize: 1048576}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		w.base.CloseIdleConnections()
		return nil, fmt.Errorf("rea_handshake_failed")
	}
	a.session = session
	fail := func() (*Adapter, error) {
		_ = session.Close()
		w.base.CloseIdleConnections()
		return nil, fmt.Errorf("rea_profile_not_qualified")
	}
	initialized := session.InitializeResult()
	if initialized.ProtocolVersion != p["protocol"] || initialized.ServerInfo.Name != p["server_name"] || initialized.ServerInfo.Version != p["server_version"] {
		return fail()
	}
	list, e := session.ListTools(ctx, nil)
	if e != nil || list.NextCursor != "" || len(list.Tools) != 3 {
		return fail()
	}
	seen := map[string]bool{}
	for _, tool := range list.Tools {
		raw := domain.JSON(tool)
		value, e := domain.Strict(raw, 65536)
		if e != nil || seen[tool.Name] || domain.Map(p, "tools")[tool.Name] != domain.Digest(domain.JSON(value)) {
			return fail()
		}
		seen[tool.Name] = true
	}
	w.reset()
	return a, nil
}
func (a *Adapter) Qualification() ports.Qualification {
	return ports.Qualification{Reference: "qualification-rea-lab-v1", Available: true, Status: true, Modules: true, Effects: domain.Object{"observe_target": true, "mutate_provider_state_possible": true, "write_research_records": true, "access_provider_transport": true, "read_retained_evidence": true}, NativeIdentity: domain.Object{"verification": "unverified", "artifact_sha256": nil, "address_space_ref": a.config.AddressSpaceRef}}
}
func (a *Adapter) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil
	}
	if e := a.session.Close(); e != nil {
		a.sealed = true
		return fmt.Errorf("rea_cleanup_unverified")
	}
	a.wire.base.CloseIdleConnections()
	a.closed = true
	return nil
}
func (w *wire) RoundTrip(r *http.Request) (*http.Response, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if r.URL.String() != w.config.Endpoint {
		return nil, fmt.Errorf("rea_foreign_destination")
	}
	if r.Method == "POST" {
		raw, e := io.ReadAll(io.LimitReader(r.Body, 16385))
		if e != nil {
			return nil, e
		}
		request, e := domain.Decode(raw)
		if e != nil {
			return nil, e
		}
		method := domain.Text(request, "method")
		if method == "tools/call" {
			name := domain.Text(domain.Map(request, "params"), "name")
			if name != w.expected {
				return nil, fmt.Errorf("rea_unapproved_tool")
			}
			if name != "read_debugger_evidence" {
				w.dispatched = true
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
	}
	r = r.Clone(r.Context())
	r.Header = r.Header.Clone()
	r.Header.Set("Authorization", "Bearer "+w.token)
	for k, v := range w.config.Headers {
		r.Header.Set(k, v)
	}
	response, e := w.base.RoundTrip(r)
	if e != nil {
		return nil, e
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, 1048577))
	response.Body.Close()
	if e != nil || len(raw) > 1048576 || bytes.Contains(raw, []byte(w.token)) || response.Header.Get("Content-Encoding") != "" {
		return nil, fmt.Errorf("rea_response_invalid")
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		for k, v := range w.config.Headers {
			if response.Header.Get(k) != v {
				return nil, fmt.Errorf("rea_owner_mismatch")
			}
		}
	}
	if len(raw) > 0 {
		checked := raw
		if strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
			parts := []string{}
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "data:") {
					parts = append(parts, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
				}
			}
			checked = []byte(strings.Join(parts, "\n"))
		}
		if w.expected == "read_debugger_evidence" {
			checked = regexp.MustCompile(`\\u[dD][89a-fA-F][0-9a-fA-F]{2}`).ReplaceAll(checked, []byte(`\ufffd`))
		}
		if _, e = domain.Strict(checked, 1048576); e != nil {
			return nil, fmt.Errorf("rea_original_json_invalid")
		}
	}
	w.bytes += len(raw)
	if len(w.receipts) >= 64 || w.bytes > 524288 {
		return nil, fmt.Errorf("rea_capture_budget")
	}
	w.receipts = append(w.receipts, domain.Object{"status": response.StatusCode, "content_type": response.Header.Get("Content-Type"), "body_base64": base64.StdEncoding.EncodeToString(raw), "sha256": domain.Digest(raw)})
	response.Body = io.NopCloser(bytes.NewReader(raw))
	return response, nil
}
func (a *Adapter) call(ctx context.Context, name string, args domain.Object) (domain.Object, error) {
	a.wire.setExpected(name)
	result, e := a.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if e != nil {
		return nil, fmt.Errorf("rea_call_unknown")
	}
	if result.IsError {
		return nil, fmt.Errorf("rea_returned_failure")
	}
	raw := domain.JSON(result.StructuredContent)
	if result.StructuredContent == nil && len(result.Content) > 0 {
		if text, ok := result.Content[0].(*mcp.TextContent); ok {
			raw = []byte(text.Text)
		}
	}
	// A UTF-16 page may end between surrogate units; the overlapping reader restores that boundary.
	if name == "read_debugger_evidence" {
		var out domain.Object
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if e = decoder.Decode(&out); e != nil {
			return nil, fmt.Errorf("rea_page_invalid")
		}
		return out, nil
	}
	value, e := domain.Strict(raw, 1048576)
	out, ok := value.(domain.Object)
	if e != nil || !ok {
		return nil, fmt.Errorf("rea_evidence_invalid")
	}
	return out, nil
}
func (a *Adapter) read(ctx context.Context, id string) ([]byte, domain.Object, error) {
	text := ""
	offset := int64(0)
	for page := 0; page < 64; page++ {
		value, e := a.call(ctx, "read_debugger_evidence", domain.Object{"evidence_id": id, "offset": offset, "limit": 16384})
		if e != nil {
			return nil, nil, e
		}
		if len(value) != 5 || value["evidence_id"] != id || value["units"] != "utf16-code-units" || domain.Number(value, "offset", -1) != offset {
			return nil, nil, fmt.Errorf("rea_page_invalid")
		}
		part, ok := value["text"].(string)
		if !ok || part == "" {
			return nil, nil, fmt.Errorf("rea_page_invalid")
		}
		units := utf16.Encode([]rune(part))
		if len(units) > 16384 {
			return nil, nil, fmt.Errorf("rea_page_invalid")
		}
		if value["next_offset"] != nil {
			if domain.Number(value, "next_offset", -1) != offset+int64(len(units)) || len(units) < 2 {
				return nil, nil, fmt.Errorf("rea_page_invalid")
			}
			runes := []rune(part)
			part = string(runes[:len(runes)-1])
			offset += int64(len(utf16.Encode([]rune(part))))
		}
		text += part
		if len(text) > 262144 {
			return nil, nil, fmt.Errorf("rea_record_budget")
		}
		if value["next_offset"] == nil {
			decoded, e := domain.Strict([]byte(text), 262144)
			record, ok := decoded.(domain.Object)
			if e != nil || !ok || record["evidence_id"] != id {
				return nil, nil, fmt.Errorf("rea_record_invalid")
			}
			return []byte(text), record, nil
		}
	}
	return nil, nil, fmt.Errorf("rea_page_budget")
}

func (w *wire) reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.receipts = nil
	w.bytes = 0
	w.dispatched = false
}
func (w *wire) setExpected(name string) { w.mu.Lock(); defer w.mu.Unlock(); w.expected = name }
func (w *wire) hasDispatched() bool     { w.mu.Lock(); defer w.mu.Unlock(); return w.dispatched }
func (w *wire) snapshot() []any {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]any{}, w.receipts...)
}
