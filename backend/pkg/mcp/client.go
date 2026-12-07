package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
)

const protocolVersion = "2025-11-25"

type ServerInfo struct {
	Name            string
	Version         string
	ProtocolVersion string
}

// Client owns one explicit connection. It serializes operations, never reconnects
// or replays them, and requires Close followed by a new client after uncertainty.
type Client struct {
	config         ServerConfig
	gate           chan struct{}
	lifetime       context.Context
	cancel         context.CancelFunc
	mu             sync.Mutex
	session        *protocol.ClientSession
	transport      *httpTransport
	info           ServerInfo
	broken         bool
	closing        bool
	closeDone      chan struct{}
	closeErr       error
	catalog        *CatalogSnapshot
	catalogCurrent bool
	workspace      *BoundWorkspace
}

// NewClient validates metadata without reading credentials or opening a connection.
func NewClient(config ServerConfig) (*Client, error) {
	if !serverNamePattern.MatchString(config.Name) || validateEndpoint(config.URL) != nil ||
		!filepath.IsAbs(config.TokenFile) || strings.ContainsRune(config.TokenFile, '\x00') {
		return nil, &RequestError{Operation: "configure", Kind: "invalid_configuration", Outcome: NotDispatched}
	}
	for _, timeout := range []time.Duration{config.ConnectTimeout, config.DiscoveryTimeout, config.CallTimeout} {
		if timeout <= 0 || timeout > time.Hour {
			return nil, &RequestError{Operation: "configure", Kind: "invalid_timeout", Outcome: NotDispatched}
		}
	}
	if config.MaxCatalogBytes <= 0 || config.MaxCatalogBytes > 16777216 ||
		config.MaxResultBytes <= 0 || config.MaxResultBytes > 16777216 ||
		config.MaxTools <= 0 || config.MaxTools > 1024 || config.MaxPages <= 0 || config.MaxPages > 1024 {
		return nil, &RequestError{Operation: "configure", Kind: "invalid_budget", Outcome: NotDispatched}
	}
	lifetime, cancel := context.WithCancel(context.Background())
	return &Client{config: config, gate: make(chan struct{}, 1), lifetime: lifetime, cancel: cancel, closeDone: make(chan struct{})}, nil
}

func (c *Client) acquire(ctx context.Context, operation string, timeout time.Duration, budget int64) (context.Context, *requestScope, func(), error) {
	if err := c.unavailable(operation); err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	stop := context.AfterFunc(c.lifetime, cancel)
	release := func() { stop(); cancel() }
	select {
	case c.gate <- struct{}{}:
	case <-ctx.Done():
		release()
		if err := c.unavailable(operation); err != nil {
			return nil, nil, nil, err
		}
		return nil, nil, nil, &RequestError{Operation: operation, Kind: "cancelled_or_expired", Outcome: NotDispatched, cause: ctx.Err()}
	}
	c.mu.Lock()
	closing, broken := c.closing, c.broken
	c.mu.Unlock()
	if ctx.Err() != nil || closing || broken {
		<-c.gate
		release()
		cause := ctx.Err()
		if closing {
			cause = ErrClosed
		} else if broken {
			cause = ErrUnusable
		}
		return nil, nil, nil, &RequestError{Operation: operation, Kind: "unavailable", Outcome: NotDispatched, cause: cause}
	}
	scope := &requestScope{operation: operation, budget: budget, owner: ctx}
	if c.workspace != nil {
		permit, _ := ctx.Value(workspacePermitKey{}).(*workspacePermit)
		if permit == nil || permit.binding != c.workspace {
			<-c.gate
			release()
			return nil, nil, nil, denyWorkspace("workspace_context_required")
		}
		if err := c.workspace.check(permit.caller, false); err != nil {
			<-c.gate
			release()
			return nil, nil, nil, err
		}
		scope.workspace = permit
	}
	return context.WithValue(ctx, requestScopeKey{}, scope), scope, func() { release(); <-c.gate }, nil
}

func (c *Client) unavailable(operation string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var cause error
	if c.closing {
		cause = ErrClosed
	} else if c.broken {
		cause = ErrUnusable
	} else {
		return nil
	}
	return &RequestError{Operation: operation, Kind: "unavailable", Outcome: NotDispatched, cause: cause}
}

