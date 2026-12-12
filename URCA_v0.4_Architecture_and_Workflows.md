# Unified Research Capability Architecture (URCA)

**Version:** v0.4  
**Status:** Proposed architecture — review candidate  
**Scope:** Logical architecture, features, responsibilities, interfaces, information ownership, operational workflows, extension mechanisms and architectural alignment criteria.  
**Selected foundations:** PentAGI and agentgateway.  
**Preserved baseline:** URCA v0.3, including its six architectural regions, three extension mechanisms, seven workflows and I01–I20. This revision clarifies architectural semantics and adds cross-system alignment requirements without selecting implementation mechanisms.

> This note defines the intended architecture and behavior of the system. It is not an implementation specification, deployment guide or development plan. Named repositories are selected foundations or candidate sources of reusable functionality; their full compatibility and operational coverage are not asserted.

---

## 1. Purpose and design direction

URCA is an extensible capability architecture for AI-assisted reverse engineering, program analysis, debugging and authorized security research. It separates the agent that decides what to investigate from the domain system that defines research operations and the software that performs those operations.

The fundamental design problem is not a shortage of tools. It is the inconsistency that arises when independently developed tools define their own operation names, target models, session lifecycles, output formats and assumptions. Directly accumulating such tools can make agent behavior dependent on particular repositories and make cross-tool investigations difficult to maintain.

URCA owns the stable architectural responsibilities and research semantics while reusing existing implementations wherever they satisfy those responsibilities.

### 1.1 Objectives

- Maintain stable system boundaries and versioned capability contracts.
- Reuse complete MCP services, native software, libraries, algorithms, features, domain models and other components.
- Avoid unnecessary reimplementation of existing functionality.
- Support independent addition, replacement and evolution of providers.
- Preserve target identity, session context, observation validity and evidence provenance across tools.
- Distinguish common capability semantics from legitimate provider-specific differences.
- Support both offline analysis and live research environments.
- Maintain bounded, authorized and observable research operations.

### 1.2 Architectural approach

URCA combines layered architecture, hexagonal architecture (ports and adapters), capability-oriented design, gateway architecture, component reuse and dependency inversion. The architecture is authoritative over the interfaces and responsibilities it defines, not over every internal algorithm or native state of its dependencies.

Stability means predictable responsibilities, semantics and compatibility boundaries. It does not mean permanently freezing the technology stack or the entire tool catalog.

---

## 2. Complete architectural placement

```text
Unified Research Capability Architecture
├── 01 Agent Control Layer
│   ├── Agent Intelligence & Orchestration — PentAGI
│   └── Agent Capability Integration
├── 02 Stable Architectural Foundation
│   ├── 02.1 Capability Access Infrastructure — agentgateway
│   └── 02.2 Research Domain Server
│       ├── Agent-facing Capability Interface
│       ├── Canonical Capability Model
│       ├── Research Domain Services
│       ├── Shared Domain Infrastructure
│       ├── Provider Management
│       └── Provider Contracts
├── 03 Extension & Integration Layer
│   ├── A. External MCP Provider Integration
│   ├── B. Native Software Provider Integration
│   └── C. Internal Implementation Extension
├── 04 Concrete Implementation Layer
│   ├── Existing MCP Services
│   ├── Existing Native Software
│   ├── Reused Implementation Components
│   └── Custom Implementations
├── 05 Research Execution Environment
│   ├── Execution Contexts
│   ├── Environment Resources
│   ├── Research Targets
│   └── Isolation & Access Boundaries
└── 06 Cross-System Governance & Assurance
    ├── Architecture & Contract Governance
    ├── Software Reuse Governance
    ├── Security & Trust Governance
    ├── State & Evidence Assurance
    ├── Operational Assurance
    └── Compatibility & Evolution Assurance
```

### 2.1 Logical architecture view

```mermaid
flowchart TB
    subgraph L1[01 — Agent Control]
      A[PentAGI: reasoning and orchestration]
      C[Agent capability integration]
      A --- C
    end
    subgraph L2[02 — Stable Architectural Foundation]
      G[agentgateway: capability access]
      subgraph D[Research Domain Server]
        I[Agent-facing capability interface]
        S[Research domain services]
        M[Canonical capability model]
        R[Provider management]
        P[Provider contracts]
        E[Shared domain infrastructure: identity, sessions, evidence]
        I --- S
        S --- M
        S --- R
        R --- P
        S --- E
        R --- E
      end
      G --- I
    end
    subgraph L3[03 — Extension and Integration]
      X[MCP provider adapter]
      N[Native provider adapter]
      K[Internal capability extension]
    end
    subgraph L4[04 — Concrete Implementations]
      REA[REA / x64dbg / other MCP services]
      SDK[Native engines / SDKs / CLI]
      LIB[Reused algorithms / custom components]
    end
    T[05 — Research environments and targets]
    C <-->|MCP| G
    P --- X
    P --- N
    P --- K
    X <-->|MCP| REA
    N <-->|Native interface| SDK
    K --- LIB
    REA -.->|Target access when required| T
    SDK -.->|Target access when required| T
    LIB -.->|Target access when required| T
    U[06 — Cross-system governance and assurance]
    U -.- L1
    U -.- L2
    U -.- L3
    U -.- L4
    U -.- T
```

Solid unlabelled links show logical associations, not mandatory network hops. The internal extension branch depicts capability realization; reusable components may also contribute directly to the domain core and other appropriate regions. Governance is cross-cutting, not a final execution stage. The diagram does not prescribe physical process or deployment boundaries.

---

