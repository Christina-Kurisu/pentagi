# MCP discovery and schema admission

Stage 1 S1.4 adds [`catalog.go`](../pkg/mcp/catalog.go), [`schema.go`](../pkg/mcp/schema.go) and discovery-scoped wire observation in [`http.go`](../pkg/mcp/http.go). It builds a complete validated inventory for review. Every entry is inert: discovery, schema compatibility, read-only hints and a generated name do not authorize model exposure or dispatch. Application startup, the native registry and agent executors do not consume these snapshots yet.

## Public contract

`Client.RefreshCatalog(ctx, CatalogOptions{Profile: mcp.PortableObjectV1, ReservedNames: nativeNames})` returns one complete copied snapshot or an error with a nil result. `Profile` must be explicitly selected. `ReservedNames` is a caller-owned inventory of native/model names, limited to 4,096 entries of 1–128 bytes each. The package does not import the native registry; M03 must supply its current names when integrating. Unknown/strict profiles and invalid local options fail without network dispatch.

`Client.Catalog()` returns a copied last successful snapshot and a `current` flag. An admitted refresh marks the previous snapshot noncurrent before requesting its first page. Success publishes the entire candidate once, under the client mutex. Failure retains the old snapshot as history with `current=false`; no partial candidate replaces it. Invalid local options or rejection before admission leave the prior state unchanged. Closing or retiring the client also makes a retained snapshot noncurrent. Neither `current` nor retained history is an approval or a freshness guarantee about a native target.

`CatalogSnapshot` records the configured server name, initialization metadata, selected profile, stable revision, consumed response-body bytes, page count and tools sorted by raw name. `CatalogTool` retains raw MCP name, generated model name, description, original input/output schema bytes, input schema dialect, provider projection, canonical advertised definition and contract SHA-256. Optional output-schema absence remains absent. Canonical definitions retain title, annotations, availability information in `_meta`, and unknown metadata without interpreting them as trustworthy facts. All returned slices and JSON byte fields are copied.

## Complete wire inventory and bounds

Refresh holds one client operation slot and one configured discovery deadline across the full traversal, including slot waiting. It follows opaque `nextCursor` strings until the cursor is absent or empty, detects cursor cycles and rejects repeated raw tool names across pages. Empty intermediate and final inventories are supported. Cursor strings are capped at 4,096 bytes. A non-string/null cursor, malformed result, invalid name or incompatible tool rejects the refresh.

`max_pages` and `max_tools` apply to the whole traversal. `max_catalog_bytes` bounds consumed HTTP response-body bytes across all pages, including RPC/SSE framing and read-ahead, rather than restarting a full budget for every page. Each next request receives the remaining budget; outgoing envelopes are bounded by that remaining operation budget too. Declared oversized bodies and an extra overflow byte cause rejection. SSE reads are cancelled after the matching response and their owned body is closed before accounting/publishing; an unbounded trailing stream cannot keep discovery running. These byte ceilings bound payload consumption, not total process RSS.

The SDK filters tools with invalid parameter-header annotations and nil tool entries. Discovery therefore captures the matching bounded wire result before SDK decoding/filtering, checks its shape, and compares tool count, order/names and cursor against the typed SDK page. A filtered, altered or missing wire inventory rejects the refresh. SDK-decoded `ListToolsPage` remains a lower-level diagnostic API; it is not the complete admission path.

Discovery JSON rejects duplicate object keys, invalid UTF-8/replacement characters, trailing documents, nesting beyond 32 levels and more than 65,536 value nodes. Malformed matched results are rejected before they can be normalized by the SDK. Resource/transport failures retire the connection and do not reconnect or replay. Pure catalog/schema incompatibility retains noncurrent history and allows an explicit corrected refresh on the same otherwise valid connection.

## Stable names and contract fingerprints

Raw names match `[A-Za-z0-9_.-]{1,128}`. Model names have the shape `mcp_<server-label>_<tool-slug>_<digest>`, at most 62 ASCII characters from `[a-z0-9_]`. The server label and lowercase punctuation-normalized slug are each truncated to 12 characters. The suffix is the first 32 hexadecimal characters of SHA-256 over a JSON array containing `pentagi-mcp-name-v1`, the full configured server name and the full case-sensitive raw name. Thus punctuation normalization, truncation and case differences cannot silently merge tools; any detected generated/native name collision still rejects publication.

The snapshot stores the forward mapping explicitly. Never recover a raw name or destination by reversing a model name. Logical alias and raw name determine the stable name; changing the endpoint behind an alias retains that name but changes its contract fingerprint. M02 must bind approval to the actual endpoint and fingerprint before dispatch.

