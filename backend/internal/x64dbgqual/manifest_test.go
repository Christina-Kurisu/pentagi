package x64dbgqual

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestManifest_Inspect_RejectsUnsafeOrAmbiguousDeclarationsAndRetainsPendingState(t *testing.T) {
	cases := []struct {
		name   string
		change func(map[string]any)
	}{
		{"version", func(m map[string]any) { m["version"] = 2 }},
		{"baseline", func(m map[string]any) { m["baseline"] = "latest" }},
		{"scope", func(m map[string]any) { m["scope"] = "arbitrary-target" }},
		{"mutation tool", func(m map[string]any) { m["requested_tools"] = []string{"GetDebugState", "ExecuteDebuggerCommand"} }},
		{"duplicate tool", func(m map[string]any) { m["requested_tools"] = []string{"ListModules", "ListModules"} }},
		{"raw credential", func(m map[string]any) { m["token"] = "SECRET_VALUE_57" }},
		{"caller readiness", func(m map[string]any) { m["native_identity"] = "verified" }},
		{"moving debugger", func(m map[string]any) { m["debugger"].(map[string]any)["build"] = "latest" }},
		{"wrong architecture", func(m map[string]any) { m["windows"].(map[string]any)["architecture"] = "x86" }},
		{"wrong plugin", func(m map[string]any) { m["plugin"].(map[string]any)["release"] = "v1.8" }},
		{"unprepared state", func(m map[string]any) { m["fixture"].(map[string]any)["expected_state"] = "running" }},
	}
	cases = append(cases, struct {
		name   string
		change func(map[string]any)
	}{"unreviewed plugin", func(m map[string]any) {
		m["plugin"].(map[string]any)["binary"] = map[string]any{"windows_path": `C:\lab\x64dbg-MCP-Server.dp64`, "sha256": strings.Repeat("a", 64), "bytes": 1061888}
	}})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := pendingManifest(t)
			tc.change(m)
			_, err := Inspect(context.Background(), manifestBytes(t, m), Inputs{})
			if !errors.Is(err, ErrManifest) {
				t.Fatalf("invalid declaration accepted: %v", err)
			}
		})
	}
	for _, raw := range []string{`{"version":1,"version":1}`, `{"Version":1}`, `{"version":1} {}`, `null`, strings.Repeat(" ", 65537), string([]byte{0xff})} {
		if _, err := Inspect(context.Background(), []byte(raw), Inputs{}); !errors.Is(err, ErrManifest) {
			t.Fatalf("invalid JSON accepted: %v", err)
		}
	}
	r, err := Inspect(context.Background(), manifestBytes(t, pendingManifest(t)), Inputs{})
	if !errors.Is(err, ErrBlocked) || r.Status != "blocked" || r.ManifestComplete || r.ArtifactsVerified || r.SourceVerified || r.Runtime != "not_probed" || r.NativeIdentity != "unverified" || r.Activation != "disabled" || len(r.Missing) != 11 {
		t.Fatalf("pending lab became ready: %+v %v", r, err)
	}
	valid := manifestBytes(t, pendingManifest(t))
	for _, ambiguous := range [][]byte{append([]byte(`{"version":1,`), valid[1:]...), []byte(strings.Replace(string(valid), `"version":1`, `"Version":1`, 1))} {
		if _, err := Inspect(context.Background(), ambiguous, Inputs{}); !errors.Is(err, ErrManifest) {
			t.Fatalf("ambiguous complete declaration accepted: %v", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Inspect(ctx, manifestBytes(t, pendingManifest(t)), Inputs{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled inspection: %v", err)
	}
}

func TestManifest_Inspect_RequiresLiteralProtectedEndpointsAndSeparateWindowsPaths(t *testing.T) {
	for _, tc := range []struct {
		hop, address string
		valid        bool
	}{
		{"northbound", "http://127.0.0.1:19094/mcp", true},
		{"northbound", "http://127.0.0.1:19094/", false},
		{"northbound", "http://127.0.0.1:19094/mcp/", false},
		{"downstream", "http://127.0.0.1:9094/", true},
		{"downstream", "http://127.0.0.1:9094/mcp", false},
	} {
		t.Run(tc.hop+tc.address, func(t *testing.T) {
			m := pendingManifest(t)
			m["topology"].(map[string]any)[tc.hop] = map[string]any{"url": tc.address, "credential_ref": "/private/token", "protection": "encrypted_tunnel", "protection_ref": "selected-tunnel"}
			_, err := Inspect(context.Background(), manifestBytes(t, m), Inputs{})
			if tc.valid {
				if !errors.Is(err, ErrBlocked) {
					t.Fatalf("valid hop path refused: %v", err)
				}
			} else if !errors.Is(err, ErrManifest) {
				t.Fatalf("wrong hop path accepted: %v", err)
			}
		})
	}

	for _, address := range []string{"http://192.168.1.2:9094/", "http://localhost:9094/", "http://user:SECRET_VALUE_57@127.0.0.1:9094/", "http://127.0.0.1:9094/sse", "http://127.0.0.1:9094/?", "http://127.0.0.1:99999/", "http://127.0.0.1:0/", "http://127.0.0.1:9094/#fragment"} {
		t.Run(address, func(t *testing.T) {
			m := pendingManifest(t)
			m["topology"].(map[string]any)["downstream"] = map[string]any{"url": address, "credential_ref": "/private/plugin-token", "protection": "encrypted_tunnel", "protection_ref": "ssh-guest"}
			if _, err := Inspect(context.Background(), manifestBytes(t, m), Inputs{}); !errors.Is(err, ErrManifest) {
				t.Fatalf("unsafe endpoint accepted: %v", err)
			}
		})
	}
	for _, path := range []string{`C:\lab\..\x64dbg.exe`, `\\guest\share\x64dbg.exe`, `C:\lab\x64dbg.exe:stream`, `C:\NUL\x64dbg.exe`, `/home/operator/x64dbg.exe`, `C:\lab\x64dbg.exe.`, `C:\lab\x32dbg.exe`} {
		t.Run(path, func(t *testing.T) {
			m := pendingManifest(t)
			m["debugger"].(map[string]any)["binary"] = binaryDeclaration(path, peFixture(false))
			if _, err := Inspect(context.Background(), manifestBytes(t, m), Inputs{}); !errors.Is(err, ErrManifest) {
				t.Fatalf("invalid Windows path accepted: %v", err)
			}
		})
	}
	for _, field := range []string{"protection", "credential_ref", "protection_ref"} {
		m := pendingManifest(t)
		e := map[string]any{"url": "http://127.0.0.1:9094/", "credential_ref": "/private/token", "protection": "encrypted_tunnel", "protection_ref": "ssh-guest"}
		e[field] = "not a reference"
		m["topology"].(map[string]any)["downstream"] = e
		if _, err := Inspect(context.Background(), manifestBytes(t, m), Inputs{}); !errors.Is(err, ErrManifest) {
			t.Fatalf("invalid %s accepted: %v", field, err)
		}
	}
	for _, value := range []string{"9223372036854775808", "0007", "0", "-1"} {
		m := pendingManifest(t)
		m["owner"] = map[string]any{"tenant_id": "lab", "user_id": value, "flow_id": "41", "generation": "1", "workspace_id": "workspace-a", "instance_id": "instance-a"}
		if _, err := Inspect(context.Background(), manifestBytes(t, m), Inputs{}); !errors.Is(err, ErrManifest) {
			t.Fatalf("invalid owner accepted: %v", err)
		}
	}
}
