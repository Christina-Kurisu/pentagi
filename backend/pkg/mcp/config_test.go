package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestConfig_ParseConfig_ValidatesAndNormalizesServers(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "unread-token")
	document := func(edit func(map[string]any, map[string]any)) []byte {
		server := map[string]any{"name": "rea_lab", "url": "https://rea.example.invalid/mcp", "token_file": tokenFile}
		root := map[string]any{"version": 1, "servers": []any{server}}
		if edit != nil {
			edit(root, server)
		}
		raw, err := json.Marshal(root)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	defaults := ServerConfig{
		Name: "rea_lab", URL: "https://rea.example.invalid/mcp", TokenFile: tokenFile,
		ConnectTimeout: 10 * time.Second, DiscoveryTimeout: 30 * time.Second, CallTimeout: 60 * time.Second,
		MaxCatalogBytes: 1048576, MaxResultBytes: 1048576, MaxTools: 128, MaxPages: 32,
	}
	type testCase struct {
		name string
		raw  []byte
		want *Config
		err  string
	}
	tests := []testCase{
		{name: "omitted limits receive bounded defaults", raw: document(nil), want: &Config{Servers: []ServerConfig{defaults}}},
		{
			name: "explicit limits replace defaults",
			raw: document(func(_, server map[string]any) {
				server["connect_timeout_seconds"] = 2
				server["discovery_timeout_seconds"] = 3
				server["call_timeout_seconds"] = 4
				server["max_catalog_bytes"] = 4096
				server["max_result_bytes"] = 8192
				server["max_tools"] = 5
				server["max_pages"] = 6
			}),
			want: &Config{Servers: []ServerConfig{{
				Name: "rea_lab", URL: "https://rea.example.invalid/mcp", TokenFile: tokenFile,
				ConnectTimeout: 2 * time.Second, DiscoveryTimeout: 3 * time.Second, CallTimeout: 4 * time.Second,
				MaxCatalogBytes: 4096, MaxResultBytes: 8192, MaxTools: 5, MaxPages: 6,
			}}},
		},
		{name: "empty input", raw: nil, err: "valid JSON"},
		{name: "malformed document", raw: []byte(`{"version":1,"servers":["do-not-disclose"`), err: "valid JSON"},
		{name: "null document", raw: []byte(`null`), err: "without nulls"},
		{name: "unsupported version", raw: document(func(root, _ map[string]any) { root["version"] = 2 }), err: "version must be 1"},
		{name: "missing version", raw: document(func(root, _ map[string]any) { delete(root, "version") }), err: "version must be 1"},
		{name: "empty server list", raw: document(func(root, _ map[string]any) { root["servers"] = []any{} }), err: "between 1 and 16"},
		{name: "unknown root field", raw: document(func(root, _ map[string]any) { root["do-not-disclose"] = true }), err: "unknown field"},
		{name: "case aliased root", raw: document(func(root, _ map[string]any) { root["Version"] = 1 }), err: "unknown field"},
		{name: "case aliased server", raw: document(func(_, server map[string]any) { server["URL"] = "https://other.example.invalid/mcp" }), err: "unknown field"},
		{name: "inline credentials", raw: document(func(_, server map[string]any) { server["token"] = "do-not-disclose" }), err: "unknown field"},
		{name: "wrong field type", raw: document(func(_, server map[string]any) { server["call_timeout_seconds"] = "do-not-disclose" }), err: "invalid field type"},
		{name: "null limit", raw: document(func(_, server map[string]any) { server["max_tools"] = nil }), err: "without nulls"},
		{name: "null server", raw: document(func(root, _ map[string]any) { root["servers"] = []any{nil} }), err: "without nulls"},
		{name: "duplicate names", raw: document(func(root, server map[string]any) { root["servers"] = []any{server, server} }), err: "name must be unique"},
		{name: "invalid name", raw: document(func(_, server map[string]any) { server["name"] = "REA.do-not-disclose" }), err: ".name must match"},
		{name: "long name", raw: document(func(_, server map[string]any) { server["name"] = strings.Repeat("a", 33) }), err: ".name must match"},
		{name: "relative credential reference", raw: document(func(_, server map[string]any) { server["token_file"] = "do-not-disclose" }), err: "token_file must be an absolute"},
		{name: "missing credential reference", raw: document(func(_, server map[string]any) { delete(server, "token_file") }), err: "token_file must be an absolute"},
		{name: "nul credential reference", raw: document(func(_, server map[string]any) { server["token_file"] = tokenFile + "\x00do-not-disclose" }), err: "token_file must be an absolute"},
		{name: "multiple documents", raw: append(document(nil), []byte(` {"do-not-disclose":true}`)...), err: "exactly one JSON document"},
		{name: "trailing garbage", raw: append(document(nil), []byte(` do-not-disclose`)...), err: "exactly one JSON document"},
		{name: "duplicate root field", raw: []byte(`{"version":1,"version":1,"servers":[]}`), err: "duplicate fields"},
		{name: "duplicate escaped field", raw: []byte(`{"version":1,"servers":[{"url":"do-not-disclose","\u0075rl":"https://example.invalid"}]}`), err: "duplicate fields"},
		{name: "duplicate valid server field", raw: []byte(strings.Replace(string(document(nil)), `"url":`, `"url":"https://other.example.invalid","url":`, 1)), err: "duplicate fields"},
		{name: "oversized valid document", raw: append([]byte(strings.Repeat(" ", 1048576)), document(nil)...), err: "exceeds 1048576 bytes"},
		{name: "excessive nesting", raw: []byte(strings.Repeat("[", 34) + "1" + strings.Repeat("]", 34)), err: "32 levels deep"},
		{
			name: "too many servers",
			raw: document(func(root, server map[string]any) {
				servers := make([]any, 17)
				for i := range servers {
					servers[i] = server
				}
				root["servers"] = servers
			}),
			err: "between 1 and 16",
		},
	}
	for _, endpoint := range []string{"http://127.0.0.1:9094/mcp", "http://[::1]:9094/mcp", "http://[::ffff:127.0.0.1]:9094/mcp"} {
		want := defaults
		want.URL = endpoint
		tests = append(tests, testCase{name: "literal loopback " + endpoint, raw: document(func(_, server map[string]any) { server["url"] = endpoint }), want: &Config{Servers: []ServerConfig{want}}})
	}
	for _, tt := range []struct{ endpoint, err string }{
		{"/mcp", "absolute HTTP or HTTPS"},
		{"http://localhost:9094/mcp", "literal loopback"},
		{"http://192.0.2.1/mcp", "literal loopback"},
		{"http://0.0.0.0:9094/mcp", "literal loopback"},
		{"ftp://example.invalid/mcp", "only HTTP and HTTPS"},
		{"https://user:do-not-disclose@example.invalid/mcp", "must not contain credentials"},
		{"https://example.invalid/mcp?token=do-not-disclose", "must not contain credentials"},
		{"https://example.invalid/mcp?", "must not contain credentials"},
		{"https://example.invalid/mcp#do-not-disclose", "must not contain credentials"},
		{"https://example.invalid/mcp#", "must not contain credentials"},
		{"https://example.invalid:0/mcp", "port must be between"},
		{"https://example.invalid:65536/mcp", "port must be between"},
		{"https://example.invalid:/mcp", "port must be between"},
		{"https://example.invalid:do-not-disclose/mcp", "absolute HTTP or HTTPS"},
		{" https://example.invalid/mcp", "absolute HTTP or HTTPS"},
	} {
		tests = append(tests, testCase{name: "refuse endpoint " + tt.endpoint, raw: document(func(_, server map[string]any) { server["url"] = tt.endpoint }), err: tt.err})
	}
	for _, field := range []struct {
		name string
		max  int64
	}{
		{"connect_timeout_seconds", 3600}, {"discovery_timeout_seconds", 3600}, {"call_timeout_seconds", 3600},
		{"max_catalog_bytes", 16777216}, {"max_result_bytes", 16777216}, {"max_tools", 1024}, {"max_pages", 1024},
	} {
		for _, value := range []int64{-1, 0, field.max + 1} {
			tests = append(tests, testCase{
				name: fmt.Sprintf("refuse %s at %d", field.name, value),
				raw:  document(func(_, server map[string]any) { server[field.name] = value }),
				err:  field.name + " must be between",
			})
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseConfig(tt.raw)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) || got != nil {
					t.Fatalf("ParseConfig() = %#v, %v; want nil and error containing %q", got, err, tt.err)
				}
				if strings.Contains(err.Error(), "do-not-disclose") {
					t.Fatal("error reproduced rejected configuration content")
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseConfig() = %#v, %v; want %#v", got, err, tt.want)
			}
		})
	}
}

