package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"urca/internal/application"
	"urca/internal/domain"
)

type peerKey struct{}

func Management(a *application.App, directory string) (*http.Server, net.Listener, error) {
	path := filepath.Join(directory, "management.sock")
	a.OperatorUID = strconv.Itoa(os.Getuid())
	if info, e := os.Lstat(path); e == nil {
		owner, ok := info.Sys().(*syscall.Stat_t)
		if info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != 0600 || !ok || owner.Uid != uint32(os.Getuid()) {
			return nil, nil, fmt.Errorf("management_path_exists")
		}
		conn, e := net.DialTimeout("unix", path, 100*time.Millisecond)
		if e == nil {
			conn.Close()
			return nil, nil, fmt.Errorf("management_already_active")
		}
		if !errors.Is(e, syscall.ECONNREFUSED) && !errors.Is(e, syscall.ENOENT) {
			return nil, nil, fmt.Errorf("management_path_unavailable")
		}
		if e = os.Remove(path); e != nil {
			return nil, nil, e
		}
	} else if !os.IsNotExist(e) {
		return nil, nil, e
	}
	listener, e := net.Listen("unix", path)
	if e != nil {
		return nil, nil, e
	}
	if e = os.Chmod(path, 0600); e != nil {
		listener.Close()
		return nil, nil, e
	}
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 8192, ConnContext: func(ctx context.Context, conn net.Conn) context.Context {
		allowed := false
		if bounded, ok := conn.(*boundedConn); ok {
			conn = bounded.Conn
		}
		if c, ok := conn.(*net.UnixConn); ok {
			raw, e := c.SyscallConn()
			if e == nil {
				_ = raw.Control(func(fd uintptr) {
					cred, e := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
					allowed = e == nil && cred.Uid == uint32(os.Getuid())
				})
			}
		}
		return context.WithValue(ctx, peerKey{}, allowed)
	}}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection", "close")
		w.Header().Set("Content-Type", "application/json")
		if r.Context().Value(peerKey{}) != true {
			w.WriteHeader(403)
			_, _ = w.Write(domain.JSON(domain.Object{"protocol": "urca-management-v1", "request_ref": nil, "status": "refused", "code": "not_authorized"}))
			return
		}
		if r.Method != "POST" || r.URL.Path != "/v1/commands" || r.Header.Get("Content-Type") != "application/json" || r.ContentLength < 0 || r.ContentLength > 16384 || len(r.TransferEncoding) > 0 || r.Header.Get("Content-Encoding") != "" {
			w.WriteHeader(400)
			_, _ = w.Write(domain.JSON(domain.Object{"protocol": "urca-management-v1", "request_ref": nil, "status": "refused", "code": "invalid_request"}))
			return
		}
		b, e := io.ReadAll(io.LimitReader(r.Body, 16385))
		if e != nil || len(b) > 16384 {
			w.WriteHeader(400)
			_, _ = w.Write(domain.JSON(domain.Object{"protocol": "urca-management-v1", "request_ref": nil, "status": "refused", "code": "invalid_request"}))
			return
		}
		request, e := domain.Decode(b)
		if e != nil {
			w.WriteHeader(400)
			_, _ = w.Write(domain.JSON(domain.Object{"protocol": "urca-management-v1", "request_ref": nil, "status": "refused", "code": "invalid_request"}))
			return
		}
		result, e := a.Manage(r.Context(), request)
		if e != nil {
			code := "unavailable"
			switch e.Error() {
			case "invalid_request", "not_authorized", "revision_conflict", "unsupported_transition", "unavailable":
				code = e.Error()
			}
			ref := request["request_ref"]
			if a.Validator.Valid("common", "DomainRef", ref) != nil {
				ref = nil
			}
			result = domain.Object{"protocol": "urca-management-v1", "request_ref": ref, "status": "refused", "code": code}
		}
		body := domain.JSON(result)
		if len(body) > 65536 {
			w.WriteHeader(503)
			_, _ = w.Write(domain.JSON(domain.Object{"protocol": "urca-management-v1", "request_ref": nil, "status": "refused", "code": "unavailable"}))
			return
		}
		_, _ = w.Write(body)
	})
	return server, BoundedListener(listener), nil
}
