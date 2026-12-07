package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"sort"
	"strings"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
)

var ErrCatalogRejected = errors.New("MCP catalog refresh rejected")

var rawToolNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

type CatalogOptions struct {
	Profile       SchemaProfile
	ReservedNames []string
}

// CatalogTool is inert advertised metadata. Neither discovery nor schema
// compatibility authorizes dispatch or model exposure. Definition retains hints
// and unknown metadata; those facts are untrusted and covered by the fingerprint.
type CatalogTool struct {
	RawName        string
	ModelName      string
	Description    string
	InputSchema    json.RawMessage
	OutputSchema   json.RawMessage
	ProviderSchema json.RawMessage
	SchemaDialect  string
	Definition     json.RawMessage
	ContractSHA256 string
}

type CatalogSnapshot struct {
	Server   string
	Info     ServerInfo
	Profile  SchemaProfile
	Revision string
	Pages    int
	Bytes    int64
	Tools    []CatalogTool
}

type wireCatalogReply struct{ result json.RawMessage }

// Catalog returns a copy, including a retained historical snapshot after a failed
// admitted refresh. Current is false during/after a failed admitted refresh, or
// on a retired client; rejected local options leave the prior state unchanged.
func (c *Client) Catalog() (snapshot *CatalogSnapshot, current bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return cloneCatalog(c.catalog), c.catalogCurrent && !c.broken && !c.closing
}

// RefreshCatalog holds one operation slot/deadline across every page, validating
// wire inventory before publishing one complete snapshot. ReservedNames must come
// from the integrating caller's native registry; no registry is imported here.
func (c *Client) RefreshCatalog(ctx context.Context, options CatalogOptions) (*CatalogSnapshot, error) {
	if options.Profile != PortableObjectV1 || len(options.ReservedNames) > 4096 {
		return nil, &RequestError{Operation: "discover", Kind: "unsupported_profile_or_options", Outcome: NotDispatched, cause: ErrCatalogRejected}
	}
	reserved := make(map[string]bool)
	for _, name := range options.ReservedNames {
		if len(name) == 0 || len(name) > 128 {
			return nil, &RequestError{Operation: "discover", Kind: "invalid_reserved_name", Outcome: NotDispatched, cause: ErrCatalogRejected}
		}
		reserved[name] = true
	}
	ctx, discovery, release, err := c.acquire(ctx, "discover", c.config.DiscoveryTimeout, c.config.MaxCatalogBytes)
	if err != nil {
		return nil, err
	}
	defer release()
	if c.session == nil {
		return nil, &RequestError{Operation: "discover", Kind: "not_connected", Outcome: NotDispatched, cause: ErrNotConnected}
	}
	c.mu.Lock()
	c.catalogCurrent = false
	info := c.info
	c.mu.Unlock()
	candidate := &CatalogSnapshot{Server: c.config.Name, Info: info, Profile: options.Profile, Tools: make([]CatalogTool, 0)}
	cursor := ""
	seenCursors := map[string]bool{"": true}
	seenRaw, seenModel := make(map[string]bool), make(map[string]bool)
	for {
		if candidate.Pages >= c.config.MaxPages {
			return nil, rejectCatalog("catalog_page_limit", ErrBudgetExceeded)
		}
		remaining := c.config.MaxCatalogBytes - candidate.Bytes
		if remaining <= 0 {
			return nil, rejectCatalog("catalog_byte_limit", ErrBudgetExceeded)
		}
		pageCtx, cancel := context.WithCancel(ctx)
		scope := &requestScope{operation: "discover", budget: remaining, owner: pageCtx, workspace: discovery.workspace, bodyDone: make(chan struct{})}
		pageCtx = context.WithValue(pageCtx, requestScopeKey{}, scope)
		page, err := c.session.ListTools(pageCtx, &protocol.ListToolsParams{Cursor: cursor})
		cancel()
		if err != nil || ctx.Err() != nil || scope.failure() != nil {
			c.invalidate()
			return nil, c.failure(ctx, scope)
		}
		select {
		case <-scope.bodyDone:
		case <-ctx.Done():
			c.invalidate()
			return nil, c.failure(ctx, scope)
		}
		if ctx.Err() != nil || scope.failure() != nil {
			c.invalidate()
			return nil, c.failure(ctx, scope)
		}
		candidate.Bytes += scope.bytesRead.Load()
		candidate.Pages++
		if candidate.Bytes > c.config.MaxCatalogBytes {
			return nil, rejectCatalog("catalog_byte_limit", ErrBudgetExceeded)
		}
		wire := scope.catalogReply.Load()
		if wire == nil || page == nil {
			return nil, rejectCatalog("missing_wire_catalog", nil)
		}
		var envelope map[string]json.RawMessage
		if json.Unmarshal(wire.result, &envelope) != nil || envelope == nil {
			return nil, rejectCatalog("malformed_catalog", nil)
		}
		var rawTools []json.RawMessage
		if json.Unmarshal(envelope["tools"], &rawTools) != nil || rawTools == nil {
			return nil, rejectCatalog("malformed_catalog", nil)
		}
		if len(page.Tools) != len(rawTools) {
			return nil, rejectCatalog("sdk_filtered_catalog", nil)
		}
		if len(candidate.Tools)+len(rawTools) > c.config.MaxTools {
			return nil, rejectCatalog("catalog_tool_limit", ErrBudgetExceeded)
		}
		for index, raw := range rawTools {
			tool, err := c.catalogTool(raw, options.Profile, info)
			if err != nil {
				return nil, err
			}
			if page.Tools[index] == nil || page.Tools[index].Name != tool.RawName {
				return nil, rejectCatalog("sdk_changed_catalog", nil)
			}
			if seenRaw[tool.RawName] {
				return nil, rejectCatalog("duplicate_tool", nil)
			}
			if seenModel[tool.ModelName] || reserved[tool.ModelName] {
				return nil, rejectCatalog("model_name_collision", nil)
			}
			seenRaw[tool.RawName], seenModel[tool.ModelName] = true, true
			candidate.Tools = append(candidate.Tools, tool)
		}
		next := ""
		if raw, exists := envelope["nextCursor"]; exists {
			if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &next) != nil || len(next) > 4096 {
				return nil, rejectCatalog("invalid_cursor", nil)
			}
		}
		if next != page.NextCursor {
			return nil, rejectCatalog("sdk_changed_catalog", nil)
		}
		if next == "" {
			break
		}
		if seenCursors[next] {
			return nil, rejectCatalog("cursor_cycle", nil)
		}
		seenCursors[next] = true
		cursor = next
	}
	sort.Slice(candidate.Tools, func(i, j int) bool { return candidate.Tools[i].RawName < candidate.Tools[j].RawName })
	revisions := make([]string, 0, len(candidate.Tools))
	for _, tool := range candidate.Tools {
		revisions = append(revisions, tool.ModelName+":"+tool.ContractSHA256)
	}
	candidate.Revision = catalogDigest("pentagi-mcp-catalog-v1", c.config.Name, c.config.URL, info.Name, info.Version, info.ProtocolVersion, string(options.Profile), strings.Join(revisions, "\n"))
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil || c.closing || c.broken {
		cause := ctx.Err()
		if c.closing {
			cause = ErrClosed
		} else if c.broken {
			cause = ErrUnusable
		}
		return nil, &RequestError{Operation: "discover", Kind: "unavailable", Outcome: ReplyReceived, cause: cause}
	}
	c.catalog, c.catalogCurrent = candidate, true
	return cloneCatalog(candidate), nil
}

