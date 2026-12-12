package x64dbgqual

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestArtifacts_Inspect_ChecksOneImmutablePESnapshotWithoutExecutingIt(t *testing.T) {
	for _, kind := range []string{"valid", "x86", "dll", "offset", "optional", "extent", "sections", "hash", "symlink", "fifo"} {
		t.Run(kind, func(t *testing.T) {
			data := peFixture(false)
			switch kind {
			case "x86":
				binary.LittleEndian.PutUint16(data[132:134], 0x14c)
			case "dll":
				binary.LittleEndian.PutUint16(data[150:152], 0x2002)
			case "offset":
				binary.LittleEndian.PutUint32(data[60:64], 0xffffffff)
			case "optional":
				binary.LittleEndian.PutUint16(data[152:154], 0x10b)
			case "extent":
				binary.LittleEndian.PutUint32(data[208:212], 0)
			case "sections":
				binary.LittleEndian.PutUint16(data[134:136], 65535)
			}
			m := pendingManifest(t)
			m["debugger"].(map[string]any)["binary"] = binaryDeclaration(`C:\lab\x64dbg.exe`, data)
			if kind == "hash" {
				data[len(data)-1] ^= 1
			}
			root := t.TempDir()
			target := filepath.Join(root, "x64dbg.exe")
			if kind == "fifo" {
				if err := syscall.Mkfifo(target, 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(target, data, 0600); err != nil {
					t.Fatal(err)
				}
				if kind == "symlink" {
					if err := os.Rename(target, filepath.Join(root, "actual")); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink("actual", target); err != nil {
						t.Fatal(err)
					}
				}
			}
			type outcome struct {
				r Report
				e error
			}
			done := make(chan outcome, 1)
			go func() {
				r, err := Inspect(context.Background(), manifestBytes(t, m), Inputs{ArtifactRoot: root})
				done <- outcome{r, err}
			}()
			select {
			case out := <-done:
				if kind == "valid" {
					if !errors.Is(out.e, ErrBlocked) || out.r.Artifacts[1].Status != "hash_and_pe_verified" {
						t.Fatalf("valid PE not checked: %+v %v", out.r, out.e)
					}
				} else if !errors.Is(out.e, ErrArtifacts) || out.r.Artifacts[1].Status == "hash_and_pe_verified" {
					t.Fatalf("invalid PE %s accepted: %+v %v", kind, out.r, out.e)
				}
				if out.r.Runtime != "not_probed" || out.r.Activation != "disabled" || out.r.NativeIdentity != "unverified" {
					t.Fatal("offline inspection activated a runtime")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("artifact inspection blocked on a non-regular file")
			}
		})
	}
}

func TestArtifacts_Inspect_VerifiesSelectedFilesWithoutClaimingRuntimeReadiness(t *testing.T) {
	source, plugin, fixture := os.Getenv("PENTAGI_X64DBG_SOURCE_ROOT"), os.Getenv("PENTAGI_X64DBG_PLUGIN_FILE"), os.Getenv("PENTAGI_X64DBG_FIXTURE_FILE")
	if source == "" || plugin == "" || fixture == "" {
		t.Skip("selected artifact tier requires source/plugin/fixture paths")
	}
	root := t.TempDir()
	pluginData, err := os.ReadFile(plugin)
	if err != nil {
		t.Fatal(err)
	}
	fixtureData, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	debuggerData := peFixture(false)
	for name, data := range map[string][]byte{"plugin.dp64": pluginData, "fixture.exe": fixtureData, "x64dbg.exe": debuggerData} {
		if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	m := pendingManifest(t)
	m["windows"].(map[string]any)["revision"] = 0
	m["plugin"].(map[string]any)["binary"] = binaryDeclaration(`C:\lab\x64dbg-MCP-Server.dp64`, pluginData)
	m["debugger"].(map[string]any)["binary"] = binaryDeclaration(`C:\lab\x64dbg.exe`, debuggerData)
	m["fixture"].(map[string]any)["binary"] = binaryDeclaration(`C:\lab\pentagi-rea-observe-x64.exe`, fixtureData)
	m["owner"] = map[string]any{"tenant_id": "lab", "user_id": "7", "flow_id": "41", "generation": "1", "workspace_id": "workspace-a", "instance_id": "instance-a"}
	m["topology"] = map[string]any{"guest_id": "guest-a", "guest_bind": "127.0.0.1", "northbound": map[string]any{"url": "http://127.0.0.1:8080/mcp", "credential_ref": "/private/SECRET_VALUE_57", "protection": "encrypted_tunnel", "protection_ref": "northbound-tunnel"}, "downstream": map[string]any{"url": "http://127.0.0.1:9094/", "credential_ref": "/private/plugin-token", "protection": "encrypted_tunnel", "protection_ref": "guest-tunnel"}}
	r, err := Inspect(context.Background(), manifestBytes(t, m), Inputs{SourceRoot: source, ArtifactRoot: root})
	if err != nil || r.Status != "offline_inputs_verified" || !r.ManifestComplete || !r.SourceVerified || !r.ArtifactsVerified || len(r.Missing) != 0 || r.Runtime != "not_probed" || r.NativeIdentity != "unverified" || r.Activation != "disabled" {
		t.Fatalf("offline agreement: %+v %v", r, err)
	}
	for _, incomplete := range []Inputs{{ArtifactRoot: root}, {SourceRoot: source}} {
		blocked, err := Inspect(context.Background(), manifestBytes(t, m), incomplete)
		if !errors.Is(err, ErrBlocked) || blocked.Status != "blocked" {
			t.Fatalf("incomplete offline verification accepted: %+v %v", blocked, err)
		}
	}
	encoded, _ := json.Marshal(r)
	if strings.Contains(string(encoded), "SECRET_VALUE_57") || strings.Contains(string(encoded), "http://") {
		t.Fatal("private manifest fields echoed")
	}
	if err := os.WriteFile(filepath.Join(root, "plugin.dp64"), debuggerData, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), manifestBytes(t, m), Inputs{SourceRoot: source, ArtifactRoot: root}); !errors.Is(err, ErrArtifacts) {
		t.Fatalf("changed selected plugin accepted: %v", err)
	}
}
