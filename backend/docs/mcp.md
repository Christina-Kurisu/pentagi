# MCP client foundation

Stage 1 milestones S1.1 and S1.2 provide the versioned configuration contract in [`pkg/mcp/config.go`](../pkg/mcp/config.go) and an explicitly owned HTTP client in [`pkg/mcp/client.go`](../pkg/mcp/client.go). S1.4 adds [complete catalog discovery and schema admission](mcp-catalog.md), while retaining the one-page diagnostic API. The library supports initialization, bounded catalog review, tool calls and cleanup against controlled endpoints. S2.5 [deployment startup](mcp-deployment.md) constructs owned metadata clients only when explicitly enabled; it does not connect or register remote agent tools. Environment variables, opt-in Compose mounts, installer controls and operator approval metadata are wired by S2.5.

The implementation plan and selected x64dbg workflow are maintained in the repository-root [`IMPLEMENTATION_PLAN.md`](../../IMPLEMENTATION_PLAN.md) and [`INTEGRATION_ARCHITECTURE.md`](../../INTEGRATION_ARCHITECTURE.md). PentAGI's northbound endpoint is host REA. The x64dbg plugin is downstream of REA; do not point an intended REA configuration at the plugin and assume the contracts are interchangeable.

## Loading and disabled behavior

`mcp.LoadConfig(enabled, path)` returns a nil configuration without accessing the path when disabled. When explicitly enabled by its caller, it requires an absolute local regular-file path, reads at most 1 MiB plus one byte to detect overflow, and returns validated metadata. It does not read the referenced credential files or perform DNS/network operations. `mcp.ParseConfig(raw)` exposes the same document validation for callers that already own the bytes. Both functions return nil configuration on rejection; no partially accepted server inventory is returned.

[`examples/configs/mcp.json`](../../examples/configs/mcp.json) is a nonfunctional template with an intentionally invalid example domain and a credential-file reference. Copying or editing it does not activate an integration. Token content stays in the referenced secret file until an explicit `Client.Connect`; inline tokens, arbitrary headers and executable commands are not supported by this configuration version.

## Document contract

The document is one JSON object with `version: 1` and between 1 and 16 `servers`. Unknown fields, duplicate fields, null values, unsupported versions, trailing documents/garbage, excessive nesting and documents over 1,048,576 bytes are rejected. Field errors do not reproduce rejected values or raw document content. File access errors retain their underlying filesystem cause.

| Server field | Default | Validation |
| --- | --- | --- |
| `name` | Required | Unique, matching `[a-z][a-z0-9_]{0,31}` |
| `url` | Required | Absolute HTTPS URL, or HTTP with a literal loopback IP for local tests; no URL credentials, query or fragment; explicit ports range from 1 to 65,535 |
| `token_file` | Required | Absolute path on the PentAGI host/container filesystem; no NUL byte; existence and credential contents are not inspected here |
| `connect_timeout_seconds` | 10 | Integer from 1 to 3,600 |
| `discovery_timeout_seconds` | 30 | Integer from 1 to 3,600 |
| `call_timeout_seconds` | 60 | Integer from 1 to 3,600 |
| `max_catalog_bytes` | 1,048,576 | Integer from 1 to 16,777,216 |
| `max_result_bytes` | 1,048,576 | Integer from 1 to 16,777,216 |
| `max_tools` | 128 | Integer from 1 to 1,024 |
| `max_pages` | 32 | Integer from 1 to 1,024 |

Missing numeric settings receive defaults; explicit zero is rejected rather than interpreted as unbounded. These are the initial integration's operator-control ceilings, not claims about limits of MCP or REA. Runtime configuration exposes timeout values as `time.Duration`. S1.2 enforces operation/HTTP body bounds; S1.4 `RefreshCatalog` also enforces aggregate catalog bytes, `max_tools`, `max_pages`, cursor limits and schema admission across the complete traversal.

Only literal loopback HTTP addresses are accepted, including IPv4-mapped loopback. A name such as `localhost` is not resolved or assumed to be local. Non-loopback HTTP is rejected. Client HTTPS uses certificate verification and bearer headers; production deployment, server-side authentication, approved tools, workspace binding and disclosure controls still require the later milestones. The loader supplies none of those authorizations.

