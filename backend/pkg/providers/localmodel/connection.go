package localmodel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"pentagi/pkg/config"
	"pentagi/pkg/providers/custom"
	"pentagi/pkg/providers/provider"
)

var (
	ErrConfiguration = errors.New("invalid local model configuration")
	ErrUnavailable   = errors.New("local model endpoint unavailable")
	ErrUnauthorized  = errors.New("local model authentication refused")
	ErrProtocol      = errors.New("local model protocol incompatible")
	ErrClosed        = errors.New("local model connection closed")
	ErrBusy          = errors.New("local model probe already running")
)

const maxResponseBytes = 1048576

type Config struct {
	Endpoint            string
	Model               string
	Credential          string `json:"-"`
	CredentialReference string
	PreserveReasoning   bool
	Timeout             time.Duration
	MaxTokens           int
}

// Descriptor records connection metadata, not permission to disclose MCP results.
type Descriptor struct {
	Endpoint                 string   `json:"endpoint"`
	RequestedModel           string   `json:"requested_model"`
	AdvertisedModels         []string `json:"advertised_models"`
	RequestedModelAdvertised bool     `json:"requested_model_advertised"`
	PreserveReasoning        bool     `json:"preserve_reasoning"`
	ConfigSHA256             string   `json:"config_sha256"`
	Status                   string   `json:"status"`
	ToolProtocol             string   `json:"tool_protocol"`
}

type Connection struct {
	model      provider.Provider
	client     *http.Client
	transport  *limitedTransport
	descriptor Descriptor
	maxTokens  int
	timeout    time.Duration
	mu         sync.RWMutex
	probeMu    sync.Mutex
}

type limitedTransport struct {
	base           *http.Transport
	endpoint       *url.URL
	catalogContext context.Context
	closed         atomic.Bool
	status         atomic.Int64
	modelRequests  atomic.Int64
}

func (t *limitedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if t.closed.Load() {
		return nil, ErrClosed
	}
	if request.URL.Scheme != t.endpoint.Scheme || request.URL.Host != t.endpoint.Host || request.URL.RawQuery != "" || request.URL.User != nil ||
		(request.Method != "GET" || request.URL.Path != "/v1/models") && (request.Method != "POST" || request.URL.Path != "/v1/chat/completions") {
		return nil, ErrConfiguration
	}
	if request.Method == "GET" {
		request = request.Clone(t.catalogContext)
	}
	t.status.Store(0)
	if request.Method == "POST" {
		t.modelRequests.Add(1)
	}
	response, err := t.base.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	t.status.Store(int64(response.StatusCode))
	defer response.Body.Close()
	if response.ContentLength > maxResponseBytes {
		return nil, ErrProtocol
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxResponseBytes {
		return nil, ErrProtocol
	}
	response.Body = io.NopCloser(bytes.NewReader(raw))
	return response, nil
}

func Open(ctx context.Context, selected Config) (*Connection, error) {
	endpoint, err := url.Parse(selected.Endpoint)
	if err != nil || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" || endpoint.RawPath != "" || endpoint.Opaque != "" || endpoint.Path != "/v1" ||
		selected.Endpoint != strings.TrimSpace(selected.Endpoint) || (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return nil, ErrConfiguration
	}
	address, err := netip.ParseAddr(endpoint.Hostname())
	if err != nil || !address.IsLoopback() || address.Zone() != "" || len(selected.Model) == 0 || len(selected.Model) > 128 || strings.TrimSpace(selected.Model) != selected.Model ||
		strings.ContainsAny(selected.Model, "\r\n\x00") || len(selected.Credential) == 0 || len(selected.Credential) > 4096 || strings.ContainsAny(selected.Credential, "\r\n\x00") ||
		len(selected.CredentialReference) == 0 || len(selected.CredentialReference) > 4096 || selected.Timeout < time.Second || selected.Timeout > 240*time.Second || selected.MaxTokens < 128 || selected.MaxTokens > 8192 {
		return nil, ErrConfiguration
	}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(ErrUnavailable, err)
	}
	catalogContext, cancel := context.WithTimeout(ctx, min(selected.Timeout, 10*time.Second))
	defer cancel()
	transport := &limitedTransport{base: &http.Transport{DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext, TLSHandshakeTimeout: 5 * time.Second, MaxIdleConns: 2, MaxConnsPerHost: 2, IdleConnTimeout: 30 * time.Second}, endpoint: endpoint, catalogContext: catalogContext}
	client := &http.Client{Transport: transport, Timeout: selected.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	cfg := &config.Config{LLMServerURL: selected.Endpoint, LLMServerModel: selected.Model, LLMServerKey: selected.Credential, LLMServerPreserveReasoning: selected.PreserveReasoning}
	raw, _ := json.Marshal(map[string]any{"assistant": map[string]any{"model": selected.Model, "max_tokens": selected.MaxTokens, "temperature": 0.0}})
	options, err := custom.BuildProviderConfig(cfg, raw)
	if err != nil {
		transport.base.CloseIdleConnections()
		return nil, ErrConfiguration
	}
	model, err := custom.NewWithHTTPClient(cfg, provider.ProviderName("mcp-local-model"), options, nil, client)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		transport.base.CloseIdleConnections()
		return nil, errors.Join(ErrUnavailable, ctx.Err())
	}
	models := model.GetModels()
	if transport.status.Load() != 200 || len(models) == 0 {
		transport.base.CloseIdleConnections()
		if transport.status.Load() == 401 || transport.status.Load() == 403 {
			return nil, ErrUnauthorized
		}
		if transport.status.Load() == 0 {
			return nil, ErrUnavailable
		}
		return nil, ErrProtocol
	}
	if len(models) > 128 {
		transport.base.CloseIdleConnections()
		return nil, ErrProtocol
	}
	advertised := make([]string, 0, len(models))
	for _, model := range models {
		if len(model.Name) == 0 || len(model.Name) > 128 || strings.ContainsAny(model.Name, "\r\n\x00") {
			transport.base.CloseIdleConnections()
			return nil, ErrProtocol
		}
		advertised = append(advertised, model.Name)
	}
	slices.Sort(advertised)
	binding, _ := json.Marshal([]any{"local-model-connection-v1", selected.Endpoint, selected.Model, selected.CredentialReference, selected.PreserveReasoning, selected.Timeout.String(), selected.MaxTokens})
	digest := sha256.Sum256(binding)
	return &Connection{model: model, client: client, transport: transport, maxTokens: selected.MaxTokens, timeout: selected.Timeout, descriptor: Descriptor{Endpoint: selected.Endpoint, RequestedModel: selected.Model, AdvertisedModels: advertised, RequestedModelAdvertised: slices.Contains(advertised, selected.Model), PreserveReasoning: selected.PreserveReasoning, ConfigSHA256: hex.EncodeToString(digest[:]), Status: "connected", ToolProtocol: "not_tested"}}, nil
}

func (c *Connection) Descriptor() Descriptor {
	c.mu.RLock()
	defer c.mu.RUnlock()
	value := c.descriptor
	value.AdvertisedModels = slices.Clone(value.AdvertisedModels)
	if c.transport.closed.Load() {
		value.Status = "closed"
	}
	return value
}

// Close blocks new requests and releases idle connections; active calls retain their caller's cancellation.
func (c *Connection) Close() {
	c.transport.closed.Store(true)
	c.client.CloseIdleConnections()
}
