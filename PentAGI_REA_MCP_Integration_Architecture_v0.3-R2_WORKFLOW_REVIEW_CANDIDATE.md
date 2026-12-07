# PentAGI–REA Distributed Research Architecture

**Document ID:** PA-REA-001  
**Version:** 0.3-R2 — End-to-end workflow-qualified design / planning review candidate  
**Date:** 2026-12-07  
**Supersedes:** PA-REA-001 v0.3-R1 for planning; historical versions retained  
**Parent architecture:** PA-CM-000 v1.0 — PentAGI Whole-Program Architecture  
**REA architecture reference:** User-supplied C01–C12 whole-program placement model  
**Integration strategy:** B — Native MCP Tool Integration

## 1. Objective, decisions and scope

Adapt PentAGI into a Docker-hosted research agent application for authorized reverse engineering, Windows internals and kernel analysis, and Hyper-V lab research. Reuse existing research tools and their integrations; centralize coordination on the physical host and minimize custom software in Windows guests.

### 1.1 Confirmed user decisions

- D01 — Retain PentAGI as the agent application running in Docker.
- D02 — Use native MCP tool integration: approved MCP tools are individual agent-visible tools within PentAGI's existing tool management, not a generic bridge tool.
- D03 — Use and modify [morluto/rea](https://github.com/morluto/rea) as the primary MCP server on the physical host. No separate competing primary gateway is required.
- D04 — PentAGI communicates with host REA using MCP over HTTP.
- D05 — Keep Windows guests as thin execution endpoints. Reuse existing tool extensions, plugins and MCP integrations for IDA Pro, x64dbg, WinDbg and other selected tools.
- D06 — Avoid unnecessary guest-side implementation and deployment. The guest need not run the complete REA application or another AI agent.
- D07 — Support research work in owned or explicitly authorized lab environments.

### 1.2 Proposed design decisions (for later qualification)

- P01 — Prefer existing tool integrations; adapt their protocols on the host where feasible; implement only missing capabilities.
- P02 — Retain PentAGI's existing Docker-dependent flow resources initially. Adding a remote tool is not equivalent to replacing its native execution environment.
- P03 — Extend REA at its provider, composition and resource boundaries rather than making its MCP adapter a general-purpose command dispatcher.
- P04 — Prefer existing network-capable tool endpoints. Add a lightweight local bridge only if an existing endpoint requires one; do not assume a universal receiver is necessary.
- P05 — Keep research-tool execution environment identity distinct from research-target environment identity.
- P06 — Start with a bounded, read-only, authorized test capability. Broader capabilities require separate qualification.

The exact commits, transports, endpoint configurations, provider contracts, required code edits and session-isolation design remain open. This is a design and planning input, not an implementation specification or evidence of runtime compatibility.

### 1.3 Inherited change from v0.1

The mandatory custom guest receiver is superseded by a thin-endpoint model. A receiver is now a *responsibility* that may already be implemented by a tool's plugin or existing MCP endpoint. A custom bridge is conditional. All PA-CM-000, IF-15–IF-19 and LC-15–LC-20 identifiers retain their conceptual identity; guest-side ownership is refined to the actual tool endpoint/provider. REA C01–C12 IDs are added from the supplied architecture model. Existing security, Docker retention, evidence and verification constraints are preserved.

### 1.4 Revision authority and qualification

This revision incorporates PA-REA-AUD-001 (22 gap records). D01–D07 remain confirmed; P01–P06 and all newly introduced design dispositions remain proposed for review. Normative requirements below constrain the proposed implementation, not permission to perform research operations. The contract is a planning review candidate; source and runtime evidence gates remain open. A responsibility may be fulfilled by existing code, configuration, or operator procedure rather than a new module. Scope remains bounded to authorized research, initially benign read-only fixtures and diagnostic observations. No repository modifications are authorized by this document alone.

## 2. Target architecture and component placement

```mermaid
flowchart TD
    subgraph D[Docker — PentAGI]
        P[03 Agent Application Core]
        T[04.01 Native Tool Management]
        M[Native MCP Client Integration]
        L[04.02 Existing Docker Execution]
        P --> T
        T --> M
        T --> L
    end
    subgraph H[Physical Host — Modified REA]
        R[C02 Main MCP Server]
        A[C05 / C06 / C07 Research Context, Analysis, Sessions and Evidence]
        C[C04 Capability Composition]
        V[C08 / C10 Provider Adapters]
        I[C11 Shared Resource and Connection Infrastructure]
        R --> A
        A --> V
        C -. composition .-> V
        V --> I
    end
    subgraph W[Windows Research Environment]
        IDA[IDA Pro + existing MCP integration]
        X[x64dbg + existing plugin]
        WD[WinDbg + compatible integration]
        B[Optional lightweight bridge]
        O[Local-only tool interface]
        B --> O
    end
    M <-->|IF-15 MCP over HTTP| R
    I <-->|IF-16 supported endpoint interface| IDA
    I <-->|IF-16 supported endpoint interface| X
    I <-->|IF-16 supported endpoint interface| WD
    I <-->|IF-16 authenticated bridge interface| B
```

This is a logical placement model, not a verified import graph or a claim that every tool offers a network-native MCP endpoint. The host-side REA provider owns adaptation; the actual tool and its local execution state remain where the tool runs.

### 2.1 Responsibility allocation

| Region | Responsibilities | Explicit exclusions |
|---|---|---|
| PentAGI agent core | AI reasoning, planning, delegation, task lifecycle, agent context and memory | Tool-specific Windows process management |
| PentAGI native MCP adapter | Discover approved tools, expose schemas, dispatch calls, record normalized results | Direct Windows protocol handling |
| Host REA | Existing analysis workflows, provider selection, capability inventory, remote coordination, investigation and evidence records | Autonomous agent planning; implicit host administration |
| REA downstream adapters | Map REA provider contracts to existing tool integrations; maintain endpoint and session references | Reimplementation of native research engines |
| Windows tool endpoint | Receive approved operations, perform native analysis/observation, report actual results and tool state | Agent reasoning, global orchestration, full REA deployment by default |
| Optional lightweight bridge | Adapt a local-only interface to an approved remote interface; enforce access limits | Research planning, duplicate analysis engines, generic unrestricted remote execution |
| Research target | Artifact, process, kernel or virtualization lab under authorized investigation | Assumed equivalence to the tool-host environment |

### 2.2 MCP terminology and boundaries

PentAGI is the MCP host application containing a client. REA is the primary MCP server from PentAGI's perspective and may also be a downstream MCP client. The physical host is a machine placement, not the MCP host role. The northbound connection is MCP over HTTP (Streamable HTTP preferred subject to compatibility); downstream interfaces may differ by tool.

Keep the PentAGI application container distinct from its per-flow Docker execution containers. Keep the REA host distinct from the Windows research-tool and target environments.

## 3. PentAGI modification boundaries

Preserve PA-CM-000 component IDs and existing responsibilities.

| Region | Disposition | Required outcome |
|---|---|---|
| 04.01 Tool Management | Primary | Native MCP discovery, registration, authorized tool exposure, dispatch and result adaptation |
| 04.02 Execution Environment | Primary design boundary; code changes conditional | Represent remote research context while preserving Docker-dependent resources |
| 03.02 Agent Execution | Supporting | Approved MCP tools in existing model-facing tool sets |
| 03.01 Execution Orchestration | Supporting | Flow context binding, cancellation and restoration coordination |
| 03.04 Prompt System | Supporting | Distinguish local and remote environments; adapt research-domain assumptions |
| 03.05 Context Management | Supporting | Environment/session identity, observation and evidence provenance |
| 04.03 Resource Management | Supporting | Scoped artifact references and controlled transfer |
| 01 Application Composition & Lifecycle | Supporting | Integration initialization, supervision and cleanup |
| 06.01 Configuration | Supporting | REA endpoint, connection and permission configuration |
| 06.02 Security & Authorization | Supporting | Enforce approved operations independently of model output |
| 06.03 Observability | Supporting | Correlate tool invocations, remote outcomes and diagnostics |
| 03.03, 05, 02, 06.04 | Retain initially | Reuse infrastructure; qualify data destinations (03.03), workflow-reference persistence (05.01), and operator visibility (02) |

### 3.1 Tool management target

```text
04.01 Tool Management
    Existing native tool inventory and executor
    Native MCP Integration
        Client connection and capability discovery
        Schema and result adaptation
        Approved tool inventory and exposure policy
        Remote invocation handler
        Error and lifecycle handling
        Audit correlation
```

Source investigation anchors: `backend/pkg/tools/registry.go`, `executor.go`, `tools.go`, `context.go`, `backend/pkg/providers/`, `backend/cmd/pentagi/main.go`. These are previously identified investigation locations, not a mandatory edit list. Check upstream MCP client work before designing a replacement. Preserve the existing agent-facing tool and invocation boundaries.

### 3.2 Execution environment target

The remote environment is initially an additional execution capability, not a replacement for the existing Docker backend. A Windows path or session reference must not be resolved as a local Linux container resource. Defer a general interchangeable execution-backend abstraction until source and runtime evidence establish its necessity.

### 3.3 Native tool contract and agent adaptation (G02, G12, G14)

Reuse qualified upstream MCP integration before writing a new adapter. Verify negotiated protocol/features, catalog pagination, stable collision-free model-facing names, schema compatibility and capability changes. Expose only an approved, bounded catalog; discovery is not approval. Reject unsupported contracts explicitly; do not silently weaken schemas. Treat downstream content as data, not instructions. Distinguish protocol, tool, and semantic failures from successful observations; preserve structured provenance, indicate truncation and reference large authorized artifacts rather than injecting them wholesale. Do not assume optional MCP features are implemented.

PentAGI 03.02/03.04/03.05 must preserve the existing orchestration infrastructure while qualifying research-oriented roles, evidence-based completion criteria, explicit local/remote context and manual fallback for unsupported capabilities. Preserve native Docker behavior and independent authorization.

## 4. REA modification boundaries — C01–C12

The following placement follows the user-supplied whole-program architecture. It is a design impact assessment; not every component requires a code change. Existing REA components retain their semantic responsibilities.

| ID / Component | Layer | Impact | Intended change or retention |
|---|---|---|---|
| C01 Bootstrap & Integration | Entry & integration | Supporting | Load approved downstream endpoints and initialize dependencies |
| C02 MCP Adapter | Entry & integration | Preserve transport where compatible; isolation qualification mandatory | Reuse northbound interface; enforce authenticated scope and qualify single-client/shared-state constraints before integrated use |
| C03 CLI Adapter | Entry & integration | Preserve | Retain existing CLI; optional environment selection only if justified |
| C04 Capability & Dependency Composition | Composition | Primary | Compose existing and remote providers; track environment-specific availability |
| C05 Investigation & Analysis Workflows | Application | Supporting | Reuse workflows; establish research context and workspace-aware target resolution |
| C06 Binary Session | Application | Critical qualification | Bind logical analysis sessions to actual tool sessions; track validity and resource ownership |
| C07 Evidence & Investigation State | Application | Important | Preserve evidence semantics; coordinate workspace evidence, provenance and retention |
| C08 External Engine Adapters | Analysis implementation | Primary | Reuse existing IDA integration; add compatible remote adapters only for missing capabilities |
| C09 Built-in Artifact Analyzers | Analysis implementation | Preserve | Retain existing analyzers; qualify remote artifact access separately |
| C10 Runtime & Environment Observation | Analysis implementation | Primary where needed | Integrate compatible additional debugger/observation capabilities |
| C11 Host Resource Infrastructure | Shared execution foundation | Primary | Reuse or extend shared connectivity, resource references and lifecycle reporting |
| C12 Domain & Contracts | Shared semantic foundation | Foundational | Extend environment, target, session and artifact identity only as required |

### 4.1 Proposed internal extension placement

```text
REA (C01–C12 baseline preserved)
    Entry & Integration Layer
        C01 Bootstrap & Integration
        C02 MCP Adapter — main server for PentAGI
        C03 CLI Adapter
    Composition Layer
        C04 Capability & Dependency Composition
            Existing provider composition
            Proposed environment-aware availability and endpoint binding
    Application Layer
        C05 Investigation & Analysis Workflows
        C06 Binary Session — logical/actual session association
        C07 Evidence & Investigation State — origin tracking
    Analysis Implementation Layer
        C08 External Engine Adapters
            Existing providers (including IDA integration)
            Additional remote providers only where missing
        C09 Built-in Artifact Analyzers
        C10 Runtime & Environment Observation
            Existing observation providers
            Additional compatible observation providers as needed
    Shared Execution Foundation
        C11 Host Resource Infrastructure
            Existing local resources
            Proposed shared remote connection/resource responsibilities
    Shared Semantic Foundation
        C12 Domain & Contracts
            Existing semantics and schemas
            Proposed environment-aware resource identities
```

The previous broad distributed-REA proposal is narrowed: prioritize provider integration and reuse before altering workflows or introducing a general guest-management subsystem. C06 and C12 changes depend on whether existing session/target contracts already support the needed identities. The environment inventory is a logical responsibility; whether a separate registry is required is open.

### 4.2 Source audit anchors

- `scripts/rea.mjs`, setup and skills — C01.
- `src/server/` — C02; examine current HTTP transport and session behavior.
- `src/cli.ts`, `src/cli/` — C03.
- `src/composition/`, including previously discussed `capabilityDeclarations.ts` and `binary.ts` — C04.
- `src/application/`, `src/application/binary/` — C05–C07 (verify exact ownership).
- `src/ida/IdaProvider.ts` and associated IDA MCP connection abstractions — C08; investigate this existing integration first as a potential reference pattern.
- C09–C11 — locate concrete analyzer, observation and resource implementation boundaries from source.
- `src/domain/`, `src/contracts/` — C12.

These paths derive from the supplied architecture and prior repository discussion; all must be verified at the selected commit. Do not infer that a component ID corresponds one-to-one to a package or class.

### 4.3 Research coordination and provider semantics (G06–G08, G13, G20)

C05 owns logical research context, C07 owns REA evidence/investigation records, C06 coordinates analysis session references, C04 composes eligible providers, C11 supplies resource/connectivity infrastructure, and C12 defines shared identity and result semantics. These are responsibilities within the existing layers, not a mandate for another gateway or evidence database. Verify whether current investigation abstractions suffice before adding workspace types. Prefer existing semantic provider contracts where compatible; qualify distinct observation capabilities without forcing them into binary-analysis interfaces. No unfiltered forwarding of downstream tools. C02 remains the northbound adapter, not a generic command dispatcher. C08/C10 remain responsible for their respective provider adaptations; C11 does not decide investigation goals.

## 5. Thin Windows execution endpoint architecture

### 5.1 Endpoint patterns (selection per tool)

| Pattern | Host-side responsibility | Guest-side responsibility | When applicable |
|---|---|---|---|
| A — Existing network-capable MCP endpoint | REA MCP client/provider adapter | Native tool and existing MCP endpoint | Supported remote MCP transport is available |
| B — Existing plugin or tool-specific interface | REA protocol/provider adapter | Native tool and compatible plugin | Plugin already exposes a suitable remote interface |
| C — Lightweight compatibility bridge | REA provider and bridge client | Native tool, local integration and minimal bridge | Existing tool interface is local-only |

No generic Windows receiver, full REA guest instance or guest-side agent is required by default. The endpoint may consist entirely of an existing plugin. If a custom bridge is needed, constrain it to that integration and preserve its existing security requirements. Local tool computation, analysis databases, tool sessions and any necessary native dependencies still reside where the tool executes.

### 5.2 Candidate integrations to qualify

| Tool | Candidate | Qualification needed |
|---|---|---|
| IDA Pro | [mrexodia/ida-pro-mcp](https://github.com/mrexodia/ida-pro-mcp); existing REA IDA provider | Compatible versions, supported transport, provider semantics, target/session ownership |
| x64dbg | [nblog/x64dbgMCP](https://github.com/nblog/x64dbgMCP), [ouonet/x64dbg-mcp](https://github.com/ouonet/x64dbg-mcp) | Plugin versus bridge placement, supported endpoint, observation capability, session validity |
| WinDbg | [Microsoft WinDbg MCP](https://learn.microsoft.com/en-us/windows-hardware/drivers/debuggercmds/windbg-mcp-overview), [glslang/windbg-mcp](https://github.com/glslang/windbg-mcp) | Local proxy/transport restrictions, supported clients and permissions, observation semantics |
| Other tools | Existing supported integrations first | Assess individual capability and resource contracts |

These are candidates from earlier discussion, not installed, approved or compatibility-tested components. The official WinDbg integration was previously described as using a local stdio proxy/named pipes, with client and protected-operation constraints; verify this at implementation time and preserve such controls. Do not assume every integration offers directly accessible HTTP or interchangeable tool schemas.

### 5.3 Tool environment versus target environment

For kernel debugging, a Windows debugger host may be separate from the target VM. The physical host may run Linux, while a dedicated Windows environment hosts the debugging tool. This is a placement alternative, not a new requirement. Actual Hyper-V and kernel lab topology, support and permissions must be qualified separately. A target environment is not implicitly a tool endpoint or an authorized administration surface.

### 5.4 Capability coverage and topology qualification (G05, G16, G20)

Tool names are candidates, not proof of coverage. Establish a matrix for each authorized workflow step: required capability, input/output meaning, provider and tool/target environment, supported versions, permissions, evidence destination, verified status, manual fallback. Include owned artifact metadata and static analysis, offline diagnostic dump inspection, permitted runtime observations, virtualization configuration inspection, evidence correlation and reporting. Identify unsupported capabilities explicitly; do not expose them as if implemented. Distinguish endpoint host, target and workspace; the operator manages VM lifecycle and privileged lab administration outside initial automation. Keep guest changes limited to native tools, existing integrations and a narrowly scoped compatibility bridge only if necessary. Qualify host/container reachability and endpoint constraints before choosing placement.

## 6. Interface architecture

Preserve PA-CM-000 IF-01–IF-14. Retain the additional interface IDs introduced in v0.1, refining receiver terminology.

| ID | Participants | Contract |
|---|---|---|
| IF-07 (existing) | Agent execution ↔ PentAGI Tool Management | Model-facing invocation and result |
| IF-15 | PentAGI MCP client ↔ host REA MCP server | Initialization, approved tool discovery, invocation, results and errors over HTTP |
| IF-16 | REA downstream adapter ↔ registered tool endpoint | Supported authenticated communication, scoped requests, environment/session references, status |
| IF-17 | Tool endpoint ↔ native research tool | Local tool operation and result; internal plugin call or bridge interface where applicable |
| IF-18 | PentAGI / REA / endpoint | Scoped artifact reference, approved transfer and provenance |
| IF-19 | Endpoint / REA / PentAGI | Availability, session validity and operation outcome reporting |

IF-16 may be MCP or a tool-specific protocol. IF-17 may be internal to a native plugin; it is not necessarily a separate network connection. IF-18/19 are logical cross-system contracts and may use existing interfaces rather than introduce additional services. Select transport, authentication and exact schemas after source qualification.

### 6.1 Normal interaction workflow (conceptual)

```mermaid
sequenceDiagram
    participant P as PentAGI
    participant R as Host REA
    participant E as Tool endpoint
    participant T as Native research tool
    P->>R: Approved analysis or observation request
    R->>R: Resolve authorized environment and provider
    R->>E: Scoped provider operation
    E->>T: Local tool operation
    T-->>E: Observation and tool status
    E-->>R: Result and session identity
    R-->>P: Normalized result and provenance
    P->>P: Record result and update task context
```

For example, inspect an owned test binary's analysis metadata through IDA and correlate it with a permitted observation from a debugger session. The tool computes the local result; REA adapts and coordinates it; PentAGI interprets it in the work context. No assumption of automatic synchronization between static analysis and debugger state is made.

### 6.2 End-to-end workflow requirements

1. Establish an authorized research objective and explicit scope (PentAGI).
2. Bind the flow to an isolated workspace and eligible environments (PentAGI / REA).
3. Qualify the approved capability inventory and endpoint availability (REA / PentAGI).
4. Validate target identity and native tool session (REA / endpoint).
5. Invoke a supported, approved operation through the native tool path.
6. Collect a result or explicit error with source and freshness (endpoint / REA).
7. Correlate evidence within the workspace without assuming that independent tools share state (REA).
8. Evaluate evidence and decide whether to continue, conclude or request operator help (PentAGI).
9. Persist authorized progress, evidence references and lifecycle status; on interruption revalidate rather than assume live state.
10. Conclude or recover with explicit outcome and resource disposition; preserve user-owned sessions unless separately authorized to close them.

IF-15–IF-19 retain their identities; authorization, scoped identity, freshness, result/error meaning and observability are cross-interface obligations. Exact wire types and feature negotiation require pinned source verification. Operator intervention is mediated by existing application controls where sufficient.

### 6.3 Practical workflow boundary and operator handoff (W01–W03)

These are acceptance refinements of G06, G10–G14, G16, G20 and G22, not new mandatory software modules or permission to expand operation scope.

- **W01 — Input-to-output workflow.** Before starting an approved workflow, the operator supplies or selects an objective, authorized target/artifact, workspace, eligible tool and target environments, and permitted data destinations. Establish an accessible input reference and intended output destination; distinguish user-supplied artifacts, tool-local artifacts and Docker-local resources. Use existing UI, configuration or CLI where sufficient. At conclusion, provide an operator-accessible result containing the objective, observed findings with evidence references, limitations, incomplete/manual steps, and final session/resource disposition. A result must remain interpretable without assuming the native tool session is still live. Map this to PA 02/03.01/03.05/04.03/05 and REA C05/C07/C11/C12.
- **W02 — Operational readiness and handoff.** Record a bounded preflight for the selected workflow: tool endpoint reachable and authorized, required capability available, intended native tool/session and target identified and valid, input resources accessible, result destination approved. Connectivity is not readiness. The operator may launch tools, load an authorized test artifact, configure lab topology or establish a diagnostic session manually; explicitly record such prerequisites and distinguish ready, blocked and unknown. No automatic tool startup or VM administration is required. On a changed session, target or environment, revalidate before further dependent work. Map to PA 03.01/04.01/06.02 and REA C04/C05/C06/C10/C11/C12.
- **W03 — Capability coverage and useful completion.** For each selected workflow, designate essential capabilities, optional capabilities and deliberate operator-owned steps. A missing essential capability blocks automated completion; an available manual step can qualify a separately labeled assisted workflow only if the operator actually performs it and evidence is recorded. Tool availability, a successful MCP call, or a generated report alone is not workflow success. Preserve provider-specific result meaning and provenance; record unsupported capabilities and distinguish complete, partial and blocked outcomes. Map to PA 03.02/03.04/03.05 and REA C04/C05/C07/C08/C09/C10/C12.

## 7. Runtime state and ownership

| State | Authoritative owner | Placement / lifetime |
|---|---|---|
| Flow, task, subtask and agent context | PentAGI | Existing workflow state and persistence |
| Northbound MCP client connection and discovery snapshot | PentAGI | Application or connection scope |
| Approved downstream inventory and environment binding policy | REA | Host configuration / registered endpoint lifetime |
| Flow-to-workspace and environment reference | PentAGI | Flow association; validated against REA scope |
| Logical research workspace | REA C05 (context authority); C07 stores investigation/evidence records; C12 defines contract | Investigation lifetime; reuse existing entities where sufficient |
| Downstream connection and logical session association | REA | Provider connection / logical analysis session |
| Actual analysis database and tool session | Native research tool | Tool environment, workspace or session lifetime |
| Actual operation outcome | Native tool; endpoint reports what it can observe | Individual operation; upstream holds correlated views, including explicit unknown when no authoritative observation is available |
| Actual target runtime state | Target environment | Target process / VM / lab lifecycle |
| Local analysis artifacts | Tool workspace | Local retention policy; scoped upstream references |
| REA investigation and evidence records | REA | Existing application state and persistence, qualified for remote origin |
| Audit records | Each component for its own operations | Correlated identifiers, redacted sensitive data |

The endpoint's reported availability is not proof of target availability. A network failure does not establish that the operation stopped. A model-generated request is not authorization. Persisted records are not live tool sessions.

### 7.1 Identity invariants

Distinguish at least logical environment identity, endpoint identity, target/artifact identity and analysis-session identity where they matter. Two guests may contain different artifacts at the same path. Use scoped references rather than treating a bare path, process ID or tool handle as globally unique. Exact type definitions depend on existing C12 contracts.

### 7.2 Workspace, identity and evidence invariants (G03, G06, G07, G10–G13)

The workspace associates authorized targets, environments, analysis sessions, evidence and resource references. PentAGI owns workflow state and its workspace association; REA owns research-domain records; native tools own actual session state. Neither protocol session nor flow ID alone establishes workspace isolation. Initially use a dedicated REA instance with one isolated workspace and controlled exclusive access; verify that a second flow cannot access or mutate that context and that reconnect does not inherit an unrelated target. Concurrent independent workspaces require separate qualification before enabling them.

Track environment, endpoint, target/artifact version, session and observation freshness. Revalidate identity after disconnect, restart, manual target change or VM restoration; report stale/unknown observations distinctly. C07 is authoritative for REA evidence; PentAGI stores workflow results and qualified references, retaining provenance through summaries and restart. Artifact resolution, integrity, permitted transfer, retention and size limits are explicit requirements (C11/C12, C07, PA 04.03); prefer minimal authorized transfer. No assumption of shared filesystem or globally unique native handles. Record whether native resources are application-owned or attached/user-owned.

## 8. Runtime lifecycle architecture

Preserve LC-01–LC-14 from PA-CM-000 and LC-15–LC-20 from v0.1.

| ID | Lifecycle | Owner / coordination |
|---|---|---|
| LC-15 | Northbound MCP connection and discovery | PentAGI MCP adapter |
| LC-16 | Endpoint registration and availability | REA inventory, informed by endpoint |
| LC-17 | Flow environment binding | PentAGI, validated by REA |
| LC-18 | Remote research session | Native tool owns actual session; REA coordinates reference |
| LC-19 | Remote operation | Native tool / endpoint owns actual execution; REA and PentAGI observe |
| LC-20 | Remote artifact handling | Tool workspace owns local artifact; REA coordinates references |

Distinguish flow, workspace, northbound protocol session, downstream connection, native tool session, target lifetime, operation and artifact lifetime. None automatically implies creation or destruction of another. LC-17 coordinates workspace binding as well as environment selection; LC-18 covers native session association; no new lifecycle ID is necessary for these responsibilities.

Required failure semantics: bounded requests; explicit unsupported-capability, denial, disconnect and operation-status reporting; invalidation of stale session references after tool restart; no automatic repeat of state-changing operations after ambiguous failure; no implicit resumption of privileged operations. Native PentAGI execution remains independent of remote endpoint availability where existing flow constraints permit.

### 8.1 Lifecycle qualification (G09, G10, G17, G18)

Use a bounded operation model that distinguishes requested/running, completed, rejected/failed, cancellation requested/confirmed (where supported) and unknown outcome. A timeout or disconnect is not cancellation or failure confirmation. Native endpoint status is authoritative where observable; if not observable, retain unknown status, stop dependent work and request revalidation or operator assistance. Do not blindly retry consequential operations. Do not require unsupported asynchronous MCP features. Qualify restart, manual target change, stale session, offline endpoint, cleanup and preservation of user-owned resources. Correlate sanitized invocation and outcome records across PentAGI, REA and endpoint where supported; do not log secrets. Verify existing Docker operations remain independent where existing flow constraints permit.

## 9. Security, isolation and evidence constraints

- Only owned or explicitly authorized lab targets and registered endpoints are in scope.
- Approve exposed capabilities explicitly; enforce authorization independently of model instructions at relevant server and tool boundaries.
- Treat tool descriptions, model requests and results as untrusted data. Do not treat MCP tool annotations as authorization.
- Restrict network reachability; qualify authenticated transport, client separation and permission controls before integration use. Do not expose local-only or unauthenticated tool endpoints to untrusted networks.
- Keep host-management credentials and hypervisor administration interfaces separate from research-tool endpoints. Physical host placement does not grant authority over it.
- Preserve tool-native security requirements, including any required client support and approvals. Do not bypass them through a bridge.
- Begin with bounded read-only inspection of benign owned artifacts and diagnostic information. Privileged or consequential lab changes require independent operator approval and explicit capability qualification. No unrestricted remote shell, arbitrary execution, guest escape or host administration is included in this baseline.
- Limit resource consumption and results; preserve provenance; correlate audit records without revealing credentials or unnecessary sensitive data.

The v0.2 audit recorded documented single-client/shared-target and unauthenticated plain HTTP behavior for REA; applicability to selected versions remains unverified. Confirm at the pinned commit. Before integrated use, require a restricted authenticated boundary, approved identities, scoped access, credentials excluded from model context, and demonstrated minimum isolation. A dedicated instance alone is not authorization. Do not bypass local tool security checks or expose unrestricted execution. Treat all tool descriptions/results as untrusted data; qualify rejection of unapproved access and untrusted instructions.

### 9.1 Data and operator governance (G15, G21, G22)

Classify research data and explicitly approve destinations before disclosure, including model providers, persistent memory, logs, exports and telemetry. Local Docker does not guarantee local inference. Withhold or redact disallowed data; test with benign sensitive-field fixtures. Enforce least privilege and deny unapproved or cross-workspace requests independently of model instructions. Keep VM administration separate; operator approval must not be inferred from a tool annotation. Provide minimum operator visibility of selected workspace, availability, blocked state and intervention/stop before sustained work; qualify full existing UI integration before wider adoption. Stop requests do not imply confirmed remote cancellation.

## 10. Planning inputs and deferred decisions

This section provides dependency order and acceptance gates for a later implementation plan; it is not an approved implementation schedule.

| Stage | Planning objective | Required evidence / exit condition |
|---|---|---|
| S01 | Pin repositories, versions and workflow scope | Source map, supported feature/compatibility matrix; provisional capability coverage and benign fixtures |
| S02 | Audit native PentAGI MCP support | Existing upstream capabilities and missing native catalog/executor behavior identified; bounded mock contract |
| S03 | Audit REA providers and integration contracts | Existing C12/C04/C08/C11/C06/C02/C07 mechanisms identified; workspace, identity and provider design qualified for prototype |
| S04 | Qualify one thin endpoint and minimum safeguards | Compatible read-only endpoint; approved catalog, authenticated restricted access, dedicated workspace, isolation/denial evidence; no mandatory bridge |
| S05 | Integrate host REA and PentAGI | Native tool path on benign fixture; success, denial, incompatibility, unavailable endpoint and existing Docker regression; P0 evidence recorded |
| S06 | Qualify workspace, lifecycle and additional providers | Identity, evidence, artifacts, restart, unknown outcomes, cleanup and multi-tool correlation verified before sustained workflows |
| S07 | Qualify lifecycle, governance and diagnostics | Complete outstanding isolation, recovery, data policy, audit and operator intervention checks before sustained use |
| S08 | Adapt domain behavior and qualify sustained workflow | Approved capability matrix with manual fallback; benign research workflow, provenance, completion criteria and regression tests |

S01 precedes S02/S03 (which may be investigated independently). S04 requires their relevant compatibility and isolation designs. Before S05, qualify G01, G03–G05 and G15 minimum safeguards, plus G02 catalog/schema behavior on a controlled mock. G02 native-path confirmation and integrated P0 acceptance occur at S05; do not enable sustained work based on the mock alone. S05 depends on S04. S06/S07 qualify broader behavior before sustained use at S08; before the first agent-facing test, approve benign data destinations, apply minimum prompt/context and credential safeguards, provide a way to halt further requests, and record sanitized outcomes. Broader data, recovery and operator-control qualification remains due before sustained use. Halt of new requests does not establish cancellation of a native operation. S08 requires all P1 evidence applicable to the explicitly declared workflow scope, as governed by §10.2; unclaimed workflows remain evidence-open. Wider adoption additionally requires G19/G22 upgrade, licensing, rollback and operator-control qualification. All stages are proposed and unexecuted; no gate is passed by this document.

### 10.1 Open decisions / verification register

| ID | Question | Dependency |
|---|---|---|
| O01 | Which upstream commits and MCP versions will be used? What native MCP code already exists in PentAGI? | S01–S02 |
| O02 | Can existing REA IDA provider contracts and connections be reused without changes? | S03–S04 |
| O03 | Which tool endpoints support remote access directly; which require a local bridge? | S03–S04, S06 |
| O04 | What actual target/session identity changes are necessary in C06 and C12? | S03–S06 |
| O05 | How will authorized endpoint access, authentication and isolation be enforced with existing capabilities? | S02–S07 |
| O06 | Can current REA server/client session semantics support PentAGI's flow concurrency? | S03–S07 |
| O07 | What host/guest and debugger/target topology is actually required? | S01, S04, S06 |
| O08 | Does remote artifact handling require copying, reference resolution or existing tool-native access? | S03–S06 |
| O09 | Which additional debugger or observation capabilities are unsupported and need new adapters? | S06 |
| O10 | Are PentAGI 04.02 or its flow persistence changes necessary beyond remote context binding? | S02–S07 |

Additional open decisions: O11 — workspace authority and evidence retention (S03/S06); O12 — catalog/schema and result compatibility (S02/S05); O13 — data destinations and operator controls (S04/S07); O14 — capability matrix and manual fallbacks (S01/S08); O15 — reproducible deployment, licensing and rollback (before wider adoption).

Do not freeze a universal receiver, downstream protocol, generalized backend abstraction, or multi-client session model before resolving the relevant questions.

### 10.2 Workflow acceptance slices and major-gap gate (W04)

S01 must define the first complete bounded workflow and its acceptance scenario, not only the first endpoint. S05 remains a connectivity/native-path milestone, not end-to-end workflow acceptance. S06/S07 qualify the P1 obligations applicable to the selected scope; S08 qualifies that complete workflow only after all applicable P0/P1 evidence is recorded. The inherited requirement to qualify all P1 obligations before sustained use remains controlling: applicability is per declared workflow scope, and no obligation affecting that scope may be deferred as a minor defect. Unselected endpoints and unclaimed workflows may remain explicitly deferred; each expansion requires qualification of its own affected obligations. Record non-applicability with rationale, not as passed evidence. P2 adoption requirements remain unchanged.

Initial acceptance scenario (proposed, not executed): operator selects an owned benign binary fixture and an approved read-only metadata inspection capability; PentAGI binds the intended workspace, uses native MCP to request REA analysis through one qualified tool endpoint, receives a correctly attributed result, evaluates it against a known expected observation, preserves a qualified evidence reference, and presents an accessible result with completion and resource disposition. Demonstrate separately a blocked prerequisite, a denied request, and a stale/disconnected session that cannot silently yield a successful current observation. Verify existing Docker behavior remains functional. This qualifies only that bounded workflow, not cross-tool correlation or full research coverage.

Subsequent slices: (a) evidence correlation across two compatible tools using owned benign fixtures; (b) offline diagnostic dump or authorized read-only kernel observation with explicit tool-host/target topology; (c) permitted virtualization configuration inspection in an owned lab, with separate feasibility and authority qualification. Select actual slices from S01's requirement matrix. Each repeats input/readiness, scoped operation, trustworthy observation, evaluation, evidence, operator output and interruption/closure acceptance. Do not equate completing one slice with qualification of all Windows kernel or Hyper-V workflows. Broader state-changing operations remain outside the initial scope and require separate approval and capability qualification under §9.

Minor defects that do not invalidate a workflow gate may be recorded for later repair. Major blockers are any missing essential capability or input/output route, incompatible required interface, ambiguous target/session ownership, unobservable outcome mistaken for success, broken evidence continuity, loss of operator control, failed independent authorization/isolation, or absent acceptance evidence. These cannot be waived as minor defects. No new mandatory guest process, generalized backend or separate gateway is introduced by this refinement.

## 11. Knowledge-construction sequence

Use the existing architecture IDs to navigate the implementation. Each deep dive preserves parent placement, provided/required interfaces, runtime objects/state ownership, lifecycle, source anchors, and modification boundary.

1. PentAGI PA-CM-000 / 04.01 Tool Management — native registry, executor, exposure and existing MCP integration.
2. PA-CM-000 / 03.02 Agent Execution — tool schemas, invocation and result consumption.
3. PA-CM-000 / 04.02 and 03.01 — Docker coupling, flow resources, state and lifecycle, limited to relevant dependencies.
4. REA C12 Domain & Contracts and C04 Capability & Dependency Composition — provider, target and session semantics.
5. REA C08 External Engine Adapters — existing `IdaProvider` and associated MCP connection as the first concrete integration trace.
6. REA C11 Host Resource Infrastructure and C06 Binary Session — connection, resource and session ownership.
7. REA C10, C05, C07, C02 — observation, workflow/evidence implications and northbound server boundary, as needed.
8. Cross-system IF-07, IF-15–IF-19 and LC-15–LC-20 — establish verified integration contracts and the later implementation plan.

This is a learning sequence, not authorization to implement all extensions. Prefer minimal changes supported by the actual source.

## 12. Sources, qualifications and revision record

### Source basis

- PA-REA-001 v0.1 — exact prior Markdown proposal (reopened for this revision).
- PA-CM-000 v1.0 — established PentAGI architectural placement, interfaces and lifecycle identifiers from the conversation.
- User-supplied REA C01–C12 architectural image — component names, layer placement and responsibility boundaries.
- User's subsequent decisions and clarification — host REA, native MCP integration, existing tool extensions, thin Windows endpoints.
- [PentAGI upstream](https://github.com/vxcontrol/pentagi), [MCP integration RFC](https://github.com/vxcontrol/pentagi/blob/main/examples/proposals/mcp_client_integration.md), [MCP issue #296](https://github.com/vxcontrol/pentagi/issues/296) — prior discussion references; PR #393 was mentioned but its merge/release and feature status remain unverified here.
- [REA upstream](https://github.com/morluto/rea), [MCP specification](https://modelcontextprotocol.io/specification), and integration candidates in §5.2 — prior discussion references, not fresh source audits for this revision.

### Audit source and retained findings

- Exact local `PentAGI_REA_v0.2_Architecture_Gap_Audit.md` (PA-REA-AUD-001). Its upstream findings are inherited, not independently reverified in this revision: REA HTTP/session limits and pagination; existing IDA provider and reported version incompatibility; PentAGI PR #393 status unknown; WinDbg transport/client restrictions. See the audit for URLs and evidence limitations. Do not infer permanent incompatibility or a completed upstream implementation.

### Revision record

| Change | Disposition |
|---|---|
| Mandatory custom receiver | Replaced with thin existing endpoints; lightweight bridge conditional |
| Full REA on each guest | Explicitly not required by default |
| Main server and native PentAGI MCP | Preserved |
| REA component placement | Added C01–C12 impact map without renumbering |
| Provider design | Reuse existing IDA integration and qualify additional providers before generalization |
| Tool/target placement | Explicitly separated |
| Interfaces and lifecycles | Existing IDs preserved; endpoint ownership clarified |
| Security and evidence limits | Preserved and applied to existing plugins/bridges |
| Planning | Updated dependency-ordered roadmap and open decision register |

### v0.3 revision record

Integrated G01–G22 as design obligations; clarified workspace authority, identity, evidence, thin endpoint and tool/target boundaries, result and operation semantics, minimum authorization/isolation gates, data destinations, operator control and adoption requirements. Kept D01–D07, P01–P06, PA-CM-000, C01–C12, IF-15–IF-19, LC-15–LC-20 and S01–S08 identifiers. Historical v0.2 and its audit remain unchanged. The following traceability register preserves the prior gap IDs and evidence obligations; no gap is claimed closed at implementation level.

## 13. Gap traceability and acceptance obligations

The inherited audit register below is retained as evidence and acceptance input. Section references in its original location column refer to v0.2, not v0.3. Gate precedence in §10 governs the revised contract.

| ID | Priority | v0.2 anchor | Gap / consequence | Proposed disposition / ownership | Acceptance evidence |
|---|---|---|---|---|---|
| G01 | P0 | §10 O01 | Upstream version and feature status unknown; duplicate implementation risk | Pin PentAGI, REA, plugins, SDK/protocol and compatible runtime versions; PA 04.01, REA C01 | Reproducible version manifest and source feature mapping |
| G02 | P0 | §§3.1,6 | Native MCP catalog exposure, schema conversion, names, pagination and approval drift unspecified | PA 04.01/03.02: verify upstream integration before extending; bounded approved catalog | Mock read-only catalog visible through model path; collision, unsupported schema and changed catalog handled |
| G03 | P0 | §§7–9 | REA HTTP single-client/shared-target behavior can mix flows | REA C02/C06/C07, PA 03.01: initial dedicated single-workspace instance and controlled access; qualify broader isolation later | Two simulated flows cannot observe or alter each other's workspace; reconnection does not silently inherit another target |
| G04 | P0 | §§2,5,9 | Transport, container-to-host reachability and auth are separate; REA HTTP has no built-in TLS/auth | PA 06.01/06.02, REA C02/C11: restricted authorized boundary, credential ownership and reachability verification | Authorized mock connection works, unapproved clients rejected, credentials absent from model context |
| G05 | P0 | §§4–5 | Downstream MCP/plug-in compatibility and version drift | C08/C10/C11: per-endpoint compatibility record; preserve native security checks | Selected read-only operation works with pinned tool; unsupported capability fails explicitly |
| G06 | P1 | §§7–8 | Workspace absent as explicit cross-tool state boundary | PA 03.01/05.01; REA C05/C07/C12: bind flow to workspace; define owner and retention | Same owned fixture observed through two tools, isolated from other workspace |
| G07 | P1 | §§5.3,7.1 | Tool endpoint, target, artifact and session identities may diverge | C06/C12: explicit scoped identities and freshness; no implicit active target | Same path in two test environments remains distinct; stale handle rejected |
| G08 | P1 | §§4,5 | Provider selection vs raw tool forwarding undefined | C04/C05/C08/C10/C12: prefer existing semantic provider contracts, qualify uncovered capabilities individually | A supported observation has consistent semantics and unsupported capabilities remain absent |
| G09 | P1 | §§6–8 | Long-running operation, timeout, cancellation, unknown outcome and retry distinctions incomplete | C11 with provider and PA executor: bounded operation lifecycle and authoritative status; no blind repeat of changes | Mock delay, disconnect, cancellation and unknown outcome tests |
| G10 | P1 | §§7–8 | Native GUI/tool session may be occupied, restarted or changed by user | C06/C11: ownership and exclusivity policy; report invalidation and require revalidation | Simulated tool restart or manual target change cannot return misleading current state |
| G11 | P1 | §§6–7 | Artifact references do not specify integrity, transfer limits, permissions, retention or location | C07/C09/C11/C12, PA 04.03: scope and provenance, minimal authorized transfer | Benign test artifact read/reference trace verified; disallowed path rejected |
| G12 | P1 | §§3.1,6 | Result format, truncation, structured output, errors, large evidence and context limits underspecified | REA C12/C02 and PA 04.01/03.05: retain structured provenance, distinguish transport/tool/semantic errors | Mock results preserve fields, truncation explicit, errors not mistaken for evidence |
| G13 | P1 | §§4,7 | REA evidence vs PentAGI memory/persistence duplication and authority | C07 authoritative for REA evidence; PA 05 for workflow record, references not unqualified copies | Evidence origin and freshness retained through summary and restart |
| G14 | P1 | §§3,9 | Agent roles, prompts and native tools may assume Linux pentest workflow | PA 03.02/03.04/03.05: bounded research profiles and completion criteria; preserve existing controls | Benign artifact review completed without wrong-environment assumptions or unsupported actions |
| G15 | P0 | §9 | Authorization model insufficiently concrete; guest privilege and host administration must stay separated | PA 06.02, REA C02/C04/C11, endpoints: least privilege, independent approvals, no unrestricted execution | Denial, credential scoping, cross-workspace and untrusted-result tests |
| G16 | P1 | §§5,9 | Research tool host vs target/VM identity and operator control | REA C04/C12: explicit topology, health and operator-owned VM lifecycle; no automatic privileged lab changes | Target/tool-host mismatch detected; offline guest reported safely |
| G17 | P1 | §§7–9 | Restart/recovery, cleanup and retained user-owned tool state | PA 01/03.01, C01/C06/C11: invalidate stale connections, don't terminate user-owned tools implicitly | Restart and cleanup tests distinguish owned vs attached resources |
| G18 | P1 | §§3,9 | Operational visibility and debugging of failures | PA 06.03, C02/C07/C11: correlation, redacted logs, endpoint health | Trace mock request/result across boundaries without secrets |
| G19 | P2 | §10 | Build/deployment, licensing, regression and upgrade compatibility | Both projects: reproducible manifests, mocks/contract tests, rollback, review licenses | Fresh installation, version upgrade regression and existing Docker tool smoke tests |
| G20 | P1 | §§5,10 | Actual workflow coverage not established by tool names | Create per-workflow capability matrix for owned benign artifacts, offline dump inspection, diagnostic observations, evidence/reporting; qualify selected tools only | Each workflow step has supported capability, owner, evidence and manual fallback |
| G21 | P1 | §§3,9 | Confidential research data may reach external models or logs | PA 03.03/03.05/05/06.03 and C07: data classification and explicit permitted destinations | Test sensitive fixture fields are withheld/redacted per policy |
| G22 | P2 | §§3,8 | Operator visibility and intervention | PA 02/03.01: expose selected workspace, availability, blocked state and stop/approval through existing interface where sufficient | Operator can identify current workspace and stop a mock workflow |

| Gap | v0.3 coverage | Qualification gate |
|---|---|---|
| G01 | §10, 12 | S01 |
| G02 | §3.3, 6, 10 | S02–S05 |
| G03 | §7.2, 9, 10 | S04; broader isolation S06–S07 |
| G04 | §5.4, 9, 10 | S04 |
| G05 | §5.2–5.4, 10 | S04; each additional endpoint S06 |
| G06 | §4.3, 6.2, 7.2 | S06 |
| G07 | §7.1–7.2 | S06 |
| G08 | §4.3, 5.4 | S03/S06 |
| G09 | §8.1 | S06–S07 |
| G10 | §7.2, 8.1 | S06 |
| G11 | §7.2, 6 | S06 |
| G12 | §3.3, 6 | S05/S06 |
| G13 | §4.3, 7.2 | S06 |
| G14 | §3.3, 6.2 | S08 |
| G15 | §9, 9.1, 10 | S04 |
| G16 | §5.3–5.4 | S06 |
| G17 | §8.1 | S07 |
| G18 | §8.1, 9.1 | S07 |
| G19 | §10, 10.1 | Adoption gate |
| G20 | §5.4, 6.2, 10 | S01/S08 |
| G21 | §9.1 | S07 |
| G22 | §9.1, 10 | Minimum visibility before sustained use; full adoption gate |

For G19 retain reproducible build/install manifests, license review, upgrade/rollback and regression evidence. G22 requires operator-visible workspace, endpoint availability, blocked state and effective intervention through existing interfaces where sufficient. Priorities remain six P0, fourteen P1 and two P2; minimum safeguards/visibility may be required earlier than the full qualification of a gap. Every row is design-addressed, evidence-open. Unsupported capabilities remain explicit gaps or manual work, not silently declared supported.

### Final audit corrections (v0.3-R1)

N01 clarified mock versus integrated P0 gates; N02 separated workspace authority and evidence storage; N03 moved minimum data, logging and stop safeguards to before the first agent-facing test; N04 clarified native outcome authority and unknown state. The final audit report records the checks and remaining evidence obligations.

### End-to-end workflow audit refinement (v0.3-R2)

W01–W04 refine input/output, readiness, essential-capability coverage and scoped workflow acceptance in §§6.3 and 10.2. No architectural identities or historical gap records changed. See PA-REA-AUD-003 for rationale and static checks.

**Final qualification:** Static planning review candidate only. No fresh upstream verification, pinned commit, complete source audit, compilation, deployment, live compatibility or security test, or repository change was performed. Actual source extension points, interface support, isolation, capability coverage and operational behavior remain unverified. Do not freeze or treat this contract as implementation authorization without review and subsequent evidence.
