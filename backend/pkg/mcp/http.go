package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
)

type requestScopeKey struct{}

type requestScope struct {
	operation           string
	budget              int64
	owner               context.Context
	admit               func() *RequestError
	authorizedTool      string
	workspace           *workspacePermit
	authority           *PolicyAuthority
	authorizationCaller AuthorizationContext
	dispatched          atomic.Bool
	fault               atomic.Pointer[RequestError]
	peerError           atomic.Pointer[peerRPCError]
	bytesRead           atomic.Int64
	catalogReply        atomic.Pointer[wireCatalogReply]
	bodyDone            chan struct{}
}

type peerRPCError struct{ code int64 }

func (s *requestScope) failure() *RequestError { return s.fault.Load() }

type httpTransport struct {
	config         ServerConfig
	token          string
	lifetime       context.Context
	base           *http.Transport
	cleanupFailure atomic.Pointer[RequestError]
	workspace      *BoundWorkspace
}

func newHTTPTransport(config ServerConfig, token string, lifetime context.Context) *httpTransport {
	return &httpTransport{config: config, token: token, lifetime: lifetime, base: &http.Transport{
		DialContext:            (&net.Dialer{Timeout: config.ConnectTimeout}).DialContext,
		TLSHandshakeTimeout:    config.ConnectTimeout,
		MaxResponseHeaderBytes: 64 * 1024,
		DisableCompression:     true,
		IdleConnTimeout:        config.ConnectTimeout,
	}}
}