func TestConfig_LoadConfig_ControlsFileAccess(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp.json")
	raw := fmt.Sprintf(`{"version":1,"servers":[{"name":"rea_lab","url":"https://rea.example.invalid/mcp","token_file":%q}]}`, filepath.Join(dir, "missing-token"))
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	invalid := filepath.Join(dir, "invalid.json")
	if err := os.WriteFile(invalid, []byte(`{"token":"do-not-disclose"}`), 0600); err != nil {
		t.Fatal(err)
	}
	oversized := filepath.Join(dir, "oversized.json")
	if err := os.WriteFile(oversized, []byte(raw+strings.Repeat(" ", 1048576)), 0600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		enabled bool
		path    string
		want    bool
		err     string
	}{
		{name: "disabled ignores missing path", path: filepath.Join(dir, "missing.json")},
		{name: "disabled ignores invalid document", path: invalid},
		{name: "disabled ignores empty path"},
		{name: "enabled reads metadata without requiring credentials", enabled: true, path: path, want: true},
		{name: "enabled requires absolute path", enabled: true, path: "mcp.json", err: "must be absolute"},
		{name: "enabled requires a path", enabled: true, err: "must be absolute"},
		{name: "enabled refuses directory", enabled: true, path: dir, err: "must be a regular file"},
		{name: "enabled validates document", enabled: true, path: invalid, err: "unknown field"},
		{name: "enabled bounds file read", enabled: true, path: oversized, err: "exceeds 1048576 bytes"},
		{name: "enabled reports missing file", enabled: true, path: filepath.Join(dir, "missing.json"), err: "inspect MCP configuration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LoadConfig(tt.enabled, tt.path)
			if tt.err != "" {
				if got != nil || err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("LoadConfig() = %#v, %v; want nil and error containing %q", got, err, tt.err)
				}
				if tt.name == "enabled reports missing file" && !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("missing file error lost its cause: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !tt.want {
				if got != nil {
					t.Fatalf("disabled LoadConfig() = %#v; want nil", got)
				}
				return
			}
			if got == nil || len(got.Servers) != 1 || got.Servers[0].Name != "rea_lab" || got.Servers[0].CallTimeout != 60*time.Second {
				t.Fatalf("LoadConfig() returned incorrect metadata: %#v", got)
			}
		})
	}
}