## 3. Agent Control Layer

### 3.1 Agent Intelligence & Orchestration — PentAGI

The agent owns goal-directed investigation: what to investigate, why a capability is needed, how evidence changes an interpretation and what action should follow.

**Architectural responsibilities and intended features:**

- Goals, tasks, plans, delegation and investigation progress.
- Reasoning, hypothesis formation and refinement.
- Research strategy and capability selection.
- Working context, agent memory and supervision.
- Observation interpretation, finding synthesis and reporting.
- Human approval coordination where required by policy.

The agent does not need to manage provider-native addresses, tool naming differences or native analysis handles except when those details are relevant to the investigation. It does not become the authority over the actual state of a debugger or analysis engine.

### 3.2 Agent Capability Integration

The agent integration boundary connects the agent host to the capability system. The host mediates tool discovery, invocation, results and supported notifications; the LLM supplies reasoning and tool selection, not the transport implementation.

Features include task-relevant tool catalogs, capability availability, invocation context, result delivery, cancellation coordination where supported and communication of operation constraints.

PentAGI is the selected agent foundation, but URCA does not assume that every PentAGI version implements the required MCP integration natively. A compatible host integration is an architectural obligation at this boundary.

---

## 4. Stable Architectural Foundation

### 4.1 Capability Access Infrastructure — agentgateway

The gateway provides the communication and access boundary between the agent host and MCP services.

**Responsibilities and intended features:** endpoint management, MCP aggregation, transport mediation, communication-level discovery, request routing, authentication, access policy, controlled tool exposure, observability and representation of communication failures.

The gateway answers **which endpoint receives the request and whether access to it is permitted**. It does not determine which debugger or analysis engine semantically satisfies a research capability. It must not become a competing authority over research sessions or evidence.

The normal canonical route is PentAGI → agentgateway → Research Domain Server. The domain server may communicate with downstream MCP providers directly or through qualified gateway routes. A gateway is not required between ordinary in-process functions. Downstream routing must not create recursive calls back to the same canonical endpoint.

### 4.2 Research Domain Server

The Research Domain Server is the stable semantic core. It defines the domain-facing meaning of research capabilities, coordinates compatible implementations and maintains canonical research representations.

#### 4.2.1 Agent-facing Capability Interface

Defines what agents may request and the meaning of returned outcomes.

Features: canonical operation identities; tool descriptions and schemas; input and output semantics; prerequisites; effect classifications; applicability; capability availability; result and error semantics; contract versions; bounded result delivery; and controlled extension exposure.

An agent-facing operation may invoke one provider operation, combine multiple provider operations or execute domain logic without a provider call. The agent-facing interface is not a mechanical copy of the provider tool catalog.

#### 4.2.2 Canonical Capability Model

Defines the semantic identity, families, dependencies, applicability, effects and compatibility of research capabilities independently of particular software products.

A defined capability, an advertised tool and an available realization are distinct. A capability can be defined without an implementation, supported only for certain target types, temporarily unavailable, or available with limited coverage. Discovery must not imply unrestricted permission or successful execution.

Provider-specific capabilities remain explicitly identified when they cannot be faithfully described by a shared abstraction. Canonical capability identity and contract version are distinct from an exposed tool name, provider tool identity and provider implementation version. Semantic support, target applicability, operational readiness and caller authorization are separate dimensions; the term availability denotes their effective combination for a particular request, not an intrinsic provider property.

#### 4.2.3 Research Domain Services

| Capability family | Intended architectural coverage |
|---|---|
| Project, artifact & target management | Research scope, artifact registration and access, target identity, relationships, context and applicability |
| Static program analysis | Binary structure, instructions, functions, decompilation, control flow, data references, types, symbols and program relationships |
| Runtime observation | Processes, threads, modules, memory, registers, execution contexts, events and traces |
| Debugging & instrumentation | Session-bound execution control, debugger operations, instrumentation and their effects |
| Comparative analysis | Artifact, build, version, structural and behavioral comparisons |
| Cross-provider correlation | Static–runtime correspondence, module/address mapping and cross-engine observation relationships |
| Investigation support | Evidence retrieval, bounded analysis workflows, observation composition, annotation and research context |
| Environment coordination | Authorized environment access, resource discovery, session context and isolation constraints |

These are capability families, not a guaranteed inventory of existing MCP tools. Families may be extended when justified by research needs. Domain workflows encapsulate bounded, reusable research operations; the agent owns investigation strategy and decisions about which workflow to use.

#### 4.2.4 Shared Domain Infrastructure

Maintains the common information and research-state semantics used by all domain services:

- Project, target, artifact, operation, provider and session identity.
- Analysis and runtime session context, native bindings, ownership and validity.
- Artifact references, locations, versions, availability and authorized access.
- Evidence retention, lineage, retrieval, normalized and original observations.
- Correlation records, temporal context, freshness, limitations and uncertainty.
- Persistent research context, isolation between projects and explicit sharing boundaries.

This infrastructure owns canonical representations, not every underlying byte or native object. Artifacts and evidence may be stored or accessed through external resources, provided their identity and provenance remain coherent. Persistent research records are distinct from the agent's temporary context window and from transport-session state.

#### 4.2.5 Provider Management

Resolves the implementation that can satisfy a domain operation within a particular context.

Features: provider registration and identity; capability discovery; applicability and compatibility; provider selection; session binding; provider availability and health; lifecycle and ownership; concurrency coordination; limitation reporting; failure isolation; cancellation; recovery; and conformance awareness.

