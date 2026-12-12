# URCA U0.1: source, reuse-candidate and ownership inventory

Status: U0.1 complete for the source/document inventory scope, recorded 2026-12-09. U0 remains in progress. No production source, runtime configuration, credential, journal or running service was changed. No gateway build, fixture probe, dependency installation or live provider/model request was performed. U0.2 contract drafting is next; compatibility, concrete reuse selection and technology decisions remain U0.3/U0.4 work.

This inventory implements [the U0.1 milestone](URCA_U0_MILESTONES.md), under [the major-stage plan](URCA_IMPLEMENTATION_PLAN.md) and [the plan audit](URCA_PLAN_AUDIT.md). It covers the first observation/evidence slice and its host/gateway/provider dependencies. It is not an exhaustive audit of every analysis algorithm in the three repositories. Every asset below has source pointers and hashes in [the inventory manifest](URCA_SOURCE_REUSE_INVENTORY_MANIFEST.json).

## 1. Source identity and local changes

| Repository | Current HEAD | Working tree before milestone outputs | Meaning |
| --- | --- | --- | --- |
| PentAGI | `e8e7444c05c550fabdf44345ece2b612c4662c47` | 44 modified tracked paths; 308 untracked files | The commit alone does not identify the implemented MCP extension; preserve the actual working files and historical source commitments |
| agentgateway | `51882729b20d7b99d4197551457bce75c2ba89dc` | Clean | Added sibling source checkout; no gateway runtime or deployment is implied |
| REA | `e77c419922491173d9566151d8a949d2f3a12a97` | Clean | Base external-provider source; local x64dbg integration is separately supplied by PentAGI's overlays |

The initial 352 PentAGI changed paths group into 96 backend source/configuration paths, 173 backend documentation/evidence paths, seven frontend paths, 63 integration profile/script/fixture paths and 13 root/deployment/planning paths. These counts precede this milestone's outputs. They identify existing working state, not authorship or changes made by this milestone. The manifest retains the path/status list and selected content identities; ignored private runtime files are excluded.

Of the 127 selected files, 73 match their repository HEAD, 20 differ from HEAD and 34 are not present in HEAD. Their relation is recorded individually. The selected files cover 26 responsibility-oriented asset groups; an entire repository is not treated as one reusable architectural unit. A source hash identifies inspected bytes, not a tested build or a license decision.

## 2. Disposition vocabulary

| Disposition | Meaning |
| --- | --- |
| Keep | Preserve the existing implementation in its current architectural owner, subject to future integration acceptance |
| Adapt | Reuse the existing seam while changing explicit contract, scope or route assumptions; retain applicable guards and evidence |
| Evaluate for reuse | A concrete candidate with identified dependencies; semantic fit, extraction cost and qualification remain open |
| Retire only after replacement | An existing application role can be superseded after the replacement passes its own acceptance; no deletion or rollback is authorized by this classification |

These classifications guide planning. They do not mark components URCA-conformant, promise that a package is independently extractable, or select a domain-server language.

## 3. PentAGI host and integration assets

