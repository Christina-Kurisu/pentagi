package localmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/vxcontrol/langchaingo/llms"
	"io"
	"net/http"
	"pentagi/pkg/providers/custom"
	"slices"
)

// GeneratePrivate retains the qualified local transport; authorization of native result delivery belongs to the host conversation binding.
func (b *Binding) GeneratePrivate(ctx context.Context, scope BindingScope, revision string, messages []llms.MessageContent, tools []llms.Tool) (*llms.ContentResponse, error) {
	if e := b.Check(ctx, scope, revision); e != nil {
		return nil, e
	}
	return custom.GeneratePrivate(ctx, b.connection.model, messages, tools)
}

type returnedModelGuard struct {
	base      http.RoundTripper
	expected  string
	closeIdle func()
}

func (g *returnedModelGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	response, e := g.base.RoundTrip(r)
	if e != nil {
		return nil, e
	}
	if r.Method == "POST" && response.StatusCode == 200 {
		raw, e := io.ReadAll(io.LimitReader(response.Body, 1048577))
		response.Body.Close()
		var value struct {
			Model string `json:"model"`
		}
		if e != nil || len(raw) > 1048576 || json.Unmarshal(raw, &value) != nil || value.Model != g.expected {
			return nil, ErrProtocol
		}
		response.Body = io.NopCloser(bytes.NewReader(raw))
	}
	return response, nil
}
func (g *returnedModelGuard) CloseIdleConnections() { g.closeIdle() }

// GuardReturnedModel pins the advertised response identity before private conversation requests begin.
func (b *Binding) GuardReturnedModel(expected string) error {
	if expected == "" || !slices.Contains(b.Descriptor().AdvertisedModels, expected) {
		return ErrConfiguration
	}
	b.connection.client.Transport = &returnedModelGuard{base: b.connection.transport, expected: expected, closeIdle: b.connection.transport.base.CloseIdleConnections}
	return nil
}
