package application_test

// Platform composition imports application, so these tests use its public port.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"urca/internal/adapters/providers"
	"urca/internal/adapters/sqlite"
	"urca/internal/application"
	"urca/internal/domain"
	"urca/internal/ports"
)

func TestApp_New_KilledProcessRecoveryWithoutReplay(t *testing.T) {
	for _, mode := range []string{"pending", "fenced"} {
		t.Run(mode, func(t *testing.T) {
			f := setup(t)
			token := f.token(t, f.Claims)
			request := f.request(t, "runtime_status_observe", "crash-key")
			f.A.Close()
			if e := f.Store.Close(); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(f.Dir, "test-token"), []byte(token), 0600); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(f.Dir, "test-request"), domain.JSON(request), 0600); e != nil {
				t.Fatal(e)
			}
			command := exec.Command(os.Args[0])
			command.Env = append(os.Environ(), "URCA_U2_CHILD="+mode, "URCA_U2_STATE="+f.Dir)
			command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if e := command.Start(); e != nil {
				t.Fatal(e)
			}
			done := make(chan error, 1)
			go func() { done <- command.Wait() }()
			stopped := false
			stop := func() {
				if stopped {
					return
				}
				_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
				select {
				case <-done:
					stopped = true
				case <-time.After(5 * time.Second):
					t.Error("owned child failed to stop")
				}
			}
			t.Cleanup(stop)
			timer := time.NewTimer(10 * time.Second)
			defer timer.Stop()
			for {
				b, e := os.ReadFile(filepath.Join(f.Dir, "boundary"))
				if e == nil && string(b) == mode {
					break
				}
				select {
				case e := <-done:
					stopped = true
					t.Fatalf("child exited before boundary: %v", e)
				case <-timer.C:
					t.Fatal("child boundary timed out")
				case <-time.After(5 * time.Millisecond):
				}
			}
			stop()
			store, e := sqlite.Open(f.Dir)
			if e != nil {
				t.Fatal(e)
			}
			provider := &providers.Fixture{Kind: "fixture-a"}
			app, e := application.New(store, f.Schemas, map[string]ports.Provider{"fixture-a": provider}, "installation-a")
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { app.Close(); store.Close() })
			op, e := app.Get(context.Background(), f.P, domain.Object{"context": domain.Object{"project_ref": "project-a"}, "selector": domain.Object{"client_operation_key": "crash-key"}}, false)
			if e != nil {
				t.Fatal(e)
			}
			execution := "not_started"
			if mode == "fenced" {
				execution = "unknown"
				if domain.Map(op, "outcomes")["retention"] != "failed" || op["known_effects"] != "unknown" || op["evidence_ref"] != nil {
					t.Fatal("uncertain recovery", op)
				}
			}
			if op["phase"] != "terminal" || domain.Map(op, "outcomes")["execution"] != execution {
				t.Fatal(op)
			}
			if _, e = app.Submit(context.Background(), f.P, request); e != nil {
				t.Fatal(e)
			}
			if provider.Calls.Load() != 0 {
				t.Fatal("restart replayed provider")
			}
			count, _ := os.ReadFile(filepath.Join(f.Dir, "count"))
			expected := ""
			if mode == "fenced" {
				expected = "effect\n"
				request["client_operation_key"] = "new-crash-key"
				if _, e = app.Submit(context.Background(), f.P, request); e == nil || e.Error() != "resource_quarantined" {
					t.Fatal(e)
				}
			}
			if string(count) != expected {
				t.Fatalf("external effect count changed: %q", count)
			}
		})
	}
}

func TestApp_New_RejectsMalformedRetainedOperation(t *testing.T) {
	f := setup(t)
	f.A.Close()
	if e := f.Store.Update(context.Background(), func(tx ports.Tx) error { return tx.Put("operation", "malformed", domain.Object{"phase": "terminal"}) }); e != nil {
		t.Fatal(e)
	}
	created, e := application.New(f.Store, f.Schemas, map[string]ports.Provider{"fixture-a": f.One}, "installation-a")
	if created != nil {
		created.Close()
	}
	if e == nil || e.Error() != "stored_operation_invalid" {
		t.Fatal(e)
	}
}
