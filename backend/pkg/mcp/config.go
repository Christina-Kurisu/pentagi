// Package mcp holds the configuration and transport boundaries for external MCP tools.
package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxConfigBytes = 1 << 20

var serverNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

type Config struct {
	Servers []ServerConfig
}

// ServerConfig contains credential references, never credential contents.
type ServerConfig struct {
	Name             string
	URL              string
	TokenFile        string
	ConnectTimeout   time.Duration
	DiscoveryTimeout time.Duration
	CallTimeout      time.Duration
	MaxCatalogBytes  int64
	MaxResultBytes   int64
	MaxTools         int
	MaxPages         int
}

type configDocument struct {
	Version int              `json:"version"`
	Servers []serverDocument `json:"servers"`
}

type serverDocument struct {
	Name                    string `json:"name"`
	URL                     string `json:"url"`
	TokenFile               string `json:"token_file"`
	ConnectTimeoutSeconds   *int64 `json:"connect_timeout_seconds"`
	DiscoveryTimeoutSeconds *int64 `json:"discovery_timeout_seconds"`
	CallTimeoutSeconds      *int64 `json:"call_timeout_seconds"`
	MaxCatalogBytes         *int64 `json:"max_catalog_bytes"`
	MaxResultBytes          *int64 `json:"max_result_bytes"`
	MaxTools                *int64 `json:"max_tools"`
	MaxPages                *int64 `json:"max_pages"`
}

// LoadConfig returns nil without accessing path when disabled. Enabled loads only
// configuration metadata; it neither reads credentials nor connects to an endpoint.
func LoadConfig(enabled bool, path string) (*Config, error) {
	if !enabled {
		return nil, nil
	}
	if !filepath.IsAbs(path) {
		return nil, errors.New("MCP configuration path must be absolute")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("inspect MCP configuration: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("MCP configuration must be a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open MCP configuration: %w", err)
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read MCP configuration: %w", err)
	}
	return ParseConfig(raw)
}

// ParseConfig validates a versioned JSON document and supplies bounded defaults.
// Errors identify fields without reproducing rejected values or document content.
func ParseConfig(raw []byte) (*Config, error) {
	if len(raw) > maxConfigBytes {
		return nil, errors.New("MCP configuration exceeds 1048576 bytes")
	}
	if err := checkJSONValue(json.NewDecoder(bytes.NewReader(raw)), 0); err != nil {
		return nil, errors.New("MCP configuration must contain valid JSON without nulls or duplicate fields, at most 32 levels deep")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var document configDocument
	if err := decoder.Decode(&document); err != nil {
		return nil, errors.New("MCP configuration has an unknown field or invalid field type")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("MCP configuration must contain exactly one JSON document")
	}
	if !exactJSONFields(raw, reflect.TypeOf(document)) {
		return nil, errors.New("MCP configuration has an unknown field or invalid field type")
	}
	if document.Version != 1 {
		return nil, errors.New("MCP configuration version must be 1")
	}
	if len(document.Servers) == 0 || len(document.Servers) > 16 {
		return nil, errors.New("MCP configuration must contain between 1 and 16 servers")
	}
	config := &Config{Servers: make([]ServerConfig, 0, len(document.Servers))}
	names := make(map[string]bool)
	for index, server := range document.Servers {
		if !serverNamePattern.MatchString(server.Name) {
			return nil, fmt.Errorf("MCP servers[%d].name must match [a-z][a-z0-9_]{0,31}", index)
		}
		if names[server.Name] {
			return nil, fmt.Errorf("MCP servers[%d].name must be unique", index)
		}
		names[server.Name] = true
		if err := validateEndpoint(server.URL); err != nil {
			return nil, fmt.Errorf("MCP servers[%d].url: %w", index, err)
		}
		if !filepath.IsAbs(server.TokenFile) || strings.ContainsRune(server.TokenFile, '\x00') {
			return nil, fmt.Errorf("MCP servers[%d].token_file must be an absolute local path", index)
		}
		var connectSeconds, discoverySeconds, callSeconds, catalogBytes, resultBytes, tools, pages int64
		values := []struct {
			name     string
			selected *int64
			target   *int64
			fallback int64
			maximum  int64
		}{
			{"connect_timeout_seconds", server.ConnectTimeoutSeconds, &connectSeconds, 10, 3600},
			{"discovery_timeout_seconds", server.DiscoveryTimeoutSeconds, &discoverySeconds, 30, 3600},
			{"call_timeout_seconds", server.CallTimeoutSeconds, &callSeconds, 60, 3600},
			{"max_catalog_bytes", server.MaxCatalogBytes, &catalogBytes, 1048576, 16777216},
			{"max_result_bytes", server.MaxResultBytes, &resultBytes, 1048576, 16777216},
			{"max_tools", server.MaxTools, &tools, 128, 1024},
			{"max_pages", server.MaxPages, &pages, 32, 1024},
		}
		for _, value := range values {
			*value.target = value.fallback
			if value.selected != nil {
				*value.target = *value.selected
			}
			if *value.target <= 0 || *value.target > value.maximum {
				return nil, fmt.Errorf("MCP servers[%d].%s must be between 1 and %d", index, value.name, value.maximum)
			}
		}
		config.Servers = append(config.Servers, ServerConfig{
			Name: server.Name, URL: server.URL, TokenFile: server.TokenFile,
			ConnectTimeout:   time.Duration(connectSeconds) * time.Second,
			DiscoveryTimeout: time.Duration(discoverySeconds) * time.Second,
			CallTimeout:      time.Duration(callSeconds) * time.Second,
			MaxCatalogBytes:  catalogBytes, MaxResultBytes: resultBytes,
			MaxTools: int(tools), MaxPages: int(pages),
		})
	}
	return config, nil
}

func validateEndpoint(value string) error {
	endpoint, err := url.Parse(value)
	if err != nil || strings.TrimSpace(value) != value || endpoint.Hostname() == "" || endpoint.Opaque != "" {
		return errors.New("must be an absolute HTTP or HTTPS URL")
	}
	if endpoint.User != nil || endpoint.RawQuery != "" || endpoint.ForceQuery || strings.Contains(value, "#") {
		return errors.New("must not contain credentials, a query or a fragment")
	}
	if strings.HasSuffix(endpoint.Host, ":") {
		return errors.New("port must be between 1 and 65535")
	}
	if port := endpoint.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return errors.New("port must be between 1 and 65535")
		}
	}
	if endpoint.Scheme == "https" {
		return nil
	}
	if endpoint.Scheme == "http" {
		address, err := netip.ParseAddr(endpoint.Hostname())
		if err == nil && address.Unmap().IsLoopback() {
			return nil
		}
		return errors.New("unencrypted HTTP requires a literal loopback IP address")
	}
	return errors.New("only HTTP and HTTPS are supported")
}