func (c *Client) catalogTool(raw json.RawMessage, profile SchemaProfile, info ServerInfo) (CatalogTool, error) {
	value, err := parseCatalogJSON(raw)
	definition, ok := value.(map[string]any)
	if err != nil || !ok {
		return CatalogTool{}, rejectCatalog("malformed_catalog", nil)
	}
	name, ok := definition["name"].(string)
	if !ok || !rawToolNamePattern.MatchString(name) {
		return CatalogTool{}, rejectCatalog("invalid_tool_name", nil)
	}
	description := ""
	for _, field := range []string{"title", "description"} {
		if value, exists := definition[field]; exists {
			text, ok := value.(string)
			if !ok || len(text) > 8192 {
				return CatalogTool{}, rejectCatalog("malformed_catalog", nil)
			}
			if field == "description" {
				description = text
			}
		}
	}
	if annotations, exists := definition["annotations"]; exists {
		object, ok := annotations.(map[string]any)
		if !ok {
			return CatalogTool{}, rejectCatalog("malformed_catalog", nil)
		}
		for _, hint := range []string{"readOnlyHint", "destructiveHint", "idempotentHint", "openWorldHint"} {
			if value, exists := object[hint]; exists {
				if _, ok := value.(bool); !ok {
					return CatalogTool{}, rejectCatalog("malformed_catalog", nil)
				}
			}
		}
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	projection, dialect, err := ProjectSchema(fields["inputSchema"], profile)
	if err != nil {
		return CatalogTool{}, rejectCatalog("unsupported_schema", ErrUnsupportedSchema)
	}
	if output, exists := fields["outputSchema"]; exists {
		if _, _, err := ProjectSchema(output, profile); err != nil {
			return CatalogTool{}, rejectCatalog("unsupported_output_schema", ErrUnsupportedSchema)
		}
	}
	canonical, _ := json.Marshal(definition)
	return CatalogTool{RawName: name, ModelName: catalogModelName(c.config.Name, name), Description: description,
		InputSchema: bytes.Clone(fields["inputSchema"]), OutputSchema: bytes.Clone(fields["outputSchema"]), ProviderSchema: projection, SchemaDialect: dialect,
		Definition: canonical, ContractSHA256: catalogDigest("pentagi-mcp-contract-v1", c.config.Name, c.config.URL, info.Name, info.Version, info.ProtocolVersion, string(profile), string(canonical))}, nil
}

func catalogModelName(server, name string) string {
	slug := strings.ToLower(name)
	slug = strings.NewReplacer(".", "_", "-", "_").Replace(slug)
	if len(slug) > 12 {
		slug = slug[:12]
	}
	label := server
	if len(label) > 12 {
		label = label[:12]
	}
	return "mcp_" + label + "_" + slug + "_" + catalogDigest("pentagi-mcp-name-v1", server, name)[:32]
}

func catalogDigest(parts ...string) string {
	encoded, _ := json.Marshal(parts)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

func rejectCatalog(reason string, cause error) error {
	return &RequestError{Operation: "discover", Kind: reason, Outcome: ReplyReceived, cause: errors.Join(ErrCatalogRejected, cause)}
}

func cloneCatalog(snapshot *CatalogSnapshot) *CatalogSnapshot {
	if snapshot == nil {
		return nil
	}
	copy := *snapshot
	copy.Tools = slices.Clone(snapshot.Tools)
	for index := range copy.Tools {
		tool := &copy.Tools[index]
		tool.InputSchema = bytes.Clone(tool.InputSchema)
		tool.OutputSchema = bytes.Clone(tool.OutputSchema)
		tool.ProviderSchema = bytes.Clone(tool.ProviderSchema)
		tool.Definition = bytes.Clone(tool.Definition)
	}
	return &copy
}
