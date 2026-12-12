package platform

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"urca/internal/adapters/sqlite"
	"urca/internal/application"
	"urca/internal/domain"
)

func TestManagement_Management_RealPeerBoundsAuditAndStaleSocket(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	store, e := sqlite.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	schemas, e := NewSchemas()
	if e != nil {
		t.Fatal(e)
	}
	app, e := application.New(store, schemas, nil, "installation-a")
	if e != nil {
		t.Fatal(e)
	}
	defer app.Close()
	stale, e := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "management.sock"), Net: "unix"})
	if e != nil {
		t.Fatal(e)
	}
	stale.SetUnlinkOnClose(false)
	if e = os.Chmod(stale.Addr().String(), 0600); e != nil {
		t.Fatal(e)
	}
	stale.Close()
	server, listener, e := Management(app, dir)
	if e != nil {
		t.Fatal(e)
	}
	defer server.Close()
	go func() { _ = server.Serve(listener) }()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(dir, "management.sock"))
	}}}
	request := domain.Object{"protocol": "urca-management-v1", "request_ref": "status-command", "command": domain.Object{"action": "status", "selector": domain.Object{"kind": "installation"}}}
	response, e := client.Post("http://unix/v1/commands", "application/json", bytes.NewReader(domain.JSON(request)))
	if e != nil {
		t.Fatal(e)
	}
	body, e := io.ReadAll(response.Body)
	response.Body.Close()
	if e != nil {
		t.Fatal(e)
	}
	result, e := domain.Decode(body)
	if e != nil || result["status"] != "accepted" || domain.Map(result, "result")["installation_ref"] != "installation-a" {
		t.Fatal(string(body), e)
	}
	bad, e := client.Post("http://unix/v1/commands", "application/json", bytes.NewReader([]byte("{")))
	if e != nil {
		t.Fatal(e)
	}
	badBody, e := io.ReadAll(bad.Body)
	bad.Body.Close()
	if e != nil {
		t.Fatal(e)
	}
	refusal, e := domain.Decode(badBody)
	if e != nil || refusal["status"] != "refused" || refusal["code"] != "invalid_request" || refusal["request_ref"] != nil {
		t.Fatal("malformed management reply is not closed JSON", string(badBody), e)
	}
	if info, e := os.Lstat(filepath.Join(dir, "management.sock")); e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("socket permissions", e)
	}
	recorder := httptest.NewRecorder()
	server.Handler.ServeHTTP(recorder, httptest.NewRequest("POST", "http://unix/v1/commands", bytes.NewReader(domain.JSON(request))))
	if recorder.Code != 403 {
		t.Fatal("unverified peer admitted")
	}
	conn, e := net.DialTimeout("unix", filepath.Join(dir, "management.sock"), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	body = domain.JSON(request)
	raw := append([]byte("POST /v1/commands HTTP/1.1\r\nHost: unix\r\nX-Padding: "), bytes.Repeat([]byte{' '}, 8200)...)
	raw = append(raw, []byte(fmt.Sprintf("\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n", len(body)))...)
	raw = append(raw, body...)
	_, e = conn.Write(raw)
	if e == nil {
		var reply []byte
		reply, e = io.ReadAll(conn)
		if bytes.Contains(reply, []byte(`"status":"accepted"`)) {
			t.Fatal("oversized original headers reached management")
		}
	}
	conn.Close()
	if e != nil {
		if n, ok := e.(net.Error); ok && n.Timeout() {
			t.Fatal("oversized raw header was not bounded")
		}
	}
}