| ID | Asset and owning source | Disposition | URCA owner and specific assessment |
| --- | --- | --- | --- |
| P01 | Existing Assistant worker, provider/performer and subscriptions: [worker](backend/pkg/controller/assistant.go), [provider](backend/pkg/providers/assistant.go), [performer](backend/pkg/providers/performer.go), [subscriptions](backend/pkg/graph/subscriptions/controller.go) | Keep | Agent host owns conversation, task/turn lifecycle, model reasoning and browser updates. These seams depend on PentAGI database, flow, tool and subscription types; they belong in PentAGI rather than the independent domain core. |
| P02 | Local model connection/probe/binding and custom HTTP seam: [connection](backend/pkg/providers/localmodel/connection.go), [binding](backend/pkg/providers/localmodel/binding.go), [custom provider](backend/pkg/providers/custom/custom.go) | Keep | Host-side inference and destination identity. The binding uses tenant/user/flow/provider selection and private file snapshots. Current local-model qualification is useful historical evidence, not authorization for arbitrary canonical result delivery. |
| P03 | MCP Go SDK/client/HTTP and errors: [client](backend/pkg/mcp/client.go), [HTTP](backend/pkg/mcp/http.go), [module manifest](backend/go.mod) | Evaluate for reuse | Candidate host/downstream transport infrastructure. The existing client deliberately pins protocol `2025-11-25`, serializes owned operations and avoids replay. The surrounding package also contains flow-specific policy and lab semantics; copying the whole package is not a neutral protocol reuse decision. |
| P04 | Catalog, schema projection, approvals and qualification: [catalog](backend/pkg/mcp/catalog.go), [schema](backend/pkg/mcp/schema.go), [policy](backend/pkg/mcp/policy.go), [qualification](backend/pkg/mcp/qualification.go) | Adapt | Preserve host tool admission and exact schema checks. The current REA profile expects one REA identity/version and three tools. A URCA/gateway catalog needs separately qualified identity, naming and approvals; the old profile must not be widened to make an unrelated route pass. |
| P05 | Fixed host workspace binding, deployment and recovery: [binding](backend/pkg/mcp/binding.go), [deployment](backend/pkg/mcp/deployment.go), [recovery](backend/pkg/mcp/recovery.go) | Adapt | Host owner is tenant/user/flow, with configured workspace/instance/generation and `X-Pentagi-*` admission headers. This does not define a URCA project, prove native exclusivity or authenticate a forwarded principal through a gateway. Retain host lifecycle protections while specifying domain/native mappings separately. |
| P06 | Invocation journal, outcome and private operator results: [invocation](backend/pkg/mcp/invocation.go), [journal](backend/pkg/mcp/journal.go), [results](backend/pkg/mcp/results.go) | Keep; adapt references | Host invocation/delivery records remain in their owner. Invocation outcomes explicitly distinguish dispatch/reply and retain journal confirmation. Future domain operation, attempt and evidence IDs must be associated with these records rather than substituting one ID or journal for another. |
| P07 | MCP runtime/controller and REST boundary: [runtime](backend/pkg/controller/mcp.go), [model state](backend/pkg/controller/mcp_model.go), [web requests](backend/pkg/controller/mcp_web.go), [REST](backend/pkg/server/services/mcp_web.go) | Adapt | Host/API orchestration is reusable. Current readiness, scope checks, one-tool planning and lab-specific routes require canonical context and authority mapping before U5. These handlers are not the independent Research Domain MCP Server. |
| P08 | MCP executor, result sinks and provider wrapper: [executor](backend/pkg/tools/mcp.go), [execution](backend/pkg/tools/mcp_execution.go), [disclosure](backend/pkg/mcp/disclosure/policy.go), [provider wrapper](backend/pkg/providers/provider/wrapper.go) | Adapt | Preserve the host's dispatch/log/disclosure boundary. Current preview execution checks a pentester role and lab/mock profiles; the actual assistant needs explicit applicable authority. The wrapper rejects restricted contexts and contains model-request retry handling, which must remain distinct from native operation replay. |
| P09 | One-tool planner and preview form: [planner](backend/pkg/providers/mcp_plan.go), [form](frontend/src/features/flows/mcp/flow-mcp-requests.tsx) | Retire application role only after replacement | The planner sends a current prompt and approved definitions, accepts at most one tool, and receives no native result continuation. Its role in full Assistant chat can be superseded after U5; useful argument/truncation checks and a direct operator form can remain where applicable. |
| P10 | Browser MCP provider, panels and Assistant selector: [provider](frontend/src/providers/mcp-provider.tsx), [panel](frontend/src/features/flows/mcp/flow-mcp.tsx), [Assistant](frontend/src/features/flows/messages/flow-assistant-messages.tsx) | Adapt | Reuse request identity, access/response isolation and retained-result display. Adapt old workspace presentation and add persistent conversation/activity/final-answer UX through the host. The current selector preserves the ordinary Docker Assistant branch. |
| P11 | Startup, config and compose wiring: [entry point](backend/cmd/pentagi/main.go), [config](backend/pkg/config/config.go), [core compose](docker-compose.yml), [MCP mounts](docker-compose-mcp.yml) | Adapt | Retain optional admission and private inputs. Define gateway and domain identities/credentials explicitly. The added sibling gateway source is not currently an automatic service in this stack. Changes to linked env/compose inputs require installer regeneration; API changes require their applicable code generation. |
| P12 | Mock/corpus, executor/controller and browser tests: [mock](backend/internal/mcptest/server.go), [corpus](backend/internal/mcptest/corpus.go), [controller test](backend/pkg/controller/mcp_model_test.go), [browser smoke](frontend/e2e/tools/mcp-web-live.mjs) | Keep; evaluate fixtures | Reuse deterministic invalid-schema, large-number, delivery, binding and result-isolation cases. Fixtures and historical reports do not qualify the new gateway/domain route automatically. Existing browser smoke is the earlier observation preview, not the full assistant acceptance. |

