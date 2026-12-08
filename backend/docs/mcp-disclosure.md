# MCP disclosure and sink policy

S3.3 qualifies disclosure for the controlled Linux/local-mock executor path. The default remains operator-only. Explicit local-mock grants can expose copied tool metadata and optionally canonical result envelopes to a deterministic local provider. MCP-capable chains are quarantined before the first provider call, observation or chain write. Ordinary real-provider controllers inject no MCP configuration; S3.4 supplies a separate explicit local-mock lane, ordinary provider wrappers refuse quarantined inputs, and no real LLM or debugger endpoint is activated. Read the [Stage 3 plan](../../IMPLEMENTATION_PLAN.md#stage-3-smaller-milestones), [invocation contract](mcp-invocations.md) and [deployment contract](mcp-deployment.md) before extending this boundary.

## Policy and trusted inputs

The immutable [`disclosure.Policy`](../pkg/mcp/disclosure/policy.go) is compiled from the mounted workspace's disclosure profile and a narrowing constructor flag. The profile is operator configuration, never an MCP producer field, schema annotation, tool argument, provider/model name or session ID. A copied approved inventory carries it from the owned deployment into the custom/pentester executor. Unknown profiles and attempts to widen operator-only permissions fail closed.

| Input or destination | `operator_only` | `local_mock` |
| --- | --- | --- |
| Default | Shipped operator configuration and zero Go policy | Requires explicit mounted workspace profile |
| Operator result | Optional explicit trusted in-memory `OperatorResult` callback | Same |
| Model tool metadata | Denied before any provider call | Allowed only for a provider implementation carrying the local mock marker |
| Model result bodies | Denied; constructor `ShareResults=true` is refused | Requires both `MockExecution=true` and `ShareResults=true`, plus inherited model scope |
| Native tool-call status and invocation journal | Bounded control metadata only; arguments are `{}`, results are disposition metadata | Same; original/derived result bodies never enter these stores |
| Chain/message storage, summaries, memory/embeddings, Graphiti, report/file export, logs and telemetry | No raw/derived MCP-chain data | Same; model permission never implies permission for another sink |
| Native tool dispatch from a quarantined chain | Denied | Denied, including apparently harmless completion/report tools |
| Ordinary provider wrappers | Refuse quarantined input before model generation or telemetry | Same; the local double does not use an ordinary provider wrapper |

`MCPPreviewConfig` remains trusted Go constructor input. `ShareResults` narrows the mounted ceiling and defaults false. `OperatorResult` defaults nil; there is no ambient operator/storage destination. The callback receives a private copy, must honor its bounded context and is trusted to deliver only to its approved operator destination. Its error is reduced to a boolean acknowledgment and cannot enter model output, logs, retry or argument repair. This milestone supplies no automatic operator file publication, retention service or authenticated result-read API; S3.4 owns those controls. Custom Go code already capable of arbitrary I/O remains trusted and must not bypass these contracts.

A `local_mock` label does not establish endpoint identity or grant network access to a real model. The performer requires the explicit `MCPMockProvider()` implementation marker; a provider name resembling a mock does not qualify. The marker is a trusted Go seam, not a security attestation against malicious Go code. Both ordinary model wrapper entries independently refuse a quarantined context. Real provider disclosure requires a separately implemented and qualified policy, not changing a model name, endpoint string or constructor boolean.

## Context ownership and destination checks

`disclosure.Restrict` creates a private context scope. Nested scopes intersect permissions and cannot widen an inherited denial; a lower-level operator entry cannot erase model-origin provenance. `context.WithoutCancel` retains the scope. Unrestricted native contexts keep their existing behavior. Unknown destinations in a restricted scope deny. Native status writes remain a separate, explicitly sanitized control channel.

The real custom executor exposes `MCPDisclosure()`. Trusted executor wrappers must forward this capability. The performer establishes the scope before reading execution context or emitting a span, checks the mounted model-metadata permission and local-provider marker, and sanitizes errors before returning to a caller outside the scope. An inherited restricted scope is checked even when the nested executor has no MCP tools. Erasing this capability in a custom wrapper before the initial performer entry is unsupported trusted-code behavior; S3.4 must retain it through authenticated runtime wiring.

| Source boundary | Enforcement |
| --- | --- |
| [`tools/mcp.go`](../pkg/tools/mcp.go) | Compile the mounted ceiling, reject constructor widening, copy configuration and retain the disclosure capability |
| [`tools/executor.go`](../pkg/tools/executor.go) | Apply the executor policy to remote calls; refuse all native handlers in a quarantined context before parsing, observations, log writes or memory storage |
| [`tools/mcp_execution.go`](../pkg/tools/mcp_execution.go) | Keep native records status-only; deliver independent envelope copies only to the explicitly granted model/operator destination; preserve known outcome on publication error |
| [`providers/performer.go`](../pkg/providers/performer.go) | Admit the local provider before using its tools, keep original MCP-chain arguments in memory, suppress streaming and database chain/usage writes, disable compaction/summaries/mentor/reflector routes, skip Graphiti before formatting or I/O, and suppress free-form completion publication |
| [`providers/provider/wrapper.go`](../pkg/providers/provider/wrapper.go) | Refuse both ordinary prompt and chain generation entries before options, generation telemetry or model I/O |
| [`observability/obs.go`](../pkg/observability/obs.go) | Replace restricted observations with a noop writer, return nonrecording spans, refuse OTel log export and use a private discard logger with no process-wide hooks |

The entire MCP-capable chain is quarantined, including initial input, producer descriptions/schemas, model arguments, thinking, malformed arguments, result bodies and derived model responses. Redacting one tool response cannot make arbitrary derived text safe. Consequently, a local model cannot copy an observation into a native file/terminal/report/memory call. Even a completion barrier cannot invoke its native handler while restricted. Ordinary native flows still use their existing tools and storage; the affected regression suites qualify that behavior.

The controlled performer may continue the in-memory conversation with the permitted local double, but it stores no raw chain or free-form completion and emits no stream to the existing message transport. Status remains available through the invocation ledger and sanitized native tool-call row. This does not complete an attributable report or an operator UI; those remain S3.4/S3.5 work. No frontend, GraphQL/REST schema, migration, sqlc output or installer setting changes are needed here.

## Result envelope and original provenance

The [invocation capture seam](../pkg/mcp/invocation.go) receives a copied canonical SDK tool result only when a result was actually observed. It is a trusted Go receiver, not a serialized model option. Unknown transport work, RPC errors without a tool result, duplicates and restored intent produce no fabricated observation and do not replay publication. Capture does not change durable invocation delivery semantics. A known result can still be delivered to its explicitly permitted destination when completion persistence fails.

The model/operator envelope includes version 1, `untrusted:true`, configured server and raw/mapped tool names, native model call ID, catalog/contract fingerprints, instance generation, a separately named `canonical_result_sha256`, explicit local omissions and the canonical MCP result. The body preserves content blocks, text-only errors, `isError`, structured content and `_meta`, including opaque source markers, Evidence/parent identifiers, partial flags, producer omissions and large JSON numbers. No reference is dereferenced, fetched or converted into an original Evidence claim. The local hash is not a producer Evidence identifier.

The canonical SDK result is a protocol projection, not a byte-for-byte original wire artifact. `wire_only_fields_not_projected` and `native_identity_unverified` remain explicit local omissions, separate from any producer omissions inside the result. Producer Evidence IDs remain unchanged inside the untrusted result and are never overwritten with the local fingerprint. Real REA Evidence mapping, native identity validation and artifact publication remain later stages.

A permitted model response uses `status:"disclosed_untrusted"` plus its observation envelope. Otherwise the response remains `status:"withheld"` with disposition metadata only. The delivery fields still distinguish `not_dispatched`, `unknown` and `reply_received`; `tool_error`/`rpc_error` remain errors and native failed statuses. `Error()` contains status only. Operator callback failure is an independent acknowledgment and never changes a known reply into an unknown operation. Callback mutation cannot alter a model copy, native log or durable ledger. No bodies are retained for duplicate/restart lookup.

## Qualification and remaining gates

The authenticated mock corpus gains a separately hashed `disclosure` result with synthetic privacy sentinels, opaque original/parent Evidence references, partial output, producer omissions and an exact 64-bit JSON integer. Existing fixtures and pinned downstream source references are retained. The mock still dispatches only its single benign synthetic metadata operation.

Tests in [`policy_test.go`](../pkg/mcp/disclosure/policy_test.go), [`mcp_execution_linux_test.go`](../pkg/tools/mcp_execution_linux_test.go), [`mcp_linux_test.go`](../pkg/tools/mcp_linux_test.go), [`performer_linux_test.go`](../pkg/providers/performer_linux_test.go), [`wrapper_test.go`](../pkg/providers/provider/wrapper_test.go) and [`obs_test.go`](../pkg/observability/obs_test.go) cover defaults, explicit grants, inherited denial, constructor refusal, operator/model isolation, mutation of receiver buffers, text-only errors, partial/provenance preservation, unknown/duplicate behavior, malformed argument fingerprints, private setup errors, denied ordinary models, native handler refusal, chain/stream/summary isolation, an enabled HTTP Graphiti recorder and active OTel/log/observation recorders. Native status and invocation snapshots are checked for fixture sentinels. The invocation/retry tests remain active; production activation is absent.

The [S3.3 validation manifest](mcp-disclosure-validation.json) and [race report](mcp-disclosure-race.jsonl) record the exact source/corpus snapshot, selected bounded sequential fault proofs, passing controls, commands, regression counts and skipped/unexecuted tiers. Earlier manifests retain their historical hashes and scopes. S3.2's scripted test adopts an explicit local-mock metadata grant and now verifies that its attempted native completion is refused; ordinary native continuations are qualified outside quarantine.

S3.4 must establish this boundary before any outer controller/provider observation, loaded-chain handling, stream or export; retain it through wrappers and cancellation; supply authenticated owned status/result/halt controls; and reconcile cross-store crash windows. No claim is made about unlabelled historical data, arbitrary trusted Go/file I/O, hostile providers that forge the Go marker or independent instrumentation that bypasses these entry points. Real providers/endpoints, persistent operator artifacts, deployed-image behavior, complete reports and live Docker remain separately qualified work.

S3.3 validation on 2026-12-08 passed 7 new public-entry tests/17 subtests and requalified two changed tests/three subtests. Complete affected race suites passed 416 top-level tests and 2123 subtests across seven packages. One live Docker preparation test skipped. Twenty-three selected sequential faults triggered failing tests, with passing baseline/restored controls, unchanged source/corpus hashes during the sweep and 60-second / 1 GiB process-family bounds. Affected vet, server/installer builds, formatting and local documentation links passed. Explicit local-model/operator grants preserve canonical untrusted partial/error/provenance data; denied raw/derived sinks remain uncalled. S3.4 authenticated runtime/operator controls are next; production activation remains absent.

## S3.4 runtime integration

The [owned runtime contract](mcp-runtime.md) supplies explicit authenticated local-mock execution, private immutable result publication/reads, exact flow ownership, truthful operator state and halt, and sealed cross-store metadata reconciliation. Earlier milestone validation records remain historical snapshots. Ordinary real-provider automation receives no MCP tools; full investigation/report qualification remains S3.5. No configuration/replacement/recovery HTTP API or real endpoint is introduced.

## S3.5 investigation/report qualification

The [workflow contract](mcp-workflow.md) and [validation manifest](mcp-workflow-validation.json) qualify the complete deterministic investigation/report lane and map applicable T06–T21 contributions and remaining tiers. A separate authenticated investigation action preserves the original untrusted envelope beside its private report, with a distinct action-key identity. Cancellation after observation retains bytes without claiming a completed report and seals further admission. Unknown replies cannot fabricate reports. Earlier milestone records remain historical snapshots; real provider, native Evidence, live Docker/PostgreSQL and deployed-stack qualification remain explicit separate gates.

The [Stage 3 audit](mcp-stage3-audit.md) additionally requires the effective inherited model-result permission before investigation performer entry. Session-retained retry UUIDs are control identities generated by the client; no observed or derived tool data, report or credential is placed in browser storage. The prior raw-result and derived-sink restrictions remain unchanged.
