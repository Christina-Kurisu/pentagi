package main

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"urca/internal/domain"
)

func TestMain_Run_RejectsDifferentConfiguredNativeScopesBeforeStartup(t *testing.T) {
	previousFlags, previousArgs := flag.CommandLine, os.Args
	mask := syscall.Umask(0077)
	defer func() { flag.CommandLine, os.Args = previousFlags, previousArgs; syscall.Umask(mask) }()
	for _, mode := range []string{"endpoint", "pid", "space", "context", "wrong kind", "missing contributor"} {
		t.Run(mode, func(t *testing.T) {
			context := domain.Object{"project_ref": "project-a", "target_ref": "target-a", "execution_context_ref": "execution-a", "research_session_ref": "session-a", "provider_binding_ref": "binding-a", "context_revision": "3", "binding_revision": "2"}
			inside := domain.Object{"endpoint": "http://127.0.0.1:9094/", "expected_pid": "4242", "address_space_ref": "space-a", "context": context}
			outside := domain.Object{"native_endpoint": "http://127.0.0.1:9094/", "expected_pid": "4242", "address_space_ref": "space-a", "context": domain.Copy(context)}
			mixed := domain.Object{"ref": "mixed-a", "internal": "component-a", "external": "rea-a"}
			switch mode {
			case "endpoint":
				outside["native_endpoint"] = "http://127.0.0.1:9095/"
			case "pid":
				outside["expected_pid"] = "4243"
			case "space":
				outside["address_space_ref"] = "space-b"
			case "context":
				domain.Map(outside, "context")["research_session_ref"] = "session-b"
			case "wrong kind":
				mixed["internal"] = "rea-a"
			case "missing contributor":
				mixed["external"] = "missing"
			}
			selected := domain.Object{"version": 1, "components": []any{domain.Object{"ref": "component-a", "config": inside}}, "external": []any{domain.Object{"ref": "rea-a", "config": outside}}, "compositions": []any{mixed}}
			root := t.TempDir()
			path := filepath.Join(root, "providers.json")
			if e := os.WriteFile(path, domain.JSON(selected), 0600); e != nil {
				t.Fatal(e)
			}
			flag.CommandLine = flag.NewFlagSet("scope-check", flag.ContinueOnError)
			os.Args = []string{"urcaextend", "--providers", path, "--state", filepath.Join(root, "state"), "--installation", "installation-a"}
			if e := run(); e == nil || e.Error() != "composition_configured_scope_mismatch" {
				t.Fatalf("configured native mismatch reached startup: %v", e)
			}
		})
	}
}

func TestMain_CanonicalEntry_SharedQuarantineSurvivesAliasesCancellationAndRestart(t *testing.T) {
	f := setup(t)
	f.inside.block = make(chan struct{})
	f.inside.entered = make(chan struct{}, 1)
	a, b := f.client(t, f.claims), f.client(t, f.other)
	op, error := call(t, a, "runtime_status_observe", request(t, f.claims, "unknown-a"))
	if error {
		t.Fatal(op)
	}
	select {
	case <-f.inside.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("internal contributor never dispatched")
	}
	denied, error := call(t, b, "runtime_status_observe", request(t, f.other, "busy-b"))
	if !error || denied["code"] != "resource_busy" || f.outside.calls.Load() != 0 {
		t.Fatal("shared alias bypassed busy group")
	}
	cancelled, error := call(t, a, "operation_cancel", domain.Object{"context": domain.Object{"project_ref": "project-a"}, "operation_ref": op["operation_ref"]})
	if error || cancelled["cancel_requested"] != true {
		t.Fatal("cancel request lost")
	}
	denied, error = call(t, b, "runtime_status_observe", request(t, f.other, "busy-after-cancel"))
	if !error || denied["code"] != "resource_busy" {
		t.Fatal("cancel prematurely released shared resource")
	}
	close(f.inside.block)
	done := terminal(t, a, "unknown-a")
	if domain.Map(done, "outcomes")["execution"] != "unknown" || done["quarantined"] != true {
		t.Fatal("uncertain contributor promoted")
	}
	denied, error = call(t, b, "runtime_status_observe", request(t, f.other, "quarantined-b"))
	if !error || denied["code"] != "resource_quarantined" {
		t.Fatal("new key bypassed quarantine")
	}
	f.close()
	f.store.Close()
	f.inside = &nativePeer{}
	f.outside = &nativePeer{}
	f.open(t)
	a, b = f.client(t, f.claims), f.client(t, f.other)
	known, error := call(t, a, "runtime_status_observe", request(t, f.claims, "unknown-a"))
	if error || known["operation_ref"] != done["operation_ref"] || domain.Map(known, "outcomes")["execution"] != "unknown" {
		t.Fatal("restart did not preserve known operation")
	}
	denied, error = call(t, b, "runtime_status_observe", request(t, f.other, "restart-new-key"))
	if !error || denied["code"] != "resource_quarantined" || f.inside.calls.Load() != 0 || f.outside.calls.Load() != 0 {
		t.Fatal("restart reobserved quarantined resource")
	}
}
func TestMain_CanonicalEntry_PendingCancelAndChangedAuthorityDoNotDispatch(t *testing.T) {
	for _, mode := range []string{"cancel", "context", "effect rights"} {
		t.Run(mode, func(t *testing.T) {
			f := setup(t)
			entered := make(chan struct{}, 1)
			release := make(chan struct{})
			f.app.BeforeFence = func(ctx context.Context, ref string) {
				entered <- struct{}{}
				select {
				case <-ctx.Done():
				case <-release:
				}
			}
			claims := domain.Copy(f.claims)
			if mode == "effect rights" {
				domain.Map(domain.Map(claims, "scope"), "effects")["read_retained_evidence"] = false
			}
			client := f.client(t, claims)
			op, error := call(t, client, "runtime_status_observe", request(t, claims, "pending-a"))
			if mode == "effect rights" {
				if !error || op["code"] != "not_authorized" || f.inside.calls.Load() != 0 {
					t.Fatal("aggregate effect rights bypassed")
				}
				close(release)
				return
			}
			if error {
				t.Fatal(op)
			}
			select {
			case <-entered:
			case <-time.After(2 * time.Second):
				t.Fatal("pre-fence hold not reached")
			}
			if mode == "cancel" {
				_, error = call(t, client, "operation_cancel", domain.Object{"context": domain.Object{"project_ref": "project-a"}, "operation_ref": op["operation_ref"]})
				if error {
					t.Fatal("cancel failed")
				}
			} else {
				session := domain.Copy(domain.Map(domain.Map(domain.Map(load(t, "v0/fixtures/context-registry.json"), "baseline"), "registry"), "sessions")["session-a"].(domain.Object))
				session["context_revision"] = "4"
				f.manage(t, "put_research_session", "3", session)
			}
			close(release)
			done := terminal(t, client, "pending-a")
			if domain.Map(done, "outcomes")["execution"] != "not_started" || f.inside.calls.Load() != 0 || f.outside.calls.Load() != 0 {
				t.Fatal("cancelled/stale composition dispatched")
			}
		})
	}
}