## 4. agentgateway assets

| ID | Asset and owning source | Disposition | URCA owner and specific assessment |
| --- | --- | --- | --- |
| G01 | Standalone routing, configuration and dependency manifests: [configuration architecture](../agentgateway/architecture/configuration.md), [local types](../agentgateway/crates/agentgateway/src/types/local.rs), [workspace](../agentgateway/Cargo.toml) | Keep as external foundation | Gateway owns access/communication. Reuse local route/policy configuration and existing runtime rather than rebuilding it in the domain server. Configuration reload and artifact identity require qualification. |
| G02 | MCP protocol/session/upstream and naming: [MCP architecture](../agentgateway/crates/agentgateway/src/mcp/README.md), [router](../agentgateway/crates/agentgateway/src/mcp/router.rs), [handler](../agentgateway/crates/agentgateway/src/mcp/handler.rs), [session](../agentgateway/crates/agentgateway/src/mcp/session.rs) | Keep; qualify configuration | Gateway stateful/stateless behavior, version negotiation, namespace/resource mediation and remote transport remain gateway responsibilities. Validate the proposed single-URCA route instead of assuming transparent forwarding or equating a transport session with research state. |
| G03 | Authentication, MCP authorization and list caching: [auth](../agentgateway/crates/agentgateway/src/mcp/auth.rs), [RBAC](../agentgateway/crates/agentgateway/src/mcp/rbac.rs), [cache](../agentgateway/crates/agentgateway/src/mcp/listcache.rs) | Keep; qualify configuration | Reuse gateway enforcement. Domain authority still needs verified originating scope and execution admission. Cache keys, auth/token forwarding, expiry and cross-context behavior require the U0.3 probe. Example demo credentials and permissive settings are not deployment choices. |
| G04 | Retry, deadlines and MCP logging context: [retry](../agentgateway/crates/agentgateway/src/http/retry/mod.rs), [timeout](../agentgateway/crates/agentgateway/src/http/timeout.rs), [MCP context](../agentgateway/crates/agentgateway/src/mcp/mod.rs) | Keep; qualify configuration | Include these existing mechanisms in no-replay, budget and data-sink obligations. Arguments/results can be captured for configured expressions; actual selected telemetry behavior is unmeasured. Gateway routing failures do not establish native execution outcomes. |
| G05 | MCP tests and build inputs: [tests](../agentgateway/crates/agentgateway/src/mcp/mcp_tests.rs), [crate manifest](../agentgateway/crates/agentgateway/Cargo.toml), [Dockerfile](../agentgateway/Dockerfile), [toolchain](../agentgateway/rust-toolchain.toml) | Evaluate for reuse | Candidate mock servers, session/cache/auth/retry/logging cases and reproducible artifacts. Source requires Rust 1.100.0 and uses patched Git dependencies. No build or test was run; pinning source alone does not qualify an image. |