## Pinned SDK and transport

The direct dependency is official `github.com/modelcontextprotocol/go-sdk v1.9.0`, tag commit `a6e937f87440453759a4f21604ee9640372d350d`, pinned in `backend/go.mod` and authenticated by `backend/go.sum`. It requires Go 1.25 or newer; these checks used the repository's Go 1.26.5. Its required JWT version raises the application's shared `github.com/golang-jwt/jwt/v5` from 5.2.2 to 5.3.1; existing authentication race tests and application compilation passed. No source was imported from PentAGI PR #393.

The initial qualified protocol is exactly `2025-11-25`, explicitly requested in the initialize handshake and checked on the reply. A different version or absent tools capability makes the connection unusable. This is a local fixture qualification, not a claim of compatibility with REA's TypeScript SDK or the x64dbg plugin. The client advertises no roots, sampling or elicitation capability. It discards SDK diagnostic logs and does not forward remote initialization instructions to a model.

Only Streamable HTTP POST operations and owned session DELETE cleanup reach the configured URL. Standalone SSE, HTTP redirects, GET stream resumption, ambient proxy configuration, OAuth discovery/refresh, legacy SSE, stdio fallback and automatic reconnect are disabled or refused. SDK retries are disabled independently of the HTTP method/ownership gate. Successful JSON and SSE replies with LF/CRLF framing are covered by tests. An interrupted stream or uncertain call is never replayed.

The pinned upstream [LICENSE](../../licenses/modelcontextprotocol-go-sdk-v1.9.0.LICENSE) is preserved verbatim. Its text records an MIT-to-Apache-2.0 transition, retained MIT contributions and CC-BY-4.0 documentation terms; do not replace it with a blanket MIT assertion. Packaging/report generation must retain the appropriate notice when M02 makes the library reachable from the shipped application.

## Client ownership and budgets

`NewClient(ServerConfig)` validates complete metadata without credential or network access. `Connect(ctx)` reads one nonempty printable ASCII bearer token from a local regular file, capped at 8,192 bytes before trimming outer whitespace. Credentials appear only in the Authorization header. Client errors contain stable categories and numeric HTTP/RPC codes, without token contents, endpoint URLs, raw request arguments or remote error bodies.

`Connect`, `ListToolsPage`, `RefreshCatalog` and `CallTool` serialize through one connection. Their configured deadlines include time waiting for that slot. Caller cancellation or `Close` cancels local HTTP work. Initialization and one discovery-page response each use `max_catalog_bytes`; a call uses `max_result_bytes`. These byte counts cover the full HTTP body, including RPC/SSE framing, not just text content. Declared lengths and chunked/SSE reads are bounded, with one extra byte read to detect overflow; response headers have a separate 64 KiB limit. Outbound RPC envelopes are bounded by the same operation budget, so arguments that fit on their own can still be rejected before dispatch. SDK decoding and bounded wire observation allocate additional memory within these finite payload ceilings; the byte setting is not a process RSS limit.

`ListToolsPage(ctx, cursor)` returns one SDK-decoded page and next cursor. It does not follow cursors or publish an approved inventory. The SDK can filter invalid tools before returning its typed page. S1.4 `RefreshCatalog` compares the complete bounded wire inventory with the typed page, validates all pages and atomically publishes an inert copied snapshot. `max_tools`, `max_pages`, aggregate discovery limits, stable names, schema/provider compatibility and contract fingerprints are not implemented by this page seam.

`CallTool(ctx, name, json.RawMessage)` requires a JSON object and preserves SDK content plus structured data, including large JSON integers. It does not validate REA Evidence, authorize a tool, sanitize model output or establish target identity. `isError` returns the failure result alongside a typed `tool_error`; its content remains untrusted. Transport, timeout, malformed-result and budget failures retire the connection. A received RPC error or tool failure does not by itself retire it. Replacement after uncertainty requires closing this client and explicitly constructing/connecting another; there is no reconnection loop.