// Connect reads the referenced bearer token once and initializes only the qualified
// protocol. SDK session-delete cleanup has its own bounded HTTP request on failure.
func (c *Client) Connect(ctx context.Context) error {
	ctx, scope, release, err := c.acquire(ctx, "connect", c.config.ConnectTimeout, c.config.MaxCatalogBytes)
	if err != nil {
		return err
	}
	defer release()
	if c.session != nil {
		return &RequestError{Operation: "connect", Kind: "already_connected", Outcome: NotDispatched}
	}
	token, err := readToken(c.config.TokenFile)
	if err != nil {
		return &RequestError{Operation: "connect", Kind: "credential_unavailable", Outcome: NotDispatched}
	}
	c.transport = newHTTPTransport(c.config, token, c.lifetime)
	c.transport.workspace = c.workspace
	client := protocol.NewClient(&protocol.Implementation{Name: "pentagi-mcp", Version: "0.1"}, &protocol.ClientOptions{
		Capabilities: &protocol.ClientCapabilities{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	session, err := client.Connect(ctx, &protocol.StreamableClientTransport{
		Endpoint: c.config.URL, HTTPClient: &http.Client{Transport: c.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		MaxRetries: -1, DisableStandaloneSSE: true, MaxEventSize: int(max(c.config.MaxCatalogBytes, c.config.MaxResultBytes)),
	}, &protocol.ClientSessionOptions{ProtocolVersion: protocolVersion})
	if err != nil {
		c.invalidate()
		c.transport.base.CloseIdleConnections()
		return c.failure(ctx, scope)
	}
	c.session = session
	if ctx.Err() != nil || scope.failure() != nil {
		c.invalidate()
		return c.failure(ctx, scope)
	}
	result := session.InitializeResult()
	if result == nil || result.ProtocolVersion != protocolVersion || result.Capabilities == nil || result.Capabilities.Tools == nil || result.ServerInfo == nil {
		c.invalidate()
		return &RequestError{Operation: "connect", Kind: "unsupported_protocol_or_capability", Outcome: ReplyReceived, cause: ErrUnsupportedProtocol}
	}
	c.mu.Lock()
	c.info = ServerInfo{Name: result.ServerInfo.Name, Version: result.ServerInfo.Version, ProtocolVersion: result.ProtocolVersion}
	c.mu.Unlock()
	return nil
}

// Info reports initialization metadata, not current provider or target readiness.
func (c *Client) Info() (ServerInfo, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info, c.info.ProtocolVersion != "" && !c.closing && !c.broken
}

// ListToolsPage returns one SDK-decoded page. Full inventory, schema admission and
// approval are separate responsibilities; a page is not an approved catalog.
func (c *Client) ListToolsPage(ctx context.Context, cursor string) (*protocol.ListToolsResult, error) {
	ctx, scope, release, err := c.acquire(ctx, "list_tools", c.config.DiscoveryTimeout, c.config.MaxCatalogBytes)
	if err != nil {
		return nil, err
	}
	defer release()
	if c.session == nil {
		return nil, &RequestError{Operation: "list_tools", Kind: "not_connected", Outcome: NotDispatched, cause: ErrNotConnected}
	}
	result, err := c.session.ListTools(ctx, &protocol.ListToolsParams{Cursor: cursor})
	if err != nil || ctx.Err() != nil || scope.failure() != nil {
		c.invalidate()
		return nil, c.failure(ctx, scope)
	}
	return result, nil
}

// CallTool is a low-level transport API without approval or Evidence validation.
// Integration consumers need CallAuthorizedTool plus workspace admission.
// A returned result alongside a tool_error is untrusted failure content.
func (c *Client) CallTool(ctx context.Context, name string, arguments json.RawMessage) (*protocol.CallToolResult, error) {
	return c.callTool(ctx, name, arguments, nil)
}

func (c *Client) callTool(ctx context.Context, name string, arguments json.RawMessage, authorize func(*requestScope) (string, error)) (*protocol.CallToolResult, error) {
	if name == "" || len(arguments) > int(c.config.MaxResultBytes) {
		return nil, &RequestError{Operation: "call_tool", Kind: "invalid_arguments", Outcome: NotDispatched}
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(arguments, &object); err != nil || object == nil {
		return nil, &RequestError{Operation: "call_tool", Kind: "invalid_arguments", Outcome: NotDispatched}
	}
	ctx, scope, release, err := c.acquire(ctx, "call_tool", c.config.CallTimeout, c.config.MaxResultBytes)
	if err != nil {
		return nil, err
	}
	defer release()
	if authorize != nil {
		name, err = authorize(scope)
		if err != nil {
			return nil, err
		}
	}
	if c.session == nil {
		return nil, &RequestError{Operation: "call_tool", Kind: "not_connected", Outcome: NotDispatched, cause: ErrNotConnected}
	}
	result, err := c.session.CallTool(ctx, &protocol.CallToolParams{Name: name, Arguments: arguments})
	if err != nil || ctx.Err() != nil || scope.failure() != nil {
		if fault := scope.failure(); !scope.dispatched.Load() && fault != nil && errors.Is(fault, ErrNotApproved) {
			return nil, c.failure(ctx, scope)
		}
		if scope.peerError.Load() == nil || scope.failure() != nil || ctx.Err() != nil {
			c.invalidate()
		}
		return nil, c.failure(ctx, scope)
	}
	if result == nil || result.Content == nil {
		c.invalidate()
		return nil, c.failure(ctx, scope)
	}
	if result.IsError {
		return result, &RequestError{Operation: "call_tool", Kind: "tool_error", Outcome: ReplyReceived}
	}
	return result, nil
}

func (c *Client) invalidate() {
	c.mu.Lock()
	c.broken = true
	c.catalogCurrent = false
	c.mu.Unlock()
}

func (c *Client) failure(ctx context.Context, scope *requestScope) error {
	failure := &RequestError{Operation: scope.operation, Kind: "protocol_or_transport", Outcome: NotDispatched}
	if scope.dispatched.Load() {
		failure.Outcome = Unknown
	}
	if fault := scope.failure(); fault != nil {
		failure.Kind, failure.cause, failure.HTTPStatus = fault.Kind, fault.cause, fault.HTTPStatus
		return failure
	}
	if ctx.Err() != nil {
		failure.Kind, failure.cause = "cancelled_or_expired", ctx.Err()
		return failure
	}
	if rpc := scope.peerError.Load(); rpc != nil {
		failure.Kind, failure.Outcome, failure.RPCCode = "rpc_error", ReplyReceived, rpc.code
	}
	return failure
}

// Close seals admission and cancels local work. If waiting expires, teardown stays
// owned by the client and another Close can await it; remote cancellation is unknown.
func (c *Client) Close(ctx context.Context) error {
	c.mu.Lock()
	if !c.closing {
		c.closing = true
		c.cancel()
		go c.finishClose()
	}
	c.mu.Unlock()
	select {
	case <-c.closeDone:
		return c.closeErr
	default:
	}
	select {
	case <-c.closeDone:
		return c.closeErr
	case <-ctx.Done():
		return &RequestError{Operation: "close", Kind: "cleanup_pending", Outcome: Unknown, cause: ctx.Err()}
	}
}

func (c *Client) finishClose() {
	c.gate <- struct{}{}
	defer func() { <-c.gate; close(c.closeDone) }()
	// A completed reply can precede remote cleanup on its HTTP/1 connection.
	// DELETE must not queue behind that handler on an idle connection.
	if c.transport != nil {
		c.transport.base.CloseIdleConnections()
	}
	if c.session != nil {
		if err := c.session.Close(); err != nil {
			c.closeErr = &RequestError{Operation: "close", Kind: "remote_close_unconfirmed", Outcome: Unknown}
		}
	}
	if c.transport != nil {
		c.transport.base.CloseIdleConnections()
		// SDK initialization can delete a session internally and discard that
		// cleanup error; keep its outcome visible even without a returned session.
		if failure := c.transport.cleanupFailure.Load(); failure != nil && c.closeErr == nil {
			c.closeErr = failure
		}
	}
}

func readToken(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("credential file unavailable")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 8193))
	if err != nil || len(raw) > 8192 {
		return "", errors.New("credential file exceeds its limit")
	}
	token := strings.TrimSpace(string(raw))
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", errors.New("credential must contain one nonempty token")
	}
	for _, ch := range token {
		if ch < 0x21 || ch > 0x7e {
			return "", errors.New("credential must be ASCII")
		}
	}
	return token, nil
}