## 5. External REA and internal reuse candidates

| ID | Asset and owning source | Disposition | URCA owner and specific assessment |
| --- | --- | --- | --- |
| R01 | REA MCP service, composition and package: [server factory](../rea/src/server/createServer.ts), [capability composition](../rea/src/composition/capabilityServices.ts), [package](../rea/package.json) | Keep as external provider | This is the selected service reuse mechanism A. Its native service/catalog/state remains REA-owned; an adapter must map the qualified subset to domain-owned provider contracts. No wholesale core adoption is selected. |
| R02 | Evidence/identity model, ledger and retained-resource support: [Evidence](../rea/src/domain/evidence.ts), [target identity](../rea/src/domain/targetIdentity.ts), [ledger](../rea/src/application/investigation/EvidenceLedger.ts), [resource](../rea/src/server/retainedEvidenceResource.ts) | Evaluate for reuse | Candidate implementation for some evidence responsibilities or a reference design. The ledger's own records are in-memory Maps with retention accounting; it is not by itself a chosen durable URCA project database. Evidence/identity import multiple REA models, integrity/unknown/bundle structures and validation utilities. Extraction and semantic ownership require assessment. |
| R03 | Effects/contracts, result/budget and JSON/digest utilities: [effects](../rea/src/contracts/toolEffects.ts), [contracts](../rea/src/contracts/toolContracts.ts), [JSON](../rea/src/domain/jsonSerialization.ts), [digest](../rea/src/domain/canonicalDigest.ts) | Evaluate for reuse | Small components can support internal responsibilities through mechanism C. Effects metadata is relatively self-contained; JSON serialization imports immutable-JSON support and uses JS representation semantics. None is automatically a cross-language, lossless wire format or URCA contract. |
| R04 | Analysis provider/session boundaries and selection: [provider port](../rea/src/ports/AnalysisProvider.ts), [binary session](../rea/src/application/binary/BinarySession.ts), [router](../rea/src/application/binary/SessionProviderRouter.ts), [debugger composition](../rea/src/composition/debuggerSessions.ts) | Evaluate for reuse | Useful ownership and selection patterns. The provider port imports REA operation families, evidence/error/health/profile/resource types; it is not a small product-independent URCA port to copy unchanged. Existing debugger session composition includes native-specific owners. |
| R05 | Process supervision/identity and tests: [ownership](../rea/src/process/ProcessOwnership.ts), [identity](../rea/src/process/ProcessOwnershipIdentity.ts), [test](../rea/src/process/ProcessOwnership.test.ts) | Evaluate for reuse | Candidate for a native provider's genuinely owned process resources. Imports include inspection cleanup and platform/process primitives, so assess the closure. Attaching to an operator's debugger does not grant the adapter authority to kill its process or target. |

Candidate reuse is broader than service adapters, but candidate components retain their source provenance and dependencies. Reusing REA code for an appropriate internal responsibility does not change the confirmed decision to treat the REA service as an external provider.

## 6. Existing local REA/x64dbg qualification lane

