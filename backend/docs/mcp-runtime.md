# Owned MCP runtime and operator controls

S3.4 adds an explicit authenticated local-mock execution lane to the running application. A flow's MCP tab can prepare its mounted synthetic endpoint, run one deterministic observation, inspect retained untrusted output, halt further admission and reconcile sanitized native tool-call logs. The normal primary, assistant and pentester automation paths continue to use their existing executors. A real provider, REA process or debugger is not selected by these controls. Stage 3’s applicable local/mock profile is completed by [S3.5 workflow qualification](mcp-workflow.md).

Read the [deployment](mcp-deployment.md), [invocation](mcp-invocations.md) and [disclosure](mcp-disclosure.md) contracts before changing this lane. The [validation manifest](mcp-runtime-validation.json) and [race report](mcp-runtime-race.jsonl) record the qualified source snapshot and limits.

## Components and control flow

| Owner | Contract |
| --- | --- |
| [`cmd/pentagi/main.go`](../cmd/pentagi/main.go) and [`controller/flows.go`](../pkg/controller/flows.go) | Inject the one default-disabled deployment owner through an optional controller constructor setting |
| [`controller/mcp.go`](../pkg/controller/mcp.go) | Verify exact authenticated flow ownership, derive trusted routing, serialize flow operations, construct the native executor/log worker, run the local script and reconcile metadata |
| [`providers/mcp_runtime.go`](../pkg/providers/mcp_runtime.go) | Invoke the production performer with a marked deterministic local provider, one approved fixture tool call and a completion that quarantine withholds |
| [`mcp/operator.go`](../pkg/mcp/operator.go) | Derive mounted owner/role/generation/revision, expose bounded truthful state, explicitly prepare the loopback mock and halt admission |
| [`mcp/results.go`](../pkg/mcp/results.go) | Persist immutable private envelopes and receipts, enforce original owner/generation on reads, and link orphan native row identities without changing outcomes |
| [`services/mcp.go`](../pkg/server/services/mcp.go) | Expose authenticated REST controls with exact body fields, privilege checks, bounded requests and constant error responses |
| [`mcp-provider.tsx`](../../frontend/src/providers/mcp-provider.tsx) and [`flow-mcp.tsx`](../../frontend/src/features/flows/mcp/flow-mcp.tsx) | Poll only the mounted MCP panel, clear state on flow navigation, preserve integer tokens and render retained bytes as escaped plain text |

A run follows the existing production performer → custom executor → durable invocation claim → native tool-call row → owned MCP attempt → typed outcome path. Only `fixture_metadata` with the literal `synthetic-x64-001` input is scripted. The mounted role must be `pentester`; the server must be a literal loopback endpoint with the `local_mock` disclosure profile and the qualified `pentagi-mcp-mock` version `1.0.0` identity. Current exact contract approvals remain mandatory. Discovery never creates an approval, and preparation never starts a debugger operation.

The operator setup context denies model/derived-data destinations before setup and observations. The model context is independently narrowed from the incoming request by the mounted executor policy; it cannot widen the setup context. Cancellation joins both contexts. The real custom executor retains its `MCPDisclosure()` capability. Quarantine prevents transcript restoration, message/chain persistence, free-form completion publication, streaming, summaries, memory, Graphiti, native-tool escape and private logs/traces. Sanitized native tool-call rows contain `{}` arguments and outcome metadata. Retained results go only to the private operator store.

## REST contract

The routes live under the existing `/api/v1` authenticated REST group. Both supported authentication modes use the application's existing middleware. Every operation also checks `GetUserFlow` and the returned row's exact user/flow identity and deletion state. Administrator privileges do not permit access to another owner's MCP workspace. HTTP callers cannot choose a server, role, credential, arbitrary tool arguments, recovery verifier or replacement workspace.