Provider selection respects existing native session bindings. Compatibility is assessed for the requested operation, its required semantics, coverage, effects and context rather than merely for a provider as a whole. A realization may require several compatible providers; selection must preserve their dependencies and binding constraints. Provider discovery and registration do not establish qualification. Equivalent operation names are not enough to establish interchangeability. A provider change may require a new analysis context, explicit state transfer or a new observation; session-bound operations must not silently switch to an unrelated provider.

#### 4.2.6 Provider Contracts

The implementation-facing boundary defines the behavior that concrete providers must satisfy. Separate capability-specific contract families cover artifact analysis, static analysis, runtime observation, debugging, instrumentation, comparison and environment operations, with applicable lifecycle and registration contracts.

Common concerns include capability identity, applicability, input/output semantics, provider and target identity, session requirements, coverage, validity, provenance, effects, ownership, errors, cancellation and compatibility.

A provider implements only the contract families for which it is qualified. There is no universal requirement that all providers implement every operation.

#### 4.2.7 Relationship between the two contract boundaries

| Contract | Consumer | Primary obligation |
|---|---|---|
| Agent-facing | Agent host | Stable research operation meaning and outcome |
| Provider-facing | Domain service | Faithful realization of required capability semantics |

Domain services mediate these contracts. Provider-specific payloads do not become canonical merely because they pass through the gateway. The system may preserve raw provider results alongside qualified canonical observations.

---

## 5. Extension & Integration Layer

URCA supports the three selected extension mechanisms. The mechanisms differ in the integration boundary, not necessarily the kind of research capability supplied.

### 5.1 A — External MCP Provider Integration

Reuses an existing MCP service as a capability realization. A provider adapter mediates the domain contract and the external MCP interface, including operation mapping, invocation, result interpretation, native session context and provenance.

Candidate examples include REA, x64dbg MCP and other specialized analysis MCP servers. The existing server can remain independently developed and need not adopt URCA internally. Its actual tool coverage and protocol compatibility remain subject to qualification.

### 5.2 B — Native Software Provider Integration

Reuses a library, SDK, executable, application API or non-MCP service through an appropriate adapter. The underlying software does not need to expose MCP.

Candidate examples include Ghidra APIs, IDA SDKs, DbgEng, Capstone, LIEF and Frida. Native integration preserves the underlying software's constraints and resource ownership rather than imposing an artificial MCP boundary.

### 5.3 C — Internal Implementation Extension

Reuses or adapts source-level algorithms, features, models, workflows, parsers, data structures, libraries and infrastructure components, or supplies custom functionality where needed.

A reused component belongs to the architectural responsibility it realizes. It may implement a provider contract, contribute to domain services, support evidence management or become a shared library. It does not have to be an independently loaded plugin or an MCP server.

### 5.4 Extension relationships

| Mechanism | Reuse unit | Integration boundary | Typical responsibility |
|---|---|---|---|
| A — External MCP | Complete existing service | MCP | Mediate tool and session semantics |
| B — Native software | Engine, library, SDK or executable | Native API, CLI or service interface | Mediate software capabilities and resources |
| C — Internal extension | Algorithm, feature or component | Internal architectural interface | Realize capability or supporting responsibility |

The mechanisms may coexist within one capability realization. For example, a domain workflow can reuse an internal algorithm and obtain observations from external MCP and native providers. They are architectural integration patterns, not mutually exclusive classifications of repositories. An imported library may be a native capability supplier (B) or an internal reusable component (C), depending on the responsibility it fulfills; an MCP wrapper around a native engine is A at the external boundary and may use B internally. No redundant adapter or wrapper is required merely to satisfy the classification.

---

## 6. Concrete Implementation Layer and software reuse

Concrete implementations perform the research operations or provide supporting functionality. They are assets, not the authorities that define URCA's canonical semantics.

- Existing MCP services: independently deployed or hosted capability systems.
- Existing native software: established engines, SDKs, libraries and executable tools.
- Reused components: selected algorithms, features, models, workflows, adapters and infrastructure.
- Custom implementations: functionality not adequately satisfied by existing assets.

A repository is not itself an architectural unit. One repository can supply assets to multiple architectural regions. For example, REA may be consumed as an external MCP provider while also serving as a potential source of reusable evidence models, session mechanisms, analysis workflows and tests.

### 6.1 Reuse relationship

```mermaid
flowchart TB
    R[Existing repositories and software]
    R --> A[Complete MCP service]
    R --> B[Native software interface]
    R --> C[Reusable source component]
    A --> PA[External MCP adapter]
    B --> PB[Native adapter]
    C --> PC[Internal provider implementation]
    C --> DS[Domain services]
    C --> SI[Shared domain infrastructure]
    C --> GA[Governance and assurance]
    PA --> P[Applicable provider contract]
    PB --> P
    PC --> P
```

The arrows depict reuse and integration relationships, not runtime execution. Reuse preserves source provenance, licensing and relevant dependencies. Extracting code is not inherently superior to consuming a maintained service or library; each form has a distinct compatibility and maintenance burden.

---

## 7. Research Execution Environment

The environment contains the execution contexts, resources and research subjects used by providers. It is distinct from both canonical research state and provider implementation.

**Execution contexts:** Linux hosts, Windows hosts, containers, virtual machines, offline analysis, live debugging, kernel and hypervisor laboratory environments, and authorized remote systems.

**Resources:** binaries, source, symbols, analysis databases, memory snapshots, trace data, runtime processes, debugging facilities, storage and compute resources.

**Research targets:** executables, libraries, modules, drivers, processes, firmware, operating-system components, memory dumps, virtualized systems and kernel/hypervisor components.

