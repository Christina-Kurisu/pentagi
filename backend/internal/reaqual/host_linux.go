package reaqual

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var ErrHost = errors.New("REA qualification host failed")

type Host struct {
	command  *exec.Cmd
	endpoint string
	done     chan struct{}
	mu       sync.Mutex
	waitErr  error
	closeMu  sync.Mutex
}

// StartHost owns only the launched process group. Qualify verifies source pins
// first; this process seam also supports isolated lifecycle regression fixtures.
func StartHost(ctx context.Context, node, root, home string) (*Host, error) {
	return startHost(ctx, node, root, home, nil)
}

// StartIntegratedHost selects a fixed operator file; no request can replace it.
func StartIntegratedHost(ctx context.Context, node, root, home, configuration string) (*Host, error) {
	if !filepath.IsAbs(configuration) {
		return nil, ErrHost
	}
	return startHost(ctx, node, root, home, []string{"REA_MCP_INTEGRATED_FILE=" + configuration})
}

func startHost(ctx context.Context, node, root, home string, environment []string) (*Host, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !filepath.IsAbs(node) || !filepath.IsAbs(root) || !filepath.IsAbs(home) {
		return nil, ErrHost
	}
	cmd := exec.Command(node, filepath.Join(root, "scripts", "rea.mjs"), "mcp", "--http", "--host", "127.0.0.1", "--port", "0")
	cmd.Dir = root
	cmd.Env = []string{"PATH=" + filepath.Dir(node) + ":/usr/bin:/bin", "HOME=" + home, "REA_MCP_TOOL_FAMILIES=session,artifact", "REA_MCP_OUTPUT_SCHEMA_PROFILE=off", "HOPPER_LAUNCHER_PATH=/rea-unconfigured-deep-provider/hopper", "NO_COLOR=1"}
	cmd.Env = append(cmd.Env, environment...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout = io.Discard
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, ErrHost
	}
	if err := cmd.Start(); err != nil {
		stderr.Close()
		return nil, ErrHost
	}
	h := &Host{command: cmd, done: make(chan struct{})}
	ready := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(io.LimitReader(stderr, 1048576))
		scanner.Buffer(make([]byte, 4096), 65536)
		for scanner.Scan() {
			var line struct {
				Message string `json:"msg"`
				URL     string `json:"url"`
			}
			if json.Unmarshal(scanner.Bytes(), &line) == nil && line.Message == "MCP transport listening" {
				select {
				case ready <- line.URL:
				default:
				}
			}
		}
	}()
	go func() {
		var status unix.Siginfo
		var err error
		for {
			err = unix.Waitid(unix.P_PID, cmd.Process.Pid, &status, unix.WEXITED|unix.WNOWAIT, nil)
			if !errors.Is(err, syscall.EINTR) {
				break
			}
		}
		h.mu.Lock()
		h.waitErr = err
		h.mu.Unlock()
		close(h.done)
	}()
	select {
	case raw := <-ready:
		u, err := url.Parse(raw)
		if err == nil {
			ip, parseErr := netip.ParseAddr(u.Hostname())
			if parseErr == nil && ip.IsLoopback() && u.Scheme == "http" && u.User == nil && u.Path == "/mcp" && u.RawQuery == "" && u.Fragment == "" && u.Port() != "" {
				h.endpoint = u.String()
				return h, nil
			}
		}
	case <-h.done:
	case <-ctx.Done():
	}
	cleanup, cancel := context.WithTimeout(context.Background(), hostCloseTimeout)
	defer cancel()
	_ = h.Close(cleanup)
	return nil, errors.Join(ErrHost, ctx.Err())
}

func (h *Host) Endpoint() string { return h.endpoint }
func (h *Host) Exited() bool     { h.mu.Lock(); defer h.mu.Unlock(); return h.command.ProcessState != nil }

// Close retains the exited leader until group cleanup, preventing PID reuse
// from redirecting a later cleanup signal. It does not attest native cancellation.
func (h *Host) Close(ctx context.Context) error {
	h.closeMu.Lock()
	defer h.closeMu.Unlock()
	if h.Exited() {
		return nil
	}
	h.mu.Lock()
	waitErr := h.waitErr
	h.mu.Unlock()
	if waitErr != nil {
		return ErrHost
	}
	_ = syscall.Kill(-h.command.Process.Pid, syscall.SIGTERM)
	var closeErr error
	select {
	case <-h.done:
	case <-ctx.Done():
		closeErr = ctx.Err()
		_ = syscall.Kill(-h.command.Process.Pid, syscall.SIGKILL)
		select {
		case <-h.done:
		case <-time.After(2 * time.Second):
			return errors.Join(ErrHost, closeErr)
		}
	}
	// waitid leaves the leader unreaped while any remaining owned group is ended.
	_ = syscall.Kill(-h.command.Process.Pid, syscall.SIGKILL)
	h.mu.Lock()
	_ = h.command.Wait()
	h.mu.Unlock()
	return closeErr
}
