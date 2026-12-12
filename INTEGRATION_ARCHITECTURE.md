# PentAGI–REA integration architecture

URCA transition: this file describes the earlier direct-REA implementation baseline. The confirmed target is a stable Research Domain MCP Server behind agentgateway, with REA integrated as an external provider through the Extension & Integration Layer. Read [URCA v0.4](URCA_v0.4_Architecture_and_Workflows.md), [confirmed interpretation](URCA_v0.4_REVIEW_NOTES.md) and [the new implementation plan](URCA_IMPLEMENTATION_PLAN.md) before new changes. Existing source and qualification records are preserved; they do not establish conformance of the new route.

The target assistant extension is defined in [the local-AI MCP assistant plan](backend/docs/mcp-local-assistant-plan.md): a Docker-hosted conversation worker alternates the selected local model with approved MCP execution, returns original observations to that model under a scoped local delivery capability, and publishes a final answer. Implementation is tracked by A1–A8; the existing one-tool planner is the current baseline.

Status: Stage 1 client/catalog/mock foundation and lifecycle qualification complete for the conservative local profile; Stage 2 / S2.1–S2.5 configuration/startup admission, authorization, fixed-owner mock binding and Linux host-local recovery qualified for applicable M02 scope; Stage 3 deterministic local-mock investigation/report profile qualified; Stage 4 / S4.1–S4.6 host admission, mock-backed observations, native Evidence, owned lifecycle and controlled performer/operator reporting qualified for the pinned local fork; Stage 5 includes an explicit controlled real-plugin local lab path with original Evidence/reporting; native identity and deployed production qualification remain pending. Revision: local 0.33 draft, 2026-12-09. This file translates the supplied PA-REA-001 v0.3-R2 design and x64dbg target profile into responsibilities, source boundaries, and implementation contracts. The companion [implementation and test plan](IMPLEMENTATION_PLAN.md) defines delivery order and evidence gates, including Stage 1's smaller milestones. S1.1/S1.2 add the isolated [client library](backend/pkg/mcp/); S1.3 adds the [mock harness and synthetic corpus](backend/internal/mcptest/) with its [contract](backend/docs/mcp-mock.md). S1.4 adds the [catalog/schema contract](backend/docs/mcp-catalog.md); S1.5 completes the [Stage 1 lifecycle qualification and shared-criteria audit](backend/docs/mcp-stage1-qualification.md). Stage 1 adds no application activation; S2.5 adds default-disabled metadata admission without agent tools. Real debugger/Windows and live LLM-provider compatibility remain unqualified.

Post-completion review: the [Stage 1 audit and remediation](backend/docs/mcp-stage1-audit.md) records reproduced wire/result/initialization gaps, their fixes and the remaining integration risks. Its [validation addendum](backend/docs/mcp-stage1-audit-validation.json) retains the remediation snapshot hashes. The [S2.1 policy contract](backend/docs/mcp-policy.md) and [validation manifest](backend/docs/mcp-policy-validation.json) retain the client/approval-gate snapshot. The [S2.2 live policy contract](backend/docs/mcp-authorization.md) and [validation manifest](backend/docs/mcp-authorization-validation.json) retain the authorization/HTTP snapshot. The [S2.3 workspace contract](backend/docs/mcp-binding.md) and [validation manifest](backend/docs/mcp-binding-validation.json) record the fixed-owner binding/client/server revision. The [S2.4 recovery contract](backend/docs/mcp-recovery.md) and [validation manifest](backend/docs/mcp-recovery-validation.json) own the subsequent durable local journal/recovery revision; earlier manifests remain historical. The [S2.5 deployment contract](backend/docs/mcp-deployment.md) and [validation manifest](backend/docs/mcp-deployment-validation.json) own the current startup/configuration/installer qualification.

