package mcpadapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"urca/contracts"
	"urca/internal/application"
	"urca/internal/domain"
	"urca/internal/ports"
)

func principal(info *auth.TokenInfo) (application.Principal, error) {
	if info == nil {
		return application.Principal{}, fmt.Errorf("not_authorized")
	}
	p, ok := info.Extra["principal"].(application.Principal)
	if !ok {
		return p, fmt.Errorf("not_authorized")
	}
	return p, nil
}

func New(a *application.App) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "urca-research-domain", Version: "0.1.0"}, &mcp.ServerOptions{SupportedProtocolVersions: []string{"2025-11-25"}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), SetCacheable: func(_ context.Context, _ mcp.Request, cache *mcp.Cacheable) {
		cache.TTLMs = 0
		cache.CacheScope = "private"
	}})
	tools := map[string]*mcp.Tool{}
	for _, alias := range []string{"runtime_status_observe", "runtime_modules_observe", "evidence_read", "operation_get", "operation_cancel"} {
		file := alias + ".json"
		if alias == "evidence_read" {
			file = "evidence_read-u2.json"
		}
		raw, e := contracts.Files.ReadFile("v0/compiled/" + file)
		if e != nil {
			panic(e)
		}
		wrapper, _ := domain.Strict(raw, 65536)
		input := wrapper.(domain.Object)
		// SDK registration requires an explicit object type alongside the selected definition.
		input["type"] = "object"
		catalogBytes, _ := contracts.Files.ReadFile("v0/catalog-u2.json")
		catalogValue, _ := domain.Strict(catalogBytes, 65536)
		meta := domain.Object{}
		for _, item := range catalogValue.(domain.Object)["capabilities"].([]any) {
			entry := item.(domain.Object)
			if entry["alias"] == alias {
				meta = domain.Copy(entry)
			}
		}
		meta["input_projection_sha256"] = domain.Digest(domain.JSON(input))
		meta["profile_id"] = "urca-u2-first-representation-v1"
		tool := &mcp.Tool{Name: alias, InputSchema: json.RawMessage(domain.JSON(input)), Meta: mcp.Meta{"urca": meta}}
		tools[alias] = tool
		server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			p, e := principal(req.Extra.TokenInfo)
			if e != nil {
				return failure("not_authorized"), nil
			}
			request, e := domain.Decode(req.Params.Arguments)
			if e != nil {
				return failure("invalid_request"), nil
			}
			var result domain.Object
			switch alias {
			case "runtime_status_observe", "runtime_modules_observe":
				if domain.Text(domain.Map(request, "capability"), "alias") != alias {
					return failure("invalid_request"), nil
				}
				result, e = a.Submit(ctx, p, request)
				if e == nil {
					wait := domain.Number(domain.Map(request, "delivery"), "wait_ms", 0)
					timer := time.NewTimer(time.Duration(wait) * time.Millisecond)
					defer timer.Stop()
					ticker := time.NewTicker(10 * time.Millisecond)
					defer ticker.Stop()
					ref := domain.Text(result, "operation_ref")
					lookup := domain.Object{"context": domain.Object{"project_ref": result["project_ref"]}, "selector": domain.Object{"operation_ref": ref}}
					for {
						result, e = a.Get(ctx, p, lookup, false)
						if e != nil || result["phase"] == "terminal" || wait == 0 {
							break
						}
						select {
						case <-ctx.Done():
							return failure("unavailable"), nil
						case <-timer.C:
							wait = 0
						case <-ticker.C:
						}
					}
				}
			case "operation_get":
				result, e = a.Get(ctx, p, request, false)
			case "operation_cancel":
				result, e = a.Get(ctx, p, request, true)
			case "evidence_read":
				result, e = a.Read(ctx, p, request)
			}
			if e != nil {
				return failure(safe(e)), nil
			}
			body := domain.JSON(result)
			if len(body) > 30000 {
				return failure("unavailable"), nil
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(body)}}, StructuredContent: result}, nil
		})
	}
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == "tools/list" {
				p, e := principal(req.GetExtra().TokenInfo)
				if e != nil {
					return nil, e
				}
				aliases, e := a.Visible(ctx, p)
				if e != nil {
					return nil, fmt.Errorf("not_authorized")
				}
				result := &mcp.ListToolsResult{Tools: []*mcp.Tool{}, Cacheable: mcp.Cacheable{TTLMs: 0, CacheScope: "private"}}
				for _, alias := range aliases {
					result.Tools = append(result.Tools, tools[alias])
				}
				return result, nil
			}
			return next(ctx, method, req)
		}
	})
	transport := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{JSONResponse: true, SessionTimeout: time.Minute, MaxRequestBodyBytes: 16384})
	verified := auth.RequireBearerToken(func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		var p application.Principal
		e := a.Store.Update(ctx, func(tx ports.Tx) error { var err error; p, err = a.Authenticate(tx, token); return err })
		if e != nil {
			return nil, auth.ErrInvalidToken
		}
		claims := p.Claims
		binding := domain.Object{"iss": claims["iss"], "sub": claims["sub"], "grant_ref": claims["grant_ref"], "grant_revision": claims["grant_revision"], "principal_revision": claims["principal_revision"], "scope": claims["scope"]}
		return &auth.TokenInfo{Expiration: time.Unix(domain.Number(claims, "exp", 0), 0), UserID: domain.Digest(domain.JSON(binding)), Extra: map[string]any{"principal": p}}, nil
	}, nil)(transport)
	semaphore := make(chan struct{}, 16)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, max-age=0, no-store")
		r.Close = true
		w.Header().Set("Connection", "close")
		if r.URL.Path != "/mcp" || r.Method == "GET" {
			http.Error(w, "unavailable", 405)
			return
		}
		headerBytes := 0
		for name, values := range r.Header {
			for _, value := range values {
				headerBytes += len(name) + len(value) + 4
			}
		}
		if headerBytes > 8192 {
			http.Error(w, "invalid_request", 431)
			return
		}
		select {
		case semaphore <- struct{}{}:
			defer func() { <-semaphore }()
		default:
			http.Error(w, "unavailable", 429)
			return
		}
		if r.Method == "POST" {
			raw, e := io.ReadAll(io.LimitReader(r.Body, 16385))
			if e != nil || len(raw) > 16384 {
				http.Error(w, "invalid_request", 413)
				return
			}
			if _, e = domain.Strict(raw, 16384); e != nil {
				http.Error(w, "invalid_request", 400)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		buffer := &boundedWriter{header: http.Header{}, code: 200}
		verified.ServeHTTP(buffer, r)
		if buffer.over {
			http.Error(w, "unavailable", 503)
			return
		}
		for name, values := range buffer.header {
			w.Header()[name] = values
		}
		w.WriteHeader(buffer.code)
		_, _ = w.Write(buffer.body.Bytes())
	})
}

func safe(e error) string {
	code := e.Error()
	switch code {
	case "not_authorized", "not_found", "stale_context", "intent_conflict", "unavailable", "unsupported", "resource_quarantined", "resource_busy", "capacity_exhausted", "digest_mismatch", "range_invalid", "cancelled", "timeout", "continuity_failed":
		return code
	}
	return "unavailable"
}
func failure(code string) *mcp.CallToolResult {
	body := domain.JSON(domain.Object{"code": code, "retryable": false})
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(body)}}}
}

type boundedWriter struct {
	header http.Header
	body   bytes.Buffer
	code   int
	over   bool
}

func (w *boundedWriter) Header() http.Header  { return w.header }
func (w *boundedWriter) WriteHeader(code int) { w.code = code }
func (w *boundedWriter) Write(b []byte) (int, error) {
	if w.body.Len()+len(b) > 65536 {
		w.over = true
		return 0, fmt.Errorf("reply_budget")
	}
	return w.body.Write(b)
}
func (w *boundedWriter) Flush() {}