Each contract SHA-256 includes the `pentagi-mcp-contract-v1` domain, configured alias/URL, initialized server name/version/protocol, selected profile and the entire canonical advertised definition. Inputs are encoded as an unambiguous JSON array. Object key order and formatting do not change the fingerprint; changed descriptions, schemas, effects/hints, output schemas, availability and unknown metadata do. Array/number spellings can conservatively change a fingerprint. The catalog revision binds the endpoint/profile/initialization metadata and the sorted model-name/contract-hash pairs, independent of page boundaries. Fingerprints identify advertised contracts, not authenticated workspace/process identity or semantic correctness.

## Initial schema profile

`PortableObjectV1` (`portable_object_v1`) is an explicit non-strict function-parameter DTO profile. It supports an intentionally small common subset of JSON Schema Draft 7 and 2020-12. An absent root `$schema` is interpreted as `https://json-schema.org/draft/2020-12/schema`. Explicit declarations are limited to that URI and `http://json-schema.org/draft-07/schema#`. There is no dialect coercion, reference resolution, network schema lookup or fallback to strict mode.

`ProjectSchema(raw, profile)` requires an object schema at the root and permits these keywords:

| Keyword | Supported meaning |
| --- | --- |
| `type` | One explicit string: object, array, string, integer, number or boolean |
| `properties` | Object schemas with named child schemas; property names contain 1–128 bytes |
| `required` | Unique declared property names; optional properties stay optional |
| `additionalProperties` | Literal true/false only; omission retains the original open-object semantics |
| `items` | One schema object, required for arrays |
| `enum` | Nonempty unique string values on a string schema, at most 1,024 values |
| `title`, `description` | String annotations, at most 8,192 bytes |

Other keywords, null/type unions, boolean schemas, refs/definitions, combinators, formats, patterns, defaults and numeric constraints are unsupported. Unsupported input or present output schemas reject the refresh; no constraint is silently dropped. Individual schema JSON is capped at 64 KiB, schema depth at 16 and schema nodes at 1,024. Output schemas use the same initial object subset, while only the input projection is intended for function parameters.

Projection removes only the supported root dialect declaration. It retains supported constraints, annotations, optionality and additional-property behavior. The original schema bytes and dialect remain available in the inert inventory. Tests verify literal valid/invalid instances against the raw and projected intersection schemas using the independent existing Draft 7 validator, and round-trip the projection through `llms.FunctionDefinition` with `Strict=false`. This qualifies the local DTO profile only; it is not live OpenAI/Anthropic/Gemini or other vendor API conformance. Native provider registration and provider-specific restrictions remain M03 work; strict or unqualified profiles are refused.

## Failures and evidence

Errors use static `RequestError.Kind` values without echoing URLs, names, schemas, remote descriptions or credentials. Semantic rejections unwrap to `ErrCatalogRejected`; schema failures also unwrap to `ErrUnsupportedSchema`, and inventory limit failures to `ErrBudgetExceeded`. Transport/body failures preserve their existing typed classification. A rejection is an incompatible/incomplete refresh, not permission to retain an old catalog as current or retry a tool call. Operator/API presentation and policy status storage belong to M02/M03.

Run from `backend/` with Go 1.26.5 and permission to bind loopback ports:

```bash
go test -race -count=1 ./pkg/mcp ./internal/mcptest
go vet ./pkg/mcp ./internal/mcptest
go build ./pkg/mcp ./internal/mcptest
```

Validation evidence and the raw race report are retained in [`mcp-catalog-validation.json`](mcp-catalog-validation.json) and [`mcp-catalog-race.jsonl`](mcp-catalog-race.jsonl). The tests cover S1.3 JSON/SSE inventories, known byte/name answers, cycles, duplicates across pages, aggregate limits, SDK filtering, malformed wire data, schema/DTO semantics and bounds, cancellation, native-name reservation, copied snapshots, complete publication, failed-refresh history and corrected refresh. S1.5's [final audit](mcp-stage1-qualification.md) completes the Stage 1 client/catalog/mock lifecycle scope; shared integrated criteria remain open. No actual REA/x64dbg endpoint, model provider, Windows tool, agent integration or deployment was exercised by S1.4.

S1.4 validation on 2026-12-07 passed with 34 top-level MCP tests and 149 subtests under the race detector, plus the unchanged 16-test/37-subtest mock harness suite, vet, library builds and formatting checks. Thirty-one targeted mutations produced test failures in a throwaway tree with passing baseline/restored controls and unchanged repository source; each ran sequentially with a 60-second / 1 GiB process-family bound. These are selected behavior proofs, not an exhaustive mutation score.
