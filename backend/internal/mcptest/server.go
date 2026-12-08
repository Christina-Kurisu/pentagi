package mcptest

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ErrOptions = errors.New("invalid MCP mock options")

type Options struct {
	Token         string
	Framing       string
	Catalog       string
	Result        string
	Fault         string
	Protocol      string
	WithoutTools  bool
	BeforeStart   *Gate
	BeforeResult  *Gate
	BeforeWrite   *Gate
	BeforeCleanup *Gate
	Access        *WorkspaceAccess
}

type Counters struct {
	Received                  int
	Rejected                  int
	Started                   int
	Produced                  int
	Written                   int
	Cancelled                 int
	RequestCancelled          int
	CancellationNotifications int
	CleanupStarted            int
	CleanupSettled            int
	CleanupInterrupted        int
	SessionDeletes            int
	DroppedEvents             int
}

// Event contains only local sequence identifiers and fixed phase labels. Written
// means the HTTP write returned, not that a peer received or accepted the result.
type Event struct {
	Sequence int
	Request  int
	Phase    string
}

type Snapshot struct {
	Counters Counters
	Events   []Event
	Active   int
	Closing  bool
	Closed   bool
}

type Server struct {
	options   Options
	corpus    *Corpus
	url       string
	http      *http.Server
	lifetime  context.Context
	cancel    context.CancelFunc
	serveDone chan struct{}
	closeDone chan struct{}
	active    sync.WaitGroup
	mu        sync.Mutex
	state     Snapshot
	changed   chan struct{}
	session   bool
	sessionID string
	sessions  uint64
	access    *workspaceAccess
	ops       map[string]context.CancelFunc
}

// Start binds only an ephemeral IPv4 loopback listener. It never launches native
// tools; fixture_metadata is the sole dispatchable synthetic operation.
func Start(options Options) (*Server, error) {
	if options.Token == "" || len(options.Token) > 8192 || strings.IndexFunc(options.Token, func(ch rune) bool { return ch < 0x21 || ch > 0x7e }) >= 0 {
		return nil, ErrOptions
	}
	for _, option := range []struct {
		value   *string
		allowed []string
	}{
		{&options.Framing, []string{"json", "sse"}},
		{&options.Catalog, []string{"single", "paged", "cycle", "duplicate", "invalid-schema"}},
		{&options.Result, []string{"metadata", "summary", "tool-error", "disclosure"}},
		{&options.Fault, []string{"none", "rpc-error", "malformed-json", "missing-content", "disconnect", "late-completion"}},
		{&options.Protocol, []string{"2025-11-25", "2024-11-05"}},
	} {
		if *option.value == "" {
			*option.value = option.allowed[0]
		}
		if !slices.Contains(option.allowed, *option.value) {
			return nil, ErrOptions
		}
	}
	corpus, err := DefaultCorpus()
	if err != nil {
		return nil, err
	}
	access, err := compileWorkspaceAccess(options.Access, options.Token, corpus.manifest.Mock)
	if err != nil {
		return nil, err
	}
	options.Access = nil
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	lifetime, cancel := context.WithCancel(context.Background())
	s := &Server{options: options, corpus: corpus, access: access, url: "http://" + listener.Addr().String() + "/mcp", lifetime: lifetime, cancel: cancel,
		serveDone: make(chan struct{}), closeDone: make(chan struct{}), changed: make(chan struct{}), ops: make(map[string]context.CancelFunc)}
	s.http = &http.Server{Handler: http.HandlerFunc(s.handle), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0),
		BaseContext: func(net.Listener) context.Context { return lifetime }}
	go func() { defer close(s.serveDone); _ = s.http.Serve(listener) }()
	return s, nil
}

func (s *Server) URL() string { return s.url }

func (s *Server) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot()
}

func (s *Server) snapshot() Snapshot {
	state := s.state
	state.Events = slices.Clone(state.Events)
	return state
}

// Wait observes a copied snapshot without polling. The predicate must return
// promptly; caller cancellation bounds the wait, not arbitrary predicate code.
func (s *Server) Wait(ctx context.Context, predicate func(Snapshot) bool) (Snapshot, error) {
	for {
		s.mu.Lock()
		state, changed := s.snapshot(), s.changed
		s.mu.Unlock()
		if predicate(state) {
			return state, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return state, ctx.Err()
		}
	}
}

func (s *Server) record(request int, phase string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recordLocked(request, phase)
}

func (s *Server) recordLocked(request int, phase string) {
	c := &s.state.Counters
	switch phase {
	case "rejected":
		c.Rejected++
	case "started":
		c.Started++
	case "produced":
		c.Produced++
	case "written":
		c.Written++
	case "cancelled":
		c.Cancelled++
	case "request_cancelled":
		c.RequestCancelled++
	case "cancel_notification":
		c.CancellationNotifications++
	case "cleanup_started":
		c.CleanupStarted++
	case "cleanup_settled":
		c.CleanupSettled++
	case "cleanup_interrupted":
		c.CleanupInterrupted++
	case "session_deleted":
		c.SessionDeletes++
	}
	if len(s.state.Events) < 4096 {
		s.state.Events = append(s.state.Events, Event{Sequence: len(s.state.Events) + 1, Request: request, Phase: phase})
	} else {
		c.DroppedEvents++
	}
	close(s.changed)
	s.changed = make(chan struct{})
}

