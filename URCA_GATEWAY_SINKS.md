# URCA U0.3.5: data sinks, limits and consolidated evidence

Status: complete for the isolated feasibility unit, with measured limitations, on 2026-12-10. [The validation and consolidation manifest](URCA_GATEWAY_SINKS_VALIDATION.json) identifies the exact artifacts, three profiles, 91 cases, cleanup and remaining gaps. This completes the U0.3 feasibility group. U0 remains in progress; U0.4 implementation and trust decisions is next. Production gateway/domain qualification remains U3, and native/provider qualification remains U4 and later.

## Artifact and experiment

The unchanged headless gateway is source `51882729b20d7b99d4197551457bce75c2ba89dc`, binary SHA-256 `b11210c085a4e7a64b7231081d32152ee320c0f1286d3b54fa36c777c2ec9e32`. The unchanged U0.3.4 fixture is binary SHA-256 `e54ecfb89b31ee85e44bc258d7b5d4ccc8043735e3ac63fc9f02af7565d5c2af`, using Go MCP SDK v1.9.0 and JWT v5.3.1. [The new harness](integrations/urca/sinks/README.md) uses raw MCP HTTP and a separate Go 1.26.5 standard-library OTLP HTTP receiver. Each selected initialization requests and accepts `2025-11-25`.

Each run owns three nonroot, resource-bounded, read-only, capability-dropped containers sharing a private `network=none` namespace. There are no published host ports, external routes, Docker socket mounts, production credentials or model/native targets. The local provider has an independent effect ledger. Two synthetic signed callers, an expired token, an argument marker and exact retained synthetic evidence distinguish authorized delivery, rejected disclosure and telemetry capture. The diagnostic provider derives its native marker from the submitted key; this is a synthetic body-capture control, not an independently originating native secret.

## Selected sink measurements

| Profile | Stdout | OTLP logs and traces | Admin/stats/readiness | SQLite request log |
| --- | --- | --- | --- | --- |
| Minimal, 83 cases | Access logs disabled; no argument/evidence/bearer/session hits | Exporters absent; private receiver gets zero requests | All six sampled surfaces refuse connection | Disabled; no database file |
| Metadata, four cases | Selected tool name and built-in metadata; no argument/evidence/bearer marker; raw MCP sessions present | Both signals received; no body/bearer markers; raw MCP sessions present | Six surfaces return HTTP 200 without authentication inside the private namespace | Schema created; zero request/payload rows; search empty |
| Capture diagnostic, four cases | Explicit CEL arguments/result/authorization expressions emit argument marker, native marker, exact evidence base64 and bearer tokens | Both signals emit the same body markers and bearer tokens | Same six reachable surfaces; no tested body/private-authority markers in their responses | Schema created; zero request/payload rows; search empty |

The six surfaces are `/config_dump`, `/api/config/effective`, `/api/logs/search`, POST `/logging` without a level change, `/metrics` and `/healthz/ready`. No authentication header is supplied to those requests. This measures reachability in the selected namespace, not external exposure or every admin operation. The config endpoints disclose topology and policy. A production trust decision must govern access and configuration changes because adding capture expressions changes the authorized data sinks.

No private provider key, signing PEM or AES session key is found in the selected stdout/protobuf-string/admin/metrics/database captures. The capture profile deliberately copies originating bearer tokens, including a rejected expired token, into stdout and OTLP. The metadata profile demonstrates that omitting body expressions still leaves raw MCP session identifiers in default telemetry fields. The minimal profile suppresses those measured sinks. None of these observations proves a universal default leak or universal absence of secrets.

The SQLite result is a limitation, not successful sensitive-record redaction: the pinned binary creates the tables but does not persist these MCP route requests, despite enabled logging and explicit capture expressions. [The emitting path](../agentgateway/crates/agentgateway/src/telemetry/log.rs) restricts database logging to selected LLM/discovery/local routes. Its behavior on actual LLM routes, alternate database backends or future binaries is unqualified. The selected OTLP HTTP receivers return successful empty protobuf acknowledgements; collector failure/retry/drop behavior is outside this check.

## Measured limits

