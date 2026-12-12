package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	mcpadapter "urca/internal/adapters/mcp"
	"urca/internal/adapters/providers"
	"urca/internal/adapters/sqlite"
	"urca/internal/application"
	"urca/internal/platform"
	"urca/internal/ports"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "urcad: startup_or_service_failed")
		os.Exit(1)
	}
}
func run() error {
	state := flag.String("state", "", "private state directory")
	installation := flag.String("installation", "", "installation reference")
	listen := flag.String("listen", "127.0.0.1:18740", "namespace-loopback MCP address")
	flag.Parse()
	if *state == "" || *installation == "" {
		return fmt.Errorf("configuration_required")
	}
	host, _, e := net.SplitHostPort(*listen)
	if e != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return fmt.Errorf("loopback_required")
	}
	syscall.Umask(0077)
	store, e := sqlite.Open(*state)
	if e != nil {
		return e
	}
	defer store.Close()
	schemas, e := platform.NewSchemas()
	if e != nil {
		return e
	}
	if schemas.Valid("common", "DomainRef", *installation) != nil {
		return fmt.Errorf("installation_invalid")
	}
	app, e := application.New(store, schemas, map[string]ports.Provider{"fixture-a": &providers.Fixture{Kind: "fixture-a"}, "fixture-b": &providers.Fixture{Kind: "fixture-b"}}, *installation)
	if e != nil {
		return e
	}
	defer app.Close()
	app.Signature = platform.VerifySignature
	management, socket, e := platform.Management(app, *state)
	if e != nil {
		return e
	}
	defer socket.Close()
	server := &http.Server{Addr: *listen, Handler: mcpadapter.New(app), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 8192}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errors := make(chan error, 2)
	go func() { errors <- management.Serve(socket) }()
	public, e := net.Listen("tcp", *listen)
	if e != nil {
		management.Close()
		return e
	}
	defer public.Close()
	go func() { errors <- server.Serve(platform.BoundedListener(public)) }()
	select {
	case <-ctx.Done():
	case e = <-errors:
		stop()
	}
	deadline, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	_ = server.Shutdown(deadline)
	_ = management.Shutdown(deadline)
	if e != nil && e != http.ErrServerClosed {
		return e
	}
	return nil
}
