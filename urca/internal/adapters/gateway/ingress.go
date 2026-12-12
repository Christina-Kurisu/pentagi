package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"urca/contracts"
	"urca/internal/application"
	"urca/internal/domain"
	"urca/internal/ports"
)

type session struct {
	owner string
	until time.Time
}

type Ingress struct {
	app      *application.App
	endpoint string
	client   *http.Client
	tools    map[string]domain.Object
	mu       sync.Mutex
	sessions map[string]session
	slots    chan struct{}
}

func New(app *application.App, endpoint string) (*Ingress, error) {
	u, e := url.Parse(endpoint)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/mcp" || u.RawQuery != "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("gateway_endpoint_invalid")
	}
	t := &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 10 * time.Second, MaxResponseHeaderBytes: 8192}
	g := &Ingress{app: app, endpoint: endpoint, client: &http.Client{Transport: t, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, tools: map[string]domain.Object{}, sessions: map[string]session{}, slots: make(chan struct{}, 16)}
	b, e := contracts.Files.ReadFile("v0/catalog-u2.json")
	if e != nil {
		return nil, e
	}
	catalog, e := domain.Decode(b)
	if e != nil {
		return nil, e
	}
	for _, row := range catalog["capabilities"].([]any) {
		meta := domain.Copy(row.(domain.Object))
		alias := domain.Text(meta, "alias")
		raw, e := contracts.Files.ReadFile("v0/compiled/" + domain.Text(meta, "compiled_file"))
		if e != nil {
			return nil, e
		}
		input, e := domain.Decode(raw)
		if e != nil {
			return nil, e
		}
		input["type"] = "object"
		meta["input_projection_sha256"] = domain.Digest(domain.JSON(input))
		meta["profile_id"] = "urca-u2-first-representation-v1"
		g.tools[alias] = domain.Object{"name": alias, "inputSchema": input, "_meta": domain.Object{"urca": meta}}
	}
	return g, nil
}

func (g *Ingress) authenticate(ctx context.Context, token string) (application.Principal, error) {
	var p application.Principal
	e := g.app.Store.Update(ctx, func(tx ports.Tx) error {
		var e error
		p, e = g.app.Authenticate(tx, token)
		return e
	})
	return p, e
}

func owner(p application.Principal) string {
	c := p.Claims
	return domain.Digest(domain.JSON(domain.Object{"iss": c["iss"], "sub": c["sub"], "principal_revision": c["principal_revision"], "grant_ref": c["grant_ref"], "grant_revision": c["grant_revision"], "scope": c["scope"]}))
}

func (g *Ingress) session(id, origin string, create bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	for key, value := range g.sessions {
		if !now.Before(value.until) {
			delete(g.sessions, key)
		}
	}
	key := domain.Digest([]byte(id))
	if !create {
		value, ok := g.sessions[key]
		return ok && value.owner == origin
	}
	if id == "" || len(id) > 4096 || len(g.sessions) >= 256 {
		return false
	}
	if value, ok := g.sessions[key]; ok && value.owner != origin {
		return false
	}
	g.sessions[key] = session{owner: origin, until: now.Add(time.Minute)}
	return true
}

func (g *Ingress) remove(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.sessions, domain.Digest([]byte(id)))
}

func refuse(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_, _ = w.Write(domain.JSON(domain.Object{"error": code, "retryable": false}))
}