| Boundary | Observed result |
| --- | --- |
| Original direct HTTP body | Padded 16,383 and 16,384-byte valid requests succeed; 16,385 bytes returns 413 before domain dispatch |
| Original gateway HTTP body | The same padded 16,385-byte request succeeds after gateway JSON reserialization; the upstream fixture bound does not constrain original client bytes |
| Large semantic arguments | A 17,000-byte payload produces HTTP 413 on direct and gateway routes, with no admitted operation or provider effect |
| Fixture payload | 256 UTF-8 bytes accepted; 257 rejected; 128 `é` characters accepted and 129 rejected, demonstrating byte counting |
| Fixture client key | 64 ASCII bytes accepted; 65 rejected |
| Operation budget | 49 ms and 5,001 ms rejected; selected 50 ms and 5,000 ms calls complete; these samples do not prove hard elapsed deadlines |
| Operation count | 64 admitted operations/64 effects; the next new intent returns `operation_budget_exhausted` with no work |
| Retained access at capacity | Identical intent still returns the same completed operation as a duplicate; retained evidence read returns exact original bytes; neither adds an effect |

The minimal run has 83 cases and 64 effects; metadata and capture have four cases/one effect each. All rejected argument/count cases add zero admitted operations and effects. Cross-owner reads return `operation_not_accessible` without evidence; expired-token calls return HTTP 401 without work. These counters describe the frozen single-process fixture.

The 16 KiB inline facts, 8/16 KiB evidence-page, one-MiB retained representation, module row counts and 64 KiB SDK event settings in earlier drafts are not all runtime-qualified here. U0.3.2 proved exact small retained-byte paging; U0.3.4 proved selected timeout/cancellation outcomes. This probe adds original-body/argument/operation-count measurements. Original-body enforcement, arbitrary large streams/events, compressed input, header limits, retention quotas, model context fit and worst-case CPU/memory/elapsed behavior still need enforceable contract/deployment tests. These gaps are inputs to U0.4/U1/U3 rather than implied support.

## Validation and cleanup

[The independent checker](integrations/urca/sinks/validate.py) verifies literal marker bytes/digests, scoped rejection, independent effect counts, direct/gateway boundary outcomes, all selected sinks, pre-redaction credential-hit inventories, configuration isolation and owned cleanup. [Eight altered-evidence controls](integrations/urca/evidence/u035/evidence-mutations.json) each fail, covering concealed capture, metadata body injection, bearer concealment, body-size misstatement, extra effect, failed cleanup, cross-owner disclosure and private material export. The collector's public HTTP tests pass with `-race`; `go vet` passes. [Six source mutations](integrations/urca/evidence/u035/collector-mutations.json) each fail in disposable network-disabled, memory/time-bounded containers. The collector tests do not use dates or the local timezone.

Exported evidence is under [U0.3.5 evidence](integrations/urca/evidence/u035/). Credentials and raw session values are replaced after counting their occurrence. OTLP exports retain printable string projections plus the raw receipt length/digest, not valid redacted protobuf or complete schema decodes. Raw OTLP files, SQLite files, signing/token/provider files and owned containers are removed. Synthetic evidence, projected captures, public JWKS, independent journals, source and selected configuration remain. The manifest separately hashes exported bytes; a digest of a private receipt is not its exported representation.

All nine final runtime containers and the source-mutation containers were removed; each final runtime ID was independently checked absent. Earlier owned exploratory runs are accounted for in [the cleanup review](integrations/urca/evidence/u035/cleanup-review.json). No U0.3 probe container remains in the final inventory. Prior U0.3.2, U0.3.3 and U0.3.4 manifests and all 140 files they hash still match. Their focused authority/continuity reports retain their historical scope. Reusable image, identified executables and ignored dependency/build caches are retained; no lab state or unrelated Docker resource was reset.

## Consolidated handoff

The [compatibility record](URCA_GATEWAY_COMPATIBILITY.md) now indexes U0.3.1–U0.3.5 and their exact evidence. The feasible fixture baseline is one stateful target, conditional naming, strict original-origin JWT passthrough, fixture-validated current scope, private zero-TTL hints, no fallback cache, zero automatic retries, explicit operation keys and disabled body telemetry/admin listeners. This is evidence for a decision, not a production technology or trust-model selection.

U0.4 must disposition SDK schema precision loss; gateway metadata/capability transformations; stale warm catalog visibility and session-management limits; deployment/credential/data-sink trust; original-request bounds; and durable intent, uncertain outcomes and cleanup ownership. Native identity, native stop, real failover, arbitrary revocation races and crash/multiprocess recovery remain unqualified. U1/U3 must turn supported choices into strict schemas, limits and conformance/runtime tests. U0.5 must reconcile the draft and create the U1 breakdown before U0 can close.