[`RequestError`](../pkg/mcp/errors.go) separates `not_dispatched`, `unknown` and `reply_received`. An HTTP send attempt is conservatively unknown on failure even when the remote operation might not have started. A remote RPC error is distinguished from SDK-synthesized network errors through the bounded wire reply. S1.5 also rejects missing/null/mistyped text fields before SDK normalization and prevents detached SDK requests from outliving their original operation owner. `reply_received` establishes a protocol response, not successful analysis, native target readiness or confirmed cancellation.

`Close(ctx)` seals admission immediately, cancels local operations and owns asynchronous teardown. A cancelled wait returns `cleanup_pending`; another `Close` can await the same teardown without replaying DELETE. Remote DELETE has a separate deadline of at most `min(connect_timeout, 5 seconds)` under this SDK. Failed initialization may also perform that bounded cleanup after the connect deadline, so callers must allow cleanup headroom. Keep the client until teardown settles. S1.5 retains failed SDK-internal initialization DELETE outcomes even without a returned session, and closes idle connections before DELETE to avoid HTTP/1 queuing behind remote cleanup. Repeating `Close` awaits/reports the same attempt; it does not retry unconfirmed remote cleanup automatically. Local credential-file access assumes an operator-controlled regular file; network deadlines are not a guarantee against a stalled host filesystem. Closing the MCP session never asserts that REA, the Windows debugger or a debuggee was stopped or cleaned up.

The [post-completion audit](mcp-stage1-audit.md) strengthens the selected wire profile independently of the SDK's broader decoder. Replies are bounded to 32 nesting levels and 65,536 JSON values as well as the configured body limit; duplicate JSON keys and case aliases of reserved envelope/result/text fields are rejected. Initialization identity needs canonical, nonempty string `name`/`version`. Present `isError` must be boolean and present `structuredContent` must be an object under the selected 2025-11-25 contract. `resultType`, `inputRequests` and `requestState` are refused because the newer continuation workflow is not negotiated. Malformed/future replies produce nil results and unknown outcomes and retire the client without replay. Valid empty content, Unicode observations and SSE comment heartbeats remain supported. This does not add semantic Evidence, output-schema, media or resource-consumer validation.

## Contract approval

S2.1 adds an immutable, default-deny operator contract policy and `Client.CallApprovedTool`; see the [policy contract](mcp-policy.md). It requires a current internal catalog, exact server/raw-tool/fingerprint grant and the catalog's mapped model name. Admission is checked inside the shared operation slot before HTTP dispatch. S2.2 adds [live scoped authorization](mcp-authorization.md) through `PolicyAuthority` and `CallAuthorizedTool`: exact tenant/user/agent-role grants, atomic replacement/revisions and final authority checks at HTTP attempt time. The low-level `CallTool` and snapshot-only `CallApprovedTool` APIs do not enforce live revocation. S2.3 adds [fixed-owner workspace binding](mcp-binding.md) through private-client `BoundWorkspace` operations and an authenticated synthetic endpoint profile. S2.4 adds [durable Linux host-local ownership and verified recovery](mcp-recovery.md). Production configuration/authentication/storage routing and agent consumers remain later milestones; this is not completed production authorization.

## Validation

Tests live beside their source in `pkg/mcp/*_test.go`, with shared endpoint helpers in `fixtures_test.go`. They exercise public config/client APIs and the HTTP RoundTripper boundary against isolated loopback fixtures, plus a real server from the pinned Go SDK. S1.3's reusable [mock harness](mcp-mock.md) has its own tests under `internal/mcptest/`. Run from `backend/` with the repository's Go toolchain and permission to bind loopback ports:

```bash
go test -race ./pkg/mcp/...
go vet ./pkg/mcp/...
go test -race ./pkg/server/auth
go build -trimpath -o /tmp/pentagi-check ./cmd/pentagi
```

S2.5 adds an explicitly enabled metadata-only application startup caller; the agent executor still has no MCP registration. S1.3 adds a reusable [deterministic mock harness and independent corpus](mcp-mock.md) under `internal/mcptest/`, retaining these smaller S1.2 fixtures for focused transport regression tests. S1.4's [catalog contract](mcp-catalog.md) records complete discovery and the explicitly selected non-strict DTO schema profile. S1.5 lifecycle qualification is complete as recorded in the [Stage 1 audit](mcp-stage1-qualification.md). Production approval/binding, agent/model tests, live provider conformance, Docker deployment and actual REA/x64dbg qualification remain pending. No migration, generated API output, installer embedding or frontend file changed.