func checkJSONValue(decoder *json.Decoder, depth int) error {
	if depth > 32 {
		return errors.New("JSON nesting limit exceeded")
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token == nil {
		return errors.New("null is not supported")
	}
	delimiter, container := token.(json.Delim)
	if !container {
		return nil
	}
	keys := make(map[string]bool)
	for decoder.More() {
		if delimiter == '{' {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || keys[name] {
				return errors.New("duplicate or invalid field")
			}
			keys[name] = true
		}
		if err := checkJSONValue(decoder, depth+1); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}

// Struct decoding accepts case aliases; operator documents and durable records
// must match their serialized contract exactly before any state is published.
func exactJSONFields(raw []byte, typ reflect.Type) bool {
	if !utf8.Valid(raw) {
		return false
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ == reflect.TypeOf(json.RawMessage{}) {
		return true
	}
	switch typ.Kind() {
	case reflect.Struct:
		var object map[string]json.RawMessage
		if json.Unmarshal(raw, &object) != nil {
			return false
		}
		fields := make(map[string]reflect.Type, typ.NumField())
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if field.PkgPath != "" {
				continue
			}
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			fields[name] = field.Type
		}
		for name, value := range object {
			field, exists := fields[name]
			if !exists || !exactJSONFields(value, field) {
				return false
			}
		}
	case reflect.Slice, reflect.Array:
		var array []json.RawMessage
		if json.Unmarshal(raw, &array) != nil {
			return false
		}
		for _, value := range array {
			if !exactJSONFields(value, typ.Elem()) {
				return false
			}
		}
	}
	return true
}
