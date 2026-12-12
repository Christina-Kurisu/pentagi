package main

import (
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type collector struct {
	mu       sync.Mutex
	writer   io.Writer
	bytes    int
	requests int
}

func (c *collector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.URL.Path == "/healthz" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != "POST" || (r.URL.Path != "/v1/traces" && r.URL.Path != "/v1/logs") {
		http.Error(w, "unknown signal", http.StatusNotFound)
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1048577))
	if err != nil || len(b) > 1048576 {
		http.Error(w, "signal body bound", http.StatusRequestEntityTooLarge)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.requests >= 64 || c.bytes+len(b) > 8388608 {
		http.Error(w, "collector capacity", http.StatusTooManyRequests)
		return
	}
	if err := json.NewEncoder(c.writer).Encode(map[string]any{"path": r.URL.Path, "content_type": r.Header.Get("Content-Type"), "body_base64": base64.StdEncoding.EncodeToString(b)}); err != nil {
		http.Error(w, "collector write failed", http.StatusInternalServerError)
		return
	}
	c.requests++
	c.bytes += len(b)
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(http.StatusOK)
}

func main() {
	work := flag.String("work", "/work", "owned private work directory")
	flag.Parse()
	f, err := os.OpenFile(filepath.Join(*work, "private-otlp.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "collector file unavailable")
		os.Exit(1)
	}
	defer f.Close()
	s := &http.Server{Addr: "127.0.0.1:18736", Handler: &collector{writer: f}, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, MaxHeaderBytes: 16384}
	if s.ListenAndServe() != nil {
		fmt.Fprintln(os.Stderr, "collector listener ended")
		os.Exit(1)
	}
}
