package component

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"urca/internal/adapters/rea"
	"urca/internal/domain"
	"urca/internal/ports"
)

type Config struct {
	Version        int           `json:"version"`
	Profile        string        `json:"profile"`
	Acknowledge    bool          `json:"acknowledge_plaintext_lab"`
	Endpoint       string        `json:"endpoint"`
	CredentialFile string        `json:"credential_file"`
	ExpectedPID    string        `json:"expected_pid"`
	RuntimeRoot    string        `json:"runtime_root"`
	Context        domain.Object `json:"context"`
	Node           string        `json:"node"`
	Worker         string        `json:"worker"`
	Diagnostics    string        `json:"diagnostics"`
	AddressSpace   string        `json:"address_space_ref"`
}
type Adapter struct {
	credentialDigest string
	source           *sourceProfile
	mu               sync.Mutex
	config           Config
	cmd              *exec.Cmd
	input            io.WriteCloser
	lines            chan []byte
	done             chan error
	sealed           bool
	closed           bool
}

func New(ctx context.Context, c Config) (*Adapter, error) {
	if len(c.Context) != 7 || c.Version != 1 || c.Profile != "urca-rea-component-v1" || !c.Acknowledge || !filepath.IsAbs(c.Node) || !filepath.IsAbs(c.Worker) || !filepath.IsAbs(c.RuntimeRoot) || !filepath.IsAbs(c.Diagnostics) {
		return nil, fmt.Errorf("component_profile_invalid")
	}
	if e := os.MkdirAll(c.Diagnostics, 0700); e != nil {
		return nil, e
	}
	info, e := os.Lstat(c.Diagnostics)
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, fmt.Errorf("component_private_state_required")
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Getuid()) {
		return nil, fmt.Errorf("component_private_state_required")
	}
	c.Context = domain.Copy(c.Context)
	source, e := verifySource(ctx, c)
	if e != nil {
		return nil, e
	}
	credential, e := rea.PrivateFile(c.CredentialFile)
	if e != nil {
		return nil, e
	}
	workerConfig := domain.Object{"version": 1, "profile": c.Profile, "acknowledge_plaintext_lab": true, "endpoint": c.Endpoint, "credential_file": c.CredentialFile, "expected_pid": c.ExpectedPID, "runtime_root": c.RuntimeRoot, "context": c.Context}
	path := filepath.Join(c.Diagnostics, "worker.json")
	if e = os.WriteFile(path, domain.JSON(workerConfig), 0600); e != nil {
		return nil, e
	}
	command := exec.Command(c.Node, c.Worker, "--config", path)
	command.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + c.Diagnostics, "LC_ALL=C.UTF-8"}
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Stderr = io.Discard
	input, e := command.StdinPipe()
	if e != nil {
		return nil, e
	}
	stdout, e := command.StdoutPipe()
	if e != nil {
		input.Close()
		return nil, e
	}
	a := &Adapter{credentialDigest: domain.Digest(credential), source: source, config: c, cmd: command, input: input, lines: make(chan []byte, 1), done: make(chan error, 1)}
	if e = command.Start(); e != nil {
		return nil, e
	}
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 4096), 1048577)
		for scanner.Scan() {
			line := append([]byte{}, scanner.Bytes()...)
			a.lines <- line
		}
		close(a.lines)
	}()
	go func() { a.done <- command.Wait() }()
	raw, e := a.read(ctx)
	if e != nil {
		a.Close()
		return nil, e
	}
	ready, e := domain.Decode(raw)
	if e != nil || ready["protocol"] != "urca-component-v1" || ready["ready"] != true || ready["component"] != "REA.DebuggerObservationService" || ready["version"] != "7.0.0" || ready["native_identity"] != "unverified" {
		a.Close()
		return nil, fmt.Errorf("component_handshake_failed")
	}
	return a, nil
}
func (a *Adapter) read(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case raw, ok := <-a.lines:
		if !ok {
			return nil, fmt.Errorf("component_disconnected")
		}
		return raw, nil
	}
}
func (a *Adapter) Qualification() ports.Qualification {
	return ports.Qualification{Reference: "qualification-rea-component-v1", Available: true, Status: true, Modules: true, Effects: domain.Object{"observe_target": true, "mutate_provider_state_possible": true, "write_research_records": true, "access_provider_transport": true, "read_retained_evidence": true}, NativeIdentity: domain.Object{"verification": "unverified", "artifact_sha256": nil, "address_space_ref": a.config.AddressSpace}}
}
func (a *Adapter) retain(request ports.Observation, raw []byte, execution, reason string) error {
	if len(raw) > 1048576 {
		raw = nil
	}
	record := domain.JSON(domain.Object{"format": "urca-component-uncertain-v1", "operation_ref": request.Operation, "attempt_ref": request.Attempt, "captured_context": request.Context, "execution": execution, "reason": reason, "reply_base64": base64.StdEncoding.EncodeToString(raw), "native_stop": "not_verified"})
	file, e := os.OpenFile(filepath.Join(a.config.Diagnostics, domain.Digest([]byte(request.Attempt))+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = file.Write(record)
	if e == nil {
		e = file.Sync()
	}
	returnError := file.Close()
	if e != nil {
		return e
	}
	return returnError
}
func (a *Adapter) Observe(ctx context.Context, request ports.Observation) (ports.Result, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	none := ports.Result{Execution: "not_started", Effects: "none"}
	if a.closed || a.sealed || !domain.Equal(request.Context, a.config.Context) {
		return none, fmt.Errorf("component_unavailable")
	}
	if request.Alias != "runtime_status_observe" && request.Alias != "runtime_modules_observe" {
		return none, fmt.Errorf("unsupported")
	}
	if ctx.Err() != nil {
		return none, ctx.Err()
	}
	if a.credentialDigest != "" {
		raw, e := rea.PrivateFile(a.config.CredentialFile)
		if e != nil || domain.Digest(raw) != a.credentialDigest {
			return none, fmt.Errorf("component_credential_changed")
		}
	}
	if a.source != nil {
		if _, e := verifySource(ctx, a.config); e != nil {
			return none, e
		}
	}
	body := domain.JSON(domain.Object{"protocol": "urca-component-v1", "id": request.Attempt, "alias": request.Alias, "context": request.Context})
	if len(body) > 16384 {
		return none, fmt.Errorf("component_request_budget")
	}
	raw := []byte{}
	completed := false
	fail := func(reason string) (ports.Result, error) {
		a.sealed = true
		execution := "unknown"
		if completed {
			execution = "completed"
		}
		if e := a.retain(request, raw, execution, reason); e != nil {
			return ports.Result{Execution: execution, Effects: "unknown"}, fmt.Errorf("component_diagnostic_retention_failed")
		}
		return ports.Result{Execution: execution, Effects: "unknown"}, fmt.Errorf("component_%s", reason)
	}
	if _, e := a.input.Write(append(body, '\n')); e != nil {
		return fail("write_unknown")
	}
	var e error
	raw, e = a.read(ctx)
	if e != nil {
		return fail("reply_unknown")
	}
	value, e := domain.Strict(raw, 1048576)
	reply, ok := value.(domain.Object)
	if e != nil || !ok || reply["protocol"] != "urca-component-v1" || reply["id"] != request.Attempt {
		return fail("protocol_invalid")
	}
	if reply["execution"] != "completed" {
		return fail("execution_unknown")
	}
	completed = true
	entries, ok := reply["records"].([]any)
	if !ok || len(entries) < 1 || len(entries) > 4 {
		return fail("sources_invalid")
	}
	records := []any{}
	seen := map[string]bool{}
	var parent domain.Object
	for i, entry := range entries {
		source, ok := entry.(string)
		if !ok {
			return fail("source_invalid")
		}
		decoded, e := domain.Strict([]byte(source), 262144)
		record, ok := decoded.(domain.Object)
		if e != nil || !ok || seen[domain.Text(record, "evidence_id")] {
			return fail("source_invalid")
		}
		id := domain.Text(record, "evidence_id")
		seen[id] = true
		if i == 0 {
			parent = record
			if id != reply["parent_evidence_id"] {
				return fail("source_reference_invalid")
			}
		} else {
			links, _ := parent["evidence_links"].([]any)
			if i > len(links) || links[i-1] != id || domain.Map(record, "parameters")["capture"] != domain.Map(parent, "parameters")["capture"] {
				return fail("source_reference_invalid")
			}
		}
		records = append(records, domain.Object{"evidence_id": id, "utf8_base64": base64.StdEncoding.EncodeToString([]byte(source)), "sha256": domain.Digest([]byte(source)), "bytes": len(source)})
	}
	links, ok := parent["evidence_links"].([]any)
	if !ok || len(links) != len(entries)-1 {
		return fail("source_closure_incomplete")
	}
	facts, e := rea.ComponentFacts(rea.Config{Context: a.config.Context, NativeEndpoint: a.config.Endpoint, ExpectedPID: a.config.ExpectedPID, AddressSpaceRef: a.config.AddressSpace}, request, parent)
	if e != nil {
		return fail("facts_invalid")
	}
	capsule := domain.JSON(domain.Object{"format": "urca-component-source-closure-v1", "component": "REA.DebuggerObservationService", "parent_evidence_id": parent["evidence_id"], "records": records, "source_closure": "complete", "representation": "exact_component_serialization_with_decoded_native_originals", "native_identity": "unverified", "native_stop": "not_verified"})
	if len(capsule) > 1048576 {
		return fail("capture_budget")
	}
	return ports.Result{Facts: facts, Raw: capsule, Execution: "completed", Effects: "occurred"}, nil
}
func (a *Adapter) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil
	}
	_ = a.input.Close()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	stage := 0
	lines := a.lines
	for {
		select {
		case raw, ok := <-lines:
			if !ok {
				lines = nil
				continue
			}
			if len(raw) > 0 {
				path := filepath.Join(a.config.Diagnostics, "late-"+domain.Digest(raw)+".json")
				f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				if e == nil {
					_, _ = f.Write(raw)
					_ = f.Sync()
					_ = f.Close()
				}
			}
		case e := <-a.done:
			a.closed = true
			if e != nil {
				return fmt.Errorf("component_worker_exit_failed")
			}
			return nil
		case <-timer.C:
			if stage == 0 {
				_ = syscall.Kill(-a.cmd.Process.Pid, syscall.SIGTERM)
			} else if stage == 1 {
				_ = syscall.Kill(-a.cmd.Process.Pid, syscall.SIGKILL)
			} else {
				return fmt.Errorf("component_cleanup_unverified")
			}
			stage++
			timer.Reset(time.Second)
		}
	}
}
