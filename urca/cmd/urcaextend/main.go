package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"bytes"
	"encoding/json"
	"urca/internal/adapters/component"
	"urca/internal/adapters/composition"
	"urca/internal/adapters/gateway"
	mcpadapter "urca/internal/adapters/mcp"
	reaadapter "urca/internal/adapters/rea"
	"urca/internal/adapters/registration"
	"urca/internal/adapters/sqlite"
	"urca/internal/application"
	domainjson "urca/internal/domain"
	"urca/internal/platform"
	"urca/internal/ports"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "urcaextend:", e)
		os.Exit(1)
	}
}

func run() error {
	providerFile := flag.String("providers", "", "private extension provider configuration")
	state := flag.String("state", "", "private state directory")
	installation := flag.String("installation", "", "installation reference")
	edge := flag.String("listen", "127.0.0.1:19740", "original-wire MCP ingress")
	domain := flag.String("domain", "127.0.0.1:19741", "private domain MCP address")
	upstream := flag.String("gateway", "http://127.0.0.1:19742/mcp", "private pinned gateway route")
	hold := flag.String("fence-hold", "", "owned acceptance-only pre-fence hold file")
	flag.Parse()
	if *state == "" || *installation == "" || *providerFile == "" || *edge == *domain {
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
	raw, e := reaadapter.PrivateFile(*providerFile)
	if e != nil {
		return e
	}
	if _, e = domainjson.Decode(raw); e != nil {
		return e
	}
	var selected struct {
		Version    int `json:"version"`
		Components []struct {
			Ref    string           `json:"ref"`
			Config component.Config `json:"config"`
		} `json:"components"`
		External []struct {
			Ref    string            `json:"ref"`
			Config reaadapter.Config `json:"config"`
		} `json:"external"`
		Compositions []struct {
			Ref      string `json:"ref"`
			Internal string `json:"internal"`
			External string `json:"external"`
		} `json:"compositions"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(&selected); e != nil || selected.Version != 1 || len(selected.Components) < 1 || len(selected.Components)+len(selected.External)+len(selected.Compositions) > 8 {
		return fmt.Errorf("provider_selection_invalid")
	}
	reserved := map[string]bool{}
	reserve := func(ref string) error {
		if schemas.Valid("common", "DomainRef", ref) != nil || reserved[ref] {
			return fmt.Errorf("provider_identity_invalid")
		}
		reserved[ref] = true
		return nil
	}
	for _, row := range selected.Components {
		if e := reserve(row.Ref); e != nil {
			return e
		}
	}
	for _, row := range selected.External {
		if e := reserve(row.Ref); e != nil {
			return e
		}
	}
	for _, row := range selected.Compositions {
		if e := reserve(row.Ref); e != nil {
			return e
		}
	}
	componentScopes, externalScopes := map[string]domainjson.Object{}, map[string]domainjson.Object{}
	for _, row := range selected.Components {
		componentScopes[row.Ref] = domainjson.Object{"endpoint": row.Config.Endpoint, "pid": row.Config.ExpectedPID, "space": row.Config.AddressSpace, "context": row.Config.Context}
	}
	for _, row := range selected.External {
		externalScopes[row.Ref] = domainjson.Object{"endpoint": row.Config.NativeEndpoint, "pid": row.Config.ExpectedPID, "space": row.Config.AddressSpaceRef, "context": row.Config.Context}
	}
	for _, row := range selected.Compositions {
		inside, outside := componentScopes[row.Internal], externalScopes[row.External]
		if inside == nil || outside == nil || !domainjson.Equal(inside, outside) {
			return fmt.Errorf("composition_configured_scope_mismatch")
		}
	}
	providers := map[string]ports.Provider{}
	closers := []func() error{}
	defer func() {
		for i := len(closers) - 1; i >= 0; i-- {
			_ = closers[i]()
		}
	}()
	admit := func(ref string, p ports.Provider) error {
		if schemas.Valid("common", "DomainRef", ref) != nil || providers[ref] != nil {
			return fmt.Errorf("provider_identity_invalid")
		}
		providers[ref] = registration.New(ref, p)
		return nil
	}
	for _, row := range selected.Components {
		if schemas.Valid("context", "LiveContext", row.Config.Context) != nil {
			return fmt.Errorf("component_context_invalid")
		}
		row.Config.Diagnostics = filepath.Join(*state, "component-"+row.Ref)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		p, e := component.New(ctx, row.Config)
		cancel()
		if e != nil {
			return e
		}
		closers = append(closers, p.Close)
		if e = admit(row.Ref, p); e != nil {
			return e
		}
	}
	for _, row := range selected.External {
		if schemas.Valid("context", "LiveContext", row.Config.Context) != nil {
			return fmt.Errorf("rea_context_invalid")
		}
		row.Config.DiagnosticsDirectory = filepath.Join(*state, "external-"+row.Ref)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		p, e := reaadapter.New(ctx, row.Config)
		cancel()
		if e != nil {
			return e
		}
		closers = append(closers, p.Close)
		if e = admit(row.Ref, p); e != nil {
			return e
		}
	}
	for _, row := range selected.Compositions {
		p, e := composition.New(composition.Contributor{Name: row.Internal, Provider: providers[row.Internal]}, composition.Contributor{Name: row.External, Provider: providers[row.External]}, filepath.Join(*state, "composition-"+row.Ref), schemas)
		if e != nil {
			return e
		}
		if e = admit(row.Ref, p); e != nil {
			return e
		}
	}
	app, e := application.New(store, schemas, providers, *installation)
	if e != nil {
		return e
	}
	defer app.Close()
	app.Signature = platform.VerifySignature
	if *hold != "" {
		if filepath.Dir(*hold) != *state {
			return fmt.Errorf("hold_path_invalid")
		}
		app.BeforeFence = func(ctx context.Context, ref string) {
			_ = os.WriteFile(filepath.Join(*state, "fence-waiting"), []byte(ref), 0600)
			for {
				if _, e := os.Lstat(*hold); os.IsNotExist(e) {
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(10 * time.Millisecond):
				}
			}
		}
	}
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
