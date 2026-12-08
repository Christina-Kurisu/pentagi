# Scripted MCP investigation and Stage 3 qualification

S3.5 completes the deterministic local-mock investigation/report lane. The flow MCP panel offers **Run mock investigation**, using one individually approved tool through the production performer, native executor, durable invocation ledger and native tool-call worker. The scripted provider consumes the returned tool response, checks the declared synthetic fixture and produces an attributable operator report. It does not select a real LLM, REA process, Windows target or debugger. Stage 3 is complete only for the applicable Linux host-local/deterministic-mock profile; real provider, native Evidence and deployed-stack tiers remain separately unqualified.

Read the [runtime](mcp-runtime.md), [disclosure](mcp-disclosure.md), [invocation](mcp-invocations.md) and [implementation plan](../../IMPLEMENTATION_PLAN.md#stage-3-smaller-milestones) before changing this path. The [workflow evidence manifest](mcp-workflow-validation.json) owns the current source hashes and validation scope; earlier milestone manifests remain historical snapshots.

## Components and contracts

| Component | Responsibility |
| --- | --- |
| [`providers/mcp_investigation.go`](../pkg/providers/mcp_investigation.go) | Consume the actual tool schema and response through the native performer; validate envelope attribution/digest and construct the typed bounded-scope report |
| [`providers/mcp_runtime.go`](../pkg/providers/mcp_runtime.go) | Share the local scripted-provider performer setup with the original one-step runtime |
| [`controller/mcp.go`](../pkg/controller/mcp.go) | Authenticate exact owner and tokens, reserve the action, independently capture the operator envelope, bind the report to that capture and publish one immutable artifact |
| [`services/mcp.go`](../pkg/server/services/mcp.go) | Route `POST /api/v1/flows/:flowID/mcp/investigate` through existing authentication and `flows.edit` plus exact flow ownership |
| [`mcp/results.go`](../pkg/mcp/results.go) | Reuse the existing confined private file/receipt store, original-generation reads, integrity checks and blocked-restart retrieval |
| [`mcp-provider.tsx`](../../frontend/src/providers/mcp-provider.tsx) and [`flow-mcp.tsx`](../../frontend/src/features/flows/mcp/flow-mcp.tsx) | Send expected tokens and an investigation UUID without automatic POST retry; expose the retained artifact as escaped exact text |

The request uses the existing control body: `generation` and `policy_revision` as positive decimal strings and a nonzero UUID `request_id`. The server derives the mounted pentester role, server and current contract. The investigation call ID hashes the full owner, canonical UUID and literal `mock-investigation-v1` action. Repeating the same investigation key cannot redispatch or replace the stored artifact. The original one-step action has a separate identity, even with the same UUID. Both actions share the flow operation fence, halt controls, current approval checks and default-disabled deployment owner.

The script admits exactly one available function with the approved mapped name. It consumes the actual object schema, including the required `fixture_id`, its single `synthetic-x64-001` enum and refusal of additional properties. It makes one literal tool call. An absent/altered schema stops the investigation before tool dispatch; there is no generic MCP bridge or arbitrary argument selection. The second model turn must contain the matching native tool response. The shared performer retains the existing terminal-MCP handling before fixer/mentor/argument repair, so transport ambiguity cannot become an automatic replay.

The consumer validates the untrusted envelope version, source server/raw tool/mapped name, call ID, contract/catalog fingerprint, instance generation and SHA-256 of the canonical result. It preserves literal text and the original structured producer data, including partial flags, Evidence/parent IDs, omissions and integers above JavaScript's safe range. The complete original result, including metadata not projected into report fields, remains beside the report in the retained envelope. A producer identifier is a retained claim; this workflow does not turn it into verified REA Evidence or dereference it.

## Report and retention behavior

Successful report publication adds `workflow_report` to the original canonical envelope and writes that combined artifact through the existing private operator store. The report records workflow/version, synthetic-only scope, mapped tool/call identity, configured workspace/instance, transport and semantic dispositions, canonical result digest, literal text, producer data, conclusion and limitations. `untrusted` stays true and `native_verified` stays false for every report status. The outer envelope retains its original identity, generation, catalog/contract fingerprints, result and omissions.

| Report status | Required interpretation |
| --- | --- |
| `completed` | Returned metadata matches the declared non-executable 61-byte `synthetic-x64-001` text fixture, its exact digest/architecture/file and the configured mock workspace/instance |
| `partial` | A producer-declared partial observation was received; it cannot establish the complete fixture |
| `summary` | A producer-declared summary was received; it cannot substitute for a complete observation or dossier |
| `tool_error` | The MCP result reports an error; its literal error text is retained without claiming successful observation |
| `unverified` | A known reply does not establish the declared fixture identity, including a wrong workspace or instance |

`completed` describes only the synthetic metadata check. It establishes no debugger compatibility, native target state, vulnerability or bounty eligibility. Missing explicit non-executable status does not satisfy the complete fixture check. Report conclusions are fixed templates chosen from validated disposition and fixture checks; producer text cannot become instructions to other tools or sinks.

The model and operator receive independent envelope copies. The report carries a private copy of the envelope it consumed, and the controller compares it with its independently captured operator envelope before combining them. The operator callback during an investigation acknowledges bounded in-memory delivery, not durable report publication; the receipt is committed only after the model finishes and the combined artifact is stored. Native tool-call rows still contain `{}` arguments and disposition metadata, never the report or literal observations. No free-form model completion, transcript, memory, Graphiti, telemetry, export, standard flow report or native-tool destination is enabled.

If cancellation or validation prevents report completion after a known observation arrived, the original observation is retained without `workflow_report`, further admission is sealed and the request returns a refusal. A known reply remains known; the runtime does not fabricate a report, erase the observation or redispatch to recover it. A publication/storage failure also seals admission; unavailable storage may prevent byte retention while the ledger keeps its truthful known disposition. The existing 2 MiB combined-artifact limit, 128-entry/32 MiB directory budget, private file permissions, sync ordering, immutable final names and receipt verification apply unchanged.

A disconnected, malformed or missing reply produces unknown metadata and no fabricated report. JSON-RPC errors remain known protocol errors, with no observation/report when no MCP result exists. Denied, revoked, stale or pre-cancelled requests perform zero remote operations. Unknown work blocks dependent work and repeated delivery. Halt still means sealed admission/local cleanup, with remote cancellation `unconfirmed` and native readiness `unverified`. Report/result retrieval after a blocked restart uses the original owner/generation and never reconnects.

## Acceptance matrix and remaining tiers

| Criterion | Qualified local contribution | Remaining qualification |
| --- | --- | --- |
| T06 | Exact grants, schemas, roles, owners and current revisions; controller denials plus lower-layer authorization tests keep denied dispatch at zero | Real REA/native policy enforcement |
| T07–T08 | Existing authenticated fixed-owner mock session and durable ownership suite; foreign report readers/controllers are refused | Actual REA listener/resource/direct-access boundaries |
| T09 | Wrong fixture/workspace becomes unverified; stale/disconnected/unapproved/blocked states cannot produce a current complete report | Native target changes, real artifacts and restored Windows/VM identity |
| T10 | Script consumes the actual individual function/schema, makes the native performer call and consumes literal known answers before report construction | Real provider tool-schema/model consumption |
| T11 | Full/summary/partial/error observations retain original result, source/identity, opaque Evidence/parent claims and omissions | Actual REA golden results, native Evidence identity/coverage |
| T12 | Tool errors/partial/summary replies receive distinct report statuses; RPC errors and malformed/disconnected/missing replies retain their distinct ledger dispositions | Real native adapter result normalization |
| T13–T15 | Post-dispatch faults start once; no fixer replay; unknown work blocks; pre-cancelled calls start zero operations; cancellation after observation retains bytes without a fabricated report; repeated action keys do not resend | Native cancellation confirmation and deployed transport/lifecycle tiers |
| T16 | Invocation crash/restore tests remain qualified; immutable combined reports survive blocked restart without reconnect or replay | Live PostgreSQL crash windows and native generation attestation |
| T17–T18 | Exact owned private artifact retrieval, original generation, confined paths, permissions, byte budgets and tamper/digest checks | REA Evidence resolution/export/import, Windows/container transfer and version matching |
| T19 | Existing whole-chain sink-quarantine tests remain qualified; actual workflow database doubles accept only sanitized native rows and private operator artifacts retain permitted data | Deployed instrumentation/provider/storage audit |
| T20 | Authenticated route authorization/owner tests, Vitest controls and production-bundle Playwright mock-tier report/halt/tab tests | Real session/token login, deployed backend/browser integration |
| T21 | Native tool/auth/Docker package regressions and existing flow-tab browser checks pass under their prerequisites | Live Docker sandbox behavior; Docker-dependent tests skip without a daemon |

The Go public-entry tests live beside the owning code: [`mcp_investigation_test.go`](../pkg/providers/mcp_investigation_test.go), [`controller/mcp_linux_test.go`](../pkg/controller/mcp_linux_test.go) and [`services/mcp_test.go`](../pkg/server/services/mcp_test.go). Frontend tests are [`flow-mcp.test.tsx`](../../frontend/src/features/flows/mcp/flow-mcp.test.tsx) and the functional mock-tier [`mcp.spec.ts`](../../frontend/e2e/specs/flows/mcp.spec.ts). No visual snapshots are generated on the host. The evidence manifest records selected sequential mutation probes, bounded process families, failing-test events, passing controls, exact commands and source/corpus integrity.

Stage 4 / M04 is next: qualify host REA ownership/transport/result contracts and a narrow x64dbg adapter against a plugin-shaped mock. Stage 5 remains the prepared real Windows endpoint. The user-selected real endpoint remains x64dbg, followed by IDA Pro, WinDbg/kernel analysis, Hyper-V and scoped research workflows in their own stages. No real endpoint or environment was provisioned by S3.5.

S3.5 validation on 2026-12-08 passed five new backend public-entry tests/30 subtests. The final affected race qualification passed 731 top-level tests and 3,161 subtests across ten packages, with 29 live Docker-dependent tests skipped. Seventeen selected backend faults and four UI faults triggered bounded failing tests in throwaway copies; baseline/restored controls passed and source/corpus hashes remained unchanged. Twenty-four Vitest cases and five production-bundle mock Playwright cases passed with zero browser failures or flaky retries. Affected Go vet, server/installer builds, Swagger regeneration, frontend typecheck/lint/build and formatting passed. The workflow manifest records exact commands and explicit remaining native, real-provider, live PostgreSQL/Docker and deployment tiers.

## Stage 3 audit follow-up

The [Stage 3 audit](mcp-stage3-audit.md) and [audit evidence](mcp-stage3-audit-validation.json) qualify subsequent fixes to delivery identity, result-display races, inherited result denial, report completeness, unbound visibility, storage preflight and publication attribution. Browser session storage holds only random per-flow/action request UUIDs until acknowledgement or an explicit new-observation decision; it never holds result/report bodies. Omissions, limitations, unknown profiles and null completeness flags cannot establish a complete fixture. Known unusable artifact storage blocks admission before native dispatch; late failures retain the existing sealing and known-outcome rules. Earlier workflow validation remains a historical snapshot.