| Method and relative path | Privilege | Input and effect |
| --- | --- | --- |
| `GET /flows/:flowID/mcp` | `flows.view` | Return bounded owned metadata and native log dispositions; no result body |
| `POST /flows/:flowID/mcp/prepare` | `flows.edit` | Explicitly initialize/discover the mounted loopback mock using current expected tokens |
| `POST /flows/:flowID/mcp/run` | `flows.edit` | Run the single local scripted observation with expected tokens and a nonzero UUID `request_id` |
| `POST /flows/:flowID/mcp/halt` | `flows.edit` | Seal admission for the expected generation; policy revocation does not strand cleanup |
| `POST /flows/:flowID/mcp/reconcile` | `flows.edit` | Repair eligible native log metadata only after halt and local drain |
| `GET /flows/:flowID/mcp/results/:callID?generation=1` | `flows.view` | Return the original retained untrusted envelope as exact JSON bytes |

Control bodies have only `generation`, `policy_revision` and optional `request_id`. Generation and revision must be positive exact unsigned integers; the documented/UI representation is a decimal string, such as `{"generation":"1","policy_revision":"2","request_id":"304ca0d5-1d51-4d13-9cc9-10e2ef0baeed"}`. Bodies are limited to 1 KiB. Duplicate, unknown and case-aliased keys, trailing JSON, fractions, exponent notation and integer overflow are refused. All controls have a 30-second request deadline. Halt ignores the policy revision after parsing the positive token, so a revoked revision still permits cleanup for the current owner/generation.

State/actions use the usual success wrapper. Result reads use a raw JSON response so opaque Evidence fields and integers above JavaScript's safe range survive unchanged. The UI fetches text without Axios JSON conversion and displays it in a React `pre`, without HTML/Markdown interpretation, URI retrieval, export or local-storage persistence. Generations, revisions and native row IDs in metadata are decimal strings. Responses are `no-store` and `nosniff`. Errors expose fixed text and no private paths or remote result text.

A run's call ID hashes the full tenant/user/flow owner and canonical request UUID. Repeating the same accepted request key consults the existing durable invocation instead of dispatching again. A distinct key requests a new observation. The frontend never automatically retries a POST. A lost response is resolved by inspecting status; a repeated HTTP request must retain the original key to preserve its identity. A stale generation or revision is refused before new work, and a halted, blocked, busy, unapproved or unavailable owner cannot run.

## Truthful state and halt

The panel distinguishes disabled, unprepared, approval-required, mock-ready, busy, recovery-required, halted and storage-unavailable states. Readiness is scoped to this synthetic lane. `native_readiness` remains `unverified`, and `native_cancellation` remains `unconfirmed`, including after a successful local halt. Owner/workspace/instance identity, policy revision, pending/unknown work, local-close completion, cleanup requirements, retained-result receipts and native-row consistency are separately visible.

Halt bypasses the per-flow run lock. It durably seals admission before cancelling local work, preserves ownership and does not assert that native work stopped. It remains available while a run is pending and after tool-policy revocation. It does not release a workspace, delete results, reconnect or supply a recovery proof. Restored owners stay blocked. Verified recovery remains the trusted Stage 2 maintenance API; there is no HTTP replacement/release endpoint.

Status returns at most the newest 100 owned invocations and reports truncation and total count. A receipt means publication committed; the actual bytes are reverified on every explicit read. The UI does not infer that a receipt alone proves an artifact remains readable. A native row is separately classified `missing`, `unavailable`, `running`, `consistent` or `conflict`.

## Private retention and crash ordering

Results live under `MCP_STATE_DIR/results`, outside served static, resource, flow-file, memory and report trees. The directory must be private `0700`; artifacts must be regular private `0600` files. `os.OpenRoot` confines access and reads reject symlinks, public permissions, invalid JSON, changed size or changed digest. Filenames hash the full owner, binding record and call ID, without caller-supplied paths. Reads require the retained original invocation generation and exact mounted owner, including after a blocked restart.

A result must match a completed owned reply and its canonical version, untrusted marker, server, call ID, generation, contract hash and mapped model name. Publication writes an exclusive temporary file, syncs and closes it, hard-links it to an immutable final name without replacement, removes the temporary name, syncs the directory and then atomically commits the receipt to the binding journal. Receipts store only digest and byte count. Repeating publication checks the existing bytes rather than trusting an old receipt.

A crash before the journal receipt can leave an unserved orphan. It does not authorize redispatch. A crash after the receipt retains a readable result on restart if integrity still holds. A reply stays `reply_received` even if publication or a later native database update fails. Runtime publication failure seals further work and returns a refusal; it does not fabricate a result, downgrade known observation to unknown or retry the native operation.