| ID | Asset and owning source | Disposition | Specific assessment |
| --- | --- | --- | --- |
| L01 | Profile applicator, fixed-owner admission and commitments: [profile guide](integrations/rea/README.md), [applicator](integrations/rea/apply.py), [admission](integrations/rea/overlay/src/server/http/integratedAdmission.ts), [lab commitment](backend/internal/reaqual/testdata/lab-profile.json) | Keep historical profile; adapt external boundary | The clean REA base is extended in separately prepared source trees. Existing caller headers, endpoint catalog and immutable fixed-owner profile are baseline constraints, not a general URCA authority model. |
| L02 | Observation port, x64dbg adapter, contracts and service: [port](integrations/rea/x64dbg-overlay/src/ports/DebuggerObservationPort.ts), [adapter](integrations/rea/x64dbg-overlay/src/providers/x64dbg/X64dbgObservationAdapter.ts), [contracts](integrations/rea/semantic-overlay/src/contracts/debuggerObservationContracts.ts), [service](integrations/rea/semantic-overlay/src/application/DebuggerObservationService.ts) | Evaluate for reuse behind external REA boundary | Existing narrow status/module/evidence realization. Port close releases local connections; expected PID and normalized state do not attest process identity. Reads can drain events and the observation contracts declare non-idempotent effects. The future URCA adapter should consume this external surface without importing its native handles into common contracts. |
| L03 | Checkpoint, observation runtime and real-lab runtime: [checkpoint](integrations/rea/lifecycle-overlay/src/application/DebuggerCheckpoint.ts), [runtime](integrations/rea/lifecycle-overlay/src/main/DebuggerObservationRuntime.ts), [lab](integrations/rea/real-lab-overlay/src/main/X64dbgLabRuntime.ts) | Keep historical records; evaluate components | Existing scoped retained Evidence continuity is useful precedent. Restore explicitly does not establish current debugger/target/transport readiness. Do not move a historical checkpoint into a new canonical owner implicitly. |
| L04 | Private-lab provisioner, approvals, fixture, runbook and historical browser/model reports: [provisioner](integrations/x64dbg/prepare_lab.py), [approvals](integrations/x64dbg/catalog-approvals.json), [runbook](integrations/x64dbg/REAL_WORKFLOW_TEST.md), [A1.3 manifest](backend/docs/mcp-local-model-binding-validation.json) | Keep historical test/provisioning lane | Existing preparer source creates private owner/deployment/checkpoint/state references and narrowly approved tools. Its runtime inputs must not be copied into public inventory or repointed to the new route. Static Docker metadata/test embedding fixtures do not qualify ordinary Docker execution or a full model/result reasoning loop. |

The lab source commitment describes the REA base plus admission, observation, semantic, lifecycle, audit and real-lab overlays: 6,518 committed source files, 61,432,712 bytes, SHA-256 `7ac6f886301f91a77bcd7861afb65f85e7b44ece7456894b67f1990739839557`. This value is read from the existing profile manifest; this milestone did not rebuild or rehash the ignored compiled runtime. The base repo commit and the overlay profile are separate source identities.

## 7. Versions, licenses and dependencies to carry forward

| Asset | Observed declarations | Reuse qualification remaining |
| --- | --- | --- |
| PentAGI | Root [MIT license](LICENSE), [NOTICE](NOTICE) and separate [EULA](EULA.md); Go `1.26.5` in `backend/go.mod`; frontend `pnpm@11.8.0`, Node `24.17.0` in `.nvmrc` | Assess the actual selected files/distribution and third-party notices; this inventory is not a legal compatibility determination |
| Existing Go MCP SDK | `v1.9.0` in `backend/go.mod`; [retained upstream license text](licenses/modelcontextprotocol-go-sdk-v1.9.0.LICENSE) describes its licensing transition and applicable original contributions | Keep the actual notice; do not reduce the dependency to an assumed single root-license label; qualify actual protocol/client behavior |
| agentgateway | Workspace Apache-2.0 declaration and [license](../agentgateway/LICENSE); edition 2024; workspace package version `0.0.0` is explicitly unused; pinned Rust `1.100.0`; crate declares `rmcp 3.9.0` and a dev legacy SDK | Record the selected lockfile/build/image, feature and Git-patch closure. Rust for the gateway does not select the domain-server language. |
| REA | `rea-agents 7.0.0`, MIT-authored code, [third-party notices](../rea/THIRD_PARTY_NOTICES.md), `npm@11.21.3`, `.nvmrc` `24.22.1`, broader package engine range | Root MIT does not describe every bundled dependency or proprietary engine. Inspect chosen asset/dependency terms and keep notices; no engine installation/redistribution is selected here. |
| REA runtime libraries | Package declares MCP client/server `2.4.0`, Zod `4.6.7`, canonicalize `5.1.0`, lossless-json `4.3.4`, write-file-atomic `8.0.0` | Dependencies are candidates, not chosen domain implementations. Validate behavior, licensing and extraction closure for the actual reuse unit in U0.3. |
| Earlier debugger-lab profile | Node `24.22.3`, REA package `7.0.0`, MCP client/server `2.4.0`, protocol `2025-11-25`, per its retained commitment | Historical profile identity is not current runtime availability, a gateway protocol proof or exact installed Windows/plugin/debugger binary attestation. |

