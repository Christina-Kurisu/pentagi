package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
)

func TestMain_Run_ReportsConnectionWithoutExposingCredentialsOrQualifyingTools(t *testing.T) {
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("fixture-private-key\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer fixture-private-key" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":"served-model"}]}`))
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"-endpoint", server.URL + "/v1", "-model", "model-alias", "-token-file", token}, &stdout, &stderr)
	var output map[string]any
	if code != 0 || json.Unmarshal(stdout.Bytes(), &output) != nil || output["status"] != "connected" || output["tool_protocol"] != "not_tested" || output["requested_model"] != "model-alias" || calls.Load() != 1 {
		t.Fatalf("exit=%d stdout=%s stderr=%s calls=%d", code, &stdout, &stderr, calls.Load())
	}
	if strings.Contains(stdout.String()+stderr.String(), "fixture-private-key") || strings.Contains(stdout.String()+stderr.String(), token) {
		t.Fatal("credential details exposed")
	}
}

func TestMain_Run_RejectsUnsafeCredentialsBeforeNetworkAccess(t *testing.T) {
	for _, mode := range []string{"missing", "symlink", "directory", "fifo", "group readable", "oversized", "header injection"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			token := filepath.Join(dir, "token")
			switch mode {
			case "symlink":
				target := filepath.Join(dir, "target")
				if err := os.WriteFile(target, []byte("private"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, token); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(token, 0700); err != nil {
					t.Fatal(err)
				}
			case "fifo":
				if err := syscall.Mkfifo(token, 0600); err != nil {
					t.Fatal(err)
				}
			case "group readable":
				if err := os.WriteFile(token, []byte("private"), 0644); err != nil {
					t.Fatal(err)
				}
			case "oversized":
				if err := os.WriteFile(token, []byte(strings.Repeat("a", 4097)), 0600); err != nil {
					t.Fatal(err)
				}
			case "header injection":
				if err := os.WriteFile(token, []byte("private\nOther: secret"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			if code := run(context.Background(), []string{"-endpoint", "http://127.0.0.1:1/v1", "-model", "model", "-token-file", token}, &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.String() != "Private model credential unavailable.\n" {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, &stdout, &stderr)
			}
		})
	}
}

func TestMain_Run_ClassifiesAuthenticationAndInvalidConfiguration(t *testing.T) {
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("fixture-private-key"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte("private server detail"))
	}))
	defer server.Close()
	for _, tc := range []struct {
		endpoint, status string
		code             int
	}{{server.URL + "/v1", "authentication_refused", 3}, {"http://example.com/v1", "invalid_configuration", 2}} {
		t.Run(tc.status, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(context.Background(), []string{"-endpoint", tc.endpoint, "-model", "model", "-token-file", token}, &stdout, &stderr)
			if code != tc.code || !strings.Contains(stdout.String(), `"status":"`+tc.status+`"`) || strings.Contains(stdout.String()+stderr.String(), "private server detail") {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, &stdout, &stderr)
			}
		})
	}
}
