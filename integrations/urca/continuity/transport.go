package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type caller struct {
	token    string
	mu       sync.Mutex
	session  string
	history  []string
	traces   []map[string]any
	client   *mcp.ClientSession
	endpoint string
}

func (c *caller) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Header.Set("Authorization", "Bearer "+c.token)
	var rpc struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name      string          `json:"name"`
			RequestID json.RawMessage `json:"requestId"`
			Arguments struct {
				Key string `json:"client_key"`
			} `json:"arguments"`
		} `json:"params"`
	}
	if r.Body != nil {
		b, err := io.ReadAll(io.LimitReader(r.Body, 16385))
		if err != nil || len(b) > 16384 {
			return nil, io.ErrUnexpectedEOF
		}
		r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(b))
		json.Unmarshal(b, &rpc)
	}
	c.mu.Lock()
	index := len(c.traces)
	c.traces = append(c.traces, map[string]any{"method": rpc.Method, "id": rpc.ID, "tool": rpc.Params.Name, "client_key": rpc.Params.Arguments.Key, "cancelled_request_id": rpc.Params.RequestID, "http_method": r.Method, "session_sha256": fingerprint(r.Header.Get("Mcp-Session-Id")), "token_sha256": fingerprint(c.token)})
	c.mu.Unlock()
	res, err := http.DefaultTransport.RoundTrip(r)
	c.mu.Lock()
	if err != nil {
		c.traces[index]["transport_error"] = err.Error()
	} else {
		c.traces[index]["http_status"] = res.StatusCode
		c.traces[index]["content_type"] = res.Header.Get("Content-Type")
	}
	c.mu.Unlock()
	if err == nil && res.Header.Get("Mcp-Session-Id") != "" {
		c.mu.Lock()
		c.session = res.Header.Get("Mcp-Session-Id")
		c.history = append(c.history, c.session)
		c.mu.Unlock()
	}
	return res, err
}
func (c *caller) requestID(key string) any {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range c.traces {
		if r["tool"] == "operation.observe" && r["client_key"] == key {
			return r["id"]
		}
	}
	return nil
}
func (c *caller) sessionID() string { c.mu.Lock(); defer c.mu.Unlock(); return c.session }

func connect(ctx context.Context, token, endpoint string) (*caller, error) {
	c := &caller{token: token, endpoint: endpoint}
	s, err := mcp.NewClient(&mcp.Implementation{Name: "urca-continuity-client", Version: "u034-1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: &http.Client{Transport: c, Timeout: 15 * time.Second}, DisableStandaloneSSE: true, MaxRetries: -1, MaxEventSize: 65536}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if err != nil {
		return nil, err
	}
	c.client = s
	return c, nil
}

func outcome(v any, err error) any {
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return v
}
func (c *caller) call(ctx context.Context, name string, a any) any {
	r, err := c.client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: a})
	return outcome(r, err)
}
func (c *caller) list(ctx context.Context) any {
	r, err := c.client.ListTools(ctx, nil)
	return outcome(r, err)
}

func raw(ctx context.Context, endpoint, token, session, verb, method string, params any, extra ...http.Header) any {
	var body io.Reader
	if verb == "POST" {
		body = bytes.NewReader(mustJSON(map[string]any{"jsonrpc": "2.0", "id": 9001, "method": method, "params": params}))
	}
	r, err := http.NewRequestWithContext(ctx, verb, endpoint, body)
	if err != nil {
		return outcome(nil, err)
	}
	for _, headers := range extra {
		for key, values := range headers {
			for _, value := range values {
				r.Header.Add(key, value)
			}
		}
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Mcp-Protocol-Version", "2025-11-25")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if session != "" {
		r.Header.Set("Mcp-Session-Id", session)
	}
	res, err := (&http.Client{Timeout: 2 * time.Second}).Do(r)
	if err != nil {
		return outcome(nil, err)
	}
	defer res.Body.Close()
	b, readErr := io.ReadAll(io.LimitReader(res.Body, 65537))
	result := map[string]any{"http_status": res.StatusCode, "body": string(b), "content_type": res.Header.Get("Content-Type"), "request_session_sha256": fingerprint(session)}
	if readErr != nil {
		result["read_error"] = readErr.Error()
	}
	var decoded any
	if json.Unmarshal(b, &decoded) == nil {
		result["body"] = decoded
	} else {
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "data: ") && json.Unmarshal([]byte(line[6:]), &decoded) == nil {
				result["body"] = decoded
				break
			}
		}
	}
	return result
}