func (g *Ingress) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, max-age=0, no-store")
	w.Header().Set("Connection", "close")
	r.Close = true
	if r.URL.Path != "/mcp" || r.URL.RawQuery != "" || r.URL.IsAbs() || (r.Method != "POST" && r.Method != "DELETE") {
		refuse(w, 405, "unsupported")
		return
	}
	if r.Method == "DELETE" && (r.ContentLength > 0 || len(r.TransferEncoding) > 0) {
		refuse(w, 400, "invalid_request")
		return
	}
	select {
	case g.slots <- struct{}{}:
		defer func() { <-g.slots }()
	default:
		refuse(w, 429, "unavailable")
		return
	}
	if len(r.Header.Values("Authorization")) != 1 || len(r.Header.Values("Mcp-Session-Id")) > 1 || len(r.Header.Values("Mcp-Protocol-Version")) > 1 || r.Header.Get("Content-Encoding") != "" || r.Header.Get("Last-Event-ID") != "" {
		refuse(w, 400, "invalid_request")
		return
	}
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		refuse(w, 401, "not_authorized")
		return
	}
	token := strings.TrimPrefix(auth, "Bearer ")
	p, e := g.authenticate(r.Context(), token)
	if e != nil {
		refuse(w, 401, "not_authorized")
		return
	}
	var request domain.Object
	raw := []byte{}
	method := ""
	if r.Method == "POST" {
		if r.Header.Get("Content-Type") != "application/json" {
			refuse(w, 415, "invalid_request")
			return
		}
		raw, e = io.ReadAll(io.LimitReader(r.Body, 16385))
		if e != nil || len(raw) > 16384 {
			refuse(w, 413, "invalid_request")
			return
		}
		request, e = domain.Decode(raw)
		if e != nil {
			refuse(w, 400, "invalid_request")
			return
		}
		for key := range request {
			if key != "jsonrpc" && key != "id" && key != "method" && key != "params" {
				refuse(w, 400, "invalid_request")
				return
			}
		}
		method = domain.Text(request, "method")
		params := domain.Map(request, "params")
		if request["jsonrpc"] != "2.0" {
			refuse(w, 400, "invalid_request")
			return
		}
		switch method {
		case "initialize":
			if params["protocolVersion"] != "2025-11-25" || len(domain.Map(params, "capabilities")) != 0 {
				refuse(w, 400, "unsupported")
				return
			}
		case "tools/call":
			if g.tools[domain.Text(params, "name")] == nil {
				refuse(w, 403, "unsupported")
				return
			}
		case "tools/list", "ping", "notifications/initialized", "notifications/cancelled":
		default:
			refuse(w, 405, "unsupported")
			return
		}
	}
	id := r.Header.Get("Mcp-Session-Id")
	if method == "initialize" {
		if id != "" {
			refuse(w, 400, "invalid_request")
			return
		}
	} else if !g.session(id, owner(p), false) || r.Header.Get("Mcp-Protocol-Version") != "2025-11-25" {
		refuse(w, 409, "session_not_accessible")
		return
	}
	upstream, e := http.NewRequestWithContext(r.Context(), r.Method, g.endpoint, bytes.NewReader(raw))
	if e != nil {
		refuse(w, 503, "unavailable")
		return
	}
	upstream.Header.Set("Authorization", auth)
	upstream.Header.Set("Accept", "application/json, text/event-stream")
	upstream.Header.Set("Content-Type", "application/json")
	upstream.Header.Set("Mcp-Protocol-Version", "2025-11-25")
	if id != "" {
		upstream.Header.Set("Mcp-Session-Id", id)
	}
	response, e := g.client.Do(upstream)
	if e != nil {
		refuse(w, 503, "gateway_unavailable")
		return
	}
	defer response.Body.Close()
	body, e := io.ReadAll(io.LimitReader(response.Body, 65537))
	if e != nil || len(body) > 65536 || response.Header.Get("Content-Encoding") != "" {
		refuse(w, 503, "gateway_response_invalid")
		return
	}
	if _, e = g.authenticate(r.Context(), token); e != nil {
		refuse(w, 401, "not_authorized")
		return
	}
	if response.StatusCode == 404 {
		g.remove(id)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		refuse(w, 503, "gateway_unavailable")
		return
	}
	if len(body) == 0 && request["id"] != nil {
		refuse(w, 503, "gateway_response_invalid")
		return
	}
	if len(body) != 0 {
		value, e := envelope(body, response.Header.Get("Content-Type"))
		if e != nil || !domain.Equal(value["id"], request["id"]) {
			refuse(w, 503, "gateway_response_invalid")
			return
		}
		if value["error"] == nil {
			switch method {
			case "initialize":
				result := domain.Map(value, "result")
				if result["protocolVersion"] != "2025-11-25" {
					refuse(w, 503, "gateway_response_invalid")
					return
				}
				result["capabilities"] = domain.Object{"tools": domain.Object{}}
			case "tools/list":
				if e = g.catalog(r.Context(), p, domain.Map(value, "result")); e != nil {
					refuse(w, 503, "catalog_not_approved")
					return
				}
			}
		}
		body = domain.JSON(value)
		if len(body) > 65536 {
			refuse(w, 503, "gateway_response_invalid")
			return
		}
	}
	if method == "initialize" {
		newID := response.Header.Get("Mcp-Session-Id")
		if !g.session(newID, owner(p), true) {
			refuse(w, 503, "session_capacity")
			return
		}
		w.Header().Set("Mcp-Session-Id", newID)
	}
	if r.Method == "DELETE" {
		g.remove(id)
	}
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(body)
}

func envelope(body []byte, contentType string) (domain.Object, error) {
	if strings.HasPrefix(contentType, "text/event-stream") {
		data := []string{}
		for _, line := range strings.Split(string(body), "\n") {
			line = strings.TrimSuffix(line, "\r")
			if strings.HasPrefix(line, "data:") {
				data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			} else if line != "" && !strings.HasPrefix(line, ":") && line != "event: message" {
				return nil, fmt.Errorf("unsupported_event")
			}
		}
		body = []byte(strings.Join(data, "\n"))
	}
	decoded, e := domain.Strict(body, 65536)
	value, ok := decoded.(domain.Object)
	if e != nil || !ok || value["jsonrpc"] != "2.0" {
		return nil, fmt.Errorf("gateway_envelope_invalid")
	}
	return value, nil
}

func (g *Ingress) catalog(ctx context.Context, p application.Principal, result domain.Object) error {
	visible, e := g.app.Visible(ctx, p)
	if e != nil {
		return e
	}
	allowed := map[string]bool{}
	for _, name := range visible {
		allowed[name] = true
	}
	rows, ok := result["tools"].([]any)
	if !ok || result["nextCursor"] != nil {
		return fmt.Errorf("catalog_shape")
	}
	out := []any{}
	seen := map[string]bool{}
	for _, item := range rows {
		tool, ok := item.(domain.Object)
		if !ok {
			return fmt.Errorf("catalog_shape")
		}
		name := domain.Text(tool, "name")
		expected := g.tools[name]
		if expected == nil || seen[name] || !domain.Equal(tool["inputSchema"], expected["inputSchema"]) {
			return fmt.Errorf("catalog_identity")
		}
		seen[name] = true
		if allowed[name] {
			out = append(out, domain.Copy(expected))
		}
	}
	for name := range allowed {
		if !seen[name] {
			return fmt.Errorf("catalog_missing")
		}
	}
	for key := range result {
		delete(result, key)
	}
	result["tools"] = out
	result["ttlMs"] = json.Number("0")
	result["cacheScope"] = "private"
	return nil
}
