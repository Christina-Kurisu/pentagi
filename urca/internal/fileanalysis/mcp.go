package fileanalysis

import (
	"bytes"
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"urca/internal/domain"
)

func Handler(s *Service, token string) (http.Handler, error) {
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{32,128}$`).MatchString(token) {
		return nil, fmt.Errorf("private_token_invalid")
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "urca-research-domain-file", Version: "1.0.0"}, &mcp.ServerOptions{SupportedProtocolVersions: []string{"2025-11-25"}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	for _, alias := range []string{"artifact_inspect", "operation_get", "evidence_read"} {
		server.AddTool(&mcp.Tool{Name: alias, InputSchema: Schema(alias), Meta: mcp.Meta{"urca": domain.Object{"profile_id": ProfileID, "capability": Identity()}}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: alias != "artifact_inspect"}}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if req.Extra == nil || req.Extra.TokenInfo == nil || req.Extra.TokenInfo.Extra["owner"] != s.Owner() {
				return toolFailure("not_authorized"), nil
			}
			request, e := domain.Decode(req.Params.Arguments)
			if e != nil {
				return toolFailure("invalid_request"), nil
			}
			var result domain.Object
			switch alias {
			case "artifact_inspect":
				result, e = s.Submit(ctx, s.Owner(), request)
				if e == nil {
					wait := time.Duration(domain.Number(domain.Map(request, "delivery"), "wait_ms", 0)) * time.Millisecond
					deadline := time.NewTimer(wait)
					defer deadline.Stop()
					tick := time.NewTicker(20 * time.Millisecond)
					defer tick.Stop()
					lookup := domain.Object{"context": request["context"], "selector": domain.Object{"operation_ref": result["operation_ref"]}}
					for wait > 0 && result["phase"] != "terminal" {
						select {
						case <-ctx.Done():
							return toolFailure("delivery_interrupted"), nil
						case <-deadline.C:
							wait = 0
						case <-tick.C:
						}
						result, e = s.Get(ctx, s.Owner(), lookup)
						if e != nil {
							break
						}
					}
				}
			case "operation_get":
				result, e = s.Get(ctx, s.Owner(), request)
			case "evidence_read":
				result, e = s.Read(ctx, s.Owner(), request)
			}
			if e != nil {
				return toolFailure(e.Error()), nil
			}
			body := domain.JSON(result)
			if len(body) > 49152 {
				return toolFailure("delivery_budget"), nil
			}
			return &mcp.CallToolResult{StructuredContent: result, Content: []mcp.Content{&mcp.TextContent{Text: string(body)}}}, nil
		})
	}
	transport := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{JSONResponse: true, MaxRequestBodyBytes: 16384, SessionTimeout: time.Minute})
	routes := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ready" {
			status, err := s.Readiness(r.Context())
			if err != nil {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(domain.JSON(domain.Object{"history": "available", "admission": status, "provider": "unchecked"}))
			return
		}
		transport.ServeHTTP(w, r)
	})
	verified := auth.RequireBearerToken(func(_ context.Context, supplied string, _ *http.Request) (*auth.TokenInfo, error) {
		if subtle.ConstantTimeCompare([]byte(supplied), []byte(token)) != 1 {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{UserID: domain.Digest(domain.JSON([]string{ProfileID, s.Owner()})), Extra: map[string]any{"owner": s.Owner()}}, nil
	}, &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})(routes)
	capacity := make(chan struct{}, 16)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if (r.URL.Path != "/mcp" || r.Method == "GET") && !(r.URL.Path == "/ready" && r.Method == "GET") {
			http.Error(w, "unavailable", 405)
			return
		}
		select {
		case capacity <- struct{}{}:
			defer func() { <-capacity }()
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
		verified.ServeHTTP(w, r)
	}), nil
}

func toolFailure(code string) *mcp.CallToolResult {
	allowed := map[string]bool{}
	for _, s := range []string{"invalid_request", "not_authorized", "stale_context", "unsupported", "resource_busy", "resource_quarantined", "intent_conflict", "not_found", "unavailable", "continuity_failed", "capacity_exhausted", "digest_mismatch", "range_invalid", "delivery_interrupted", "delivery_budget", "history_only"} {
		allowed[s] = true
	}
	if !allowed[code] {
		code = "unavailable"
	}
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(domain.JSON(domain.Object{"code": code, "retryable": false}))}}}
}