Lockfile hashes and source identities are in the inventory manifest. No dependency manager was run. Full transitive dependency, artifact reproducibility and license assessment remain U0.3; the inventory identifies the entry points and known coupling rather than asserting those assessments are complete.

## 8. Canonical ownership and boundary map

| Responsibility or state | Owner in the target architecture | Existing evidence / action for U0.2 |
| --- | --- | --- |
| User/flow/conversation, model selection, investigation strategy and turn lifecycle | PentAGI host | P01/P02/P07; specify a permitted host context's references to domain project/session, without making flow ID the canonical project ID |
| Inference endpoint and model-visible context | PentAGI host under authorized data-disclosure rules | P02/P08; distinguish model protocol preservation from authority to disclose research results |
| Communication authentication, endpoint routing/filtering and transport sessions | Gateway and respective MCP endpoints | G01–G04; define verified principal propagation, audience/trusted-hop policy, catalog scope and transport failure correlation |
| Canonical project, target, artifact, execution/research session and provider binding | Research Domain Server | No authority implementation selected; U0.2 defines identities/access/validity and U0.4 chooses persistence/reference ownership |
| Canonical capability meaning, operation/attempt identity, effect admission and composite outcomes | Research Domain Server | L02/R03 are reference candidates, not authoritative URCA contracts; correlate host/model/protocol/provider IDs explicitly |
| Canonical retained/derived evidence, references, provenance and correlation | Research Domain Server | R02/R03/L03 candidates; preserve producing owner, location, transformation, limitations and actual availability of external records |
| Provider-native sessions, analysis databases, child processes and original provider records | Actual external provider/resource owner | R01/R04/R05/L02/L03; binding is not transfer of ownership or blanket cleanup authority |
| Actual target execution, memory, process generation and environment resources | Target/environment and authorized owner | Historical PID/status/lock values are observations, not durable native identity; resource-level conflicts and human/external changes require explicit semantics |
| Existing host invocation/delivery journals and UI projections | PentAGI host | P06; retain records with their original meaning and attach domain references under a future explicit mapping |
| Findings, hypotheses and final interpretations | Agent host | Evidence can support or contradict interpretations; whether a domain annotation/projection is retained is a later explicit design choice |

```mermaid
flowchart TD
    H[PentAGI host: conversations, model, tool/result loop] -->|MCP and scoped authority| G[agentgateway: communication and access]
    G -->|Canonical MCP route| D[URCA domain: contracts, records, evidence, provider coordination]
    D -->|Domain-owned provider contracts| X[Extension and Integration Layer]
    X -->|External MCP adapter| R[REA service and its qualified lab profile]
    X -->|Native interface| N[Qualified native software]
    X -->|Internal interfaces| C[Selected reusable components]
    R -->|Provider-owned context| T[Actual native targets and resources]
    N --> T
```

The diagram describes target responsibilities, not deployed services. PentAGI retains its own Go/DB/provider dependencies. agentgateway remains its own Rust/runtime/configuration unit. External REA retains its Node/provider/process dependencies. Internal reusable components can realize appropriate core or provider responsibilities, with adapters depending on domain-owned contracts. No domain core dependency on PentAGI database rows or a wholesale REA `AnalysisProvider` is selected.

## 9. Historical profiles, journals and runtime evidence by reference

