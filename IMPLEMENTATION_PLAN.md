# PentAGI–REA implementation and test plan

Status: Stage 1 / M01 complete for the isolated client/catalog/mock qualification scope, 2026-12-07. S1.1–S1.5 are complete; Stage 2 / M02 is complete for the applicable Linux host-local/authenticated-mock admission scope: S2.1–S2.5 include startup/environment/Compose/installer wiring and explicit provisioning. Stage 3 / M03 is complete for the applicable deterministic Linux/local-mock profile: S3.1 implements scoped inventory/executor previews; S3.2 adds durable mock invocation/outcomes and terminal retry exclusion; S3.3 adds explicit local-mock disclosure and quarantined sink controls; S3.4 adds owned runtime/operator controls and S3.5 completes the deterministic investigation/report; Stage 4 / M04 is next. Architecture owner: [INTEGRATION_ARCHITECTURE.md](INTEGRATION_ARCHITECTURE.md). Inputs: [PA-REA-001 v0.3-R2 candidate](PentAGI_REA_MCP_Integration_Architecture_v0.3-R2_WORKFLOW_REVIEW_CANDIDATE.md) and [PA-REA-X64DBG-001 target profile](PA-REA-X64DBG-001_Target_Profile_v0.1.md). User direction: **mock-first development, then x64dbg with duty1g/x64dbg-mcp-server as the first real endpoint**. IDA Pro, WinDbg and further tools support the Windows kernel, Hyper-V and bug bounty roadmap. The isolated client/catalog library, conservative local DTO profile and synthetic lifecycle workflows are qualified. Real endpoint approval/enforcement, live provider conformance, ordinary real-provider agent exposure, deployed-image qualification and target operations remain pending.

## Ten-stage delivery roadmap

All ten stages below are required parts of the product roadmap. Stage 1 is complete only for its isolated client/catalog/mock scope. Stage 2 is complete for the applicable Linux host-local/authenticated-mock configuration and admission scope; shared native/provider/real endpoint criteria remain assigned below. Stage 3 is complete through S3.5 for the applicable Linux host-local/deterministic-mock integration scope; stages 4–10 are not started. M01–M07 remain stable work-package identifiers used by the existing acceptance tables. Stages 6–9 have separate M06.1–M06.4 milestones, required validation and completion records. The architecture input's S01–S08 gates are a separate numbering system.

