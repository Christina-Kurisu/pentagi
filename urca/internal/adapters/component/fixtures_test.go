package component

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"urca/internal/domain"
	"urca/internal/ports"
)

func setup(t *testing.T, mode string, modules bool) (*Adapter, ports.Observation, string) {
	t.Helper()
	dir := t.TempDir()
	file := "status.json"
	alias := "runtime_status_observe"
	if modules {
		file = "modules.json"
		alias = "runtime_modules_observe"
	}
	path, e := filepath.Abs(filepath.Join("testdata", file))
	if e != nil {
		t.Fatal(e)
	}
	ledger := filepath.Join(dir, "ledger")
	command := exec.Command(os.Args[0])
	command.Env = []string{"GORACE=atexit_sleep_ms=0", "U6_COMPONENT_HELPER=1", "U6_COMPONENT_MODE=" + mode, "U6_COMPONENT_RECORDS=" + path, "U6_COMPONENT_LEDGER=" + ledger}
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	input, _ := command.StdinPipe()
	output, _ := command.StdoutPipe()
	a := &Adapter{config: Config{Context: domain.Object{"project_ref": "project-a", "target_ref": "target-a", "execution_context_ref": "execution-a", "research_session_ref": "session-a", "provider_binding_ref": "binding-a", "context_revision": "3", "binding_revision": "2"}, Diagnostics: dir, Endpoint: "http://127.0.0.1:9094/", ExpectedPID: "8480", AddressSpace: "space-a"}, cmd: command, input: input, lines: make(chan []byte, 1), done: make(chan error, 1)}
	if e = command.Start(); e != nil {
		t.Fatal(e)
	}
	go func() {
		s := bufio.NewScanner(output)
		s.Buffer(make([]byte, 4096), 1048577)
		for s.Scan() {
			a.lines <- append([]byte{}, s.Bytes()...)
		}
		close(a.lines)
	}()
	go func() { a.done <- command.Wait() }()
	if _, e = a.read(context.Background()); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := a.Close(); e != nil {
			t.Error(e)
		}
	})
	return a, ports.Observation{Context: domain.Copy(a.config.Context), Alias: alias, Operation: "operation-a", Attempt: "attempt-a", MaxItems: 128}, ledger
}
