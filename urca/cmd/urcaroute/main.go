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

	"urca/internal/adapters/gateway"
	mcpadapter "urca/internal/adapters/mcp"
	"urca/internal/adapters/providers"
	"urca/internal/adapters/sqlite"
	"urca/internal/application"
	"urca/internal/platform"
	"urca/internal/ports"
)

func main() {
	if run() != nil {
		fmt.Fprintln(os.Stderr, "urcaroute: startup_or_service_failed")
		os.Exit(1)
	}
}

func run() error {
	state := flag.String("state", "", "private state directory")
	installation := flag.String("installation", "", "installation reference")
	edge := flag.String("listen", "127.0.0.1:18740", "original-wire MCP ingress")
	domain := flag.String("domain", "127.0.0.1:18741", "private domain MCP address")
	upstream := flag.String("gateway", "http://127.0.0.1:18742/mcp", "private pinned gateway route")
	flag.Parse()
	if *state == "" || *installation == "" || *edge == *domain {
		return fmt.Errorf("configuration_required")
	}
	for _, address := range []string{*edge, *domain} {
		host, _, e := net.SplitHostPort(address)
		if e != nil || host != "127.0.0.1" {
			return fmt.Errorf("loopback_required")
		}
	}
	if *upstream == "http://"+*edge+"/mcp" || *upstream == "http://"+*domain+"/mcp" {
		return fmt.Errorf("recursive_route")
	}
	syscall.Umask(0077)
	store, e := sqlite.Open(*state)
	if e != nil {
		return e
	}
	defer store.Close()
	schemas, e := platform.NewSchemas()
	if e != nil || schemas.Valid("common", "DomainRef", *installation) != nil {
		return fmt.Errorf("installation_invalid")
	}
	app, e := application.New(store, schemas, map[string]ports.Provider{"fixture-a": &providers.Fixture{Kind: "fixture-a"}, "fixture-b": &providers.Fixture{Kind: "fixture-b"}}, *installation)
	if e != nil {
		return e
	}
	defer app.Close()
	app.Signature = platform.VerifySignature
	ingress, e := gateway.New(app, *upstream)
	if e != nil {
		return e
	}
	management, socket, e := platform.Management(app, *state)
	if e != nil {
		return e
	}
	defer socket.Close()
	servers := []*http.Server{management}
	listeners := []net.Listener{socket}
	defer func() {
		for _, listener := range listeners {
			listener.Close()
		}
	}()
	for _, entry := range []struct {
		address string
		handler http.Handler
	}{{*domain, mcpadapter.New(app)}, {*edge, ingress}} {
		listener, e := net.Listen("tcp", entry.address)
		if e != nil {
			return e
		}
		listeners = append(listeners, platform.BoundedListener(listener))
		servers = append(servers, &http.Server{Handler: entry.handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 11 * time.Second, IdleTimeout: time.Second, MaxHeaderBytes: 8192})
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failures := make(chan error, len(servers))
	for i := range servers {
		go func(i int) { failures <- servers[i].Serve(listeners[i]) }(i)
	}
	select {
	case <-ctx.Done():
	case e = <-failures:
	}
	deadline, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	for _, server := range servers {
		_ = server.Shutdown(deadline)
	}
	if e != nil && e != http.ErrServerClosed {
		return e
	}
	return nil
}