Environment access is governed by target authorization, isolation, resource ownership and effect containment. A reachable target is not necessarily an authorized target. Provider location, artifact location and target location may differ. A path visible to one provider is not automatically visible to another.

---

## 8. Cross-system semantic models

### 8.1 State and authority model

| State category | Primary authority | Relationship to other layers |
|---|---|---|
| Agent state | Agent Control Layer | Goals, reasoning, plans, context, investigation decisions |
| Canonical research state | Research Domain Server | Project, target, artifact, session binding, evidence and correlation records |
| Native analysis/debugging state | Concrete provider | Actual loaded analysis database, debugger state, instrumentation and provider resources |
| Actual target/runtime state | Target and execution environment | Observed or affected through authorized provider operations |
| Communication state | Respective MCP host/client/server and gateway | Transport and protocol session state, distinct from research sessions |

A canonical record describing provider state is not the same as the provider state itself. Canonical records must represent whether native state is observed, stale, inferred or unknown. Agent memory may reference research state but does not replace its authority. A provider observation of a target is not necessarily complete or correct.

### 8.2 Canonical information model

| Entity | Meaning |
|---|---|
| Research Project | Persistent investigation scope and access boundary |
| Target | Object or system of investigation |
| Artifact | Concrete research input or retained object, with identity and version/provenance |
| Execution Context | Environment or execution instance associated with an operation |
| Analysis Session | Context associated with analysis operations |
| Runtime Session | Context associated with live or recorded execution |
| Provider | Concrete supplier of capability realizations |
| Provider Binding | Relationship between canonical and provider-native context |
| Capability | Defined research functionality and semantics |
| Operation | A particular requested or performed realization of a capability |
| Observation | Information obtained through an operation |
| Evidence | Retained observation or derived representation with identity, context and provenance |
| Correlation | Explicit correspondence between research entities, locations or observations |
| Finding | Interpretation or conclusion supported by evidence |
| Hypothesis | Proposed explanation or relationship requiring evaluation |

```mermaid
flowchart LR
    P[Project] -->|Scopes| T[Target]
    T -->|Associated artifacts| A[Artifact]
    T -->|Investigated through| S[Research session]
    S -->|Bound through| B[Provider binding]
    B -->|References| V[Provider-native context]
    S -->|Context for| O[Operation]
    V -->|Produces via operation| OBS[Observation]
    O --> OBS
    OBS -->|Retained with provenance| E[Evidence]
    E -->|Supports or contradicts| F[Finding / hypothesis]
    A -.->|Explicit correlation| V
```

This is a conceptual relationship model, not a database schema or fixed cardinality specification. A target may have multiple artifacts and sessions. Sessions may have multiple qualified bindings. Correlations are explicit records or relationships, not implicit assertions of equivalence.

### 8.3 Identity, location and correlation

Cross-provider correspondence requires matching the relevant artifact/version, module, process, thread, execution instance, address space and location semantics. Static addresses, file offsets, relative virtual addresses and runtime virtual addresses are different coordinate systems. A numeric address without its context is insufficient to identify a research location.

Correlation preserves its basis and limitations. Module relocation, different builds, runtime modification and analysis assumptions may invalidate a simple static–runtime mapping. Similar names or addresses do not establish identity.

### 8.4 Observation and evidence semantics

Original observations retain what a provider actually reported. Normalized observations represent compatible meaning in the canonical model. Derived evidence records transformations and relationships to its source observations. Findings and hypotheses remain interpretations rather than direct provider facts.

Provenance includes the relevant producing operation, realization and provider, applicable contract and producing implementation version when known, target, session/context, temporal information and known limitations. Raw data and normalized representations remain distinguishable. Incomplete observations must not be promoted to complete facts by normalization. A failed operation may still produce valid partial evidence. A successful provider operation is distinct from successful retention or delivery of its evidence; the domain must represent each outcome without falsely claiming a record exists. Internal and composed operations identify their producing component or constituent observations even when there is no external provider.

### 8.5 Temporal and validity model

The system distinguishes immutable artifact observations, version-dependent analysis, session-dependent observations, live runtime observations, retained historical evidence and derived representations. Current runtime state cannot be established merely by replaying an earlier observation.

Changes to execution, analysis databases, module mappings, target versions or provider bindings may invalidate particular observations or correlations. Historical evidence remains evidence of its earlier context. Freshness and validity depend on the operation and subject, not merely on a timestamp. Human debugger actions, autonomous target execution, other agents and external providers can change native state outside URCA requests. When such changes cannot be observed reliably, the affected state and assumptions must be treated as uncertain rather than claimed synchronized. Revalidation is scoped to affected observations, bindings and correlations.

### 8.6 Session and resource ownership

Canonical session ownership, native session ownership, resource ownership, operation authority and lifecycle responsibility are distinct. The system can bind to a session created elsewhere without acquiring unrestricted control or cleanup authority over it.

One research session may coordinate multiple provider contexts. Several agents or sessions may also refer to one native debugger or resource. A distinct canonical session does not establish exclusive native access. Conflicting operations are governed at the actual shared resource boundary, including external ownership and human interaction; where exclusive control cannot be established, the system must not claim it. Session identity must not be conflated with an MCP transport connection. Disconnecting the agent or gateway does not necessarily terminate a native session or target. Reconnecting does not automatically prove that the earlier session remains valid.

### 8.7 Capability and outcome semantics

A capability has a canonical definition, agent-facing operation(s), applicable provider contracts and one or more possible realizations. Availability depends on support, applicability, current provider/session state and authorization.

