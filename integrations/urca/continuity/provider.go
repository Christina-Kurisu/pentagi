package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type eventLog struct {
	mu     sync.Mutex
	seq    int
	writer io.Writer
}

func (a *eventLog) write(event string, fields map[string]any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seq++
	fields["event"] = event
	fields["sequence"] = a.seq
	if err := json.NewEncoder(a.writer).Encode(fields); err != nil {
		panic(err)
	}
}

type providerRequest struct{ Ref, Attempt, Subject, Project, Key, Mode string }
type providerJob struct {
	release     chan struct{}
	released    bool
	active      bool
	contextDone bool
}
type countedProvider struct {
	mu       sync.Mutex
	secret   string
	url      string
	work     string
	audit    *eventLog
	requests map[string]int
	effects  map[string]int
	jobs     map[string]*providerJob
	total    int
}

func newProvider(work, secret string, audit *eventLog) *countedProvider {
	return &countedProvider{secret: secret, url: "http://127.0.0.1:18730/effect", work: work, audit: audit, requests: map[string]int{}, effects: map[string]int{}, jobs: map[string]*providerJob{}}
}
func (p *countedProvider) release(ref string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if j := p.jobs[ref]; j != nil && !j.released {
		j.released = true
		close(j.release)
	}
}
func (p *countedProvider) snapshot() any {
	p.mu.Lock()
	defer p.mu.Unlock()
	active := 0
	done := map[string]bool{}
	for ref, j := range p.jobs {
		if j.active {
			active++
		}
		done[ref] = j.contextDone
	}
	v := map[string]any{}
	json.Unmarshal(mustJSON(map[string]any{"requests": p.requests, "effects": p.effects, "total_effects": p.total, "active": active, "request_context_done": done}), &v)
	return v
}
func appendSynced(path string, v any) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.Write(append(mustJSON(v), '\n')); err != nil {
		return err
	}
	return f.Sync()
}
func (p *countedProvider) handler(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Fixture-Provider-Key") != p.secret {
		http.Error(w, "provider authority missing", 401)
		return
	}
	var req providerRequest
	if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "invalid provider request", 400)
		return
	}
	p.mu.Lock()
	p.requests[req.Ref]++
	if req.Mode == "provider-refuse" {
		p.audit.write("provider_refused", map[string]any{"operation_ref": req.Ref})
		p.mu.Unlock()
		w.WriteHeader(503)
		json.NewEncoder(w).Encode(map[string]any{"execution": "not_started", "effects": "none"})
		return
	}
	j := &providerJob{release: make(chan struct{}), active: true}
	p.jobs[req.Ref] = j
	p.total++
	p.effects[req.Ref]++
	row := map[string]any{"operation_ref": req.Ref, "attempt_ref": req.Attempt, "subject": req.Subject, "project": req.Project, "client_key": req.Key, "effect_number": p.total, "effect_for_operation": p.effects[req.Ref]}
	if err := appendSynced(filepath.Join(p.work, "provider.jsonl"), row); err != nil {
		p.mu.Unlock()
		panic(err)
	}
	p.audit.write("provider_effect", row)
	counter := p.total
	p.mu.Unlock()
	defer func() { p.mu.Lock(); j.active = false; p.mu.Unlock() }()
	if req.Mode == "provider-drop" {
		p.audit.write("provider_reply_dropped", map[string]any{"operation_ref": req.Ref})
		h, ok := w.(http.Hijacker)
		if !ok {
			panic("HTTP/1 hijacker unavailable")
		}
		conn, _, err := h.Hijack()
		if err == nil {
			conn.Close()
		}
		return
	}
	if req.Mode == "hold-after" {
		timer := time.NewTimer(6 * time.Second)
		defer timer.Stop()
		select {
		case <-j.release:
		case <-r.Context().Done():
			p.mu.Lock()
			j.contextDone = true
			p.mu.Unlock()
			p.audit.write("provider_request_context_done", map[string]any{"operation_ref": req.Ref})
			select {
			case <-j.release:
			case <-timer.C:
			}
		case <-timer.C:
		}
	}
	b := []byte(fmt.Sprintf("synthetic-provider:%s:%s:%d", req.Subject, req.Key, counter))
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"counter": fmt.Sprint(counter), "record_text": string(b)})
	p.audit.write("provider_response_prepared", map[string]any{"operation_ref": req.Ref})
}
