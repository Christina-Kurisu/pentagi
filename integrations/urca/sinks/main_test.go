package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("selected write failure") }

func TestMain_ServeHTTP_RecordsBoundedSignals(t *testing.T) {
	var output bytes.Buffer
	c := &collector{writer: &output}
	for _, path := range []string{"/v1/traces", "/v1/logs"} {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader("selected-native-marker"))
		r.Header.Set("Content-Type", "application/x-protobuf")
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Content-Type") != "application/x-protobuf" {
			t.Fatalf("signal response: %d %v", w.Code, w.Header())
		}
	}
	d := json.NewDecoder(&output)
	for _, expectedPath := range []string{"/v1/traces", "/v1/logs"} {
		var row struct{ Path, ContentType, Body string }
		var v map[string]string
		if err := d.Decode(&v); err != nil {
			t.Fatal(err)
		}
		row.Path, row.ContentType, row.Body = v["path"], v["content_type"], v["body_base64"]
		b, err := base64.StdEncoding.DecodeString(row.Body)
		if err != nil || string(b) != "selected-native-marker" || row.ContentType != "application/x-protobuf" || row.Path != expectedPath {
			t.Fatalf("record: %v %s", v, b)
		}
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		t.Fatalf("extra capture: %v", err)
	}
	for _, tc := range []struct {
		name, method, path   string
		body                 int
		requests, used, want int
		writer               io.Writer
	}{
		{"exact body", "POST", "/v1/traces", 1048576, 0, 0, 200, io.Discard},
		{"oversized body", "POST", "/v1/traces", 1048577, 0, 0, 413, io.Discard},
		{"last request", "POST", "/v1/traces", 1, 63, 0, 200, io.Discard},
		{"request capacity", "POST", "/v1/traces", 1, 64, 0, 429, io.Discard},
		{"last byte", "POST", "/v1/traces", 1, 0, 8388607, 200, io.Discard},
		{"byte capacity", "POST", "/v1/traces", 1, 0, 8388608, 429, io.Discard},
		{"write failure", "POST", "/v1/traces", 1, 0, 0, 500, failingWriter{}},
		{"unknown signal", "POST", "/v1/unknown", 1, 0, 0, 404, io.Discard},
		{"wrong method", "GET", "/v1/logs", 0, 0, 0, 404, io.Discard},
		{"health", "GET", "/healthz", 0, 0, 0, 200, io.Discard},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &collector{writer: tc.writer, requests: tc.requests, bytes: tc.used}
			w := httptest.NewRecorder()
			c.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(strings.Repeat("x", tc.body))))
			if w.Code != tc.want {
				t.Fatalf("response %d, expected %d: %s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}