Operation effects include observation, computation, domain state mutation, provider state mutation, execution control, target state modification and resource creation/release. An operation may have more than one effect. A nominally observational capability may still change provider analysis state, consume resources or temporarily affect target execution; effect classification covers relevant actual and permitted effects, not just the operation name. Composed operations have aggregate effects and constituent outcomes. Completion of one constituent is not evidence that the entire composition completed, and a later failure does not imply rollback of earlier effects.

Outcomes distinguish success, partial result, unsupported capability, inapplicability, provider unavailability, rejection, failure, cancellation and uncertain completion. Empty, absent, unknown and unobserved are not interchangeable. A failed or interrupted operation that can change state does not establish that no state change occurred. Execution, target effects, observation completeness, evidence retention and response delivery are related but distinct outcome dimensions.

### 8.8 Operation identity and execution continuity

A research operation has a domain identity independent of any transport request identifier. One operation may involve multiple attempts or constituent operations. Relationships between them preserve the original intent, selected realization, applicable contract, relevant session/context, authorization and observed outcomes. A retried message is not necessarily a new research action, and a new request is not proof that a previous action did not occur.

Logical operation states distinguish admission or rejection, execution in progress, and terminal outcomes including uncertain completion. State transitions may be incompletely observable. Operation status, cancellation, evidence and recovery must refer to the applicable operation or attempt; repeated calls must not silently replay uncertain effects.

### 8.9 Authority and delegated execution

The authority to perform a research operation originates in an authorized principal and research scope. Agent delegation, gateway authentication, provider credentials and native process permissions are different forms of authority. A delegated agent or composed domain operation must not expand the originating authorization. The domain establishes applicable project, target, resource and effect authority; the environment and provider boundaries enforce their own permissions. Revoked, expired or changed authority affects subsequent admissions and continuing access as applicable. The system does not assume that provider credentials alone establish end-to-end authorization.

### 8.10 Research information lifecycle and movement

Canonical information may be retained locally or referenced externally. Artifact and evidence access, transfer, sharing, retention and release are governed by project and data boundaries, including data sent to model services. References identify the relevant content and context; a missing or inaccessible external object is not silently replaced with another version. Retention or deletion policies must represent resulting evidence availability and preserve applicable audit and provenance obligations. Availability of an artifact to one component does not grant access to every component.

---

## 9. System workflows

The following workflows describe logical behavior, responsibilities and state transitions. They do not prescribe algorithms, message formats, process layouts or implementation procedures.

### 9.1 Capability discovery and exposure

```mermaid
sequenceDiagram
    participant P as Provider
    participant D as Research Domain Server
    participant G as agentgateway
    participant A as PentAGI host
    P-->>D: Supported capabilities and availability
    D->>D: Resolve canonical applicability and exposure
    A->>G: Discover accessible tools
    G->>D: Request exposed capability catalog
    D-->>G: Canonical tool definitions and constraints
    G-->>A: Authorized visible catalog
```

Provider discovery may be explicit, configured or dynamically observed. The diagram expresses logical information exchange, not a mandatory provider-initiated notification. The agent receives a controlled catalog of canonical capabilities and explicitly admitted extensions. Discovery, availability, semantic compatibility and authorization remain separate conditions. The catalog may evolve as capabilities and permissions change. Discovery must be scoped to the relevant caller and research context where available. Catalog entries identify the applicable contract version; changes in provider schemas, capabilities or permissions invalidate affected assumptions. A previously advertised operation is not a reservation of resources or permission to execute.

### 9.2 Canonical operation invocation and result delivery

```mermaid
sequenceDiagram
    participant A as PentAGI host
    participant G as agentgateway
    participant D as Research Domain Server
    participant X as Selected realization
    participant T as Target / resource
    A->>G: Invoke capability with research context
    G->>D: Access-admitted routed request
    D->>D: Validate context, effect, applicability and authority
    D->>D: Resolve capability and compatible binding
    D->>X: Invoke applicable provider contract or internal service
    opt Target or resource access is needed
      X->>T: Authorized research operation
      T-->>X: Observation or outcome
    end
    X-->>D: Result, effects, context and limitations
    D->>D: Interpret outcome, retain evidence and update state as applicable
    D-->>G: Canonical response or qualified failure
    G-->>A: Deliver result
```

The realization can use mechanism A, B, C or a composition. The domain associates admission, execution attempts, constituent outcomes and returned evidence with the research operation identity. It checks applicable authorization and context at the point of execution, not only at catalog discovery. Composed workflows preserve per-operation constraints and partial effects; they do not imply transactionality or automatic rollback. A purely internal domain computation may not require a separate provider. The LLM interprets delivered results through the agent host and decides what follows. Domain state updates must reflect observed outcomes, including uncertain completion, rather than assume that every request succeeds.

### 9.3 Research session and artifact context workflow

A project establishes the scope of the investigation. The relevant target, artifacts and execution contexts are identified and associated with the project. Domain services establish or reference an analysis or runtime session and bind it to appropriate providers. Provider-native handles remain within their actual ownership boundaries.

A provider must have authorized access to the relevant artifact or target; identity alone does not provide file access or guarantee that a path is portable across environments. Any required artifact transfer or reference resolution respects access, provenance and data-movement boundaries. Reopening a session or restoring a project must distinguish retained canonical records from native resources that still exist, have changed or are no longer reachable. Session operations reference the applicable binding. Closing or releasing a canonical session affects only resources for which the system has lifecycle authority. Externally owned sessions may instead be unbound.

