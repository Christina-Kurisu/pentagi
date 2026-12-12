package localmodel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestConnection_Open_PinsEndpointAndKeepsAliasDistinctFromAdvertisedModels(t *testing.T) {
	f := newModelFixture(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	c, err := Open(ctx, fixtureConfig(f))
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	d := c.Descriptor()
	if d.Status != "connected" || d.ToolProtocol != "not_tested" || d.RequestedModel != "requested-alias" || d.RequestedModelAdvertised || len(d.AdvertisedModels) != 1 || d.AdvertisedModels[0] != "fixture-reasoning" || len(d.ConfigSHA256) != 64 {
		t.Fatalf("descriptor=%+v", d)
	}
	d.AdvertisedModels[0] = "changed"
	if c.Descriptor().AdvertisedModels[0] != "fixture-reasoning" {
		t.Fatal("descriptor aliases internal metadata")
	}
	encoded, _ := json.Marshal(d)
	if strings.Contains(string(encoded), "fixture-private-key") || strings.Contains(string(encoded), "fixture-reference") {
		t.Fatal("descriptor exposes credential material")
	}
	if _, err := c.Probe(context.Background()); err != nil {
		t.Fatalf("completed opening context poisoned a later call: %v", err)
	}
}

func TestConnection_Open_RejectsUnapprovedDestinations(t *testing.T) {
	for _, endpoint := range []string{"http://example.com/v1", "http://localhost/v1", "http://127.0.0.1/v1?token=hidden", "http://user:password@127.0.0.1/v1", "http://127.0.0.1/v1#hidden", "http://127.0.0.1/%76%31", "file:///v1", "http://127.0.0.1:invalid/v1"} {
		t.Run(endpoint, func(t *testing.T) {
			cfg := Config{Endpoint: endpoint, Model: "model", Credential: "key", CredentialReference: "ref", MaxTokens: 512, Timeout: 5 * time.Second}
			if _, err := Open(context.Background(), cfg); !errors.Is(err, ErrConfiguration) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestConnection_Open_RejectsInvalidLimitsAndCredentialConfiguration(t *testing.T) {
	for _, mode := range []string{"small budget", "large budget", "small timeout", "large timeout", "missing credential", "missing reference", "header injection", "model injection"} {
		t.Run(mode, func(t *testing.T) {
			f := newModelFixture(t, "")
			cfg := fixtureConfig(f)
			switch mode {
			case "small budget":
				cfg.MaxTokens = 127
			case "large budget":
				cfg.MaxTokens = 8193
			case "small timeout":
				cfg.Timeout = time.Millisecond
			case "large timeout":
				cfg.Timeout = 241 * time.Second
			case "missing credential":
				cfg.Credential = ""
			case "missing reference":
				cfg.CredentialReference = ""
			case "header injection":
				cfg.Credential = "key\nOther: secret"
			case "model injection":
				cfg.Model = "model\x00"
			}
			if _, err := Open(context.Background(), cfg); !errors.Is(err, ErrConfiguration) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestConnection_Open_RejectsAuthenticationEmptyAndOversizedCatalogues(t *testing.T) {
	for _, mode := range []string{"unauthorized", "invalid catalogue", "oversized catalogue"} {
		t.Run(mode, func(t *testing.T) {
			f := newModelFixture(t, mode)
			_, err := Open(context.Background(), fixtureConfig(f))
			want := ErrProtocol
			if mode == "unauthorized" {
				want = ErrUnauthorized
			}
			if !errors.Is(err, want) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestConnection_Open_NeverFollowsRedirects(t *testing.T) {
	var forwarded atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded.Add(1)
		w.Write([]byte(`{"data":[{"id":"other"}]}`))
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL+"/v1/models", 302) }))
	defer redirect.Close()
	f := newModelFixture(t, "")
	cfg := fixtureConfig(f)
	cfg.Endpoint = redirect.URL + "/v1"
	if _, err := Open(context.Background(), cfg); !errors.Is(err, ErrProtocol) {
		t.Fatalf("err=%v", err)
	}
	if forwarded.Load() != 0 {
		t.Fatal("credentials forwarded to redirected endpoint")
	}
}