func (t *httpTransport) RoundTrip(request *http.Request) (_ *http.Response, returnedErr error) {
	defer func() {
		if request.Method == http.MethodDelete && returnedErr != nil {
			t.cleanupFailure.Store(&RequestError{Operation: "close", Kind: "remote_close_unconfirmed", Outcome: Unknown})
		}
	}()
	scope, _ := request.Context().Value(requestScopeKey{}).(*requestScope)
	owned := scope != nil && scope.owner != nil
	if !owned || request.Method == http.MethodDelete {
		scope = &requestScope{operation: "transport", budget: min(t.config.MaxCatalogBytes, t.config.MaxResultBytes)}
	}
	if request.URL.String() != t.config.URL || (request.Method != http.MethodPost && request.Method != http.MethodDelete) || (!owned && request.Method != http.MethodDelete) {
		fault := &RequestError{Kind: "unsupported_transport_request", Outcome: NotDispatched}
		scope.fault.Store(fault)
		return nil, fault
	}
	// SDK cancellation notifications can detach deadlines while retaining values.
	if request.Method == http.MethodPost && scope.owner != nil {
		if err := scope.owner.Err(); err != nil {
			return nil, err
		}
	}
	timeout := t.config.CallTimeout
	if request.Method == http.MethodDelete {
		timeout = t.config.ConnectTimeout
	}
	ctx, cancel := context.WithTimeout(request.Context(), timeout)
	stop := func() bool { return false }
	if request.Method != http.MethodDelete {
		stop = context.AfterFunc(t.lifetime, cancel)
	}
	finish := func() { stop(); cancel() }
	if ctx.Err() != nil || (request.Method != http.MethodDelete && t.lifetime.Err() != nil) {
		finish()
		return nil, context.Canceled
	}
	if request.ContentLength > scope.budget {
		finish()
		scope.fault.Store(&RequestError{Kind: "request_budget_exceeded", cause: ErrBudgetExceeded})
		return nil, ErrBudgetExceeded
	}
	clone := request.Clone(ctx)
	clone.Header.Set("Authorization", "Bearer "+t.token)
	if t.workspace != nil {
		t.workspace.headers(clone.Header)
	}
	var sent struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	if request.GetBody != nil {
		body, err := request.GetBody()
		if err != nil {
			finish()
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(body, scope.budget+1))
		body.Close()
		if err != nil || int64(len(data)) > scope.budget {
			finish()
			scope.fault.Store(&RequestError{Kind: "request_budget_exceeded", cause: ErrBudgetExceeded})
			return nil, ErrBudgetExceeded
		}
		_ = json.Unmarshal(data, &sent)
	}
	var admissionFault *RequestError
	if scope.admit != nil && (sent.Method != "tools/call" || len(sent.ID) == 0 || scope.authorizedTool == "" || sent.Params.Name != scope.authorizedTool) {
		admissionFault = denyApproval("unsupported_authorized_request")
	} else if t.workspace != nil && request.Method != http.MethodDelete {
		if sent.Method == "tools/call" && scope.admit == nil {
			admissionFault = denyWorkspace("workspace_tool_authorization_required")
		} else if sent.Method != "initialize" && sent.Method != "notifications/initialized" && sent.Method != "tools/list" && sent.Method != "tools/call" {
			admissionFault = denyWorkspace("unsupported_workspace_request")
		} else {
			admissionFault = t.workspace.admit(scope)
		}
	} else if scope.admit != nil {
		admissionFault = scope.admit()
	} else {
		scope.dispatched.Store(true)
	}
	if admissionFault != nil {
		finish()
		scope.fault.Store(admissionFault)
		return nil, admissionFault
	}
	response, err := t.base.RoundTrip(clone)
	if err != nil {
		finish()
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		response.Body.Close()
		finish()
		fault := &RequestError{Kind: "http_error", HTTPStatus: response.StatusCode}
		scope.fault.Store(fault)
		return nil, fault
	}
	if t.workspace != nil && !t.workspace.verified(response.Header) {
		response.Body.Close()
		finish()
		fault := denyWorkspace("workspace_profile_unverified")
		scope.fault.Store(fault)
		return nil, fault
	}
	if response.ContentLength > scope.budget {
		response.Body.Close()
		finish()
		scope.fault.Store(&RequestError{Kind: "response_budget_exceeded", cause: ErrBudgetExceeded})
		return nil, ErrBudgetExceeded
	}
	response.Body = &boundedBody{source: response.Body, remaining: scope.budget, scope: scope, finish: finish,
		observer: wireObserver{id: sent.ID, method: sent.Method, sse: strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream"), scope: scope}}
	return response, nil
}

type boundedBody struct {
	source    io.ReadCloser
	remaining int64
	scope     *requestScope
	finish    func()
	once      sync.Once
	observer  wireObserver
}

func (b *boundedBody) Read(buffer []byte) (int, error) {
	if b.scope.failure() != nil {
		return 0, ErrBudgetExceeded
	}
	if len(buffer) == 0 {
		return 0, nil
	}
	if int64(len(buffer)) > b.remaining+1 {
		buffer = buffer[:b.remaining+1]
	}
	n, err := b.source.Read(buffer)
	b.scope.bytesRead.Add(int64(n))
	if int64(n) > b.remaining {
		b.scope.fault.Store(&RequestError{Kind: "response_budget_exceeded", cause: ErrBudgetExceeded})
		b.Close()
		return 0, ErrBudgetExceeded
	}
	b.remaining -= int64(n)
	b.observer.read(buffer[:n], errors.Is(err, io.EOF))
	if fault := b.scope.failure(); fault != nil {
		b.Close()
		return 0, fault
	}
	if err != nil && !errors.Is(err, io.EOF) {
		b.Close()
	}
	return n, err
}

// The SDK can synthesize RPC errors for network failures and normalize absent
// content. Observe bounded wire replies before assigning a remote outcome.
type wireObserver struct {
	id      json.RawMessage
	method  string
	sse     bool
	cr      bool
	scan    int
	pending []byte
	scope   *requestScope
}

func (o *wireObserver) read(data []byte, eof bool) {
	if len(o.id) == 0 {
		return
	}
	if !o.sse {
		o.pending = append(o.pending, data...)
		if eof {
			o.message(o.pending)
			o.pending = nil
		}
		return
	}
	for _, ch := range data {
		if ch == '\r' {
			o.pending = append(o.pending, '\n')
		} else if ch != '\n' || !o.cr {
			o.pending = append(o.pending, ch)
		}
		o.cr = ch == '\r'
	}
	for {
		end := bytes.Index(o.pending[o.scan:], []byte("\n\n"))
		if end < 0 {
			o.scan = max(0, len(o.pending)-1)
			return
		}
		end += o.scan
		var payload []byte
		var event string
		for _, line := range bytes.Split(bytes.TrimPrefix(o.pending[:end], []byte("\xef\xbb\xbf")), []byte("\n")) {
			if bytes.HasPrefix(line, []byte("event:")) {
				event = string(bytes.TrimPrefix(line[6:], []byte(" ")))
			}
			if bytes.HasPrefix(line, []byte("data:")) {
				payload = append(payload, bytes.TrimPrefix(line[5:], []byte(" "))...)
				payload = append(payload, '\n')
			}
		}
		if len(payload) > 0 && (event == "" || event == "message") {
			o.message(payload)
		}
		o.pending = o.pending[end+2:]
		o.scan = 0
	}
}

func (o *wireObserver) message(data []byte) {
	captured, err := parseBoundedJSON(data, o.scope.bodyDone != nil)
	envelope, object := captured.(map[string]any)
	if err != nil || !object || hasFieldAliases(envelope, "jsonrpc", "id", "result", "error", "method", "params") {
		fault := &RequestError{Kind: "protocol_or_transport"}
		if o.scope.bodyDone != nil {
			fault = &RequestError{Kind: "malformed_catalog", cause: ErrCatalogRejected}
		}
		o.scope.fault.Store(fault)
		return
	}
	var reply struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *struct {
			Code    *int64  `json:"code"`
			Message *string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &reply) != nil || reply.Version != "2.0" || !bytes.Equal(reply.ID, o.id) {
		return
	}
	if reply.Error != nil && reply.Error.Code != nil && reply.Error.Message != nil && len(reply.Result) == 0 {
		o.scope.peerError.Store(&peerRPCError{code: *reply.Error.Code})
	}
	if o.method == "initialize" && len(reply.Result) != 0 && !validInitializeResult(envelope["result"]) {
		o.scope.fault.Store(&RequestError{Kind: "protocol_or_transport"})
	}
	if o.scope.bodyDone != nil && o.method == "tools/list" && reply.Error == nil {
		result, object := envelope["result"].(map[string]any)
		_, tools := result["tools"].([]any)
		if !object || !tools {
			o.scope.fault.Store(&RequestError{Kind: "malformed_catalog", cause: ErrCatalogRejected})
			return
		}
		if !o.scope.catalogReply.CompareAndSwap(nil, &wireCatalogReply{result: bytes.Clone(reply.Result)}) {
			o.scope.fault.Store(&RequestError{Kind: "malformed_catalog", cause: ErrCatalogRejected})
		}
	}
	if o.method == "tools/call" && len(reply.Result) != 0 {
		if !validCallContent(envelope["result"]) {
			o.scope.fault.Store(&RequestError{Kind: "protocol_or_transport"})
		}
	}
}

func validInitializeResult(value any) bool {
	result, ok := value.(map[string]any)
	if !ok || hasFieldAliases(result, "protocolVersion", "capabilities", "serverInfo") {
		return false
	}
	identity, ok := result["serverInfo"].(map[string]any)
	if !ok || hasFieldAliases(identity, "name", "version") {
		return false
	}
	name, named := identity["name"].(string)
	version, versioned := identity["version"].(string)
	return named && versioned && name != "" && version != ""
}

func validCallContent(value any) bool {
	result, ok := value.(map[string]any)
	if !ok || hasFieldAliases(result, "content", "structuredContent", "isError", "resultType", "inputRequests", "requestState") {
		return false
	}
	if flag, exists := result["isError"]; exists {
		if _, ok := flag.(bool); !ok {
			return false
		}
	}
	if structured, exists := result["structuredContent"]; exists {
		if _, ok := structured.(map[string]any); !ok {
			return false
		}
	}
	// The SDK also decodes a newer input-required workflow that we do not negotiate.
	for _, key := range []string{"resultType", "inputRequests", "requestState"} {
		if _, exists := result[key]; exists {
			return false
		}
	}
	content, ok := result["content"].([]any)
	if !ok {
		return false
	}
	for _, raw := range content {
		block, ok := raw.(map[string]any)
		if !ok || hasFieldAliases(block, "type", "text") {
			return false
		}
		kind, ok := block["type"].(string)
		if !ok || kind == "" {
			return false
		}
		if kind == "text" {
			if _, ok := block["text"].(string); !ok {
				return false
			}
		}
	}
	return true
}

func hasFieldAliases(object map[string]any, fields ...string) bool {
	for key := range object {
		for _, field := range fields {
			if key != field && strings.EqualFold(key, field) {
				return true
			}
		}
	}
	return false
}

func (b *boundedBody) Close() error {
	var err error
	b.once.Do(func() {
		b.finish()
		err = b.source.Close()
		if b.scope.bodyDone != nil {
			close(b.scope.bodyDone)
		}
	})
	return err
}
