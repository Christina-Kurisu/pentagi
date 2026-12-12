package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"urca/internal/adapters/rea"
	"urca/internal/adapters/sqlite"
	"urca/internal/fileanalysis"
	"urca/internal/platform"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "urcafile: startup_or_service_failed")
		os.Exit(1)
	}
}
func run() error {
	state := flag.String("state", "", "new private file-analysis state directory")
	configFile := flag.String("config", "", "private selected provider/artifact configuration")
	tokenFile := flag.String("token-file", "", "private control-host bearer credential file")
	listen := flag.String("listen", "127.0.0.1:18750", "control-host loopback MCP address")
	flag.Parse()
	if *state == "" || *configFile == "" || *tokenFile == "" {
		return fmt.Errorf("configuration_required")
	}
	host, _, e := net.SplitHostPort(*listen)
	if e != nil || host != "127.0.0.1" {
		return fmt.Errorf("loopback_required")
	}
	syscall.Umask(0077)
	raw, e := rea.PrivateFile(*configFile)
	if e != nil {
		return e
	}
	config, e := fileanalysis.ParseConfig(raw)
	if e != nil {
		return e
	}
	token, e := rea.PrivateFile(*tokenFile)
	if e != nil {
		return e
	}
	store, e := sqlite.Open(*state)
	if e != nil {
		return e
	}
	defer store.Close()
	provider, e := fileanalysis.NewREA(config)
	if e != nil {
		return e
	}
	app, e := fileanalysis.New(store, provider, config)
	if e != nil {
		return e
	}
	defer app.Close()
	handler, e := fileanalysis.Handler(app, strings.TrimSpace(string(token)))
	if e != nil {
		return e
	}
	listener, e := net.Listen("tcp", *listen)
	if e != nil {
		return e
	}
	defer listener.Close()
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 8192}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.Serve(platform.BoundedListener(listener)) }()
	select {
	case <-ctx.Done():
	case e = <-done:
	}
	deadline, cancel := context.WithTimeout(context.Background(), 26*time.Second)
	defer cancel()
	_ = server.Shutdown(deadline)
	if e != nil && e != http.ErrServerClosed {
		return e
	}
	return nil
}