type rpcRequest struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.state.Closing {
		s.mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	s.active.Add(1)
	s.state.Active++
	s.state.Counters.Received++
	request := s.state.Counters.Received
	s.recordLocked(request, "received")
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.state.Active--
		s.recordLocked(request, "request_settled")
		s.mu.Unlock()
		s.active.Done()
	}()
	reject := func(status int) { s.record(request, "rejected"); w.WriteHeader(status) }
	if s.access != nil {
		if status := s.access.authorize(r); status != 0 {
			reject(status)
			return
		}
		s.access.acknowledge(w.Header())
	} else if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.options.Token)) != 1 {
		reject(http.StatusUnauthorized)
		return
	}
	if request > 512 {
		reject(http.StatusServiceUnavailable)
		return
	}
	if r.URL.Path != "/mcp" || r.URL.RawQuery != "" {
		reject(http.StatusNotFound)
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		reject(http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodDelete {
		// Stale cleanup must not clear a replacement between lookup and mutation.
		s.mu.Lock()
		if !s.session || r.Header.Get("Mcp-Session-Id") != s.sessionID {
			s.mu.Unlock()
			reject(http.StatusNotFound)
			return
		}
		s.session = false
		s.recordLocked(request, "session_deleted")
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 16385))
	var message rpcRequest
	if err != nil || len(data) > 16384 || json.Unmarshal(data, &message) != nil || message.Version != "2.0" || message.Method == "" {
		reject(http.StatusBadRequest)
		return
	}
	if message.Method == "initialize" {
		if !validID(message.ID) {
			reject(http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		if s.session {
			s.mu.Unlock()
			reject(http.StatusConflict)
			return
		}
		s.session = true
		s.sessionID = "mock-session-001"
		if s.access != nil {
			s.sessions++
			s.sessionID = fmt.Sprintf("bound-session-%d", s.sessions)
		}
		sessionID := s.sessionID
		s.mu.Unlock()
		w.Header().Set("Mcp-Session-Id", sessionID)
		capabilities := map[string]any{}
		if !s.options.WithoutTools {
			capabilities["tools"] = map[string]any{}
		}
		identity := s.corpus.manifest.Mock
		result, _ := json.Marshal(map[string]any{"protocolVersion": s.options.Protocol, "capabilities": capabilities,
			"serverInfo": map[string]string{"name": identity.Name, "version": identity.Version}, "instructions": "Synthetic mock only; not REA or a Windows debugger."})
		_ = s.reply(r.Context(), w, message.ID, result, 0)
		return
	}
	if !s.validSession(r) {
		reject(http.StatusNotFound)
		return
	}
	if r.Header.Get("MCP-Protocol-Version") != s.options.Protocol {
		reject(http.StatusBadRequest)
		return
	}
	if message.Method == "notifications/initialized" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if message.Method == "notifications/cancelled" {
		var params struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		if json.Unmarshal(message.Params, &params) != nil || !validID(params.RequestID) {
			reject(http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		cancel := s.ops[string(params.RequestID)]
		s.recordLocked(request, "cancel_notification")
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if !validID(message.ID) {
		reject(http.StatusBadRequest)
		return
	}
	switch message.Method {
	case "tools/list":
		var params struct {
			Cursor string `json:"cursor"`
		}
		if json.Unmarshal(message.Params, &params) != nil {
			_ = s.reply(r.Context(), w, message.ID, nil, -32602)
			return
		}
		id := s.options.Catalog
		if id == "single" {
			id = "catalog"
		}
		if s.options.Catalog == "paged" || s.options.Catalog == "cycle" {
			if params.Cursor == "" {
				id = "page-one"
			} else if params.Cursor == "page-two" {
				id = "page-two"
				if s.options.Catalog == "cycle" {
					id = "cycle"
				}
			} else {
				id = ""
			}
		} else if params.Cursor != "" {
			id = ""
		}
		result, err := s.corpus.Read(id)
		if err != nil || s.options.WithoutTools {
			_ = s.reply(r.Context(), w, message.ID, nil, -32602)
			return
		}
		_ = s.reply(r.Context(), w, message.ID, result, 0)
	case "tools/call":
		s.call(w, r, request, message)
	default:
		_ = s.reply(r.Context(), w, message.ID, nil, -32601)
	}
}

func validID(raw json.RawMessage) bool {
	if len(raw) == 0 || len(raw) > 64 {
		return false
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil {
		return false
	}
	switch value := value.(type) {
	case string:
		return value != ""
	case json.Number:
		_, err := value.Int64()
		return err == nil
	}
	return false
}

func (s *Server) validSession(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.session && r.Header.Get("Mcp-Session-Id") == s.sessionID
}

func (s *Server) call(w http.ResponseWriter, r *http.Request, request int, message rpcRequest) {
	var params struct {
		Name      string                     `json:"name"`
		Arguments map[string]json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal(message.Params, &params) != nil || params.Name != "fixture_metadata" || s.options.WithoutTools {
		s.record(request, "rejected")
		_ = s.reply(r.Context(), w, message.ID, nil, -32601)
		return
	}
	var fixtureID string
	if len(params.Arguments) != 1 || json.Unmarshal(params.Arguments["fixture_id"], &fixtureID) != nil || fixtureID != s.corpus.manifest.FixtureID {
		s.record(request, "rejected")
		_ = s.reply(r.Context(), w, message.ID, nil, -32602)
		return
	}
	parent := r.Context()
	if s.options.Fault == "late-completion" {
		parent = s.lifetime
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	s.mu.Lock()
	if s.ops[string(message.ID)] != nil {
		s.mu.Unlock()
		s.record(request, "rejected")
		_ = s.reply(ctx, w, message.ID, nil, -32600)
		return
	}
	s.ops[string(message.ID)] = cancel
	s.mu.Unlock()
	defer func() {
		s.record(request, "cleanup_started")
		cleanupCtx, cleanupCancel := context.WithTimeout(s.lifetime, 5*time.Second)
		defer cleanupCancel()
		if s.options.BeforeCleanup.wait(cleanupCtx) != nil {
			s.record(request, "cleanup_interrupted")
		} else {
			s.record(request, "cleanup_settled")
		}
		s.mu.Lock()
		delete(s.ops, string(message.ID))
		s.mu.Unlock()
	}()
	if err := s.options.BeforeStart.wait(ctx); err != nil {
		s.record(request, "cancelled")
		return
	}
	s.record(request, "started")
	if s.options.Fault == "late-completion" {
		select {
		case <-r.Context().Done():
			s.record(request, "request_cancelled")
		case <-ctx.Done():
			s.record(request, "cancelled")
			return
		}
	}
	if err := s.options.BeforeResult.wait(ctx); err != nil {
		s.record(request, "cancelled")
		return
	}
	result, _ := s.corpus.Read(s.options.Result)
	s.record(request, "produced")
	if err := s.options.BeforeWrite.wait(ctx); err != nil {
		s.record(request, "cancelled")
		return
	}
	var err error
	switch s.options.Fault {
	case "disconnect":
		connection, _, hijackErr := w.(http.Hijacker).Hijack()
		if hijackErr == nil {
			_ = connection.Close()
		}
		return
	case "malformed-json":
		err = s.write(ctx, w, []byte(`{"jsonrpc":`))
	case "missing-content":
		err = s.reply(ctx, w, message.ID, json.RawMessage(`{}`), 0)
	case "rpc-error":
		err = s.reply(ctx, w, message.ID, nil, -32603)
	default:
		writeCtx := ctx
		if s.options.Fault == "late-completion" {
			writeCtx = r.Context()
		}
		err = s.reply(writeCtx, w, message.ID, result, 0)
	}
	if err == nil {
		s.record(request, "written")
	} else if ctx.Err() != nil || r.Context().Err() != nil {
		s.record(request, "cancelled")
	}
}

func (s *Server) reply(ctx context.Context, w http.ResponseWriter, id json.RawMessage, result json.RawMessage, code int) error {
	message := map[string]any{"jsonrpc": "2.0", "id": id}
	if code == 0 {
		message["result"] = result
	} else {
		message["error"] = map[string]any{"code": code, "message": "Synthetic mock RPC failure"}
	}
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	return s.write(ctx, w, data)
}

func (s *Server) write(ctx context.Context, w http.ResponseWriter, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.options.Framing == "sse" {
		w.Header().Set("Content-Type", "text/event-stream")
		data = []byte(fmt.Sprintf("event: message\ndata: %s\n\n", bytes.ReplaceAll(data, []byte("\n"), []byte(""))))
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	// Reply delivery must finish independently of simulated cleanup.
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if err := ctx.Err(); err != nil {
		return err
	}
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = http.NewResponseController(w).Flush()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// Close seals admission and cancels server-owned requests/cleanup. A cancelled
// wait leaves teardown owned by this server; repeated Close waits for the same work.
func (s *Server) Close(ctx context.Context) error {
	s.mu.Lock()
	if !s.state.Closing {
		s.state.Closing = true
		s.recordLocked(0, "closing")
		s.cancel()
		go func() {
			_ = s.http.Close()
			s.active.Wait()
			<-s.serveDone
			s.mu.Lock()
			s.state.Closed = true
			s.recordLocked(0, "closed")
			s.mu.Unlock()
			close(s.closeDone)
		}()
	}
	s.mu.Unlock()
	select {
	case <-s.closeDone:
		return nil
	default:
	}
	select {
	case <-s.closeDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