### 9.4 Static–dynamic investigation workflow

```mermaid
flowchart LR
    A[Agent investigation question] --> S[Static observation]
    S --> E1[Retained static evidence]
    E1 --> H[Agent interpretation or hypothesis]
    H --> R[Runtime observation]
    R --> E2[Retained runtime evidence]
    E1 --> C[Domain correlation]
    E2 --> C
    C --> F[Agent evaluates findings and uncertainty]
    F -.->|Further question if needed| S
```

For example, REA can supply static function information and x64dbg can supply live user-mode observations if both integrations are qualified. The domain correlates artifact identity, loaded module, execution context and location semantics. It preserves whether correspondence is verified, limited or unresolved. The agent interprets what the observations support, including contradictions. This is an illustrative cooperation model, not a fixed investigation sequence or a claim that every provider supports these operations.

### 9.5 Live events and asynchronous operations

A native provider may produce events or operation progress independently of an immediate agent request. The integration observes available events through the supported provider interface and associates them with the appropriate research context. The domain represents relevant state changes, ordering limitations and observation gaps. The agent host receives notifications where supported or obtains updates through explicit observation capabilities.

Notifications do not automatically initiate a new LLM reasoning cycle. The agent host owns that decision. A transport notification, a research event and a completed operation are distinct. Long-running operations have identifiable status and outcome semantics; cancellation requests do not guarantee that native work or target effects have stopped. Events may be delayed, duplicated, missed or delivered out of order. An event is evidence of what the source reported, not proof of a complete current-state view; a detected gap or reconnect may require a fresh observation before a dependent operation. Event context, access scope and operation association must be preserved where available.

### 9.6 Failure, partial outcomes and recovery

| Condition | Expected architectural behavior |
|---|---|
| Capability unsupported or inapplicable | Return the specific limitation; do not fabricate an equivalent operation. |
| Provider unavailable before execution | Preserve the failure; alternative realization is allowed only if compatible and authorized. |
| Provider response incomplete | Retain supported observations with coverage limitations. |
| Connection lost or request times out | Distinguish communication failure from unknown native operation outcome. |
| Mutating operation has uncertain outcome | Treat affected state as uncertain until appropriately reconciled; do not assume safe replay. |
| Session or target changes | Reassess affected bindings, observations and correlations. |
| Concurrent conflicting operations | Respect native resource ownership and ordering constraints; represent conflicts. |
| Agent context or result delivery limited | Preserve evidence references where retained and expose meaningful partial results rather than silently discard context. |
| Evidence retention fails after provider execution | Report retention failure separately from the provider outcome; retain the original observation if available and do not claim an evidence reference that was not created. |
| Composed operation fails after a constituent completes | Preserve completed effects and observations; report remaining or uncertain work without assuming rollback. |
| Provider contract or permissions change | Reassess affected catalog entries, qualification and bindings; do not silently substitute changed semantics or reuse stale authorization. |

Provider failure should not invalidate unrelated capabilities or evidence. However, a shared target or resource may introduce legitimate dependencies that require broader state reconciliation. Recovery preserves the actual effects and limitations of the original operation.

### 9.7 Repository reuse and capability expansion

```mermaid
flowchart LR
    R[Required architectural responsibility] --> E[Existing reusable assets]
    E --> Q[Semantic, dependency, license and trust qualification]
    Q --> A[External MCP integration]
    Q --> B[Native integration]
    Q --> C[Internal component reuse]
    A --> V[Applicable contract conformance]
    B --> V
    C --> V
    V --> K[Admitted capability realization or supporting component]
```

This is the governance relationship for architectural evolution, not an implementation roadmap. A new repository may supply multiple assets. Compatible new realizations extend existing contracts; genuinely new semantics may require an explicitly governed capability extension. A provider update does not automatically qualify for the canonical catalog. A candidate can be admitted for only the operations and contexts it demonstrably supports. Qualification evidence is tied to applicable versions, capability scope and known limitations; changes in those conditions require reassessment of affected claims. Existing qualified components need not be replaced merely because a new candidate exists. An architecture change is justified by a domain requirement, not merely by the interface of an available tool.

---

## 10. Feature and responsibility map

| Feature | Primary architectural owner | Supporting components |
|---|---|---|
| Goal-directed investigation | Agent Control | Domain observations and workflows |
| Endpoint access and protocol routing | Capability Access | Agent and domain MCP interfaces |
| Canonical tool semantics and exposure | Research Domain Server | Gateway access policy, provider catalog |
| Semantic provider selection | Provider Management | Capability model, sessions, contracts |
| Research operation coordination | Domain Services | Providers and shared infrastructure |
| Concrete analysis algorithms | Applicable realization | Existing engines or reusable components |
| Native execution and debugging state | Provider / environment | Domain bindings and observations |
| Target, artifact and project identity | Shared Domain Infrastructure | Provider and environment identity evidence |
| Cross-provider correlation | Domain Services / shared infrastructure | Provider-specific context |
| Evidence and provenance | Shared Domain Infrastructure | Provider observations, agent references |
| Findings and hypotheses | Agent Control | Retained domain evidence |
| Operation identity and constituent outcome tracking | Research Domain Server | Agent host, provider execution and transport correlation |
| Research authorization | Domain and environment boundary owners | Originating principal, agent delegation and gateway access policy |
| Research data lifecycle and transfer | Shared Domain Infrastructure and authorized resource owners | Provider access, environment boundaries and agent context |
| Bounded result delivery | Domain interface and agent integration | Gateway transport limits, evidence retrieval |
| Live events and progress | Provider as producer; domain as contextual mediator | Agent host as consumer |
| Extension and reuse | Extension boundary or appropriate core responsibility | Reuse governance and conformance |
| Security, lifecycle, failure and compatibility assurance | Respective boundary owners under cross-system governance | All layers |

