package rea

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"urca/internal/domain"
)

func TestClient_New_QualifiedCatalogPrivateCredentialAndCurrentOwner(t *testing.T) {
	for _, mode := range []string{"wrong-server", "catalog", "credential-mode", "credential-symlink", "endpoint", "owner", "valid", "immutable"} {
		t.Run(mode, func(t *testing.T) {
			p := setup(t, false)
			p.Mode = mode
			switch mode {
			case "credential-mode":
				os.Chmod(p.Config.CredentialFile, 0644)
			case "credential-symlink":
				link := filepath.Join(t.TempDir(), "link")
				if e := os.Symlink(p.Config.CredentialFile, link); e != nil {
					t.Fatal(e)
				}
				p.Config.CredentialFile = link
			case "endpoint":
				p.Config.Endpoint = "http://example.org/mcp"
			case "owner":
				delete(p.Config.Headers, "X-Pentagi-Instance")
			}
			a, e := New(context.Background(), p.Config)
			if mode == "valid" || mode == "immutable" {
				if e != nil {
					t.Fatal(e)
				}
				if mode == "immutable" {
					request := p.request(false)
					p.Config.Context["project_ref"] = "changed-after-construction"
					p.Config.Headers["X-Pentagi-Workspace"] = "changed-after-construction"
					result, e := a.Observe(context.Background(), request)
					if e != nil || result.Execution != "completed" {
						t.Fatal("provider scope mutated through caller alias", result, e)
					}
				}
				q := a.Qualification()
				if q.Reference != "qualification-rea-lab-v1" || !q.Available || q.Effects["mutate_provider_state_possible"] != true || q.Effects["read_retained_evidence"] != true {
					t.Fatal(q)
				}
				if e = a.Close(); e != nil {
					t.Fatal(e)
				}
				if e = a.Close(); e != nil {
					t.Fatal(e)
				}
			} else {
				if e == nil {
					a.Close()
					t.Fatal("invalid profile accepted")
				}
				if !strings.HasPrefix(e.Error(), "rea_") && !strings.HasPrefix(e.Error(), "private_file_") {
					t.Fatal(e)
				}
			}
			expected := int64(0)
			if mode == "immutable" {
				expected = 1
			}
			if p.Observations.Load() != expected {
				t.Fatal("handshake observed target")
			}
		})
	}
}
func TestClient_Observe_DeadlinePreservesUncertaintyAndDoesNotRetry(t *testing.T) {
	p := setup(t, false)
	p.connect(t)
	p.Mode = "timeout"
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	result, e := p.Adapter.Observe(ctx, p.request(false))
	if e == nil || result.Execution != "unknown" || p.Observations.Load() != 1 {
		t.Fatal(result, e)
	}
	result, e = p.Adapter.Observe(context.Background(), p.request(false))
	if e == nil || e.Error() != "rea_unavailable" || result.Execution != "not_started" || p.Observations.Load() != 1 {
		t.Fatal(result, e)
	}
}

func TestClient_Observe_UTF16PageBoundaryPreservesExactUTF8(t *testing.T) {
	p := setup(t, false)
	source := p.Records[domain.Text(p.Parent, "evidence_id")]
	prefix := `{"limitations":["`
	padding := strings.Repeat("x", 16383-len(prefix))
	source = prefix + padding + "🙂漢字" + `"],` + source[1:]
	p.Records[domain.Text(p.Parent, "evidence_id")] = source
	p.Mode = "unicode-page"
	p.connect(t)
	result, e := p.Adapter.Observe(context.Background(), p.request(false))
	if e != nil || result.Execution != "completed" {
		t.Fatal(result, e)
	}
	capture, e := domain.Strict(result.Raw, 1048576)
	if e != nil {
		t.Fatal(e)
	}
	rows := capture.(domain.Object)["records"].([]any)
	raw, e := base64.StdEncoding.DecodeString(rows[0].(domain.Object)["utf8_base64"].(string))
	if e != nil || string(raw) != source || p.Reads.Load() < 2 {
		t.Fatal("split surrogate changed retained source", e, p.Reads.Load())
	}
}