S1.1 validation on 2026-12-07 passed with Go 1.26.5: package race tests (two top-level tests, 76 subtests), vet, build, gofmt and loading the inactive example through the public API. Ten deliberately broken guards/defaults were detected in an isolated throwaway copy; baseline/restored controls passed, with production code unchanged by the mutation runs. This does not establish network, model, Docker, REA or x64dbg compatibility.

S1.2 validation on 2026-12-07 passed with Go 1.26.5: package race tests (21 top-level tests, 115 subtests including S1.1), vet, application compilation and the existing authentication race suite. Twenty-two targeted fault mutations produced test failures in a throwaway tree; baseline/restored controls passed and production hashes stayed unchanged. One fault deliberately disables both independent stream-resumption defenses together. The sweep used sequential 60-second / 1 GiB process-family limits; it is not an exhaustive mutation score. [Structured validation evidence](mcp-client-validation.json) records commands, passing test names, mutations and source hashes. The full backend suite and live dependency tiers were not run.

S1.4 adds complete catalog traversal with wire/SDK inventory comparison, aggregate budgets, atomic publication/history, explicit name mappings and whole-contract fingerprints. Schema projection is limited to `portable_object_v1`; it preserves supported constraints and refuses unsupported/strict profiles. [Catalog validation evidence](mcp-catalog-validation.json) and a [raw race report](mcp-catalog-race.jsonl) record the current qualification. Earlier milestone reports retain their original source hashes; they are historical evidence, while S1.4 records changed client/HTTP code. Stage 1 qualification is complete through S1.5; the final audit preserves the boundaries of shared acceptance criteria.

The [audit validation addendum](mcp-stage1-audit-validation.json) and [audit race report](mcp-stage1-audit-race.jsonl) record the remediated source and checks. Prior S1.1–S1.5 evidence files retain their historical hashes.

The [S2.1 validation manifest](mcp-policy-validation.json) and [race report](mcp-policy-race.jsonl) qualify the client/policy revision after approval-gate implementation, including Stage 1 regressions. Audit and earlier milestone reports retain their historical snapshots.

The [S2.2 authorization manifest](mcp-authorization-validation.json) and [race report](mcp-authorization-race.jsonl) qualify the subsequent client/HTTP/live-authority revision, including all earlier component regressions. Production consumers need the live authorization entry and upcoming workspace/disclosure gates.

The [S2.3 binding manifest](mcp-binding-validation.json) and [race report](mcp-binding-race.jsonl) qualify the subsequent client/catalog/HTTP/owner-binding revision and authenticated synthetic endpoint. Use bound operations for owner-facing dispatch; disconnect/Close never release the reservation. S2.4 now adds durable local recovery/release below; real server qualification remains open.

The [S2.4 recovery manifest](mcp-recovery-validation.json) and [race report](mcp-recovery-race.jsonl) qualify the current durable journal/binding/recovery snapshot and preceding regressions. The [recovery contract](mcp-recovery.md) defines explicit fresh creation versus existing Open, blocked restart, unknown-intent retention, atomic verified generation recovery/release and Linux local filesystem limitations. Startup remains inactive; S2.5 production wiring/integration qualification is next.

The [S2.5 deployment contract](mcp-deployment.md), [manifest](mcp-deployment-validation.json) and [integration race report](mcp-deployment-race.jsonl) qualify the current startup/configuration/installer revision and earlier component regressions. The operator-only profile registers no agent tools; Stage 3 native executor/outcome/disclosure integration is next.

The [Stage 2 audit](mcp-stage2-audit.md) rejects case aliases recursively in operator transport/deployment documents and journal records. It also qualifies scoped maintenance, explicit transition-bound recovery, protected application paths and startup preflight; the [audit manifest](mcp-stage2-audit-validation.json) records the current source snapshot.