A feature can depend on several components without assigning all of them ownership of the same state or decision. For example, gateway authorization does not substitute for target-level operation authorization, and native session ownership does not grant canonical project authority.

---

## 11. Cross-system governance and assurance

### 11.1 Architecture and contract governance

Defines architectural responsibility boundaries, canonical semantic authority, contract versions, compatibility, extension admission and permitted evolution. The architecture distinguishes compatible additions from changes that alter existing operation meaning. Provider-specific extensions are explicit, namespaced or otherwise distinguishable from common capability contracts.

### 11.2 Software reuse governance

Governs reusable asset applicability, source provenance, licenses, dependencies, version relationships, trust and maintenance responsibility. Reusing useful code does not imply adopting its originating architecture. Reuse must preserve the relevant semantics, constraints and provenance of the selected asset.

### 11.3 Security and trust governance

Applies authentication, access policy, target and operation authorization, isolation, sensitive-data handling, least-privilege resource access, side-effect containment and auditability across boundaries. Gateway access, domain operation authority and environment permissions are distinct enforcement concerns.

External MCP services and target-derived content are trust boundaries. Delegation and composed operations preserve the originating authority and constraints; downstream access must not turn a narrowly authorized request into unrestricted provider authority. Canonical and explicitly exposed provider-native invocation paths remain subject to applicable domain and environment policy; other external activity remains outside URCA guarantees and may invalidate shared state. Tool descriptions, binary strings, decompiled content, event messages and provider output are not inherently trusted agent instructions. Results must retain provenance and be evaluated according to their authority. MCP is not an execution sandbox.

### 11.4 State and evidence assurance

Governs identity consistency, session binding, freshness, evidence lineage, correlation validity, incomplete observations and separation of evidence from interpretations. Project and target boundaries apply to shared research records and references as well as provider operations.

### 11.5 Operational assurance

Governs availability, effect classification, resource lifecycle, concurrency, operation limits, result size, progress, cancellation, failure isolation, uncertain outcomes, recovery and observability. Resource and cost bounds apply to composed operations and repeated attempts, including execution time, computation, storage and model-context consumption. Control, execution, retention and delivery failures remain distinguishable. Operational accountability follows the component that owns the effect or resource.

### 11.6 Compatibility and evolution assurance

Governs interface compatibility, semantic conformance, provider qualification, dependency changes and preservation of stable responsibilities. Compatibility at the MCP transport level does not establish compatibility at the research domain level.

---

## 12. Architectural alignment and invariants

The following are alignment criteria for any eventual implementation. They describe what must remain true, not how code should be written.

| ID | Architectural invariant | Observable alignment condition |
|---|---|---|
| I01 | Domain authority | Canonical operation meanings do not change merely because a provider changes its interface. |
| I02 | Responsibility separation | Gateway routing, semantic provider selection and agent investigation decisions have distinct owners. |
| I03 | Contract-governed integration | Canonical operations invoke qualified realizations; provider-specific behavior is explicitly represented. |
| I04 | Provider independence | Compatible provider additions or replacements do not require unrelated changes in agent or domain contracts. |
| I05 | Three extension mechanisms | External MCP, native software and internal reuse are all supported as architectural options. |
| I06 | Appropriate interfaces | Internal components are not required to become MCP services or dynamically loaded plugins. |
| I07 | Dependency direction | Domain semantics do not depend on provider-specific transport, tool naming or native data formats. |
| I08 | Semantic preservation | Normalization retains relevant distinctions, limitations and applicability. |
| I09 | Explicit state ownership | Agent, domain, provider, target and protocol states are not conflated. |
| I10 | Research identity | Observations and operations are associated with the applicable project, target and execution context. |
| I11 | Evidence integrity | Evidence preserves producing provenance, validity and relevant lineage; interpretations remain distinct. |
| I12 | Temporal validity | Historical observations are not silently represented as current state. |
| I13 | Session continuity | Native bindings, ownership and lifecycle authority remain explicit across provider or connection changes. |
| I14 | Authorized effects | Capability visibility does not imply authority to execute it; effects respect target and resource boundaries. |
| I15 | Truthful outcomes | Unsupported, partial, failed and uncertain outcomes are represented distinctly. |
| I16 | Bounded recovery | Fallback, retry and cancellation do not silently duplicate effects or substitute incompatible state. |
| I17 | Systematic reuse | Existing components may contribute across layers under appropriate contracts and governance. |
| I18 | Controlled evolution | Contract changes, provider updates and new capabilities preserve or explicitly revise established obligations. |
| I19 | Controlled exposure | Native or provider-specific tool access cannot bypass applicable authorization, state and evidence obligations when represented as URCA research operations. |
| I20 | No false completeness | Intended architectural features are distinguished from qualified available functionality. |
| I21 | Operation continuity | Domain operation identity and associated attempts remain distinct from protocol requests; constituent outcomes and effects are attributable. |
| I22 | Authority continuity | Delegation, composition and alternate access paths preserve applicable project, target and effect authority. |
| I23 | External state awareness | Changes outside URCA and incomplete event observation do not silently establish current-state validity or exclusive control. |
| I24 | Independent outcome dimensions | Execution, effects, evidence retention and delivery are not conflated, including partial completion. |
| I25 | Information lifecycle | Artifact and evidence movement, access, retention and release respect scope, provenance and availability semantics. |
| I26 | Version-scoped qualification | Provider and contract qualification is bounded by the relevant operation, context, version and supported semantics. |

