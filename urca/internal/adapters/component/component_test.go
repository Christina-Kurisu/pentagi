package component

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"urca/internal/domain"
)

func TestComponent_Observe_PreservesExactComponentSourcesAndCanonicalFacts(t *testing.T) {
	for _, modules := range []bool{false, true} {
		t.Run(map[bool]string{false: "status", true: "modules"}[modules], func(t *testing.T) {
			a, request, ledger := setup(t, "normal", modules)
			result, e := a.Observe(context.Background(), request)
			if e != nil || result.Execution != "completed" || result.Effects != "occurred" {
				t.Fatalf("result=%+v error=%v", result, e)
			}
			if domain.Map(result.Facts, "native_identity")["process_id"] != "8480" || domain.Map(result.Facts, "source")["capture_kind"] != "normalized_json" {
				t.Fatal("canonical mapping changed")
			}
			if modules {
				if domain.Map(result.Facts, "coverage")["completeness"] != "unknown" || len(result.Facts["modules"].([]any)) != 4 {
					t.Fatal("coverage promoted or inventory lost")
				}
			} else if result.Facts["state"] != "paused" || result.Facts["instruction_pointer"] != "0x7ffffa8a0861" {
				t.Fatal("status facts changed")
			}
			capsule, e := domain.Decode(result.Raw)
			if e != nil {
				t.Fatal(e)
			}
			records := capsule["records"].([]any)
			expected := 1
			if modules {
				expected = 4
			}
			if len(records) != expected {
				t.Fatalf("source count %d", len(records))
			}
			for _, v := range records {
				r := v.(domain.Object)
				raw, _ := base64.StdEncoding.DecodeString(r["utf8_base64"].(string))
				if fmt.Sprintf("%x", sha256.Sum256(raw)) != r["sha256"] {
					t.Fatal("original bytes changed")
				}
			}
			raw, _ := os.ReadFile(ledger)
			if string(raw) != "dispatch\n" {
				t.Fatal("unexpected dispatch count")
			}
		})
	}
}
func TestComponent_Observe_SealsUnknownAndRetainsKnownFailure(t *testing.T) {
	for _, mode := range []string{"unknown", "bad id", "bad parent", "missing source", "native mismatch", "bad original"} {
		t.Run(mode, func(t *testing.T) {
			a, request, ledger := setup(t, mode, true)
			result, e := a.Observe(context.Background(), request)
			if e == nil || !strings.HasPrefix(e.Error(), "component_") {
				t.Fatalf("wrong failure: %v", e)
			}
			want := "completed"
			if mode == "unknown" || mode == "bad id" {
				want = "unknown"
			}
			if result.Execution != want {
				t.Fatalf("lost known completion: %s", result.Execution)
			}
			if _, e = a.Observe(context.Background(), request); e == nil || e.Error() != "component_unavailable" {
				t.Fatalf("uncertain worker reused: %v", e)
			}
			raw, _ := os.ReadFile(ledger)
			if string(raw) != "dispatch\n" {
				t.Fatal("replayed observation")
			}
			files, _ := os.ReadDir(a.config.Diagnostics)
			found := false
			for _, f := range files {
				if strings.HasSuffix(f.Name(), ".json") {
					bytes, _ := os.ReadFile(a.config.Diagnostics + "/" + f.Name())
					var v domain.Object
					json.Unmarshal(bytes, &v)
					if v["attempt_ref"] == "attempt-a" && v["execution"] == want {
						found = true
					}
				}
			}
			if !found {
				t.Fatal("uncertainty diagnostic missing")
			}
		})
	}
}
func TestComponent_Observe_DeniesContextAndCancellationWithoutReplay(t *testing.T) {
	for _, mode := range []string{"context", "cancelled", "in flight", "source", "credential"} {
		t.Run(mode, func(t *testing.T) {
			helper := "normal"
			if mode == "in flight" {
				helper = "delayed"
			}
			a, request, ledger := setup(t, helper, false)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "source" {
				a.source = &sourceProfile{}
			}
			if mode == "credential" {
				path := filepath.Join(a.config.Diagnostics, "credential")
				if e := os.WriteFile(path, []byte("new credential"), 0600); e != nil {
					t.Fatal(e)
				}
				a.config.CredentialFile = path
				a.credentialDigest = domain.Digest([]byte("previous credential"))
			}
			if mode == "context" {
				request.Context["context_revision"] = "4"
			}
			if mode == "cancelled" {
				cancel()
			}
			if mode == "in flight" {
				var stop context.CancelFunc
				ctx, stop = context.WithTimeout(ctx, 20*time.Millisecond)
				defer stop()
			}
			result, e := a.Observe(ctx, request)
			if e == nil {
				t.Fatal("invalid request accepted")
			}
			if mode == "in flight" {
				if result.Execution != "unknown" {
					t.Fatal("in-flight outcome promoted")
				}
			} else {
				raw, _ := os.ReadFile(ledger)
				if len(raw) != 0 || result.Execution != "not_started" {
					t.Fatal("denied request dispatched")
				}
			}
		})
	}
}
func TestComponent_New_RefusesUnqualifiedSourceBeforeProcessStart(t *testing.T) {
	_, e := New(context.Background(), Config{Context: domain.Object{"project_ref": "project-a", "target_ref": "target-a", "execution_context_ref": "execution-a", "research_session_ref": "session-a", "provider_binding_ref": "binding-a", "context_revision": "3", "binding_revision": "2"}, Version: 1, Profile: "urca-rea-component-v1", Acknowledge: true, Node: "/unqualified/node", Worker: "/unqualified/worker", RuntimeRoot: "/unqualified/runtime", Diagnostics: filepath.Join(t.TempDir(), "private")})
	if e == nil || e.Error() != "component_executable_changed" {
		t.Fatalf("unqualified worker accepted: %v", e)
	}
}