| Reference | What it identifies | What this inventory does not do |
| --- | --- | --- |
| `backend/docs/mcp-local-model-a1-validation.json` | Earlier A1.1/A1.2 fixture model qualification snapshot | Rewrite its then-pending A1.3 status into a later result |
| `backend/docs/mcp-local-model-binding-validation.json` | Later A1.3 real-local-model web tool-selection and operator-only result evidence | Claim full result-bearing Assistant, current listener availability or new URCA/gateway conformance |
| `backend/internal/reaqual/testdata/*-profile.json`, `integrations/rea/README.md` | Frozen source profiles and their composition/apply rules | Rebuild or alter the sibling REA checkout or ignored runtime |
| `integrations/x64dbg/prepare_lab.py` and `REAL_WORKFLOW_TEST.md` | Rules for private `owner.json`, `deployment.json`, `lab.json`, `checkpoint.json` and `state/` under the operator-selected lab root | Read, publish, migrate, delete, release or regenerate those private records |
| Ignored `.local/a13/lab/state/` and `.local/a13/lab-final/state/` references from earlier workflow records | Earlier retained host journals with different instance histories | Open or infer live validity from their contents; these paths are references only |
| Private model binding/proof/credential references and the original installation `.env` | Operator-owned configuration outside this public source inventory | Read secrets, serialize the ambient environment or expose private raw model/native data |

The current source already separates the ordinary Docker Assistant and the explicit MCP preview. Historical manifests describe their own earlier scope, including fixture dependencies. No existing evidence is silently upgraded by this inventory. No native provider endpoint was contacted.

## 10. Gaps and next design questions

1. Define the smallest canonical status/module/evidence contracts and the supported specialized facts. A gateway-visible REA tool name is not automatically a canonical capability identity.
2. Specify host flow/conversation → domain project/session authority and native-resource binding relationships. Decide how shared native access and external operator changes affect validity without claiming exclusivity from separate flow IDs.
3. Define domain operation/attempt IDs, correlating transport/model/host IDs, and independent execution/effect/coverage/retention/delivery outcomes. Preserve old host journals and external Evidence namespaces.
4. Specify evidence identity, source closure, ownership and availability when the original bytes remain in external REA. An imported in-memory ledger is not an answer to canonical durable storage by itself.
5. Specify the authorized local-model result-delivery sink and bounds. Complete the host loop later without removing existing provider disclosure controls globally.
6. Measure gateway protocol/naming/schema/data/authority/retry/cache/session/logging behavior through an isolated fixture in U0.3. Its source tests are reuse candidates, not executed evidence here.
7. Choose core implementation/reuse/persistence only after semantic and dependency fit is assessed. Favor configured gateway and external REA use; select small internal components where their closure is suitable.
8. Define replacement acceptance before retiring the old preview role. Ordinary Docker behavior, historical journals, credential ownership and lab limits retain their existing scopes.

No unavailable required source prevented this inventory. The external native plugin/debugger source/build and Windows target identity are not qualified inputs to U0.1; their actual versions, capabilities and native ownership remain later provider acceptance work. The missing canonical contracts are the expected U0.2 deliverable, not a reason to claim an implemented domain server.

## 11. Validation and handoff

The inventory manifest records all 26 asset groups, 127 selected source hashes, each selected file's relation to HEAD, the pre-output working-tree path/status snapshot and public changed-file identities. Validation checks source pointers, document links, count/ID consistency, selected sources against their recorded hashes, unchanged application/integration files and clean sibling checkouts. Private `.local` state, credentials, original installation `.env` and ignored compiled runtime bodies are excluded.

No application tests were run because this milestone changes documentation only. Source/document verification is the applicable evidence; it does not substitute for U0.3 runtime measurements or later conformance tests. The plan audit remains a historical snapshot and is not rewritten to disguise later planning changes.

U0.1 supplies the owners, source identities, candidate versions/licenses/dependencies, reuse classifications, source limitations and dependency map required for contract drafting. U0.2 is the next milestone. U0.3–U0.5 and all later major stages remain pending; each later major stage still requires its own smaller-milestone breakdown before execution.