### 12.1 Dependency and placement rules

- The Research Domain Server owns semantic ports and domain models; provider adapters depend on those boundaries, not the reverse.
- Gateway infrastructure mediates communication without becoming the domain authority.
- An external provider's native context is represented through bindings, not imported as the canonical state model by default.
- Shared reusable components belong to their actual responsibilities; internal reuse is not forced into a provider abstraction. Extracted provider-specific dependencies must not leak into canonical domain semantics merely because the source component is reused.
- Common capability contracts cover shared semantics, while specialized capabilities retain explicit extensions.
- Governance applies to all invocation paths. An optional native-tool passthrough must be clearly identified; it is not automatically a canonical operation. If it can alter shared state, its effects must remain subject to authorization and reconciliation obligations. Unmediated external actions cannot be assumed to satisfy canonical evidence guarantees.

### 12.2 Scope boundaries

URCA is a research capability system, not a replacement for an LLM, agent framework, debugger, decompiler, OS, hypervisor or generic MCP protocol implementation. It does not claim to make all providers interchangeable, migrate all native sessions, guarantee analysis correctness or eliminate every custom domain integration. It need not normalize every provider-specific tool.

---

## 13. Selected foundations and ownership

| Responsibility | Selected foundation or authority |
|---|---|
| Agent intelligence and orchestration | PentAGI |
| Capability access infrastructure | agentgateway |
| Agent-facing research semantics and canonical contracts | URCA |
| Research capability model and domain services | URCA; reusable implementations where appropriate |
| Canonical research state and evidence semantics | URCA |
| Provider contracts and extension boundaries | URCA |
| Concrete capability realizations | Existing MCP services, native software, internal components and custom functionality |
| Provider-native state | Respective provider |
| Actual target state and environmental resources | Respective target and authorized environment owners |
| Cross-system governance | URCA, with responsibilities enforced by relevant boundary owners |

PentAGI and agentgateway are selected foundations, not permanent definitions of their architectural roles. REA and x64dbg MCP are candidate reusable systems, not authorities over URCA's architecture.

### 13.1 Public repository references

These references identify the software foundations and representative reusable systems discussed in the architecture. They are not a fresh source-code audit or compatibility qualification.

- [PentAGI](https://github.com/vxcontrol/pentagi)
- [agentgateway](https://github.com/agentgateway/agentgateway)
- [vxcontrol Kali MCP reference environment](https://github.com/vxcontrol/kali-linux-image/tree/master/mcp)
- [Reverse Engineer Anything (REA)](https://github.com/morluto/rea)
- [x64dbg-MCP Server](https://github.com/duty1g/x64dbg-mcp-server)
- [Model Context Protocol](https://modelcontextprotocol.io/)

---

## 14. Open architectural decisions and qualification boundaries

The architecture deliberately leaves the following decisions open. Resolving them requires actual requirements or evidence from the selected software, not arbitrary commitments in this note.

| Open decision | Architectural question to resolve |
|---|---|
| PentAGI integration | What is the qualified agent-side integration boundary in the actual deployed version or fork? |
| Domain core reuse | Which REA services, models and infrastructure can be reused directly without importing conflicting ownership? |
| Contract granularity | Which research capabilities deserve common contracts, and which should remain specialized extensions? |
| State persistence and authority | Which components retain authoritative canonical records, and how are external evidence references represented? |
| Session semantics | What session ownership and concurrency guarantees are possible with each provider and shared target? |
| Provider selection | Which capabilities permit interchangeable realizations, and which require explicit binding or user choice? |
| Provider-native access | Under what circumstances may qualified native tools be exposed outside the common capability catalog? |
| Environment and artifact access | What access, identity and isolation boundaries are required across hosts, containers and VMs? |
| Event and operation semantics | Which hosts and providers support events, progress, cancellation and reliable completion observation? |
| Contract and provider compatibility | What supported versions, behavioral guarantees and evidence limitations can be established? |
| Physical topology and technology | Which process boundaries, languages, storage systems and deployment models satisfy the architecture? |
| Delegated authority | How can the actual agent host, gateway and providers preserve scoped authority across delegation and composition? |
| Operation continuity | Which execution and recovery semantics can be supported given actual provider guarantees, especially for externally controlled targets? |
| Information lifecycle | What retention, transfer, model-service disclosure and resource policies apply to research data? |

These are unresolved design choices, not missing implementations disguised as completed features. The note does not prescribe a database, plugin loader, SDK, service protocol version, deployment topology or migration sequence. Qualification of the actual repositories and interoperability is separate from architectural completeness.

---

## 15. Architecture summary

URCA separates the agent's investigation decisions from communication infrastructure, canonical research semantics and concrete capability realization. PentAGI and agentgateway provide reusable foundations. The Research Domain Server owns the research contracts, domain services, canonical state, evidence and provider coordination. External MCP integration, native software integration and internal implementation extension provide complementary reuse paths.

The stable architecture governs how reusable assets participate, without requiring the system to inherit their entire repository structure or reinvent their existing algorithms. State, identity, effect, evidence, trust and failure models define the consistency that a gateway alone cannot provide.

**Status:** v0.4 proposed review candidate. The architecture is sufficiently defined for evaluating alignment of candidate components, but repository-specific coverage, implementation conformance and runtime interoperability remain unverified.