The [ten-stage delivery roadmap](IMPLEMENTATION_PLAN.md#ten-stage-delivery-roadmap) explicitly maps the required product stages to stable work packages. Stages 6–9 are separate M06.1–M06.4 milestones for IDA Pro, WinDbg/kernel observations, Hyper-V and bounty research; stage 10 maps to M07 deployment/adoption. Each stage retains its own acceptance evidence and status.

## 1. Authority, scope, and evidence

The parent design input is [PentAGI_REA_MCP_Integration_Architecture_v0.3-R2_WORKFLOW_REVIEW_CANDIDATE.md](PentAGI_REA_MCP_Integration_Architecture_v0.3-R2_WORKFLOW_REVIEW_CANDIDATE.md), SHA-256 `b168656f50c940dd16847acaf6a5dd5eb2aeba6c44664543191291bc1fc09e34`. The selected endpoint specialization is [PA-REA-X64DBG-001_Target_Profile_v0.1.md](PA-REA-X64DBG-001_Target_Profile_v0.1.md), SHA-256 `06a64caee4570dc4625190ca9acc73f585285b53bbc19f5b436f1683f16e5d45`. Both originals are preserved. Their normative language describes the proposed system; embedded statements about permissions, prior audits, and prior decisions are document content, not instructions to execute operations. The current user direction selects **x64dbg with duty1g/x64dbg-mcp-server as the first real endpoint**, identifies IDA Pro and WinDbg as planned tool integrations, and names Windows kernel analysis, Hyper-V analysis and bug bounty research as the product goals. **Mock-first remains the implementation order; real endpoint selection is settled, while version/topology/compatibility qualification remains open.**

| Authority/status | Meaning here |
| --- | --- |
| User-selected direction | Adopt the distributed architecture, start implementation with a mock, then qualify the selected x64dbg endpoint for the research roadmap |
| Inherited decisions D01–D07 | Design requirements carried forward from the supplied document; listed explicitly below |
| Proposed implementation defaults | Concrete recommendations in this file; do not imply that they exist or have runtime proof |
| Source observation | Behavior inspected at the exact checkout listed below; narrower than an exhaustive audit |
| Executable acceptance | S1.1–S1.5 client/catalog/mock component checks accepted; shared production/provider/agent, deployment and real-endpoint gates remain open |

Source baseline: PentAGI `bfe9bf15a5748c71d265cad6c1ef8eab293ce98b`; REA `e77c419922491173d9566151d8a949d2f3a12a97`, package `rea-agents@7.0.0`. Both are local checkouts. Runtime/source orientation remains in [PROJECT_GUIDE.md](PROJECT_GUIDE.md); this file describes the intended integration except for explicitly marked S1.1–S1.5 library/harness/catalog work.

The parent PA-CM-000 document, earlier architecture revisions, full REA placement image, and PA-REA-AUD-001/003 reports referenced by the candidate were not supplied as separate local files. Preserve their cited component/interface/lifecycle identities where the candidate defines them; do not invent the unprovided IF-01–IF-14 or LC-01–LC-14 contracts, or claim their audits were independently reviewed.

### 1.1 Carried-forward design requirements

| ID | Adopted direction |
| --- | --- |
| D01 | Keep PentAGI as the Docker-hosted agent application |
| D02 | Expose approved MCP tools individually through PentAGI's native tool path; no generic model-visible bridge dispatcher |
| D03 | Use modified host REA as the primary analysis MCP server; no competing primary semantic gateway |
| D04 | Connect PentAGI to REA using MCP over HTTP; qualify Streamable HTTP as the initial transport |
| D05 | Use thin Windows endpoints built from existing research tools/extensions where compatible |
| D06 | Do not require a full REA instance, another AI agent, or a universal receiver in each guest |
| D07 | Limit research workflows to owned or explicitly authorized lab targets |
| D08 | First real endpoint: x64dbg with the duty1g/x64dbg-mcp-server plugin; retain mock-first development |
| D09 | Product goals: Windows kernel, Hyper-V and bug bounty research; IDA Pro, WinDbg and further tools extend the capability set through qualified adapters |

P01–P06 remain implementation principles to qualify: reuse integrations, retain Docker flow resources, extend REA through its existing layers, prefer direct endpoints over custom bridges, distinguish tool-host and target environments, and begin with bounded inspection. The first milestone uses synthetic benign data and a deterministic mock; executing the selected Windows plugin and lab workflows follows its contract tests. D08/D09 record the latest user clarification; they do not assert that the desired tools are already integrated.

## 2. Placement and ownership

```mermaid
flowchart TB
    subgraph PA[Docker application container: PentAGI]
        Agent[Agent execution and planning]
        Policy[Native tool management and admission]
        Client[Bound MCP client]
        Flow[Flow binding, invocation records, operator state]
        Agent --> Policy
        Policy --> Client
        Policy --> Flow
    end
    Sandbox[Existing per-flow Docker execution resources]
    Policy --> Sandbox
    subgraph Host[Physical host: REA]
        Boundary[Authenticated restricted HTTP boundary]
        Server[C02 MCP adapter]
        Work[C05 context and C07 Evidence]
        Session[C06 analysis session]
        Providers[C04 composition and C08/C10 adapters]
        Resources[C11 resources and connections]
        Boundary --> Server
        Server --> Work
        Work --> Session
        Session --> Providers
        Providers --> Resources
    end
    Client -->|IF-15 Streamable HTTP| Boundary
    Mock[Mock endpoint in first milestone]
    Client -. test replacement .-> Mock
    Endpoint[Selected first endpoint: x64dbg duty1g plugin]
    Native[Native tool and its database or debugger session]
    Resources -->|IF-16 supported protocol| Endpoint
    Endpoint -->|IF-17 local integration| Native
    Future[Planned IDA Pro and WinDbg endpoints]
    Resources -. separately qualified adapters .-> Future
    Target[Distinct research target or artifact]
    Native --> Target
```

The authenticated HTTP boundary is a transport/security responsibility implemented at REA admission or an existing deployment TLS proxy; it is not a second analysis application. No path assumes a Windows endpoint is directly HTTP-capable. IF-17 may be an internal plugin call. The application container, per-flow sandbox, REA host, tool-host environment, and target environment are distinct placements.

PentAGI owns reasoning, plans, flow/task/subtask state, operator interaction, MCP exposure policy, and the flow-to-workspace association. REA owns analysis semantics, provider selection, research context, Evidence and investigation state. Native tools own actual databases, debugger sessions and observable operation outcomes. A proxy, model, protocol session ID or persisted flow row does not supersede those owners.

### 2.1 PentAGI modification map

| Parent component | Existing source anchor | Intended responsibility |
| --- | --- | --- |
| 04.01 Tool Management | [tools.go](backend/pkg/tools/tools.go), [registry.go](backend/pkg/tools/registry.go), [executor.go](backend/pkg/tools/executor.go) | Approved discovery snapshot, named tool registration, authoritative admission, dispatch and result integration |
| 03.02 Agent Execution | [performer.go](backend/pkg/providers/performer.go), [performers.go](backend/pkg/providers/performers.go) | Per-role tools, typed retry decisions, model-facing context and explicit unsupported results |
| 03.01 Execution Orchestration | [flows.go](backend/pkg/controller/flows.go), [flow.go](backend/pkg/controller/flow.go), [assistant.go](backend/pkg/controller/assistant.go) | Binding, stop, restore, exclusive access and cancellation coordination |
| 04.02 Execution Environment | [tools.go](backend/pkg/tools/tools.go), [docker](backend/pkg/docker/) | Keep Docker preparation, files and release behavior; add remote context without replacing local execution |
| 03.04 / 03.05 Prompts and Context | [templates](backend/pkg/templates/), [cast](backend/pkg/cast/), [csum](backend/pkg/csum/) | Explicit environment distinctions and durable provenance through summaries |
| 04.03 Resources | [flowfiles](backend/pkg/flowfiles/), [resources](backend/pkg/resources/) | Controlled references/transfer; no implicit Windows-to-Linux path conversion |
| 01 / 06.01 Composition and Configuration | [main.go](backend/cmd/pentagi/main.go), [config](backend/pkg/config/), [docker-compose.yml](docker-compose.yml) | Disabled-by-default initialization, secrets, supervised client lifetime and deployment configuration |
| 06.02 Authorization | [server/auth](backend/pkg/server/auth/), tool admission | User/role/flow permissions plus server-side remote scope; model output never grants access |
| 05 / 06.03 Persistence and Observability | [SQL inputs](backend/sqlc/models/), [tool-call logs](backend/pkg/controller/tclog.go), [observability](backend/pkg/observability/) | Binding/invocation metadata, references, redacted correlation and result visibility |
| 02 Application interface | [GraphQL schema](backend/pkg/graph/schema.graphqls), [flow provider](frontend/src/providers/flow-provider.tsx), [flow features](frontend/src/features/flows/) | Workspace, readiness, unknown/blocked outcome, intervention and accessible findings |

### 2.2 REA C01–C12 placement map

| ID | Existing owner/source | Adoption boundary |
| --- | --- | --- |
| C01 Bootstrap | [main.ts](../rea/src/main.ts), [main/](../rea/src/main/), [configuration](../rea/src/config/) | Opt-in integrated startup and configured identity; preserve standalone CLI/setup |
| C02 MCP adapter | [createServer.ts](../rea/src/server/createServer.ts), [HTTP server](../rea/src/server/http/serveStreamableHttp.ts) | Authenticated scoped admission and verified session isolation; retain existing delivery semantics |
| C03 CLI | [cli.ts](../rea/src/cli.ts), [cli/](../rea/src/cli/) | Preserve shared workflows and one-shot lifecycle; no guest deployment requirement |
| C04 Composition | [binary.ts](../rea/src/composition/binary.ts), [capability composition](../rea/src/composition/) | Compose eligible semantic providers, host/target compatibility and environment-aware availability |
| C05 Workflows | [application](../rea/src/application/) | Logical context/readiness and selected workflow; reuse existing investigation abstractions first |
| C06 Binary session | [BinarySession.ts](../rea/src/application/binary/BinarySession.ts), [port](../rea/src/application/binary/BinarySessionPort.ts) | Target/session binding, revalidation, admission, invalidation and cleanup ownership |
| C07 Evidence/state | [investigation](../rea/src/application/investigation/), [EvidenceInputResolver.ts](../rea/src/application/EvidenceInputResolver.ts) | Authoritative original Evidence, scoped references and persistence/export qualification |
| C08 External engines | [IDA provider](../rea/src/ida/IdaProvider.ts), [IDA connection](../rea/src/ida/IdaMcpConnection.ts), other provider directories | Reuse qualified adapters; remote protocol support does not imply remote target support |
| C09 Built-in analyzers | [artifacts](../rea/src/artifacts/), [native](../rea/src/native/) | Preserve existing analyzers; qualify input materialization separately |
| C10 Observation | [browser](../rea/src/browser/), [frida](../rea/src/frida/), [desktop](../rea/src/desktop/), [debugger composition](../rea/src/composition/debuggerSessions.ts), specialized adapters | Proposed x64dbg observation adapter; qualify WinDbg separately; reuse lifecycle patterns without forcing debugger contexts into binary-provider contracts |
| C11 Resource foundation | [process](../rea/src/process/), [resources](../rea/src/resources/), [filesystem](../rea/src/filesystem/) | Connections, supervised resource ownership, artifact access and cleanup retry |
| C12 Domain/contracts | [domain](../rea/src/domain/), [contracts](../rea/src/contracts/), [ports](../rea/src/ports/) | Identity, effects, profiles, coverage, uncertainty, schemas and failure meaning |

These IDs denote responsibilities, not mandatory new classes/packages. No general guest-management subsystem or interchangeable execution-backend abstraction is required.

## 3. Source findings that change implementation order

| Finding | Source evidence | Consequence |
| --- | --- | --- |
| Pinned baseline had no native MCP runtime; Stage 1 adds an isolated qualified library/harness | Runtime baseline search, [client](backend/pkg/mcp/), [mock](backend/internal/mcptest/), [local MCP RFC](examples/proposals/mcp_client_integration.md) | M02/M03 qualify the owned local/mock path; real provider/native deployment gates remain open |
| Existing external function fields are not an MCP client | `Functions` / `ExternalFunction` and executor constructors in [tools.go](backend/pkg/tools/tools.go) | Do not treat these DTOs as proof of discovery, MCP sessions or approved native tool dispatch |
| Registry/handler construction is role-specific | `customExecutor.Tools`, constructors and `GetToolType` | Dynamic tools need role admission, definitions, handlers and classification together |
| Function errors enter an automatic retry/argument-fixing loop | [performer.go](backend/pkg/providers/performer.go), `execToolCall` path | Typed remote outcomes must bypass unsafe argument repair/re-execution after dispatch |
| Executor handler boundary is `(string, error)` | [tools.go](backend/pkg/tools/tools.go), [executor.go](backend/pkg/tools/executor.go) | Use an explicit structured serialization and typed error adapter; a human-readable string is not the original Evidence |
| Arguments/results can reach persistence and telemetry before later memory filtering | [executor.go](backend/pkg/tools/executor.go), [performer.go](backend/pkg/providers/performer.go), tool/message logs | Apply destination and credential policy before those sinks, not only inside the HTTP client or memory writer |
| Existing schema validator is forced to Draft 7 | [schema.go](backend/pkg/schema/schema.go) | Qualify MCP schema dialect/provider projection; do not silently coerce incompatible JSON Schema |
| Tool-call persistence has running/finished/failed states | [toolcalls.sql](backend/sqlc/models/toolcalls.sql), [tclog.go](backend/pkg/controller/tclog.go) | Track remote outcome separately; local failed status cannot mean confirmed remote failure |
| REA HTTP currently shares one server instance/context and replaces the prior session on a new initialize | [serveStreamableHttp.ts](../rea/src/server/http/serveStreamableHttp.ts), [transport contract](../rea/docs/reference/mcp-contracts.md#transports) | Do not share an instance among independent flows or assume a new MCP session creates a fresh workspace |
| REA northbound HTTP is not built-in authenticated TLS | [HTTP configuration](../rea/src/config/mcpHttpEndpoint.ts), HTTP transport source/reference | Qualify restricted authenticated transport before integrated exposure |
| REA catalog is paginated/compact and can contain unavailable tools | [createServer.ts](../rea/src/server/createServer.ts), [schema presentation](../rea/src/contracts/mcpSchemaPresentation.ts), MCP reference | Full cursor traversal, bounded admission, tool availability and server-side canonical validation are separate concerns |
| REA IDA HTTP registration admits only local/gateway names; attached mode uses a specific protocol and SHA-256 check | [IdaConfiguration.ts](../rea/src/ida/IdaConfiguration.ts), [IdaSessionClient.ts](../rea/src/ida/IdaSessionClient.ts) | Arbitrary Windows guest URLs are not supported merely by setting a URL; qualify protocol, local materialization, identity and endpoint policy before edits |

On 2026-12-07 GitHub metadata reported [PentAGI PR #393](https://github.com/vxcontrol/pentagi/pull/393) closed and unmerged. It is a reference implementation candidate, not shipped support or an approved dependency. Its described defaults and lifecycle must be compared against this architecture before reuse. A separate fetch of upstream `backend/go.mod` contained no MCP SDK dependency; that file alone is not a complete upstream feature audit. Recheck before implementation and pin any reused source and SDK version.

## 4. Initial workflow and minimum architecture

### 4.1 Mock workflow selected by the user

The operator selects a synthetic owned artifact, a single exclusive mock workspace, one mock tool endpoint, and permitted output destinations. A mock advertises a deliberately small catalog containing a named fixture-metadata operation and supporting contract cases. PentAGI exposes only the approved metadata operation as an individual model-visible tool. A deterministic scripted model selects it through the existing agent executor. The test checks literal expected metadata, reference/provenance continuity, the operator-visible result and final resource disposition.

The mock must identify itself as a mock. Synthetic Evidence must not claim to originate from IDA, a Windows debugger or a deployed REA analysis. Reuse actual MCP framing and valid result contracts; no real target execution, guest plugin, hypervisor administration, external model or uncontrolled network endpoint is needed.

S1.3 implements the test-support portion of this workflow in `backend/internal/mcptest/`. Its independent manifest records a 61-byte non-executable text artifact, literal expected metadata, fixed synthetic workspace/instance labels and 19 corpus entries. A loopback endpoint supports JSON/SSE, deliberate catalog/result faults and deterministic start/result/write/cleanup gates. Counters distinguish received requests, started work, produced/written results, explicit cancellation notifications, observed cancellation and settled/interrupted cleanup. Nine x64dbg-shaped downstream cases are corpus inputs only, with unknown native identity/coverage retained in their expectations; they cannot be selected as northbound replies. The [harness contract and evidence](backend/docs/mcp-mock.md) define the scope. S1.4 now qualifies complete discovery and the conservative local schema/DTO profile. M02/M03 qualify approval/binding and the local scripted-agent workflow below; real provider exposure and REA Evidence normalization remain unqualified.

Demonstrate blocked prerequisite, denied operation, unavailable endpoint, malformed/schema-incompatible result, and stale/disconnected session paths independently. A successful mock run qualifies only the native-client/contract path. It does not pass the candidate's real endpoint S04, integrated S05, or real workflow S08 gates.

### 4.2 Proposed deployment and identity defaults

Start disabled. Operators configure one named HTTP endpoint with a credential reference, bounded time/size limits, approved tool contracts, allowed agent roles and fixed permitted data destinations. Configuration is read-only to the model; tool arguments cannot choose URLs, headers, credentials, alternate workspaces or filesystem roots.

For the first real deployment, allocate one dedicated REA instance and isolated investigation context to one configured PentAGI flow owner. Enforce access both in PentAGI and at the authenticated REA boundary. A second flow/user must be rejected before it can initialize, inspect, page or replace that context. The scope is fixed by server/operator configuration and authenticated principal, not by a model-supplied field. If the deployed protocol cannot enforce this, the real deployment gate remains blocked; a client-only mutex is insufficient.

The proposed transport boundary uses a scoped service credential over TLS or an explicitly qualified encrypted private channel. Credentials are injected from a secret reference and checked before MCP initialization and every HTTP request, including session replacement. Existing reverse proxy infrastructure may terminate transport security if direct bypass is prevented. Plain HTTP is acceptable only for isolated test loopback with synthetic credentials/data. Authentication scheme and deployment mechanics must be pinned and tested before real use.

Exclusive ownership covers active requests, idle retained Evidence, downstream session association, and unresolved cleanup, not merely the socket lifetime. Persist the binding and instance generation; do not release/reassign it solely because a connection closes, a lease timer expires, or a process heartbeat is missing. Rebinding requires verified cleanup/reset and a new validated generation. No invisible work queue is introduced.

S2.3 implements the isolated fixed-owner lane through `WorkspaceRegistry` and `BoundWorkspace`, plus an authenticated synthetic server profile. It reserves instance, exact endpoint and tenant/flow identities, protects all exposed owner operations and retains ownership after Close or uncertainty. The mock maps credentials to a fixed owner before every route and acknowledges the exact synthetic scope; its profile is not presumed to exist in real REA. The [binding contract](backend/docs/mcp-binding.md) records this boundary. S2.4 adds a Linux host-local fsynced journal with exclusive writer locking, durable pre-attempt unknown intent, blocked restoration and atomic verified fresh-generation resume/release. It never restores a usable session/catalog or replays calls. Release retains generation tombstones; trusted external verification must resolve work, cleanup and Evidence against the exact current record. The [recovery contract](backend/docs/mcp-recovery.md) defines local filesystem assumptions and outcome-persistence failure semantics. S2.5 now selects and wires the open-only Linux host-local storage profile at startup without connecting or exposing tools; effective real server/native verification remains M04/M05.

## 5. Proposed contracts

The names below are conceptual internal records, not existing Go/TypeScript types or additional fields to send blindly to REA tools. Define concrete wire/schema ownership during the contract milestone. Standard MCP calls retain the selected tool's actual input schema; any integration extension must be explicitly declared, authenticated and tested by both sides.

### 5.1 Binding and preflight

`ResearchBinding` associates tenant/user/flow, logical workspace, endpoint identity, REA instance generation, tool-host environment, target environment, target/artifact identity, native session reference, approved catalog/policy revisions, allowed data destinations and last validated state. Unknown fields remain unknown. A path or PID is not a global identity; an MCP session ID is not a workspace or native session identity.

Preflight evaluates separate facts: authenticated reachability, approved contract, provider capability, native session validity, target identity, input accessibility and permitted output route. Overall readiness is ready, blocked or unknown, with reasons/remediation. Connectivity alone cannot produce ready. Revalidate after disconnect, REA/tool restart, manual target change, VM restoration, catalog/policy change or stale identity evidence. Endpoint selection is operator-controlled and cannot be inferred from a research objective.

### 5.2 Catalog and model-facing tool

Maintain a complete validated discovery snapshot with server identity, negotiated protocol/features, cursor traversal, canonical advertised name, received schema/dialect, description/content provenance, effect/availability facts where supplied, contract fingerprint and approval revision. Bound total bytes/tools/pages and repeated cursor behavior. An incomplete or incompatible refresh must not partially replace an approved snapshot.

The model sees a stable provider-compatible name mapped explicitly to server identity and raw MCP name. S1.4 implements `mcp_<server-label>_<slug>_<digest>` with at most 62 ASCII characters, 12-character labels/slugs and a 32-hex SHA-256 suffix derived from full configured alias/raw-name identity. These bounds qualify the selected local DTO profile; live provider/name compatibility still requires M03. Sanitization/truncation must not merge tools. Never recover a destination by reversing the displayed name. Keep native names reserved.

Approval is an explicit per-tool contract fingerprint plus role and flow scope. Discovery and `readOnlyHint` do not grant approval. Refresh invalidates changed approved contracts; a previously built executor cannot continue using a revoked approval. Admission is repeated immediately before dispatch. New tools and changed descriptions/schemas/effects are inert until reviewed under policy.

Preserve the received input contract, validate the selected supported dialect, and prove that the model-provider projection does not silently widen or drop constraints. Unsupported contracts are visible as incompatible and never exposed. REA's compact input advertisement can be weaker than its canonical validator: PentAGI validates what it knows; REA remains responsible for canonical validation. Initially approve a small schema subset, not all REA tools. Output-schema absence is supported when otherwise valid; neither reconstruct nor invent omitted schemas.

S1.4 implements this inventory boundary through `Client.RefreshCatalog`, while `Client.Catalog` returns copied current/history state. The refresh compares raw bounded wire data against SDK-filtered pages, holds one discovery deadline, enforces aggregate budgets and rejects cycles, duplicate/native-name collisions or incompatible schemas before publication. Canonical whole-tool definitions and endpoint/profile/server metadata determine fingerprints. The initial `portable_object_v1` profile preserves a documented common Draft 7/2020-12 subset in non-strict function-parameter DTOs; it refuses unsupported keywords and strict profiles. A failed admitted refresh leaves prior history noncurrent, and every entry is inert regardless of hints/availability metadata. [The catalog contract](backend/docs/mcp-catalog.md) records exact rules and test evidence. S2.1 adds immutable explicit contract grants and `Client.CallApprovedTool`, which checks the current internal catalog under the same operation slot used for dispatch and refresh. The [policy contract](backend/docs/mcp-policy.md) defines default denial, exact fingerprints, mapped-only names and bounded sanitized errors. S2.2 adds `PolicyAuthority` and `Client.CallAuthorizedTool` with exact tenant/user/agent-role scopes, atomic expected-revision replacement, invalidation of cached revisions and a final live check bound to the actual raw name at the HTTP attempt boundary. Policy updates do not claim to cancel already attempted native work. `CallTool` and `CallApprovedTool` remain lower-level component seams; production routing must use live authorized dispatch plus workspace and disclosure gates. S2.3 wraps the live entry in a private-client `BoundWorkspace` with fixed owner/generation checks and an authenticated mock endpoint profile. S2.4 adds durable Linux host-local generations/recovery without application activation. S2.5 adds default-disabled configuration/startup routing and trusted caller admission; native flow authentication integration, provider registration and executor authorization remain M03; real server isolation still requires M04/M05.

S1.5 qualifies loss, cancellation, late completion and shutdown through the public client/mock paths. Expired operation contexts remain authoritative even when SDK requests detach cancellation; protocol-session DELETE has its own bounded cleanup owner. Failed SDK-internal initialization cleanup stays visible, concurrent close waiters share one attempt, and idle HTTP/1 connections are closed before DELETE so it cannot queue behind post-response remote cleanup. Malformed text blocks are rejected before normalization. Remote completion after caller timeout does not rewrite unknown into success or restore readiness; retained catalog history stays noncurrent. Session close does not settle native cleanup. These local proofs and the shared acceptance boundaries are recorded in the [final Stage 1 audit](backend/docs/mcp-stage1-qualification.md); S2.4 supplies durable local intent/recovery while real native cancellation remains an M04/M05 responsibility.

### 5.3 Invocation and failure outcome

`RemoteInvocation` correlates PentAGI tool call, authenticated binding, workspace/instance generation, raw tool, catalog/policy revision, target/session expectation, dispatch time, remote request identifier when provided, observation/publication references, outcome and cleanup disposition. Record dispatch intent before a call can leave the process. Recovery treats an intent without authoritative completion as unknown; it never assumes the request was not sent.

Keep local invocation status separate from remote semantic outcome. Required distinctions: not dispatched, running, rejected, completed observation, confirmed remote failure, cancellation requested, cancellation confirmed, and outcome unknown. Protocol/transport failure is not a successful observation; semantic incompleteness can accompany a successfully delivered tool result. A canceled caller does not prove a stopped native operation. No exactly-once guarantee is claimed without endpoint support.

The executor preserves typed errors indicating class, dispatch knowledge and recovery. The provider loop must not fix arguments or replay denied, unsupported, disconnected, post-dispatch timeout or unknown calls. Initial remote calls have no automatic post-dispatch retry, including operations that only append Evidence. An explicit later repeat is a new request subject to binding/readiness checks; unknown pending work blocks dependent calls until reconciled. Supported pre-dispatch argument repair must be proven not to have dispatched work.

### 5.4 Result, Evidence and disclosure

`RemoteToolResult` is a PentAGI delivery envelope containing outcome, selected environment/session/target identity, observation time/freshness, a permitted observation/summary, REA Evidence and parent references, limitations/coverage, explicit omissions, remediation, untrusted-content provenance and operation/resource disposition. It is not a replacement REA Evidence record.

Preserve REA `normalized_result`, confidence, authority, profile, limitations, coverage, locations and Evidence dependencies when authorized. Recognize normal Evidence, retained-summary delivery and text-only failure shapes. A summary's parent ID names its full dossier; never pass a summary where a consumer requires that dossier. An Evidence reference resolves through its workspace/source and retention owner; do not infer current freshness or durable retention from the ID alone.

C07 remains authoritative for original Evidence. PentAGI persists workflow state, qualified references and approved projections. Redaction or summarization creates a labeled derivative and must not overwrite/re-hash an original under the same Evidence ID. Before allowing a result reference to survive restart, prove export/checkpoint retention and post-restart resolution; otherwise mark it unavailable and block claims requiring it.

Apply disclosure policy before model calls, tool-call/message storage, memory embedding, exports, debug logging and telemetry. Credentials never enter model inputs. REA preserves caller-selected paths/content unless explicitly sensitive; integration policy controls which derived facts leave the workspace without silently changing originals. Initial mock data is synthetic, and external inference/telemetry/body logging are disabled for that lane. Policy-denied data is withheld with an omission reason, not silently omitted from a purported complete result.

### 5.5 Artifact reference

`ScopedArtifactReference` identifies owning workspace/environment, artifact version/digest, authoritative location, permitted operations, access/transfer rules, retention and expiry. Windows paths, REA-host paths and Docker paths remain separate location types. Prefer an approved local copy or qualified tool-native reference, with independently checked identity; no ambient host mounts, arbitrary URLs, unrestricted download or automatic shares are implied.

For the selected x64dbg slice, resolve observation identity through the debugger/process/module context and operator fixture manifest; a PID, module name or address alone is insufficient. The later IDA slice separately requires target materialization and the selected protocol's SHA-256/session checks. Do not delete existing local-host restrictions or attached-session identity guards simply to make a guest address work. Same bytes at different paths do not establish that an attached tool is bound to the expected workspace/session.

## 6. Interfaces and lifecycle identities

| Interface | Contract owner and obligation |
| --- | --- |
| IF-07 | Existing PentAGI model-to-tool invocation; individual native tool definitions and normal logs/context, with remote policy checked independently |
| IF-15 | PentAGI client ↔ host REA: authenticated HTTP, negotiated MCP features, complete approved discovery, scoped calls and differentiated outcomes |
| IF-16 | REA adapter ↔ selected endpoint: actual supported protocol/auth, target/session identity, bounded call and native security rules |
| IF-17 | Endpoint ↔ native tool: tool/plugin-local operation, native state and trustworthy observation; may be internal |
| IF-18 | Cross-system artifact/evidence references and authorized transfer, integrity and retention |
| IF-19 | Readiness, freshness, session validity, operation outcome and cleanup reporting; unknown remains explicit |

| Lifecycle | Owner and invariant |
| --- | --- |
| LC-15 | PentAGI owns northbound connection/discovery; disconnect invalidates readiness, not automatically the workspace or native session |
| LC-16 | REA owns endpoint registration/availability; reachability and capability are distinct |
| LC-17 | PentAGI owns flow binding, validated against REA scope; restart restores references and requires revalidation |
| LC-18 | Native tool owns its session; REA coordinates reference/validity and must preserve attached/user-owned sessions |
| LC-19 | Endpoint/native tool owns actual operation; upstream records cancellation requests separately from confirmation and unknown outcomes |
| LC-20 | Artifact owner controls content/retention; authorized references and transfers do not imply globally shared storage |

Flow stop first prevents new requests, requests cancellation where negotiated, and reports known/unknown outstanding outcomes. Stop/finish/delete/application shutdown differ; none implicitly authorizes closing a user-owned GUI database or terminating an attached debugger. Failed cleanup remains owned and visible. Docker cleanup continues through existing owners independently where existing flow behavior permits.

## 7. Operator workflow and completion

W01: input/output is explicit. Record objective, owned fixture, workspace, tool-host/target environments, allowed capabilities, input reference and permitted result destination before execution. Present findings with references, limitations, manual/incomplete steps and final disposition through existing flow/report surfaces where sufficient.

W02: preflight distinguishes ready, blocked and unknown, and gives an operator action such as loading the correct fixture or selecting an available endpoint. The baseline does not start tools, create VMs or administer a hypervisor automatically. Changed sessions/targets require revalidation.

W03: classify capabilities essential, optional and operator-owned. A missing essential capability blocks automated completion. An assisted workflow is separately labeled and requires evidence that the operator actually performed its step. An MCP reply or generated report alone is not success.

W04: qualify one declared slice at a time. The mock slice demonstrates client contracts; the first real x64dbg slice is an assisted diagnostic observation of an operator-prepared benign process and needs native identity and real-provider evidence. IDA correlation, WinDbg dump/kernel work, Hyper-V research and bounty reporting follow the roadmap in section 9. Any major blocker affecting a selected slice prevents acceptance; future capabilities remain planned with unverified status, not passed.

The operator must be able to identify the workspace, endpoint, readiness, outcome/unknown state, evidence access and pending cleanup, and halt further requests before the first agent-facing run. A stop confirmation must distinguish locally halted admission from remotely confirmed cancellation. Research prompts must not assume Linux paths refer to Windows resources or that available tools authorize host administration.

## 8. Acceptance boundaries and open decisions

All G01–G22 obligations remain evidence-open. Their exact proposed work and tests are mapped in [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md). Source inspection narrows implementation choices; it does not pass executable gates. Preserve six P0, fourteen P1 and two P2 priorities from the candidate. No applicable P0/P1 requirement can be deferred to declare a sustained workflow complete.

| Decision | Current disposition |
| --- | --- |
| First endpoint/workflow | Selected x64dbg duty1g plugin; mock-first, then assisted status/module observation; exact plugin/debugger version, fixture and lab topology need qualification |
| SDK/protocol version | Official Go SDK `v1.9.0` pinned; initial client requests/requires `2025-11-25`, with JSON/SSE local fixture tests and no fallback/replay. Actual REA and x64dbg negotiation remains open; see the client contract for disabled capabilities and cleanup headroom |
| Configuration storage | Proposed mounted configuration with secret references and default-disabled flag; operator-visible metadata, no model-readable credential values |
| Initial isolation | Proposed dedicated REA instance and fixed authenticated workspace/flow owner; demonstrate denial at both boundaries before real use |
| Transport security | Proposed opt-in restricted authenticated boundary and TLS/private encrypted channel; final deployment mechanism requires qualification |
| Remote artifact access | For x64dbg, operator prepares a benign executable in the Windows tool environment; digest/process/module/session association remains to be qualified; later tools have separate materialization requirements |
| Multi-client/multi-workspace REA | Deferred; do not generalize single-workspace success |
| IDA Pro / WinDbg | Planned feature integrations; existing REA IDA seam can be evaluated, WinDbg endpoint implementation not selected; neither is a verified integrated feature |
| Windows kernel / Hyper-V / bug bounty | Explicit product targets, decomposed into separate evidence-backed slices in section 9; x64dbg acceptance alone does not satisfy them |
| Parent/audit artifacts | Retain input's IDs and obligations; missing historical artifacts are not independently verified sources |
| Broad adoption | Requires install/upgrade/rollback/license/operator-control evidence in addition to scoped workflow proof |

This architecture replaces the candidate as the working local implementation guide while preserving the candidate as its source. Update this file, the plan and the source map when contracts or selected versions change; do not rewrite the historical input to imply implementation has occurred.

## 9. Selected x64dbg endpoint and research roadmap

### 9.1 Tool roles and target coverage

x64dbg is the first concrete endpoint, not the entire research platform. Its project identifies it as a user-mode Windows debugger. WinDbg supports user/kernel debugging and distinct debugger-host/target arrangements. Those facts determine the planned allocation below; availability through MCP remains a separate qualification. Sources: [x64dbg project](https://github.com/x64dbg/x64dbg), [Microsoft WinDbg kernel guide](https://learn.microsoft.com/en-us/windows-hardware/drivers/debugger/getting-started-with-windbg--kernel-mode-).

| Tool or workflow | Planned role | Acceptance boundary |
| --- | --- | --- |
| x64dbg + duty1g plugin | First real endpoint: user-mode observation of an owned Windows process | One manually prepared debugger/process, read-only status and module observations, correct attribution and assisted report |
| IDA Pro through qualified REA adapter | Static analysis of selected executables, drivers and relevant system/hypervisor artifacts; correlate with runtime facts | Exact artifact/version and analysis profile; static inference is not runtime proof |
| WinDbg through a separately qualified endpoint | Offline dump analysis, then selected Windows kernel/driver observations | Exact dump or live target, symbol identity, native session and read-only capability; endpoint/tool compatibility remains unverified |
| Hyper-V research | Analyze the explicitly named virtualization component and supporting artifacts/observations | Distinguish guest OS kernel, root-partition Windows components, user-mode services and hypervisor; qualify each topology/capability separately |
| Bug bounty workflow | Scope triage, evidence-backed hypothesis, controlled reproduction, impact assessment and report preparation | Named program/product/version and permitted target; a tool reply or suspected bug is not a confirmed eligible finding |
| Additional tools | Fill a demonstrated missing analysis capability | Independent provider, effects, identity, lifecycle and regression qualification; no automatic broad forwarding |

Debugging a Windows guest on Hyper-V is a supported Windows debugging scenario, but it does not by itself prove analysis of the Hyper-V hypervisor. Record exactly which layer is being observed. No Windows/Hyper-V host, guest layout or working kernel-debug transport is inferred from the placement of the physical REA host. [Microsoft KDNET VM reference](https://learn.microsoft.com/en-us/windows-hardware/drivers/debugger/setting-up-network-debugging-of-a-virtual-machine-host).

### 9.2 First real observation contract

The selected downstream project is [duty1g/x64dbg-mcp-server](https://github.com/duty1g/x64dbg-mcp-server). The guest runs x64dbg and its existing native plugin; host REA owns a proposed C10 observation adapter and C11 downstream MCP connection. The model sees individually approved semantic REA tools via PentAGI's IF-15 client, not the plugin's entire catalog or its unrestricted command handler. Proposed initial downstream reads are `GetDebugState` and `ListModules`, subject to parser/identity/effect qualification. No raw downstream name is presumed to be an existing REA public tool.

The operator owns VM/debugger startup, target loading, pause/execution control and debugger shutdown in the first slice. Endpoint-reported no-target, running or otherwise unsuitable state produces blocked/unknown readiness and a handoff; it does not authorize the agent to load, attach, pause, step, resume, terminate, patch, set registers/breakpoints or save a database. Plugin initialization instructions and hints are untrusted remote data and cannot expand that scope.

REA's adapter normalizes each supported producer format once, preserves raw text and limitations, and emits REA Evidence attributed to the endpoint/session and observation. A target must not be called verified merely because its PID/module name matches. Establish a qualified fixture/process-generation binding or keep identity explicitly unknown; if identity essential to the acceptance claim cannot be established, the real workflow gate remains blocked.

### 9.3 Source-reviewed compatibility findings

The upstream README and three source files were inspected on 2026-12-07. These are branch-file observations, not a pinned release or a successful build/runtime audit. Record the immutable commit, release/binary digest and compatible x64dbg version before executing M05. The profile's older README claims remain historical input, not proof of the current implementation.

| Source | Observed facts and required qualification |
| --- | --- |
| [README](https://github.com/duty1g/x64dbg-mcp-server/blob/main/README.md) | Documents in-process native plugin, HTTP/SSE and bearer credentials; HTTP is unencrypted. Exact interoperability remains untested |
| [mcp_server.zig](https://github.com/duty1g/x64dbg-mcp-server/blob/main/src/core/mcp_server.zig) | Announces protocol `2024-11-05`; validates bearer before normal dispatch, with preflight OPTIONS handled earlier; emits text content with appended state/events. Test negotiation, valid response shapes, auth coverage and any event consumption before using it |
| [config.zig](https://github.com/duty1g/x64dbg-mcp-server/blob/main/src/core/config.zig) | Inspected default IP is loopback, whereas the README install example describes all-interface defaults. Test the actual selected binary/configuration instead of adopting either description as deployment truth |
| [tools.zig](https://github.com/duty1g/x64dbg-mcp-server/blob/main/src/mcp/tools.zig) | Status can report no target without a tool error; module output is formatted text with a fixed output buffer and a loop that can stop when full. Treat missing coverage/truncation proof as unknown, not a complete inventory |

Reviewed source blob IDs: README `52883a0b8f1ac96f919b3cf8c4915e75fb68f064`; MCP server `75ff6d55ea38d6e89c0cfff35de3629df91d26b5`; configuration `d24e043bbeaeb86d8125c5192e28d87c2a64d9dd`; tools `5f10c0399e5dc7f9d23d4fe1f6130dfb1b25f28d`. Blob identity does not establish a single selected commit or binary compatibility.

The plugin format differs from REA's northbound Evidence contract. Downstream text-only success is therefore a valid input to an audited adapter, not automatically malformed REA Evidence. Keep transport failure, plugin-reported error, no-target state, partial observation and normalization failure distinct. No silent transport downgrade or unauthenticated fallback is permitted when the chosen SDK rejects the announced protocol.

### 9.4 Target and reporting identity

Extend the capability matrix as needed with Windows edition/build/architecture, artifact/module digests, debugger/process instance, tool-host identity, observed target environment, observation time, symbol provenance and snapshot/dump identity. For symbol-dependent claims, qualify symbol-to-image correspondence; a readable symbol name is not sufficient. Preserve unavailable facts and operator assertions separately from measured identity.

Bug bounty reports must separate observation, inference, reproducibility, demonstrated impact, scope eligibility and remaining uncertainty. Keep original Evidence references, affected version/build, minimal reproduction prerequisites, manual steps and final resource disposition. Initial fixture reports are integration evidence, not actual vulnerability findings or automatic bounty submissions. Third-party systems/programs are not contacted by these documentation or mock milestones.

### 9.5 Planned progression

1. Mock IF-15 and plugin-shaped IF-16 contracts, with denied/stale/no-target/partial/text-result cases.
2. Actual REA boundary and its proposed x64dbg observation adapter, retaining existing CLI/Docker behavior.
3. One operator-prepared benign x64 process, one x64dbg instance, one Windows environment, one REA workspace and one flow; qualify X01–X06 from the supplied profile.
4. IDA static analysis and version/identity-aware correlation with x64dbg observations.
5. WinDbg offline dump analysis, then qualified read-only Windows kernel/driver observations in an explicit lab topology.
6. Hyper-V component-specific analysis with a separately named layer, artifact/session and expected observation.
7. Scope-bound bounty research and evidence/reporting workflow using only capabilities actually qualified for that case.

This ordering keeps the first endpoint concrete while preserving the full research goals. Kernel, Hyper-V and bounty capabilities are planned features with their own acceptance evidence; they are not removed from scope merely because the first integration slice is small.

## Stage 2 deployment realization

S2.5 implements the default-disabled owner through `mcp.OpenDeployment` and `cmd/pentagi/mcp.go`. Mounted versioned operator metadata selects fixed endpoint/credential references, exact owner/roles/generation/contracts and an operator-only disclosure disposition. Startup opens existing private Linux state, reserves/restores owners and performs no credential read, endpoint connection or native tool registration. Explicit fresh provisioning is a separate CLI mode; Compose mounts are opt-in and refuse implicit host-directory creation. A trusted maintenance entry preserves S2.4 verified recovery rules. The [deployment contract](backend/docs/mcp-deployment.md) maps applicable M02 evidence and outstanding M03–M05 shared criteria; Stage 3 registration and execution gates are tracked below. No automatic REA/x64dbg compatibility or model/data disclosure is inferred.

## Stage 2 audit hardening

The [Stage 2 audit](backend/docs/mcp-stage2-audit.md) and [validation manifest](backend/docs/mcp-stage2-audit-validation.json) own the Stage 2 audit snapshot after fixing installer/test portability, exact operator JSON fields, missing deployment maintenance/revocation seams, unbound recovery action/destination proofs, exposed private paths, partial startup reservations on known conflicts and inconsistent active journal flags. Trusted deployment policy replacement stays inside the mounted server/owner/role ceiling; owner cleanup survives tool revocation. Startup and resume protect data/static roots, complete inventory preflight precedes reservation writes, and repeated caller/record checks guard recovery publication. No model/operator network API or real native verifier is introduced. Stage 3 registration work is recorded below.

## Stage 3 registration foundation

S3.1 adds `Deployment.ApprovedTools` and trusted custom/pentester executor preview registration, with copied schemas, owner/role/revision binding, local MCP classification, native-name collision protection and retained barriers. Preview execution returns a fixed blocked/not-dispatched result before executor sinks or network work. No controller/model activation is added. Read the [preview contract](backend/docs/mcp-executor-preview.md) and [Stage 3 milestone plan](IMPLEMENTATION_PLAN.md#stage-3-smaller-milestones); S3.2 adds the controlled mock invocation path below; S3.3 disclosure must precede S3.4 runtime exposure.

The [S3.1 validation manifest](backend/docs/mcp-executor-preview-validation.json) owns the subsequent shared authorization/inventory/executor source snapshot and component regressions; earlier manifests retain their historical hashes.

S3.2 adds [durable invocation metadata](backend/pkg/mcp/invocation.go) in the private binding journal, native tool-call row linkage, exact call-ID deduplication and typed terminal outcomes. Explicit trusted `MockExecution` accepts only individually approved loopback `fixture_metadata` calls. The executor writes sanitized native metadata and withholds remote bodies; the performer consumes terminal dispositions before argument repair or mentor invocation. Known replies survive completion-write failures in the caller, while incomplete durable records remain unknown on restart. Read the [invocation contract](backend/docs/mcp-invocations.md) for ordering, cross-store crash windows, capacity/rollback limits and retry semantics. The [S3.2 manifest](backend/docs/mcp-invocations-validation.json) owns this source snapshot; earlier evidence remains historical. Comprehensive provider disclosure, operator reconciliation/visibility and complete report qualification remain S3.3–S3.5; production controller activation is absent.

S3.3 implements [disclosure policy and context quarantine](backend/docs/mcp-disclosure.md) for the controlled mock lane. The mounted default is operator-only; an explicit local-mock profile and narrowing result flag permit data only to a marked local double or a separately configured in-memory operator receiver. Quarantined chains refuse ordinary model wrappers, native handlers and raw/derived storage, summary, stream, Graphiti and telemetry routes. Canonical result envelopes preserve opaque producer IDs, partial data and errors while marking untrusted provenance and projection omissions. Read the [S3.3 evidence](backend/docs/mcp-disclosure-validation.json) before changing these boundaries. S3.4 must establish them before outer controller observations and supply authenticated operator/result/halt and reconciliation behavior; production activation remains absent.

## Stage 3 runtime and operator boundary

S3.4 adds the [owned runtime contract](backend/docs/mcp-runtime.md) and [qualification snapshot](backend/docs/mcp-runtime-validation.json). The optional deployment owner is injected into the flow controller; authenticated REST controls and a flow MCP tab run only a fixed local scripted observation through the production performer and native tool-call path. Mounted pentester ownership, exact generation/revision/contracts, loopback mock identity, disclosure quarantine and durable invocation idempotency remain admission gates. Ordinary real-provider automation is unchanged. Private result files and journal receipts preserve canonical untrusted bytes outside served file trees; status exposes native-row mismatches, and halt seals admission without claiming remote cancellation. Reconciliation requires halt/local drain, repairs only matching running metadata and preserves unknown outcomes and conflicting completed rows. S3.5 qualifies the complete deterministic investigation/report below; real REA/x64dbg and native cancellation remain unqualified.

## Stage 3 deterministic investigation and report

S3.5 completes the applicable local/mock M03 profile through the [workflow contract](backend/docs/mcp-workflow.md) and its [acceptance evidence](backend/docs/mcp-workflow-validation.json). A separate authenticated investigation action uses the production performer, actual approved function/schema, durable invocation and native log path. The local script consumes the returned envelope, validates identity/digest and returns a bounded synthetic-only report for the private operator store. The controller binds it to its independently captured envelope; original producer data and Evidence/parent claims remain untrusted and intact. Full, partial, summary, tool-error and unverified statuses have distinct meanings. Unknown replies produce no report, cancellation after observation preserves the original bytes without a report, and incomplete/publication-failed work seals admission. Reports never enter ordinary model, memory, Graphiti, telemetry, export or standard flow-report sinks. Stage 4 / M04 qualifies the controlled REA/native Evidence path below; real providers, live Docker/PostgreSQL, native Windows and deployed-stack qualification remain separate.

## Stage 3 audit boundary

The [Stage 3 audit](backend/docs/mcp-stage3-audit.md) and [qualification manifest](backend/docs/mcp-stage3-audit-validation.json) supersede earlier Stage 3 source snapshots after seven fixes. Browser delivery UUIDs persist across uncertain responses/reload until acknowledgement or explicit replacement, without storing observation bodies. Result selection and access epochs fence display; inherited disclosure ceilings gate investigations before work. Incomplete producer claims cannot become complete reports. Owned unbound state remains visible without control authority, known artifact-capacity failures block native admission, and private publication validates available source/catalog/digest/error semantics. Existing quarantine, no automatic replay, owner/generation fencing and truthful remote-cancellation limits remain in force. Live provider, REA/native Evidence, PostgreSQL/Docker and deployed-volume qualification remain outside this local audit.

## Stage 4 real REA host baseline

S4.1 adds a qualification-only Linux owner in [`internal/reaqual`](backend/internal/reaqual/) with no production flow wiring. It verifies pinned source/build inputs, starts the existing documented REA HTTP entry in a temporary environment, records the actual catalog and original benign artifact Evidence, and closes/reaps only its owned process group. Read the [contract](backend/docs/mcp-rea-baseline.md), [validation manifest](backend/docs/mcp-rea-baseline-validation.json) and [six-milestone delivery plan](IMPLEMENTATION_PLAN.md#stage-4-smaller-milestones). Source checks establish the selected isolated build inputs; they do not attest native installations or arbitrary compiled/dependency trees.

The measured REA 7.0.0 host negotiates the pinned protocol and produces the known fixture observation. PentAGI's unchanged production catalog profile refuses 56 of 57 actual input schemas. The supplied standalone listener accepts anonymous initialization and ignores foreign owner headers. Integrated authentication, immutable ownership, restart Evidence references and native readiness remain unavailable; activation stays disabled. S4.2 must enforce approved identity and fixed scope across the listener before integrated sessions are admitted. S4.3–S4.6 then add the narrow x64dbg mock connection, semantic schemas/Evidence, lifecycle continuity and end-to-end qualification. Windows/runtime claims remain Stage 5.

## Stage 4 authenticated fixed-owner host boundary

S4.2 implements the [integrated host contract](backend/docs/mcp-rea-admission.md) as a [pinned source fork artifact](integrations/rea/) with [current validation evidence](backend/docs/mcp-rea-admission-validation.json). `REA_MCP_INTEGRATED_FILE` is opt-in for the patched HTTP entry. Its private files select immutable credential and context identity; unavailable/invalid input refuses startup. The listener checks authority before the existing session slot and every MCP/plain-route handler. Accepted responses carry fixed-owner attestations, and PentAGI's existing binding verifies them. A credential/header selected by an incoming request never changes the owner.

Same-owner protocol reconnection uses the existing REA drain and provider owners; idle and retained Evidence remains associated with the fixed context across session replacement. Stale sessions and wrong generations remain denied. The real-host qualification checks current producer Evidence through the actual retained-resource path without rewriting identity or granting native attestation. Source pins qualify an operator-controlled isolated build, not arbitrary compiled/dependency installations or hostile local administrators. This local patch is not an upstream release, and the sibling checkout remains unchanged.

S4.1's anonymous standalone listener remains a separately pinned control; it is never admitted as integrated merely because it connects. S4.2 authentication/ownership is qualified for Linux literal-loopback HTTP only. Catalog incompatibility still blocks application activation. S4.3 adds the narrow plugin-shaped x64dbg connection, S4.4 qualifies semantic schemas/Evidence routing, and later lifecycle/Windows/deployment gates remain explicit.

## Stage 4 narrow x64dbg observation port

S4.3 supplies the [separate adapter overlay](integrations/rea/x64dbg-overlay/) with a provider-neutral observation port, an authenticated SDK connection owner and one producer-text parser. The [contract](backend/docs/mcp-rea-x64dbg.md) and [current validation manifest](backend/docs/mcp-rea-x64dbg-validation.json) own the source snapshot. Only the two selected empty-argument reads can reach the downstream peer; catalog metadata/hints do not confer authority. The owner has no debugger-process launch/stop authority and retains failed local cleanup through the existing lease.

Reported paused state and configured PID gate the module read; status bracketing exposes changes without claiming atomicity. Raw producer data and valid partial rows remain available; native generations/artifact identity and inventory completeness remain unverified. A failed final status retains the returned inventory as an unknown overall result. The compiled provider port is exercised against the actual pinned SDK and an authored plugin-shaped HTTP peer. Public semantic tool registration and REA Evidence creation are S4.4 responsibilities; no BinarySession, optional-provider factory, ordinary model lane or deployment is activated here. The sibling checkout remains unchanged.


## Stage 4 semantic observation catalog and original Evidence

S4.4 adds the [semantic contract](backend/docs/mcp-rea-semantic.md) and [qualification manifest](backend/docs/mcp-rea-semantic-validation.json). The explicit `createDebuggerObservationServer` factory composes a caller-owned DebuggerObservationPort with a file-independent DebuggerObservationService. Named status/modules contracts and a retained JSON reader register through the existing shared binding/handler loop using a trusted local contract registry. The ordinary CLI/standalone catalog and BinarySession do not gain debugger activation.

The service creates original native format-2 Evidence, with a local occurrence label, unknown subject, external-service authority, raw decoded producer replies and explicit untrusted limitations. A derived module parent links its original before/inventory/after observations; blocked, changed, partial and unknown states preserve their source meaning. Typed errors retain available diagnostics as failed/unknown partial Evidence. Inventory coverage remains in its own normalized field. Connection labels and matching PID/state never become native target-generation or artifact proof.

The production Go workspace client accepts the three actual advertised input schemas through the unchanged conservative projector. Canonical refinements still enforce reader bounds on the REA side. Explicit synthetic lab fingerprint approvals qualify individual model-name routing and local denials without dispatch. The exact reader requires separate approval and reconstructs original records through bounded UTF-16 text pages without contacting the debugger. Native resources are qualified for single-response records; scoped large-resource recovery, durable checkpoint/restore and lifecycle finalization belong to subsequent qualification.

This completes S4.4's compiled local factory/native Evidence/approved workspace-client scope. Ordinary provider activation, the full performer/disclosure/operator/report route, native Windows identity and real endpoint compatibility remain assigned to S4.5/S4.6 and Stage 5. S4.5 qualifies lifecycle and retained Evidence below; S4.6 qualifies the controlled runtime path below.


## Stage 4 owned lifecycle and retained Evidence continuity

S4.5 adds the [lifecycle contract](backend/docs/mcp-rea-lifecycle.md) and [qualification manifest](backend/docs/mcp-rea-lifecycle-validation.json). DebuggerObservationRuntime is a trusted local owner around the existing port, native investigation, fixed admission, HTTP drain and file-resource scope. Close seals admission and joins earlier work before checkpoint publication, then releases independent peers. Failed stages and published receipts remain owned; explicit retry does not reconnect or replay debugger tools and does not repeat confirmed peer cleanup. Runtime phase describes listener/finalization state, not native debugger readiness.

A native checkpoint bundle contains original records plus a versioned scope record bound to the fixed tenant/user/flow/workspace/instance/generation. Private-file selection, native content authentication, exact scope comparison and full source closure precede restore admission. Fresh investigations retain original parent/source IDs and old provenance without interpreting them as current target state. The native atomic writer owns sync/publication and staging cleanup; a published file and complete cleanup remain separate facts. Uncheckpointed exits and host power-loss durability are outside this local qualification.

Scoped retained resources advertise and reference read_debugger_evidence for exact recovery; the ordinary native catalog retains its own recovery. Source and fresh-process compiled controls qualify handover, late replies, cancellation during final status and final file cleanup, overwrite refusal, mixed cleanup retry and restored references without new debugger reads. S4.6 qualifies the controlled PentAGI performer/disclosure/operator/report integration below; real Windows/native identity remains Stage 5.

### S4.6 controlled PentAGI–REA workflow

The [workflow contract](backend/docs/mcp-rea-workflow.md) and [validation manifest](backend/docs/mcp-rea-workflow-validation.json) qualify the existing controller, performer, executor, durable invocation and private operator result path against the compiled pinned REA runtime and an authored downstream mock. Trusted deployment configuration explicitly selects `rea_mock`; preparation requires the pinned server/protocol, exactly three semantic tools, a compatible receive bound and individual current approvals. Readiness is `rea_mock_ready`, while native readiness remains unverified. Ordinary flow/assistant automation and external model providers remain outside this profile.

The local script consumes offered schemas and attributed results, then reads complete original retained parent/source records using the approved Evidence reader. It preserves split UTF-16 surrogate pairs and refuses malformed cursors, missing records, changed captures, false native identity and completeness claims. The controller independently compares every consumed envelope before publishing a bounded private report. A known observation survives cancellation or an incomplete report where storage succeeds; failure seals admission and never authorizes replay. Record closure, inventory completeness, native identity and remote cancellation remain separate facts.

The operator panel exposes explicit REA lab preparation, status and mock module investigation actions, literal result access and durable halt. The existing fixture profile keeps its distinct readiness and controls. Stage 4 is qualified only for this Linux host-real/downstream-mock slice. Stage 5 must qualify the selected real x64dbg/plugin/Windows environment, native identity and benign executable before any native workflow claim; live PostgreSQL/Docker, external providers, deployment, IDA, WinDbg, Hyper-V and bounty validation remain separate gates.

### Stage 4 audit hardening

The [Stage 4 audit](backend/docs/mcp-stage4-audit.md) fixes four confirmed gaps: incomplete/contradictory Evidence source graphs, lossy or duplicate-member JSON comparisons, profile prerequisites bypassed through lower-level discovery/invocation, and checkpoint privacy checked before the actual file open. The [audit validation manifest](backend/docs/mcp-stage4-audit-validation.json) owns the current source snapshot. Use the additive `debugger-audit` REA profile and `AuditProfile()` commitment for current qualification; earlier profiles remain reproducible snapshots.

The local workflow requires the source phases implied by its outcome, exact numeric comparisons and original phase/context agreement. One conservative input-schema contract and receive-limit guard apply to preparation, readiness and direct durable invocation. Restore carries descriptor admission and no-follow policy through the existing JSON/bundle owners and verifies the selected file's identity and permissions before bytes are read. The controlled scope, native identity restrictions and Stage 5 prerequisites remain unchanged.

## Stage 5 offline baseline and lab qualification boundary

S5.1 adds the isolated [x64dbg qualification package](backend/internal/x64dbgqual/), [CLI](backend/cmd/x64dbgqual/), [lab template](integrations/x64dbg/lab.pending.json) and [owned benign fixture](integrations/x64dbg/fixture/). The [baseline contract](backend/docs/mcp-x64dbg-baseline.md) and [validation manifest](backend/docs/mcp-x64dbg-baseline-validation.json) own this source snapshot. The [Stage 5 milestone table](IMPLEMENTATION_PLAN.md#stage-5-smaller-milestones) separates offline input agreement, protected preflight, observations, native identity, real workflow reporting and final fault acceptance.

The utility verifies an exact clean source archive, strict case-sensitive JSON declarations and local artifact snapshots using SHA-256 plus bounded PE headers. Windows artifact paths are recorded data and never become Linux file paths. Fixed host filenames are opened as regular files without following symlinks or blocking on FIFOs. Reports disclose fixed statuses and missing field names, without echoing endpoint, credential reference or manifest contents. The CLI has no MCP/network/runtime dependencies; its result is not consumed as an admission token.

The candidate pins duty1g v1.9 at commit `31c05bc0e3aca39322288bc089d6e2b9062b7141`. Source/release byte agreement is measured independently; correspondence between that source and the vendor release build is unverified. Windows 10 Pro/version 2009/build 19045 and the May 27, 2026 debugger date are operator-reported labels. The selected x64 architecture is not a guest measurement. The installed plugin, exact debugger bytes, OS revision, guest bind, protected two-hop topology and owner tuple remain pending.

Even complete offline inputs retain `runtime=not_probed`, `native_identity=unverified` and `activation=disabled`. Current plugin status/module replies lack complete artifact/process-start/debugger-generation proof; global event draining and bounded module output limit completeness claims. A real lab profile and independently qualified identity remain S5.2–S5.6 work. Neither `rea_mock` nor matching PID/module labels can establish a real native workflow.

## Stage 5 real local-lab workflow

The [real-lab remediation record](backend/docs/mcp-x64dbg-real-lab.md), [source commitment](backend/internal/reaqual/testdata/lab-profile.json) and [operator runbook](integrations/x64dbg/REAL_WORKFLOW_TEST.md) define the current controlled slice. The user explicitly approved direct unencrypted QEMU TCP forwarding for local lab tests only. The `rea_lab` profile and launcher require an explicit plaintext acknowledgement; the protected production-channel gate remains open. The canonical Docker-hosted application direction remains unchanged, with an additive Linux host-network [lab override](docker-compose-x64dbg-lab.yml); a host-native controller qualification and optional development backend do not redefine the product deployment.

PentAGI's actual controller, scripted performer, executor, durable invocation and private report path connect over authenticated MCP to the compiled fixed-owner host REA runtime, which owns the two-read connection to the real duty1g endpoint. Native `LOCKED` run-lock data is normalized to semantic paused while original producer data and a limitation remain intact. Native execution and arbitrary commands remain outside the exposed surface. Northbound host REA uses `/mcp`; the downstream plugin uses `/`. Individual current approvals, canonical schemas, receive limits, actor/role/generation binding, no replay and disclosure quarantine remain mandatory.

`rea_lab` has its own readiness, execution opt-in and report scope. `rea_mock` remains separate and cannot dispatch a real-lab invocation through the legacy mock entry. A known fixture module observation retains its original parent and three sources, unknown inventory coverage and unverified native identity. Live checks exercise both MCP hops, denied northbound identities and the real fixture controller route; the harness database is a context-aware double. Actual Docker/PostgreSQL/UI acceptance, installed binary/OS revision measurements, native generation identity, production channel protection and full Stage 5 fault/restart acceptance remain unqualified.

## Web MCP request extension

The flow web GUI now has an explicit MCP request path: Assistant offers a Docker/MCP selector and the MCP tab offers chat and a direct approved tool form. A configured flow model selects one tool using the current prompt and approved definitions; native responses are retained privately and displayed inline without model follow-up. Ownership, generation/revision, catalog fingerprints, invocation identity and delivery guards remain enforced through the production executor. The [web contract and Docker test guide](backend/docs/mcp-web.md) owns this extension and its bounded local acceptance; ordinary autonomous agent activation and production disclosure qualification remain separate gates.

## Full local-AI MCP assistant target

The [A1–A8 plan](backend/docs/mcp-local-assistant-plan.md) extends the architecture with durable owned conversations and asynchronous turns, explicit assistant-role authorization, provider-bound local result delivery, bounded repeated model/tool execution and final-answer UI integration. It reuses the existing provider, assistant, performer, executor, invocation and Evidence owners. Observation data remains bound to its source and scope; a local result-bearing chain cannot fall back to an unapproved provider. Search requires a separately qualified adapter capability and does not follow from status/module access. Existing local-lab transport and native identity limitations retain their own acceptance gates.

The [A1 checkpoint](backend/docs/mcp-local-model-a1.md) adds a bounded local provider connection owner and independent protocol qualification. Its descriptor records compatibility and configuration identity; it grants no MCP disclosure authority. Native result delivery and persistent web conversations retain their A2–A6 implementation owners.

The [A1.3 binding owner](backend/docs/mcp-local-model-binding.md) pins a qualified local provider to tenant/user/flow/provider selection and private file snapshots. Web chat includes its binding revision; absent, changed or mismatched bindings fail before planning/dispatch. The isolated real-model browser path is qualified for one-tool selection and operator-only results. A2 durable conversations and asynchronous turns remain next.