Limits are 2 MiB per envelope, 128 directory entries including pending/orphan files and 32 MiB total directory bytes. Retention never evicts automatically. Full, malformed or insecure storage refuses publication. Preserve this private state and its journal together; backup/rotation, migration, multi-host storage, encrypted retention and deployed-volume failure qualification are not supplied by this milestone. Do not remove unknown native ownership records to free artifact space.

## Reconciliation and remaining work

Reconciliation requires current owner/generation/revision, a sealed binding, completed local close and no live operation. It reads at most the durable 4,096-invocation bound, repairing at most 100 eligible running rows per request. Later calls skip settled rows and can reach older entries. Missing rows are reported, foreign rows are refused and mismatched call ID, tool name, `{}` arguments or completed outcome are preserved as conflicts. Matching orphan rows can acquire a durable linkage only under the sealed/drained owner.

Repair copies only the ledger's existing disposition into a running native log row. An incomplete/unknown intent remains incomplete/unknown; a known reply remains known. A finished/failed conflicting row is never overwritten. There is no endpoint request, target reconnection, native cancellation claim, outcome inference from database text or tool retry during repair. The journal and PostgreSQL remain separate commits, so interrupted repair can be retried as metadata maintenance under the same safeguards.

S3.5 must qualify the complete scripted investigation/report and the applicable Stage 3 acceptance matrix. Real provider tool-schema consumption, live PostgreSQL/Docker behavior, deployed authentication/browser sessions, real REA Evidence access, native debugger readiness and Windows/x64dbg remain separate qualification tiers. Swagger is regenerated with CLI `v1.8.12` and `--parseDependency --parseInternal --parseDepth 2 -d cmd/pentagi,pkg/server/services`; no Go runtime dependency or GraphQL schema changed. The generated document retains all previous paths and adds six MCP paths.

S3.4 validation on 2026-12-08 passed eight new backend public-entry tests/13 subtests and three new UI tests. The eight affected backend race packages passed 687 top-level tests and 2,938 subtests; one live Docker preparation test skipped because no daemon was available. Sixteen selected backend faults and three UI faults triggered failing tests in sequential throwaway copies, with passing baseline/restored controls, unchanged source hashes and 60-second / 1 GiB process-family bounds. Twenty UI navigation regressions, frontend typecheck/lint/format/build, affected Go vet, server/installer builds, compatible Swagger regeneration and 544 local documentation links passed. Complete report, live PostgreSQL/Docker, deployed authentication, real provider and native debugger tiers remain unexecuted.

## S3.5 investigation/report qualification

The [workflow contract](mcp-workflow.md) and [validation manifest](mcp-workflow-validation.json) qualify the complete deterministic investigation/report lane and map applicable T06–T21 contributions and remaining tiers. A separate authenticated investigation action preserves the original untrusted envelope beside its private report, with a distinct action-key identity. Cancellation after observation retains bytes without claiming a completed report and seals further admission. Unknown replies cannot fabricate reports. Earlier milestone records remain historical snapshots; real provider, native Evidence, live Docker/PostgreSQL and deployed-stack qualification remain explicit separate gates.

## Stage 3 audit follow-up

The [Stage 3 audit](mcp-stage3-audit.md) and [audit evidence](mcp-stage3-audit-validation.json) add truthful owned unbound state, read-only artifact-capacity preflight and complete available envelope/digest/error-semantic checks at publication. Status does not create artifact directories. New work requires a free entry and at least 2 MiB of remaining domain capacity, reserving the maximum envelope size; existing owned artifact reads retain their original integrity/authorization rules. Private storage can still fail after preflight, so publication failures continue to seal admission. UI retries retain only random delivery UUIDs in session storage, keep action errors through polling and reject stale result selections or access-invalidated responses.

S4.6 adds the separately selected [`rea_mock` runtime qualification](mcp-rea-workflow.md). Its local script consumes original REA status/module Evidence and separately approved retained source pages through the same performer, durable journal and private operator controls. Its readiness, tool selection and report scope are distinct from the fixture workflow described above; native readiness and remote cancellation remain unverified.