| Stage | Features and modifications | Required validation | Work-package owner | Current status |
| --- | --- | --- | --- | --- |
| 1. MCP client and mock server | HTTP MCP client, configuration, discovery, schema handling and deterministic mock endpoint | Connection, pagination, incompatible schemas, timeouts and shutdown; the four audited wire/result/identity gaps have regression and mutation evidence | [M01 / S1.1–S1.5](#m01--pin-client-contracts-and-build-the-mock-harness) | Complete for isolated component scope; audit fixes qualified |
| 2. Authorization and workspace binding | Approved tool lists, role restrictions, credential references and exclusive flow-to-workspace binding | Unapproved calls never dispatch; another flow cannot access or replace the workspace | [M02](#m02--configuration-approval-and-exclusive-workspace-admission) | Complete for applicable local/mock admission; real deployment gates remain M04/M05 |
| 3. Native PentAGI integration | Individual MCP tools through existing executors, invocation records, typed outcomes, disclosure controls and minimum operator visibility | Scripted agent completes a mock workflow; ambiguous calls are not automatically retried; existing Docker tools work | [M03](#m03--native-model-tool-path-outcome-and-disclosure-handling) | Complete for applicable local/mock M03 scope through S3.5; live provider/Docker/deployment/native tiers remain unqualified |
| 4. REA x64dbg adapter | Narrow observation adapter, downstream connection ownership, result normalization and Evidence mapping, initially against a plugin-shaped mock | Status/module results, errors, partial output, identity, cancellation and cleanup tests | [M04](#m04--qualify-actual-rea-transport-identity-and-result-contracts) | Not started |
| 5. Real x64dbg endpoint | Pin duty1g plugin/debugger versions and connect one prepared Windows environment through host REA | One benign executable produces verified observations and an accessible report; denied, stale and disconnected cases remain truthful | [M05](#m05--qualify-the-selected-x64dbg-thin-endpoint) | Not started |
| 6. IDA Pro integration | Qualify the existing REA IDA adapter and correlate static analysis with x64dbg observations | Artifact/version/load-context matching; mismatched inputs cannot produce false correlation | [M06.1 / R02](#m061--stage-6-ida-pro-integration) | Not started |
| 7. WinDbg integration | Select and qualify its endpoint; begin with offline dumps, then bounded kernel/driver observations | Dump/target identity, matching symbols, session validity and known diagnostic results | [M06.2 / R03–R04](#m062--stage-7-windbg-integration) | Not started |
| 8. Hyper-V analysis | Workflows for explicitly selected guest, root-partition, service or hypervisor components | Correct topology, component identity and layer-specific evidence | [M06.3 / R05](#m063--stage-8-hyper-v-analysis) | Not started |
| 9. Bug bounty research workflow | Scoped investigation, hypothesis tracking, reproducibility, impact assessment and report generation | Controlled fixtures distinguish suspected issues, demonstrated behavior and remaining uncertainty | [M06.4 / R06](#m064--stage-9-bug-bounty-research-workflow) | Not started |
| 10. Deployment and adoption | Packaging, operator controls, upgrade/rollback procedures and compatibility documentation | Fresh installation, restart recovery, rollback and full applicable regression checks | [M07](#m07--adoption-upgrade-and-rollback) | Not started |

A release qualified for one named slice must state its accepted scope and retain the unfinished stage statuses. Completion of the ten-stage research platform requires separate evidence for stages 6–9 and the applicable stage 10 regression/deployment gates; a passing x64dbg workflow does not complete those stages.

## 1. Outcome and gate rules

The first implementation deliverable is a disabled-by-default native MCP integration exercised against a deterministic HTTP mock. It must demonstrate individual approved model-facing tools through PentAGI's existing agent/executor/logging path, exclusive flow binding, truthful outcomes, controlled disclosure, accessible operator results, and unchanged Docker behavior. It must not depend on Windows, IDA, x64dbg, WinDbg, a hypervisor, a real model provider, or a new guest receiver.

Passing this deliverable proves the client and integration contracts in the mock lane. It does not establish real REA compatibility, native tool coverage, a Windows session, cross-tool correlation or a sustained research workflow. Those receive separate gates after endpoint selection.

Use these statuses in implementation records: not started, source-reviewed, implemented, tested-unit, tested-mock, tested-real, blocked, deferred, and not applicable with rationale. Do not substitute implemented or source-reviewed for tested. S1.1 is tested-unit; S1.2–S1.5 are tested-mock at the library/harness boundary as recorded below. Stage 1 / M01 component acceptance is complete; shared integrated and real endpoint acceptance remains open as audited in `backend/docs/mcp-stage1-qualification.md`.

The candidate's original S01–S08 gates remain controlling for real workflows. x64dbg endpoint selection is settled; S04/S05 still require its version, protocol, scope and runtime qualification. Mock work precedes those gates under the explicit mock lane. All applicable P0/P1 obligations must pass before sustained use of a declared real slice; P2 adoption requirements still apply before wider rollout. Kernel/Hyper-V and bounty goals are required roadmap slices, not capabilities inferred from a passing user-mode debugger test.

## 2. Baseline manifest and source findings

| Item | Recorded baseline | Qualification remaining |
| --- | --- | --- |
| PentAGI | `bfe9bf15a5748c71d265cad6c1ef8eab293ce98b` | Runtime build/test health and any later upstream reuse |
| REA | `e77c419922491173d9566151d8a949d2f3a12a97`, `rea-agents@7.0.0` | Runtime/client compatibility and integrated-mode admission |
| PentAGI Go | `1.26.5` from `backend/go.mod`; S1.4 conservative Draft 7/2020-12 intersection profile | Broader schema support, strict modes and live provider conformance remain unqualified |
| MCP Go SDK | `github.com/modelcontextprotocol/go-sdk v1.9.0`, commit `a6e937f87440453759a4f21604ee9640372d350d`; Go minimum 1.25; checksums in `go.sum` | Initial exact `2025-11-25` locally qualified; actual REA/x64dbg compatibility remains open; preserved upstream license and client details in `backend/docs/mcp.md` |
| PentAGI frontend | Node `24.17.0`, `pnpm@11.8.0` | Install/typecheck/test when changed |
| REA development | Node `24.22.1`, `npm@11.21.3` | Separate toolchain from PentAGI frontend |
| REA MCP packages | `@modelcontextprotocol/client` / `server` `2.4.0` | Negotiated protocol/features with chosen Go SDK; package version is not protocol version |
| Upstream client reference | [PR #393](https://github.com/vxcontrol/pentagi/pull/393) reported closed/unmerged on 2026-12-07 | Compare code, license and behavior before borrowing; do not assume merged feature status |
| Supplied architecture | Input hash recorded in `INTEGRATION_ARCHITECTURE.md` | Historical parent/audit artifacts remain unavailable separately |
| First implementation endpoint | `internal/mcptest`, independently hashed 19-entry corpus, bounded catalog and S1.5 lifecycle qualification | M02/M03 production approval/agent path and real endpoint qualification; no real endpoint claim |
| First real endpoint | x64dbg with [duty1g/x64dbg-mcp-server](https://github.com/duty1g/x64dbg-mcp-server), selected by user/profile | Exact commit/release/binary/debugger version, negotiated transport and lab topology remain unqualified |
| Research targets and future tools | Windows kernel, Hyper-V, bug bounty; planned IDA Pro/WinDbg integrations | Separate capability/fixture/report acceptance, not completed by x64dbg metadata observation |

Source findings are linked in architecture section 3. Highest-impact changes are dynamic registry/role exposure, schema compatibility, typed remote errors at `performer.go` retry handling, policy before logs/telemetry/model/memory, durable flow binding/outcome metadata, and REA's single-context authenticated boundary. An external-function DTO or an HTTP connection alone does not implement these responsibilities.

## 3. Proposed work packages and dependencies

Each milestone should be a reviewable change with its own validation evidence. Suggested paths are proposals except for explicitly recorded S1.1–S1.5 source; choose final filenames to match ownership and keep one Go test file per production source file. Both repositories keep their own contribution rules and changesets. Store these cross-project planning records in this PentAGI checkout rather than adding architecture/planning records to REA's source tree.

### M00 — Adopt architecture and map source

Scope: retain both supplied inputs, record local commits and endpoint source observations, map PA/C01–C12/IF/LC responsibilities, identify source gaps and make mock-first plus selected x64dbg explicit. Deliver these two documents and add their links to `PROJECT_GUIDE.md`.

Exit: document links/anchors/source pointers are checked; design-versus-current distinctions and unverified claims remain visible. This completes documentation preparation only. No real stage or executable gate is closed.

### M01 — Pin client contracts and build the mock harness

Depends on M00. Corresponds to source/contract preparation in S01, S02 and S03 and controlled G02 mock work, not real S04.

- Select a maintained official Go MCP client seam, pin its exact release, and verify Go/dependency/license compatibility. Evaluate PR #393 as a source reference; do not import its whole lifecycle or permissive defaults without review.
- Define the minimum negotiated Streamable HTTP features, disabled feature handling, connection/discovery/call deadlines, total catalog/result budgets, and supported schema dialect/subset. Pin numeric values in configuration and literal test cases rather than leaving unbounded defaults.
- Add a mock server using real SDK-compatible framing, loopback ephemeral ports, bounded request ownership and deterministic fault controls. Shared doubles/harness helpers belong in the package's `fixtures_test.go`; reusable integration infrastructure can live in a clearly owned test-support path.
- Give the mock explicit identity and a synthetic fixture manifest with independently recorded expected bytes/digest/metadata. The normal catalog contains an approved fixture metadata tool and deliberately unapproved tool examples. Additional scenarios exercise paging, schema errors, summary results and unavailable capabilities without claiming to be IDA or deployed REA.
- Add a separate downstream plugin-shaped fixture corpus for x64dbg status/module text, appended state/events, no-target replies, malformed/error replies and uncertain inventory completeness. Keep downstream producer observations distinct from the normalized Evidence REA returns northbound. Record the profile's X01–X06 gates alongside generic client tests.
- Capture request counts and dispatch boundaries. The harness must distinguish request received, operation started, result produced, cancellation received, and cleanup settled. Doubles must honor cancellation for writes and expose partial completion.

Exit: deterministic isolated client/harness tests cover initialization, complete paginated discovery, typed failures and bounded shutdown. No discovered tool reaches an agent/model or Windows endpoint. M01-owned component portions of T01–T05 and T11–T14 pass, with the integrated/API/model/REA portions retaining their M02–M04 owners. The [shared-criteria audit](backend/docs/mcp-stage1-qualification.md) makes that boundary explicit. A version/source/corpus validation manifest and raw test report are retained without credentials.

#### Stage 1 smaller milestones

| Milestone | Deliverable | Exit evidence | Status |
| --- | --- | --- | --- |
| S1.1 Configuration foundation | Standard-library configuration types, strict versioned JSON parsing, bounded disabled-aware file loading, token-file references, finite default budgets and an inactive example | Public parser/loader tests, affected-package race/vet checks and mutation proof | Complete; tested-unit |
| S1.2 SDK and HTTP client | Pin SDK/protocol, add explicitly owned connection/call/close boundaries and enforce operation/body budgets; inventory totals remain S1.4; keep application startup and agent exposure disabled | Negotiation, timeout, body-budget and bounded-close tests against isolated controlled endpoints and the pinned SDK server | Complete; tested-mock at library boundary |
| S1.3 Deterministic mock server | SDK-compatible loopback server, independent fixture manifest, dispatch counters and fault controls; separate downstream corpus | Known-answer JSON/SSE round trip, malformed/error replies, explicit/request cancellation and owned cleanup tests | Complete; tested-mock at harness boundary |
| S1.4 Discovery and schema admission | Complete bounded paginated snapshot, explicit stable mappings, conservative dialect/non-strict DTO profile and inert inventory | Wire/SDK completeness, cursor/duplicate/collision, schema/projection, overflow, cancellation and atomic-refresh tests | Complete; tested-mock for the selected local profile |
| S1.5 Failure/lifecycle qualification | Realistic mock workflows for loss, timeout/cancellation, late work/initialize, shared close ownership and cleanup uncertainty without replay | Client/harness portions of shared criteria audited; nine synthetic downstream shapes; source/version manifest and raw reports | Complete; tested-mock, Stage 1 component exit accepted |

S1.1 implements only a library boundary in [backend/pkg/mcp/config.go](backend/pkg/mcp/config.go), with [configuration reference](backend/docs/mcp.md) and [inactive example](examples/configs/mcp.json). Its `LoadConfig(false, path)` performs no path access; explicit loading validates metadata without opening a network connection or reading a credential. It is deliberately not wired to `config.NewConfig`, environment variables, Compose or installer enablement yet. That production configuration/exposure wiring stays in M02 with approval and workspace policy. This prevents a partial client implementation from being advertised as an active feature.

S1.2 adds [client.go](backend/pkg/mcp/client.go), [http.go](backend/pkg/mcp/http.go) and [typed errors](backend/pkg/mcp/errors.go). It pins SDK `v1.9.0`, requests/requires protocol `2025-11-25`, serializes explicit operations, reads bounded token files only on connect, enforces HTTP body/deadline limits and owns bounded cleanup. No fallback/replay or model exposure is enabled. Its one-page discovery seam is SDK-decoded and can omit SDK-filtered tools; it is not a complete approved catalog. See [the precise ownership/limit contract](backend/docs/mcp.md). These tests cover parts of T02/T04/T11–T14, not full T02–T05, M01 completion, REA compatibility or X01–X06. No migration, generated API output, installer embedding or frontend change was required.

S1.1 evidence, 2026-12-07: Go 1.26.5 `go test -race -count=1 ./pkg/mcp/...` passed with two top-level tests and 76 subtests; `go vet ./pkg/mcp/...`, `go build ./pkg/mcp/...`, gofmt checks and the example configuration's public `LoadConfig` validation passed. Dependencies were offline/disabled for these standard-library-only checks. Ten targeted mutants covering disabled loading, unknown/duplicate fields, loopback HTTP, document size, credential references, numeric bounds/defaults, unique names and document version each produced `--- FAIL` in a throwaway package tree; the restored control passed and production source hash remained unchanged. Each mutant ran sequentially with a 60-second timeout and 1 GiB process-family RSS cap. This is targeted mutation evidence, not an exhaustive mutation score. No whole-backend, network/mock integration, Docker or real-provider test is claimed.

S1.2 evidence, 2026-12-07: Go 1.26.5 race tests passed for `./pkg/mcp` with 21 top-level tests and 115 subtests, including the S1.1 tests. Isolated loopback HTTP fixtures and a real server from pinned SDK `v1.9.0` covered bearer headers, exact protocol/feature negotiation, typed tool/RPC/HTTP failures, JSON/SSE and structured results, local rejection, byte limits, deadlines, no replay, serialized admission and owned cleanup. Twenty-two targeted mutations produced failing tests in a throwaway tree; baseline/restored controls passed with production hashes unchanged. The paired resume-policy mutation weakens both SDK retry configuration and transport admission; the independent RoundTripper admission test also detects removal of its own guard. Each process family had a 60-second / 1 GiB cap. `go vet ./pkg/mcp`, existing `go test -race -count=1 -timeout=120s ./pkg/server/auth` and `go build -trimpath -o /tmp/pentagi-mcp-check ./cmd/pentagi` passed; the auth check covers the required JWT 5.2.2-to-5.3.1 update. [Structured evidence](backend/docs/mcp-client-validation.json) retains test names, mutations, commands and source hashes. The pinned upstream license is preserved verbatim. No full-backend suite, live database/Docker tier, agent integration, real REA/Windows endpoint or deployment rehearsal is claimed.

S1.3 adds [`backend/internal/mcptest/`](backend/internal/mcptest/): `server.go` owns the isolated endpoint and lifecycle, `gate.go` owns deterministic phase controls, and `corpus.go` validates/copies the independent [fixture manifest](backend/internal/mcptest/testdata/manifest.json). The default catalog contains one dispatchable synthetic metadata tool and two deliberately unapproved examples. JSON/SSE, paging/cycle/duplicate/schema-fault catalogs, summary/tool/RPC errors, malformed replies, disconnect and unavailable capability/protocol scenarios are available. Nine downstream x64dbg-shaped cases remain separate from northbound metadata and are never forwarded as REA Evidence. [The harness contract](backend/docs/mcp-mock.md) records API, origin, bounds, counters and ownership. This is reusable test support, not a production endpoint or REA adapter.

S1.3 evidence, 2026-12-07: Go 1.26.5 race tests passed for `./internal/mcptest` with 16 top-level tests and 37 subtests; `./pkg/mcp` regression race tests also passed. `go vet ./internal/mcptest ./pkg/mcp` and `go build ./internal/mcptest` passed. Twenty-six targeted mutations produced failing tests in a throwaway tree, with baseline/restored controls passing and repository hashes unchanged; each process family had a 60-second / 1 GiB bound. The two fixture-payload mutations also update the throwaway manifest hashes, proving that literal known-answer/shape checks are independent of those hashes. [Structured evidence](backend/docs/mcp-mock-validation.json), a [raw race report](backend/docs/mcp-mock-race.jsonl) and the versioned fixture manifest are retained. Source-format references use the exact plugin blob IDs recorded in the architecture; no plugin binary or Windows process was run. These checks qualify S1.3 harness portions of T02/T04/T11–T14 and provide inputs for TX03/TX04/TX07; they do not pass complete discovery, REA normalization, X01–X06 or agent-facing workflow acceptance. No application, client implementation, dependency, migration, generated API, installer or frontend change was needed in S1.3.

S1.4 adds [`catalog.go`](backend/pkg/mcp/catalog.go), [`schema.go`](backend/pkg/mcp/schema.go) and discovery-scoped raw result capture/body ownership in `http.go`, with copied catalog state in `Client`. `RefreshCatalog` holds one slot/deadline across all pages, enforces total bytes/tools/pages and cursor bounds, compares unfiltered wire inventory to SDK output and publishes one complete snapshot atomically. Failed admitted refreshes retain history as noncurrent. Full definitions and endpoint/profile/initialization metadata enter contract fingerprints; 62-character ASCII model names use full alias/raw-name identity with a 128-bit hash suffix and explicit forward mappings. Reserved native names come from the integrating caller. All entries remain inert; no approval revision or agent registration is implemented here.

The explicit `portable_object_v1` profile supports a small common Draft 7/2020-12 subset with object roots. It preserves supported input constraints, optionality and additional-property semantics; the model projection removes only the supported root dialect declaration. Unsupported keywords/dialects/strict profiles reject without coercion or external schema fetch. Independent validator and `llms.FunctionDefinition` round trips qualify local non-strict DTO semantics, not live vendor APIs. Present output schemas must fit the same initial subset; absence stays absent. See the [catalog contract](backend/docs/mcp-catalog.md), [structured evidence](backend/docs/mcp-catalog-validation.json) and [raw race report](backend/docs/mcp-catalog-race.jsonl). S1.5 closes M01 component qualification as recorded below; real REA/x64dbg, production policy, model/provider integration and deployment gates remain open.

S1.4 evidence, 2026-12-07: Go 1.26.5 race tests passed for `./pkg/mcp` with 34 top-level tests and 149 subtests, including S1.1/S1.2 regressions. The 16-test/37-subtest `./internal/mcptest` regression suite also passed. `go vet ./pkg/mcp ./internal/mcptest`, `go build ./pkg/mcp ./internal/mcptest` and gofmt checks passed. Thirty-one selected catalog/schema/wire mutations caused test failures in an isolated tree, with passing baseline/restored controls and unchanged source hashes; each process family had a 60-second / 1 GiB bound. Covered cases include complete JSON/SSE snapshots, consumed-byte/name known answers, total budgets, duplicate/cycle/native collision rejection, full server aliases, raw/SDK mismatch, hostile JSON/schema bounds, preserved DTO constraints, open SSE body teardown, cancellation, atomic publication/history and corrected refresh. This qualifies M01 library portions of T03/T04 and the selected local T05 schema/DTO profile; actual selected model adapters, approval/flow scope, broader S1.5 lifecycle and real endpoint gates remain open. No application startup, dependency, migration, generated API, installer, frontend or REA source changed in S1.4. Prior evidence files retain their historical hashes; the S1.4 report retains its qualified client/HTTP/catalog/schema snapshot hashes.

S1.5 adds complete client/catalog/result/close workflows and an explicit late-completion fault in the mock. The fault retains simulated native work under a server-owned context after caller cancellation, while writes must honor the cancelled HTTP context. The library now preserves SDK-internal failed initialization DELETE outcomes, closes idle connections before DELETE to avoid queuing behind remote HTTP/1 cleanup, rejects malformed text blocks, and binds every POST to its original operation owner so SDK-detached cancellation notifications cannot escape an expired budget. Repeated/concurrent `Close` calls share one attempt; an unconfirmed remote cleanup stays unknown and is never automatically replayed. Nine x64dbg-shaped replies are exercised as explicitly synthetic raw inputs under the qualified client protocol; this is content preservation/rejection, not actual plugin negotiation, readiness, normalization or Evidence acceptance. The [Stage 1 qualification record](backend/docs/mcp-stage1-qualification.md) audits shared T01–T05/T11–T14 and X01–X06 boundaries. The [S1.5 validation manifest](backend/docs/mcp-stage1-validation.json) and raw reports retain their qualified hashes; the post-completion audit addendum records subsequent remediation.

S1.5 evidence, 2026-12-07: Go 1.26.5 race tests passed for `./pkg/mcp` (45 top-level tests, 169 subtests) and `./internal/mcptest` (17 top-level tests, 37 subtests), totaling 62 tests and 206 subtests. Existing authentication race tests and the PentAGI application build passed. Selected late-completion, detached-context and close paths passed five repeated race runs; affected-package vet and gofmt passed. Seventeen targeted lifecycle mutations produced test failures in isolated copies with passing baseline/restored controls, a sequential 60-second / 1 GiB process-family bound and unchanged repository hashes. The final source/dependency/corpus/version manifest and [raw race report](backend/docs/mcp-stage1-race.jsonl) are retained. A restored-control failure exposed detached SDK cancellation POSTs; the original-owner guard was added and its deterministic test, mutation proof, repeated run and final controls pass. Stage 1 / M01 component exit is accepted under the shared-criteria audit; no full shared agent/provider/REA/real endpoint acceptance is inferred.

The [post-completion Stage 1 audit](backend/docs/mcp-stage1-audit.md) reproduced duplicate/aliased control fields, malformed error/structured result shapes, unnegotiated SDK continuation results and incomplete initialization identity. These are fixed at the bounded wire boundary and covered through public client APIs. The [audit validation addendum](backend/docs/mcp-stage1-audit-validation.json) records the remediated hashes and mutation proofs; the S1.5 manifest remains the historical pre-audit snapshot. M02 must address the remaining ownership/admission/recovery gates before production use.

### M02 — Configuration, approval and exclusive workspace admission

Depends on M01. Addresses minimum G03/G04/G15 safeguards in the mock lane; does not claim a real authenticated endpoint.

- Owner: `backend/pkg/mcp/`, including implemented `config.go`, `catalog.go`, S2.1 `policy.go` and S2.2 `authorization.go` and S2.3 `binding.go`, plus S2.4 `journal.go`/`recovery.go`; S2.5 `deployment.go` owns open-only host-local bootstrap; real server/native qualification remains M04/M05. Keep protocol code separate from flow/business state; do not create a new command gateway.
- Add a default-disabled integration setting and mounted operator configuration with named endpoint, secret reference, exact approved tools/contract fingerprints, allowed agent roles, fixed workspace owner, budgets and data destinations. Mirror configuration handling in `.env.example`, Compose, installer and config docs as required. Expose only sanitized metadata through APIs.
- Define catalog refresh as atomic validation followed by publication. Follow cursors, detect cycles/duplicates/unsupported schemas, derive collision-resistant model names and retain explicit raw-name mappings. A changed contract cannot inherit approval automatically.
- Enforce server enablement, approval revision, current role/user/flow binding, endpoint/instance generation and readiness immediately before every dispatch. Cached executor definitions do not bypass revocation. Model-selected arguments cannot replace the configured endpoint or credentials.
- Specify and test fixed authenticated workspace admission in the mock. Require authorization on initialize and all request/session/read paths. A second flow/principal cannot replace the first flow's session or retrieve its Evidence even when it knows the ID.
- Add durable binding metadata through a migration and sqlc if needed for restart safety. Suggested logical fields are tenant/user/flow, configured endpoint/workspace, instance generation, policy/catalog revisions and readiness/disposition; never credential values. Do not reuse the native MCP session ID as durable workspace identity.

Exit: T01, T03–T09 and T16/T17 scope checks pass against the mock. Invalid/revoked/mismatched calls make zero downstream operation dispatches. Reconnect requires a validated owner/generation. A binding remains reserved while Evidence or cleanup ownership is unresolved. Default-disabled startup and ordinary flows continue to work.

#### Stage 2 smaller milestones

| Milestone | Concrete change | Required proof | Status |
| --- | --- | --- | --- |
| S2.1 Approval policy and gate | Immutable explicit server/raw-name/contract grants, default-deny policy, current-catalog mapped dispatch through the owned client slot | Unapproved/disabled/mismatched/noncurrent calls make zero HTTP requests and zero started operations; valid calls preserve known results and honest failure outcomes | Complete; tested-mock for isolated contract approval |
| S2.2 Roles and live policy authority | Trusted role/user scope, current policy/configuration owner and revisions, replacement/revocation, cached-consumer rechecks | Wrong role/user, revoked grant and stale policy cannot dispatch even through cached definitions | Complete; tested-mock for scoped in-memory authority |
| S2.3 Exclusive workspace binding | Authenticated tenant/user/flow ownership of the configured workspace and instance generation | A second flow cannot initialize, read, call, replace or reset the first owner's workspace | Complete; tested-mock for fixed-owner client/server profile |
| S2.4 Stale/restart/cleanup ownership | Durable binding generations, unknown invocation/cleanup retention and explicit recovery prerequisites | Disconnect, restart, stale owner and unresolved cleanup cannot silently release, steal or replay work | Complete; tested-mock for Linux host-local durability/recovery |
| S2.5 Stage 2 integration qualification | Complete default-disabled environment/Compose/installer/configuration wiring and the applicable M02 integration checks | T01/T03–T09/T16/T17 M02 scope passes; ordinary flows and disabled mode remain correct; no model exposure before M03 | Complete for applicable Linux local/mock admission scope |

S2.1 adds [`policy.go`](backend/pkg/mcp/policy.go) and [`policy_test.go`](backend/pkg/mcp/policy_test.go), with the [approval contract](backend/docs/mcp-policy.md). `NewApprovalPolicy` copies bounded exact grants without I/O; nil, zero, disabled and empty policies deny. `CallApprovedTool` resolves only an internally retained current catalog mapping and checks its server/tool fingerprint after acquiring the operation slot, then uses the existing bounded call path. Discovery and read-only hints never authorize a call; failed/changed refreshes cannot reuse a prior approval. The raw `CallTool` transport seam remains unguarded for component use; production consumers must use approved dispatch plus the later role/workspace/disclosure gates.

The [S2.1 validation manifest](backend/docs/mcp-policy-validation.json) and [raw race report](backend/docs/mcp-policy-race.jsonl) own this client/policy revision and regressions. Eighteen sequential mutations in a throwaway tree produced assertion failures, with passing baseline/restored controls and unchanged workspace source hashes; each process family was bounded to 60 seconds / 1 GiB. The full affected client/mock race suites passed 68 top-level tests and 276 subtests, including five new policy tests/24 subtests; vet, affected-package build and gofmt passed. This qualifies the S2.1 contract gate only, not full T06 authorization or M02 exit. Live policy/revocation, role/user/flow binding, production configuration wiring, durable ownership, server-side multi-principal isolation and real endpoints remain pending.

S2.2 adds [`authorization.go`](backend/pkg/mcp/authorization.go), its public-entry tests and the [live authorization contract](backend/docs/mcp-authorization.md). One shared `PolicyAuthority` owns copied exact tenant/user/agent-role tuples and contract grants, starts at revision 1 and atomically replaces validated policy through expected-revision comparison. `CallAuthorizedTool` resolves the current catalog mapping, binds the actual outbound raw name and checks the live authority at the local HTTP attempt boundary. Replacement invalidates cached revisions; denials send zero requests and preserve the healthy client. Already attempted work is not relabeled cancelled or stopped by revocation.

The [S2.2 validation manifest](backend/docs/mcp-authorization-validation.json) and [raw race report](backend/docs/mcp-authorization-race.jsonl) record source/dependency/corpus hashes, public denial/replacement/revocation/concurrency checks and 29 detected targeted mutations. Baseline/restored mutation controls pass with unchanged workspace hashes under sequential 60-second / 1 GiB process-family limits. The complete client/mock race suites pass 76 top-level tests and 314 subtests, including eight new public-entry tests/38 subtests; affected vet, package build and gofmt pass. This is scoped in-memory library qualification; production identity/configuration routing, exclusive workspace ownership, durable restart/cleanup state and real endpoints remain open. The S2.1 and earlier manifests retain their historical snapshots.

S2.3 adds [`binding.go`](backend/pkg/mcp/binding.go), [`binding_test.go`](backend/pkg/mcp/binding_test.go), the opt-in authenticated mock [`access.go`](backend/internal/mcptest/access.go) / [`access_test.go`](backend/internal/mcptest/access_test.go), and the [workspace contract](backend/docs/mcp-binding.md). One shared registry fences instance, exact endpoint and tenant/flow identities. The bound handle keeps its client private and checks owner/generation and live policy before credentials, after slot admission and at the HTTP boundary. It carries ownership into every discovery page and refuses raw/snapshot-only tool bypasses, foreign authorities and mismatched caller captures. Close retains the reservation and history; it does not settle native cleanup or authorize reassignment.

The synthetic `fixed-owner-v1` profile maps credentials to one fixed tenant/user/flow, rejects other principals or forged scope before all MCP/plain routes, and acknowledges the exact configured scope in successful responses. Unknown endpoints that ignore scope headers are refused with an honest unknown outcome after the attempt. Protocol session IDs are distinct in this profile, and DELETE compares/clears the session under one mutex so stale cleanup cannot clear a replacement. This is an explicitly declared mock extension, not assumed REA/x64dbg support or native identity attestation.

The [S2.3 validation manifest](backend/docs/mcp-binding-validation.json) and [raw race report](backend/docs/mcp-binding-race.jsonl) record 89 top-level tests/385 subtests, including 13 new tests/71 subtests, under the race detector. Forty-seven targeted sequential mutations produced failing tests in throwaway copies with passing baseline/restored controls, unchanged source hashes and 60-second / 1 GiB process-family bounds. Affected vet, package build and gofmt pass. This qualifies fixed-owner in-memory local/mock binding only. This historical snapshot predates S2.4 durable restoration/recovery. S2.5 production wiring, M03 native integration and M04/M05 real authenticated endpoint gates remain open; no full shared T08/T17 or native workflow acceptance is inferred.

S2.4 adds a private Linux host-local fsynced snapshot journal with exclusive writer locking, retained owner/generation fences and blocked restoration. Bound connect/discovery/tool operations commit unknown intent before HTTP attempts and preserve known reply outcomes even if completion persistence fails. Explicit trusted verification of exact current record/owner, work, cleanup and Evidence permits atomic fresh-generation resume or tombstoned release. No reconnect, invocation replay, catalog restoration or native reset occurs automatically. Read the [recovery contract](backend/docs/mcp-recovery.md) before modifying persistence or recovery. This file profile assumes trusted local storage; production storage/routing and full Stage 2 acceptance remain S2.5. The [S2.4 manifest](backend/docs/mcp-recovery-validation.json) and [race report](backend/docs/mcp-recovery-race.jsonl) qualify the current snapshot; older manifests retain their historical hashes.

S2.4 validation on 2026-12-07 passed 11 new public-entry tests/21 subtests. The complete affected race suites passed 80 MCP tests/343 subtests and 20 harness tests/63 subtests: 100 top-level tests and 406 subtests. Twenty-seven selected sequential mutations triggered failing tests, with passing baseline/restored controls, unchanged workspace source hashes and 60-second / 1 GiB process-family bounds. Affected vet, package build and gofmt passed. This is Linux host-local/mock qualification, not hardware/power-loss, distributed-storage, native verifier or real endpoint qualification.

S2.5 adds [deployment admission](backend/docs/mcp-deployment.md), default-disabled backend/environment settings, installer save/reset controls, an opt-in existing-directory Compose overlay and `pentagi --mcp-init-state PATH` for explicit fresh provisioning. Enabled startup validates operator metadata and opens existing private Linux state without credential reads, network calls or agent tool registration. Configured exact roles/owners route through the bound live gate; restart stays blocked, and trusted maintenance uses the existing verified recovery contract. The runtime SDK notice is copied explicitly into the image. The [S2.5 manifest](backend/docs/mcp-deployment-validation.json), [integration race report](backend/docs/mcp-deployment-race.jsonl) and [tool/auth/Docker regression report](backend/docs/mcp-deployment-regression.jsonl) qualify the current source; historical reports retain their original hashes. M02 is complete only for its applicable local/mock contribution. Actual provider/model/executor/disclosure paths and real Evidence/native endpoint enforcement remain M03–M05 as mapped in the deployment contract.

S2.5 validation on 2026-12-07 passed seven new public-entry tests/29 subtests. The eight affected integration/configuration/installer packages passed 179 top-level tests/663 subtests under the race detector. Tool/auth/Docker regressions passed 220 top-level tests/990 subtests; 29 live Docker-dependent events skipped with no daemon available. Twenty-three selected faults triggered test failures in temporary copies, with passing controls, unchanged workspace source hashes and sequential 60-second / 1 GiB process-family bounds. Affected vet, server/installer builds, actual executable state provisioning, installer embedding generation, base/overlay Compose parsing, inactive example admission and formatting/link checks passed. No real endpoint, provider, live sandbox or deployed-image qualification is inferred.

The [Stage 2 audit and remediation](backend/docs/mcp-stage2-audit.md) fixes seven configuration, maintenance, verification, path-isolation and durability gaps. Its [validation manifest](backend/docs/mcp-stage2-audit-validation.json) owns the current source; S2.1–S2.5 evidence remains historical. The audit does not expand local/mock completion into real endpoint or native agent acceptance.

Final validation on 2026-12-07 passed 184 affected integration/configuration/installer tests and 688 subtests under the race detector, plus 220 executor/auth/Docker regression tests and 990 subtests. Twenty-nine live Docker-dependent events skipped with no daemon available. Five new top-level tests and 25 new/extended subtests cover the audit changes. Twenty selected sequential mutations triggered failing tests in temporary copies; baseline/restored controls passed, source/fixture hashes remained unchanged and no 60-second / 1 GiB process-family limit was exceeded. Affected vet, server/installer builds, actual executable state provisioning, formatting and documentation checks passed. Windows execution and real native/deployment gates remain unqualified.

### M03 — Native model tool path, outcome and disclosure handling

Depends on M02 and its denial tests. Addresses controlled native-path behavior for G02/G09/G12–G15/G18/G21/G22 before the first scripted agent-facing mock test.

- Add definitions and handlers to explicitly allowed role executors in `backend/pkg/tools/tools.go`. Preserve native tools and barrier semantics; register dynamic classification/metadata without shadowing built-ins or relying on registry ordering.
- Route each model-visible MCP tool through `ContextToolsExecutor.Tools()` and `Execute`. Reuse normal tool-call/message visibility with a typed remote adapter. Do not expose `call_any_mcp_tool`, arbitrary server selectors, shell wrappers or provider wire protocols to the model.
- Add typed remote dispatch/outcome errors and modify `backend/pkg/providers/performer.go` so denied, incompatible, already-dispatched and ambiguous calls bypass its argument-fix/retry loop. Test this through `performAgentChain` or the public agent execution path with a scripted provider, not only through the error helper.
- Record invocation intent before dispatch and outcome after observation in a proposed invocation metadata store linked to the normal tool-call row. Separate local invocation completion from remote semantic outcome. If a crash leaves intent without authoritative completion, restore unknown and do not resend. Prefer additive metadata over changing every existing tool-call enum to represent remote states.
- Deliver permitted structured results as an explicit serialized envelope while retaining original REA/mock Evidence references. Preserve text-only tool errors, source markers, parent IDs, partial data and omissions. Do not turn `isError` into normal success or overwrite an original Evidence ID with a sanitized derivative.
- Enforce permitted data destinations before executor observations, provider argument/debug logs, message/tool-call persistence, model calls, csum summaries, vector embeddings, Graphiti, report exports and telemetry. Initial model interaction is a deterministic local double; disabled remote sinks cannot silently become active from ambient configuration.
- Add minimum operator-visible workspace/readiness/outcome/unknown/cleanup state and halt-further-requests controls through existing flow/provider/GraphQL surfaces. Distinguish stop requested from remote cancellation confirmed. Implement backend authorization and tests for the visibility/control entry points.

Exit: T06–T21 applicable mock tests pass. The scripted agent receives individually approved names, makes the expected native tool call, gets the literal known answer and completes a visible mock report with reference and disposition. A post-dispatch fault causes exactly one remote execution and zero fixer-driven replay. Sensitive fixture sentinels are absent from disallowed sinks. Mutation proof is recorded for new/rewritten Go tests.

#### Stage 3 smaller milestones

| Milestone | Concrete change | Required validation | Status |
| --- | --- | --- | --- |
| S3.1 Approved inventory and executor registration | Export only current exact scoped grants; register individual copied MCP review definitions in custom/pentester executors; add local classification and collision protection; keep execution blocked before executor sinks | Wrong owner/role/revision, unapproved contracts and collisions refuse; schemas cannot mutate registrations; native tools/barriers remain; preview Execute performs zero HTTP/remote operations and zero executor writes | Complete; local/mock metadata and preview qualification |
| S3.2 Invocation ledger and terminal outcomes | Link durable invocation intent/outcome to native tool-call identity, add typed remote dispositions and performer retry/fixer exclusion; enable controlled mock adapter execution only behind these gates | Known replies survive persistence failures; crash/duplicate/unknown work never auto-resends; scripted performer fault starts exactly one mock operation with zero automatic repair/replay | Complete; Linux host-local controlled mock invocation and retry exclusion |
| S3.3 Disclosure and sink policy | Define explicit permitted model/operator/storage destinations and gate arguments, observations, provider logs, chain persistence, summaries, embeddings, Graphiti, exports and telemetry | Sensitive sentinels stay absent from denied sinks; structured/text/error/partial outputs and original Evidence references retain truthful disposition; operator-only remains default | Complete; operator-only default and isolated local-mock disclosure |
| S3.4 Native runtime and operator controls | Add an explicit authenticated flow-scoped local-mock lane through native executors; expose owned workspace/readiness/outcome/cleanup/result state, halt and metadata reconciliation through existing API/UI paths | Foreign flow/user cannot inspect or halt; halt blocks new requests without claiming remote cancellation; disabled mode and native tools remain correct; generated API outputs stay synchronized | Complete for explicit Linux/local-mock runtime and operator controls; normal real-provider automation remains gated |
| S3.5 Stage 3 workflow qualification | Run one complete deterministic scripted mock-agent investigation/report through the production execution path and complete applicable M03 regression/acceptance evidence | Agent sees individually approved names, receives permitted literal observations, completes an attributable report; ambiguous calls execute once; unauthorized/disconnected/stale cases stay truthful; Docker-native regression scope is recorded | Complete for the deterministic local-mock investigation/report profile; remaining tiers are explicit |

S3.1's [executor preview contract](backend/docs/mcp-executor-preview.md) deliberately qualifies registration before invocation/disclosure activation. Its construction inputs are trusted Go values and are not wired into application flow/controller startup. Preview `Execute` returns a fixed blocked/not-dispatched result before executor logging or network work. Later milestones must close their gates before production agent exposure; S3.1 does not satisfy the complete M03 scripted workflow exit.

S3.2 adds a bounded host-local invocation ledger linked to native call/row identity, copied explicit mock-execution configuration, status-only typed outcomes and performer terminal-type handling before the fixer/mentor path. Intent and row linkage commit before dispatch; pending/completed duplicates and restored owners cannot replay. Known replies remain known when ledger/native-log completion writes fail. Read the [invocation contract](backend/docs/mcp-invocations.md) and its [validation manifest](backend/docs/mcp-invocations-validation.json). This lane accepts only the approved loopback synthetic fixture; S3.3 supplies comprehensive sink/disclosure enforcement, and S3.4 supplies explicit authenticated local-mock runtime controls and native row reconciliation across journal/database crash windows.


S3.1 validation on 2026-12-07 passed four new public-entry tests/11 subtests. The complete affected race suites passed 178 tools tests/898 subtests, 89 MCP tests/385 subtests and 20 mock tests/63 subtests: 287 top-level tests and 1,346 subtests. One live Docker-dependent preparation test skipped because no daemon was available. Thirteen selected sequential mutations triggered failing tests, with passing baseline/restored controls, unchanged source/fixture hashes and 60-second / 1 GiB process-family bounds. Affected vet, server/installer builds, formatting and link checks passed. This qualifies metadata/registration and blocked preview behavior only; real invocation, provider disclosure and complete agent workflows remain later Stage 3 milestones.

### M04 — Qualify actual REA transport, identity and result contracts

Depends on M03. A real REA process may be used with benign local built-in inspection and a mock of the already selected x64dbg endpoint before connecting to Windows. This proves the actual REA northbound boundary and relevant adapter contracts; Windows runtime qualification is M05.

- Add opt-in integrated-mode authentication/fixed context ownership at REA C01/C02/C06/C07/C12, reusing admission and resource owners. Keep existing CLI, setup and standalone stdio behavior intact. Alternatively qualify existing deployment transport infrastructure with direct-listener bypass prevented; do not add another semantic gateway.
- Reject a wrong principal before initialize, session replacement, tools/call, resource/Evidence reads and any plain route sharing the listener. A random workspace field supplied by a caller does not confer authority. Test stale protocol session IDs and new initialize attempts as separate cases.
- Launch a pinned REA runtime through its documented entry point with synthetic local fixtures. Use real catalog/paging and the selected actual tool contract; do not pass mock-only field names to REA.
- Verify summary/complete/text failure formats, advertised compact schemas, absent output schemas, canonical server validation, untrusted `_meta` provenance and reference resolution. Use an actual C07-produced golden Evidence record for authentication/identity tests.
- Test connection handover, request drain, EOF/signals where relevant, late initialization, cancellation during finalization, failed cleanup retention and standalone regression. Preserve original Evidence across summary/export/import; no cached record is presented as a new current observation.
- Qualify durable authorized Evidence export/checkpoint and reference restoration. If retained in-memory references cannot survive a restart, expose unavailable retention and block completion requiring them until a qualified retention path exists.
- Implement a narrowly scoped proposed C10 x64dbg observation adapter with C11 connection/resource ownership and C12 schemas after reviewing existing debugger/observation patterns. Do not force its attached process context into `BinarySession` merely because IDA has a binary adapter. Normalize plugin text once, preserve raw producer data/coverage limits, and expose only the approved semantic observation tools. No existing x64dbg/WinDbg runtime integration was found in the sampled REA source search.

Exit: T07–T09/T11–T20/T22 and applicable TX cases in section 10 pass with the pinned REA process and a synthetic downstream endpoint. Actual data-path source and runtime observations are recorded. The result is tested-real for local REA contracts and tested-mock for x64dbg, not a real downstream tool or Windows workflow.

### M05 — Qualify the selected x64dbg thin endpoint

Depends on M04 and operator selection of the exact Windows fixture, debugger/plugin build and lab topology. The endpoint project is already selected: duty1g/x64dbg-mcp-server. Real S04 then precedes real S05. Qualify the supplied profile's X01–X06 gates without replacing the broader G/W obligations.

- Pin the plugin commit/release/binary digest, compatible x64dbg build/architecture, Windows version and fixture manifest. Branch blob IDs from the architecture's source review are evidence anchors, not a deployable version manifest. Verify producer code at the selected commit and inspect license/build requirements.
- Produce a capability row for each required input/readiness/observation/output step: essential/optional/operator-owned, adapter, tool-host/target environment, session identity, Evidence destination and fallback. Connectivity is not a capability row's pass condition.
- Test actual protocol negotiation and required HTTP behavior rather than assuming the README's transport labels imply SDK compatibility. Qualify mandatory bearer handling and effective bind/port; the sampled source and README differ on the default bind. Do not silently downgrade to a legacy transport or fall back without authentication.
- Verify the proposed initial downstream reads, `GetDebugState` and `ListModules`, through the host observation adapter. Treat no target as blocked even when upstream does not mark a tool error. A running/unsuitable target requests operator handoff; do not call pause/resume/load/attach/step/stop/patch/command tools to repair readiness automatically.
- Establish the exact target/process/debugger-generation binding independently of display labels and PID reuse. Record what can actually be attested. If the selected read-only capabilities cannot establish a required identity, design a narrow additional observation or retain a blocker; do not substitute arbitrary debugger command execution.
- Use the existing in-process native plugin as the thin endpoint. A bridge or guest REA instance is not planned unless an actual qualified incompatibility justifies it. New provider/execution-related implementation follows REA's applicable contribution-scope requirements.
- Verify authenticated container-to-host reachability independently of host-to-tool reachability. Keep credentials outside model context and preserve endpoint-native approvals/client requirements.
- Run the complete PentAGI→host REA→x64dbg observation path against one owned benign x64 executable with known expected status/module observations. The operator starts the VM/debugger, loads and prepares the fixture, controls execution and closes the debugger. Record this as an assisted diagnostic workflow.

Exit: applicable real P0 evidence, T23/T26 and X01–X06/TX checks pass for the bounded x64dbg workflow, with Docker regression intact. Preserve actual identity/unknowns, Evidence references and operator-accessible findings/disposition without needing a live debugger to interpret the report. No-target, denied, stale, disconnected and operator-stop paths are demonstrated separately. This does not qualify kernel, Hyper-V, IDA or WinDbg workflows; sustained acceptance still follows M06/S08.

### M06 — Sustained real workflow and required research feature stages

Depends on M05, applicable S06/S07 checks and all selected-slice P0/P1 evidence. The first sustained x64dbg slice follows W01–W04: authorized input, readiness, supported operation, trustworthy observation, known-answer evaluation, Evidence continuity, accessible result and interruption/closure behavior. Re-run fault/restart/isolation/disclosure/operator checks with each actual adapter. Record unqualified workflows as not started or blocked with a reason, rather than passed.

Stages 6–9 are separately required roadmap milestones delivered in the order below. They share the authorization, invocation, Evidence and operator-control foundations; each needs its own capability/fixture/version manifest and acceptance record. A scoped earlier release does not remove a later stage from the roadmap.

#### M06.1 — Stage 6: IDA Pro integration

Qualify the existing REA IDA adapter at the pinned revision, including its protocol, local-access, SHA-256 and session restrictions. Add static artifact/function observations and correlate them with qualified x64dbg observations only after verifying exact artifact/version/load-context correspondence. Preserve both producers' original Evidence references and label any address/load mapping.

Exit: R02 and T24/T26 pass on an owned build with independently known facts. Same path/function labels, a different build, stale context and an incorrect load mapping cannot yield a verified correlation. Record permitted partial or unavailable IDA results without inventing correspondence.

#### M06.2 — Stage 7: WinDbg integration

Select and pin the endpoint/adapter contract. Qualify offline dumps first, including dump/build identity, exact symbol correspondence, bounded module/stack diagnostics and original Evidence. Then qualify bounded Windows kernel/driver observations under an explicit debugger-host/target topology, session generation and operator-owned lifecycle.

Exit: R03/R04 and applicable T09/T11–T20/T26 pass with known-answer dump and controlled kernel/driver fixtures. Mismatched symbols/builds, partial dumps, target replacement and stale/rebooted sessions remain partial, unknown or blocked as appropriate. Offline-dump acceptance does not close the live kernel/driver gate.

#### M06.3 — Stage 8: Hyper-V analysis

Select the precise guest, root-partition, service or hypervisor component for each workflow. Record host/target topology, appropriate qualified analysis tools, read-only authority and build/artifact/session identity. Add component-specific observations, limitations and Evidence mapping with independent known answers.

Exit: R05 and applicable T09/T11–T20/T26 pass for the named layer and controlled fixture. Wrong-layer observations, incorrect topology and a different component/build cannot satisfy the requested claim. Unselected Hyper-V layers remain explicitly unqualified.

#### M06.4 — Stage 9: Bug bounty research workflow

Add program/product/version scope, permitted investigation boundaries, hypothesis records, reproduction steps, observed versus inferred impact and Evidence-backed report generation. Track suspected, reproduced, disproved and unresolved hypotheses without promoting an uncertain result to a verified finding. Report artifacts must remain accessible after the analysis session closes.

Exit: R06 and applicable T11–T20/T26 pass on a controlled vulnerable/fixed fixture pair or an authorized reproduction fixture. Known behavior, impact evidence, reproduction failures and remaining uncertainty stay distinct. Report submission and third-party testing require their own explicit authorization and are not performed by this milestone's local validation.

M06 completion requires each of M06.1–M06.4 to have its own accepted evidence. No missing essential step, untrustworthy observation, authorization/isolation failure, Evidence break or loss of operator control may be classified as a minor defect. The accepted sustained x64dbg slice and each subsequent research milestone retain separate status.

### M07 — Adoption, upgrade and rollback

Stage 10. Depends on the accepted scope being packaged. Addresses G19/G22 adoption obligations beyond the first run. Full ten-stage adoption requires accepted M06.1–M06.4 evidence; an earlier limited deployment must name its narrower supported scope and unfinished stages.

- Record reproducible builds, configuration/version manifests, dependencies/licenses, deployment topology and secret provisioning without committing secrets or binaries.
- Test disabled mode, install/upgrade compatibility, restart recovery, documented rollback and outstanding-call behavior. A kill switch halts admission; it does not certify downstream cancellation or justify destructive schema rollback.
- Preserve ordinary PentAGI Docker workflows and REA standalone onboarding/CLI. Test restoration of references after upgrade and explicitly incompatible old data. Use forward-compatible/additive schema changes and a backup/recovery procedure appropriate to the migration.

Exit: T20–T22/T25 pass, selected workflow evidence is linked, operator controls are demonstrated and rollback is rehearsed on disposable fixtures. No wider adoption claim is made for untested endpoints, multiple concurrent workspaces, or privileged operations.

## 4. Contracts to settle before coding their consumers

| Contract decision | Concrete output | Due |
| --- | --- | --- |
| SDK/protocol/features | Exact dependency pin, supported negotiation, rejected optional features and protocol-level fixture transcript | M01 |
| Tool naming | Stable map from endpoint/raw name to provider-safe name, collision rule and literal expected examples | M01–M02 |
| Schema compatibility | Supported dialect/keyword/provider subset, `$ref` resolution policy, no unauthorized remote schema fetch, fail-closed incompatibility report | M01–M02 |
| Configuration/auth | Disabled defaults, endpoint/secret reference shape, scoped credential ownership, TLS/private-channel selection and direct-bypass denial | Mock M02; real M04/M05 |
| Workspace identity | Persistent flow-owner mapping, fixed REA scope, instance generation, lease/reset/disposition rules and server-side denial | M02; actual REA M04 |
| Invocation outcome | Local log versus remote outcome, dispatch knowledge, journal ordering, retry prohibition and operator recovery | M03 |
| Data/Evidence | Per-destination permitted projection, original Evidence ownership, authenticated parent references, durable retention/retrieval | M03–M04 |
| UI/authorization | Sanitized metadata API, privileges/ownership checks, cache/subscription behavior, operator readiness/stop/result semantics | Minimum M03 |
| Endpoint/capability | Selected duty1g x64dbg plugin; pin its protocol/build, target/process-generation identity, ownership and read-only capability/fallback matrix | M05 |

Use architecture conceptual records to settle field ownership; do not turn them into undocumented MCP request parameters. Record contract changes with generated output in the same changeset. Approval fingerprints and deployed schema/policy identities must be reproducible; do not base them on unordered serialization.

## 5. Test specification

The rows below specify shared acceptance criteria across milestones. Stage 1 component portions are qualified in the linked audit; integrated and real portions remain planned/not run. A passed mock case is explicitly labeled mock, and a test requiring a real service/provider remains not run until executed with prerequisites. Expected values come from literal independent fixture manifests/goldens, not production constants or the code under test.

| ID | Test and required assertion | Owning level and milestone |
| --- | --- | --- |
| T01 | Disabled/invalid/missing-secret config opens no connection; valid config bounds time/size and never serializes credential values into APIs | Config public entry; M01/M02 |
| T02 | Supported initialize negotiates features; incompatible protocol/unsupported required feature refuses safely; startup/close has a bounded owner | MCP client against HTTP mock; M01 |
| T03 | Multi-page catalog is complete and atomic; repeated/invalid cursor, duplicate raw name, over-budget or interrupted refresh cannot publish partial approval | Catalog client public discovery; M01/M02 |
| T04 | Sanitization collisions, long names, same raw name on different servers and native-name lookalikes produce distinct explicit mappings or explicit rejection; map order is irrelevant | Catalog/model exposure path; M01/M02 |
| T05 | Supported nested input validates; unsupported dialect/keyword/ref/provider shape refuses without weakening; no network retrieval from an attacker `$ref`; absent output schema remains supported | Schema admission plus actual selected model adapter; M01–M04 |
| T06 | Unapproved server/tool, wrong role/user/flow, revoked approval and changed schema/effects/description refuse even with a cached executor; dispatch count remains zero | Native executor public entry; M02/M03 |
| T07 | Missing/wrong/revoked credential is denied at initialize and every method/resource path; direct listener bypass and unauthorized session replacement fail | Mock then real REA HTTP boundary; M02/M04 |
| T08 | Flow A holds workspace including idle Evidence/cleanup; flow B cannot initialize/read/call/page/reset it; reconnect and restored bindings cannot steal it | Two independent clients and persistence; M02/M04 |
| T09 | Unreachable, authenticated-but-unready, target mismatch, manual target change, restart, restored VM and same-path/different-artifact cases cannot return misleading current success | Preflight/invocation through session owner; M02–M06 |
| T10 | Scripted model sees individually approved tool definitions through `Tools()`, dispatches through normal agent execution and receives the fixture answer; no generic bridge definition is present | Provider/agent public path then local end-to-end; M03 |
| T11 | Valid full and summary results preserve origin, Evidence/parent IDs, identity, profile, confidence, limitations, coverage, untrusted marker and explicit omissions | Native result delivery plus actual REA golden; M03/M04 |
| T12 | JSON-RPC/protocol/HTTP failure, MCP `isError`, text-only error, semantic partial result and malformed output produce distinct correct outcomes; none is mislabeled a completed observation | Transport→executor→visible result; M01/M03/M04 |
| T13 | Mock starts then drops/delays reply: exactly one dispatch, outcome unknown, zero argument-fixer calls/replays, dependent work blocked | `performAgentChain`/public agent execution path; M03 |
| T14 | Cancel before dispatch makes zero calls; cancel during/after observation retains partial data and honest cancellation status; late handshake/final cleanup failure remains owned and retryable | Client/session/shutdown lifecycle; M01/M03/M04 |
| T15 | Repeated delivery of a known invocation or attempted new dependent call during unresolved work cannot silently duplicate it; no exactly-once endpoint claim is fabricated | Admission + journal with scripted model; M03 |
| T16 | Crash/restart between journal intent, dispatch and response restores unknown without auto-resend; stale generation/session is rejected until revalidated | PostgreSQL/restore and mock endpoint; M02/M03/M04 |
| T17 | Scoped Evidence/parent reference resolves before/after qualified export/import; wrong workspace, tampered record, missing retention and summary-as-dossier refuse; paging is not a fresh observation | REA records + PA persisted references; M02–M04 |
| T18 | Windows/host/container path identities stay distinct; disallowed paths/URLs, traversal, oversized transfer, changed digest and wrong retained version refuse | Resource public boundary; M03/M05 |
| T19 | Explicit synthetic sensitive fields/credentials are absent from disallowed model, fixer, summary, memory/embedder, Graphiti, log, database, export and telemetry sinks; allowed benign data/provenance remains intact | End-to-end recording doubles plus local stack; M03/M04 |
| T20 | Operator identifies workspace/readiness/blocked/unknown/cleanup state, retrieves permitted result and halts new work; UI never claims remote stop confirmation without evidence; other users cannot control/read it | REST/GraphQL entry, Vitest and Playwright; M03–M07 |
| T21 | With MCP disabled/unavailable, existing terminal/file/browser tool definitions and Docker flow preparation/resources/stop/finish remain correct under their existing prerequisites | Existing packages and isolated local browser tier; M03 onward |
| T22 | Actual REA full/paged catalog, authenticated integrated mode, session drain, standalone stdio/CLI/setup regression and result contracts work at pinned revision | REA public MCP/CLI boundary; M04 |
| T23 | Selected x64dbg endpoint returns literal known benign status/module observations with correct native identity, ownership and disposition; denial/unavailable/stale tests remain truthful | Real-provider conformance; M05 |
| T24 | Two qualified tools correlate the intended artifact/session/version; intentionally mismatched fixture/age/address context remains unknown or different | Real multi-tool workflow; M06.1 / Stage 6 |
| T25 | Fresh install, upgrade, disable, rollback, retained references, license manifest and old/incompatible data behavior are demonstrated | Disposable deployment and migration lane; M07 |
| T26 | Objective→input→preflight→call→known-answer evaluation→qualified Evidence→accessible output→closure passes; separate partial, denied, blocked, stale and stop scenarios cannot be declared complete | Whole workflow, mock M03 and selected real slice M06 |

For code tests, place assertions at the public boundary under test and use realistic controls. Examples of intended Go names: `TestClient_Call_PreservesUnknownOutcomeAfterDisconnect` in proposed `client_test.go`, `TestCatalog_Discover_RejectsIncompleteRefresh` in proposed `catalog_test.go`, and an extension of existing `performer_test.go` for the one-dispatch/no-fixer path. Do not create a new regression-themed Go test file. Reuse existing REA lifecycle/support harnesses and add boundary tests following REA's own test guidance.

Every new/rewritten Go test must demonstrate failure with the relevant behavior broken in a throwaway copy, then restore there. Candidate mutations include removing approval/revocation checks, allowing a second owner, replaying an unknown call, marking unknown as completed, dropping a parent Evidence ID, and moving disclosure filtering after a log sink. Keep expected failures specific, avoid hanging mutants, and run affected packages with `-race`. Structured cast/csum algorithm changes additionally require their mandated mutation sweeps; avoid such changes unless the integration actually needs them.

## 6. Requirements traceability

The G IDs below preserve the supplied candidate's obligations. Actions are scoped to the selected workflow and carry no implementation-level pass claim. Mock evidence never closes a real endpoint/isolation/security claim by itself.

| Gap / priority | Planned disposition | Tests | Stage/gate |
| --- | --- | --- | --- |
| G01 / P0 | Pin sources, SDK/protocol and selected endpoint versions; compare upstream reuse | T01/T02/T22/T23/T25 | M01 manifest; real S01/S04 |
| G02 / P0 | Native tool map, pagination, schema compatibility, approval and model exposure | T03–T06/T10/T12 | Mock M01–M03; integrated real S05 |
| G03 / P0 | Exclusive authenticated workspace owner across clients/reconnect/restore; no shared-context assumption | T07–T09/T16/T17 | Mock M02; real S04 and S06/S07 |
| G04 / P0 | Qualify reachability, auth and TLS/private channel independently; prevent direct bypass | T01/T02/T07/T19 | Mock M02; real M04/M05 before S05 |
| G05 / P0 | Pin protocol/plugin semantics and preserve endpoint-native controls | T02/T05/T22/T23 | Real endpoint selection/S04 |
| G06 / P1 | Flow-to-workspace binding and REA context/Evidence authority; later multi-tool scope separately | T08/T16/T17/T24/T26 | M02–M06; S06 |
| G07 / P1 | Environment/endpoint/target/version/session/generation/freshness distinct | T09/T11/T16/T18/T24 | M02–M06; S06 |
| G08 / P1 | Reuse semantic provider ports; reject unsupported operations rather than raw forwarding | T05/T06/T09/T22/T23 | M04/M05; S03/S06 |
| G09 / P1 | Typed dispatch knowledge, unknown outcomes, cancel confirmation, no blind replay | T12–T16/T20 | M03–M06; S06/S07 |
| G10 / P1 | Native ownership, occupancy/target-change/restart invalidation and revalidation | T08/T09/T14/T23 | M04/M05; S06 |
| G11 / P1 | Scoped artifact identity, access, transfer limits, integrity and retention | T17/T18/T23 | M03–M06; S06 |
| G12 / P1 | Structured/full/summary/error/overflow contracts and explicit provenance/omissions | T05/T11/T12/T17/T19 | M03/M04; S05/S06 |
| G13 / P1 | C07 owns original Evidence; durable qualified PA references and labeled projections | T11/T16/T17/T19 | M03/M04; S06 |
| G14 / P1 | Research prompt/role/tool profile, correct environment assumptions and known-answer completion | T06/T10/T19/T26 | Minimum M03; sustained S08 |
| G15 / P0 | Independent authorization, scoped credentials, no host-admin/tool bypass | T06–T09/T18–T20 | Mock M02/M03; real S04 before S05 |
| G16 / P1 | Tool-host versus target/VM topology and manual operator-owned lab prerequisites | T09/T18/T23/T24/T26 | Deferred M05/M06; S06 |
| G17 / P1 | Restore unknown state, preserve attached tools, retain failed cleanup owners | T14–T17/T20/T22/T23 | M03–M06; S07 |
| G18 / P1 | Sanitized correlation across dispatch/outcome/Evidence and visible readiness | T11/T12/T16/T19/T20 | Minimum M03; S07 |
| G19 / P2 | Reproducible install, license review, upgrade/rollback and existing behavior | T21/T22/T25 | M07 adoption |
| G20 / P1 | Essential/optional/operator-owned capability matrix and scoped workflow proof | T09/T23/T24/T26 | Mock scope M01; real S01/S08 |
| G21 / P1 | Approve data destinations and enforce policy before every sink | T19/T26 | Minimum M03 before agent exposure; S07 |
| G22 / P2 | Minimum workspace/stop/intervention/result visibility before use; full operator control before adoption | T20/T25/T26 | Minimum M03; full M07 |

| Workflow refinement | Acceptance evidence |
| --- | --- |
| W01 input/output | T18/T20/T26 show accessible input, permitted output, objective/findings/limitations/manual steps/references/disposition |
| W02 readiness/handoff | T07–T09/T20/T23 show ready/blocked/unknown and actual manual prerequisites without auto-admin assumptions |
| W03 useful completion | T12/T17/T23/T26 distinguish observation, essential capability, assisted evidence, partial and complete |
| W04 scoped qualification | Explicit capability matrix, G applicability register and T26 for each claimed slice; no endpoint smoke test substitutes |

## 7. Open decisions carried forward

| Input decision | Resolution or next concrete task |
| --- | --- |
| O01 source/native MCP | Local commits recorded and no runtime found; SDK pin/upstream reuse review remains M01 |
| O02 reuse REA IDA | Source seam exists with protocol/local-access/identity restrictions; planned IDA feature evaluated in M06, not substituted for selected x64dbg |
| O03 endpoint transport/bridge | x64dbg duty1g plugin selected; qualify actual downstream HTTP/protocol/auth, retain northbound HTTP and no universal bridge |
| O04 target/session types | Specify conceptual→concrete binding fields in M02/M04; preserve existing Evidence identity and native ownership |
| O05 access/auth/isolation | Fixed principal/workspace/owner in mock; actual authenticated REA boundary and deployment qualification in M04/M05 |
| O06 concurrency | Reject independent concurrent flows on one instance; broader workspace concurrency explicitly deferred |
| O07 topology | Mock loopback first; one Windows tool environment/process for x64dbg M05; WinDbg kernel-host and Hyper-V target topology remain separate M06 decisions |
| O08 remote artifacts | Synthetic local fixture first; operator-prepared Windows executable for x64dbg, with digest/process/session binding qualified at M05 |
| O09 new observations | Proposed x64dbg C10 observation adapter now identified; planned IDA/WinDbg and target-specific capabilities have separate M06 gates |
| O10 execution/persistence impact | Retain Docker; additive binding/invocation metadata proposed, migration/API shape settled M02/M03 |
| O11 workspace/evidence retention | C05 context/C07 original Evidence; qualify export/checkpoint and PA reference restoration M04 |
| O12 schema/result compatibility | Named contract/mock cases in M01/M03; actual REA contract tests in M04 |
| O13 data/operators | Synthetic data and recording doubles first; per-destination policy/minimum UI before M03 agent exposure |
| O14 capability/manual fallback | Mock matrix in M01; x64dbg assisted status/module matrix before M05/S08; kernel/Hyper-V/bounty matrices in M06 |
| O15 deployment/license/rollback | Record SDK/license choices early; rehearse whole adoption in M07 |

## 8. Validation commands and evidence recording

Run only checks justified by the changed code and prerequisites. The commands below describe broader implementation validation; the isolated S1.1–S1.5 component checks and subsequent audit remediation are recorded above and in the linked evidence. Tests must not read ambient production `.env`, inherit live model credentials, contact real research endpoints or clean unrelated containers.

PentAGI backend, from `backend/`, after the proposed MCP package exists:

```bash
go test -race ./pkg/mcp/... ./pkg/tools/... ./pkg/providers/... ./pkg/controller/...
go generate ./cmd/installer/files/
go build -trimpath -o pentagi ./cmd/pentagi
go test ./... -race
golangci-lint run --timeout=5m
```

For persistence, use an explicitly dedicated test database with `PENTAGI_TEST_DSN` set and run the serialized PostgreSQL tier:

```bash
go test -p 1 -tags postgres ./pkg/database/... ./pkg/timezone/... ./migrations/ ./pkg/server/rdb/... ./pkg/server/services/...
```

Do not use `-trimpath` for Go tests. New tests require the mutation proof described above. Date-dependent invocation/expiry tests must also run with `-count=1` under the three prescribed timezones; prefer literal deadlines and controlled clocks where possible.

PentAGI frontend, from `frontend/`, when visibility/API behavior changes:

```bash
pnpm run typescript
pnpm run lint
pnpm run prettier
pnpm run test
pnpm run build
pnpm run e2e
```

`pnpm run e2e` is the cassette/mock tier, not proof of a backend MCP call. Add coverage to the isolated local backend tier and extend [run-local-tier.sh](frontend/e2e/tools/run-local-tier.sh) only as required for the mock server, retaining its isolated Compose project, credential exclusion and ownership-aware cleanup. Check `.last-run.json`. Visual snapshots run in the pinned container only. Date tests also use the required frontend locale/timezone settings.

REA, from `../rea/`, with its pinned Node/npm toolchain, when actual REA code changes:

```bash
npm run check:fast
npm run test:local -- src/server/EvidenceMcpServer.test.ts
npm run test:focused -- src/server/ToolResultDelivery.agentBudget.test.ts
npm run build:cached
npm run docs:check
```

The two shown test paths are existing examples, not the complete future selection. Add the affected HTTP/session/config/identity boundary tests and public-process tests to the exact focused run. Run real-provider conformance only when the selected tool is available and authorized; a skipped test cannot satisfy T23. Use REA's resource-supervision harnesses and contribution rules.

If schema/storage contracts change, regenerate from their owners: sqlc against a disposable PostgreSQL database; gqlgen then Swagger then frontend GraphQL codegen for GraphQL changes; installer embedding after linked files change. REA contracts/skills/docs regenerate with its declared commands and ownership rules. Review generated diffs, and never hand-edit generated frontend GraphQL or database code.

Each milestone evidence record must contain: source/dependency revisions, fixture identity, test IDs and exact commands, prerequisite/simulated/real/skipped classification, pass/fail results, safe redacted request/outcome counts, expected versus observed assertions, mutation proof when required, scope limitations and outstanding blockers. Secret material and target-derived disallowed data are excluded. Keep one authoritative status per test/gap; do not infer success from an exit code when a live dependency was skipped.

## 9. Ready-to-start change and stop conditions

Stage 1 / M01 is complete for the isolated client/catalog/mock scope; S1.1–S1.5 are qualified as recorded above. Stage 2 / M02 is complete for the applicable Linux host-local/authenticated-mock admission scope through S2.5: startup stays disabled by default, enabled admission opens existing private state without connecting, and no agent tools are registered. Stage 3 / M03 is complete for the applicable deterministic Linux/local-mock profile: S3.1 approved inventory/preview registration is complete locally; S3.2 durable mock invocation/outcomes and performer retry exclusion are complete locally; S3.3 explicit local-mock disclosure and quarantined sink controls are complete locally; S3.4 explicit authenticated local-mock runtime/operator controls and private result retention are complete locally; S3.5 completes the deterministic investigation/report qualification below; Stage 4 / M04 is next. Live Docker, actual provider/schema consumption, real REA/native Evidence enforcement and X01–X06 remain unqualified; exact x64dbg build/topology and both-hop compatibility remain M04/M05 work.

Stop the affected workflow on an identity/owner mismatch, lost required capability, revoked policy, unsupported schema, blocked data destination, unresolved dispatched operation, missing required Evidence, or incomplete cleanup that prevents safe reuse. Preserve known partial facts and operator recovery. Do not stop unrelated Docker-native workflows solely because the remote endpoint is unavailable where existing flow constraints allow them to continue.

Revisit the plan when repository/plugin versions change, a future tool endpoint is selected, scope expands beyond the benign read-only slice, or tests invalidate a proposed contract. Architecture direction stays host REA plus native PentAGI tools and thin endpoints; new services, generic guest receivers, concurrent workspace abstractions or privileged automation require a demonstrated need and a separate scoped design decision.

## 10. x64dbg profile gates and research acceptance

The [selected target profile](PA-REA-X64DBG-001_Target_Profile_v0.1.md) is preserved unchanged. Its X01–X06 gates specialize the first real endpoint and supplement G01–G22/W01–W04. These tests are planned, not executed. Use the source findings in architecture section 9 to build independent fixtures; do not assume all plugin catalog entries are permitted because they carry a read-only hint.

| Endpoint test | Required evidence | Phase |
| --- | --- | --- |
| TX01 version/protocol | Pin commit/release/binary/x64dbg build and actual bind/port; validate initialize, JSON validity, announced protocol, feature negotiation and both MCP hops; incompatibility refuses without silent downgrade | Mock M01/M04; real M05 |
| TX02 authenticated boundary | Missing/wrong/rotated token fails all operation routes; preflight is distinct from authorized dispatch; credentials stay out of prompts/logs and plaintext network exposure is not treated as protected | M04/M05 with T07/T19 |
| TX03 no-target/readiness | No-target normal reply maps to blocked, unsuitable/running/locked state cannot trigger automatic execution control, and manual preparation is explicitly recorded | M04/M05 with T09/T20 |
| TX04 text/result normalization | Plugin text, state/event blocks, malformed result, plugin error and missing/overflowed module coverage map to preserved observations/limitations; no-target is not a successful complete workflow | M04/M05 with T11/T12 |
| TX05 target/session identity | PID reuse, debugger restart, manual target replacement and same-label/different-artifact cases cannot pass as verified current identity; unsupported identity remains unknown and blocks essential claims | M04/M05 with T08/T09/T16 |
| TX06 strict observation exposure | Only approved semantic observations are model-visible; raw commands, loading/attach, execution control, memory/register/breakpoint edits and database-save operations cannot dispatch, including after catalog refresh | M03–M05 with T06/T10 |
| TX07 freshness/events | Repeated reads and multiple callers do not establish complete event history merely from appended blocks; retain observation time/coverage and any event consumption semantics | M04/M05 with T11/T17 |
| TX08 outage/stop/cleanup | Drop/delay after dispatch is unknown without replay; halt further requests and preserve attached x64dbg/debuggee ownership; token rotation/config restart invalidates old connection/session readiness | M04/M05 with T13–T16/T20 |
| TX09 assisted known-answer report | One fixture/process/debugger/workspace/flow completes observed status/module checks with operator steps, limitations, Evidence and accessible final disposition; blocked/denied/stale cases cannot yield complete | M05/M06 with T23/T26 |

| Profile gate | Acceptance mapping |
| --- | --- |
| X01 source baseline | M01/M05 manifest and TX01; plugin binary/x64dbg version must be pinned, not just README or branch blob IDs |
| X02 compatibility | TX01/TX04/TX06 plus T02–T06/T10–T12 for both northbound and downstream contracts |
| X03 isolation | TX02/TX05/TX06 plus T07/T08/T19; bearer availability alone does not prove workspace authorization or transport privacy |
| X04 readiness/lifecycle | TX03/TX05/TX07/TX08 plus T09/T13–T16/T20 |
| X05 evidence/output | TX04/TX09 plus T11/T17/T18/T26, with an independently verified fixture and an interpretable offline report |
| X06 regression | T21/T22 and TX03/TX06/TX08/TX09 failure paths; Docker and standalone REA remain usable |

### Research workflow matrix

| Slice | Essential capabilities | Known-answer/acceptance fixture | What remains unqualified until it passes |
| --- | --- | --- | --- |
| R01 x64dbg assisted observation | Readiness, process/session identity, module/status observation, Evidence/report and safe failure | Owned benign x64 executable manually prepared in x64dbg; compare operator-observed state/module identity; TX01–TX09 | Full reverse engineering, kernel and Hyper-V support |
| R02 IDA + x64dbg | Static function/artifact analysis, exact artifact/version/load-context correspondence, provenance-preserving correlation | Owned build with known symbols/functions; deliberately mismatched build/load mapping must fail correlation | Unknown binaries/versions and other tool protocols |
| R03 WinDbg offline dump | Qualified endpoint, dump/build identity, matching symbols, bounded module/stack/diagnostic reads and Evidence | Owned lab dump with independently known diagnostic facts; mismatched symbols/partial dump must preserve limitations | Live kernel and hypervisor coverage |
| R04 Windows kernel/driver | Declared debugger-host/target topology, native kernel session identity, supported read-only observations and manual lifecycle | Owned controlled lab with a known benign module/state; stale/rebooted target requires revalidation | Other kernel builds/drivers, automatic execution control |
| R05 Hyper-V component | Exact guest/root-partition/service/hypervisor subject, appropriate analysis tool, build/artifact/session identity and necessary observations | Owned lab/artifact with layer-specific known facts; wrong-layer evidence must not satisfy the claim | Unselected layers, topology and capabilities |
| R06 bug bounty research/report | Program/product scope, affected version, repeatable observation, impact evidence, uncertainty and reporting | Local synthetic vulnerable/fixed pair or program-approved reproduction fixture; distinguish suspected issue from verified behavior and eligibility | Automatic real-world probing, finding confirmation without evidence, or report submission |

R02–R06 implement the user's broader product goals through future feature integrations. Each needs its own applicable G/W matrix, tooling/version and test evidence. The initial R01 result may be useful integration progress while R02–R06 remain explicitly planned; it must not be marketed as completion of the full research platform.

S3.2 validation on 2026-12-08 passed 8 new public-entry tests/30 subtests. The complete affected race suites passed 377 top-level tests and 1956 subtests across tools, MCP, providers and the mock harness. One live Docker preparation test skipped. Fifteen sequential mutations triggered failing tests, with passing baseline/restored controls, unchanged source/corpus hashes and 60-second / 1 GiB process-family bounds. Affected vet, server/installer builds, formatting and documentation links passed. The scripted local provider reaches a native completion after one remote operation and zero fixer calls, including uncertain work and native log-write failure. This qualifies controlled mock invocation and terminal outcomes; S3.3 disclosure is next and production activation remains blocked.

S3.3 adds the [disclosure contract](backend/docs/mcp-disclosure.md): mounted operator-only/local-mock ceilings, an explicit narrowing model-result opt-in, independent operator/model envelopes, inherited context restrictions, ordinary-model refusal and whole-chain quarantine. Raw and derived values cannot enter native handlers, logs/traces, chain/message storage, streaming, summaries, memory, Graphiti or export through the qualified path. Opaque producer Evidence identifiers and partial/error data remain untrusted and unchanged in canonical permitted envelopes. The [S3.3 manifest](backend/docs/mcp-disclosure-validation.json) owns the new source/corpus snapshot. S3.4 supplies explicit local-mock runtime wiring, private operator publication and authenticated visibility/halt; full report qualification remains S3.5.

S3.3 validation on 2026-12-08 passed 7 new public-entry tests/17 subtests and requalified two changed tests/three subtests. Complete affected race suites passed 416 top-level tests and 2123 subtests across seven packages. One live Docker preparation test skipped. Twenty-three selected sequential faults triggered failing tests, with passing baseline/restored controls, unchanged source/corpus hashes during the sweep and 60-second / 1 GiB process-family bounds. Affected vet, server/installer builds, formatting and local documentation links passed. Explicit local-model/operator grants preserve canonical untrusted partial/error/provenance data; denied raw/derived sinks remain uncalled. S3.4 adds the explicit local-mock runtime controls described below; ordinary real-provider automation remains unchanged.

## S3.4 owned local-mock runtime and operator controls

S3.4 adds the [runtime contract](backend/docs/mcp-runtime.md): an authenticated per-flow local scripted observation through the production performer/executor/native-log path, exact owner/role/generation/revision routing, request-key idempotency, private immutable operator artifacts, truthful bounded status, halt during in-flight work and sealed metadata reconciliation. The flow MCP tab preserves opaque JSON bytes and clears state on navigation. Startup remains default-disabled; normal primary/assistant/pentester real-provider automation receives no remote tools. S3.5 completes the applicable local/mock Stage 3 profile below; Stage 4 / M04 is next. The [S3.4 validation manifest](backend/docs/mcp-runtime-validation.json) owns the current source snapshot and explicit unexecuted tiers.

S3.4 validation on 2026-12-08 passed eight new backend public-entry tests/13 subtests and three new UI tests. The eight affected backend race packages passed 687 top-level tests and 2,938 subtests; one live Docker preparation test skipped because no daemon was available. Sixteen selected backend faults and three UI faults triggered failing tests in sequential throwaway copies, with passing baseline/restored controls, unchanged source hashes and 60-second / 1 GiB process-family bounds. Twenty UI navigation regressions, frontend typecheck/lint/format/build, affected Go vet, server/installer builds, compatible Swagger regeneration and 544 local documentation links passed. Complete report, live PostgreSQL/Docker, deployed authentication, real provider and native debugger tiers remain unexecuted.

## S3.5 scripted investigation and Stage 3 exit

S3.5 adds the [workflow contract and acceptance matrix](backend/docs/mcp-workflow.md) and [qualification manifest](backend/docs/mcp-workflow-validation.json). The authenticated investigation action consumes an individual approved tool schema and literal result through the production performer/executor path, validates attribution/fixture identity, and retains a bounded private report with the original untrusted observation. Partial/summary/tool-error results remain limited; mismatches remain unverified; unknown replies cannot produce reports. Repeated action keys do not resend. Cancellation after observation retains the original bytes without claiming report completion, then seals admission. The original one-step action remains available under a separate invocation identity. Stage 3 is complete for the applicable deterministic Linux/local-mock profile; actual provider, live PostgreSQL/Docker, native Evidence and deployed-stack gates remain explicitly unqualified. Stage 4 / M04 is next.

S3.5 validation on 2026-12-08 passed five new backend public-entry tests/30 subtests. The final affected race qualification passed 731 top-level tests and 3,161 subtests across ten packages, with 29 live Docker-dependent tests skipped. Seventeen selected backend faults and four UI faults triggered bounded failing tests in throwaway copies; baseline/restored controls passed and source/corpus hashes remained unchanged. Twenty-four Vitest cases and five production-bundle mock Playwright cases passed with zero browser failures or flaky retries. Affected Go vet, server/installer builds, Swagger regeneration, frontend typecheck/lint/build and formatting passed. The workflow manifest records exact commands and explicit remaining native, real-provider, live PostgreSQL/Docker and deployment tiers.

## Stage 3 audit and remediation

The [Stage 3 audit](backend/docs/mcp-stage3-audit.md) records seven confirmed gaps and their fixes. The [audit manifest](backend/docs/mcp-stage3-audit-validation.json) owns the current source snapshot: session-retained delivery identity and explicit new-observation controls, fenced result display/access invalidation, inherited result-denial preflight, conservative completeness classification, owned unbound visibility, bounded storage-capacity admission and strict available frame/digest/semantic validation. Eleven affected backend race packages passed 745 tests/3,181 subtests; 29 live Docker cases skipped. Twenty-nine Vitest and six mock browser cases passed. Fourteen backend and seven UI fault probes failed as expected with passing restored controls and source/corpus integrity. Stage 3 remains qualified only for the applicable deterministic Linux/local-mock profile; Stage 4 / M04 is next, and live/native/deployment tiers remain explicit separate gates.
