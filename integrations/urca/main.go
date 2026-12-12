package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
)

const protocol = "2025-11-25"

type transcript struct {
	mu sync.Mutex
	f  *os.File
}

func (t *transcript) write(v any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := json.NewEncoder(t.f).Encode(v); err != nil {
		panic(err)
	}
}

func decode(b []byte) any {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		panic(err)
	}
	return v
}

func encoded(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func readFile(path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return b
}

func main() {
	mode := flag.String("mode", "probe", "fixture or probe")
	addr := flag.String("address", "127.0.0.1:18731", "fixture listener")
	endpoint := flag.String("endpoint", "http://127.0.0.1:18731/mcp", "synthetic endpoint")
	examples := flag.String("examples", "../../URCA_INITIAL_CONTRACT_EXAMPLES.json", "literal fixture inputs")
	trace := flag.String("trace", "transcript.jsonl", "wire transcript output")
	output := flag.String("output", "report.json", "decoded probe output")
	counts := flag.String("counts-endpoint", "", "isolated fixture counter endpoint")
	flag.Parse()
	f, err := os.Create(*trace)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	t := &transcript{f: f}
	if *mode == "fixture" {
		err = serve(*addr, *examples, t)
	} else if *mode == "probe" {
		err = probe(context.Background(), *endpoint, *output, t, *counts)
	} else {
		err = fmt.Errorf("unknown mode %q", *mode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type captureBody struct {
	io.ReadCloser
	buf bytes.Buffer
	end func(string)
}

func (b *captureBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if b.buf.Len()+n > 65536 {
		return 0, fmt.Errorf("fixture response exceeds capture bound")
	}
	b.buf.Write(p[:n])
	return n, err
}

func (b *captureBody) Close() error {
	b.end(b.buf.String())
	return b.ReadCloser.Close()
}

type wireTransport struct{ trace *transcript }

func (t *wireTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var request string
	if r.Body != nil {
		b, err := io.ReadAll(io.LimitReader(r.Body, 16385))
		if err != nil || len(b) > 16384 {
			return nil, fmt.Errorf("request capture bound: %v", err)
		}
		r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(b))
		request = string(b)
	}
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	res.Body = &captureBody{ReadCloser: res.Body, end: func(body string) {
		t.trace.write(map[string]any{"method": r.Method, "request": request, "request_protocol": r.Header.Get("Mcp-Protocol-Version"), "status": res.StatusCode, "content_type": res.Header.Get("Content-Type"), "response": body})
	}}
	return res, nil
}
