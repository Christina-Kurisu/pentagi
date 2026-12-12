# Unified Research Capability Architecture (URCA)

**Version:** v0.6-R1  
**Status:** Proposed architecture — post-audit Research Domain MCP Server review candidate  
**Scope:** Logical architecture, features, responsibilities, interfaces, information ownership, operational workflows, extension mechanisms and architectural alignment criteria.  
**Selected foundations:** PentAGI and agentgateway. **Primary reuse references:** REA (research domain and composition), ToolHive vMCP (remote MCP infrastructure), and existing RDS code / an appropriate MCP SDK (protocol and operation infrastructure).  
**Preserved baseline:** URCA v0.5, including its six architectural regions, three extension mechanisms, seven workflow families, remote-provider reference deployment, and I01–I30. This revision refines the complete Research Domain MCP Server and its Research Domain Core, establishes REA as the primary research-domain reuse reference, and adopts an incremental, researcher-directed capability and operation catalog. It retains implementation and repository qualification boundaries. R1 clarifies responsibility ownership, assistant authority, incremental admission and reuse boundaries without changing the established subsystem structure.

> This note defines the intended architecture and behavior of the system. It is not an implementation specification, deployment guide or development plan. The reference deployment describes placement and communication boundaries, not a mandatory physical topology or installation procedure. Named repositories are selected foundations or candidate sources of reusable functionality; their full compatibility and operational coverage are not asserted.

---

## 1. Purpose and design direction

URCA is an extensible capability architecture for AI-assisted reverse engineering, program analysis, debugging and authorized security research. It separates the agent that decides what to investigate from the domain system that defines research operations and the software that performs those operations.

The fundamental design problem is not a shortage of tools. It is the inconsistency that arises when independently developed tools define their own operation names, target models, session lifecycles, output formats and assumptions. Directly accumulating such tools can make agent behavior dependent on particular repositories and make cross-tool investigations difficult to maintain.

URCA owns the stable architectural responsibilities and research semantics while reusing existing implementations wherever they satisfy those responsibilities.

The primary use case is assistance to a human researcher, not autonomous investigation. The assistant supports reasoning and chooses requested actions under researcher direction; the Research Domain Server executes admitted, bounded operations and compositions. Automatic provider selection, validation, result processing and session coordination are operational automation, not independent goal pursuit. No LLM, autonomous investigation loop, generalized workflow engine or distributed scheduler is required inside the RDS. The researcher may discover, select and define additional capabilities and operations incrementally as actual research needs emerge.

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
│   └── 02.2 Research Domain MCP Server (RDS)
│       ├── MCP Interface System
│       ├── Research Domain Core
│       │   ├── Capability System
│       │   ├── Operation Processing System
│       │   ├── Research State System
│       │   ├── Evidence Management System
│       │   └── Provider Management System
│       ├── Provider Integration System
│       ├── Shared Technical Infrastructure
│       ├── Server Composition & Lifecycle
│       └── Cross-System Governance & Assurance (local application)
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
      subgraph D[Research Domain MCP Server]
        I[MCP Interface System]
        subgraph DC[Research Domain Core]
          S[Operation Processing]
          M[Capability System / provider contracts]
          R[Provider Management]
          E[Research State]
          EV[Evidence Management]
          S --- M
          S --- R
          S --- E
          S --- EV
          R --- E
        end
        PI[Provider Integration System]
        INF[Shared Technical Infrastructure]
        BOOT[Server Composition and Lifecycle]
        I --- S
        M --- PI
        R --- PI
        INF -.- DC
        BOOT -.- DC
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
    PI --- X
    PI --- N
    PI --- K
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

Solid unlabelled links show logical associations, not mandatory network hops. Region 03 is a mechanism view: its adapter branches refine the RDS Provider Integration System where hosted there, rather than adding a second adapter hop. The placement of other integration components is determined by the responsibility they realize. The internal extension branch depicts capability realization; reusable components may also contribute directly to the domain core and other appropriate regions. Governance is cross-cutting, not a final execution stage. The diagram does not prescribe physical process or deployment boundaries.

### 2.2 Simplified reference deployment

The preferred initial deployment is a centralized Research Domain Server (RDS) connected to independently running research providers in analysis environments. Existing dedicated MCP servers are execution providers in this architecture: they may manage their own local sessions, coordinate engines and perform work. No universal worker runtime, distributed scheduler or VM orchestration service is required initially.

```mermaid
flowchart TB
    subgraph C[Central control machine — reference placement]
      A[PentAGI: agent control]
      G[agentgateway: MCP access and routing]
      subgraph R[Research Domain Server]
        I[Agent-facing MCP server interface]
        subgraph D[Research Domain Core]
          P[Provider management and contracts]
          O[Other core subsystems]
          O <--> P
        end
        X[Remote MCP clients and provider adapters]
        I <--> O
        P <--> X
      end
      A <-->|MCP| G
      G <-->|MCP| I
    end
    subgraph V1[Analysis VM — static analysis]
      B[Remote endpoint or bridge if needed]
      REA[REA MCP service]
      ENG[Local analysis engines and artifacts]
      B <--> REA
      REA <--> ENG
    end
    subgraph V2[Analysis VM — user-mode debugging]
      DB[x64dbg MCP endpoint or bridge]
      XD[x64dbg and debuggee context]
      DB <--> XD
    end
    subgraph V3[Analysis VM — kernel debugging]
      W[WinDbg provider adapter or suitable remote interface]
      WD[WinDbg / DbgEng]
      W <--> WD
    end
    T[Authorized target VM or other target environment]
    X <-->|Remote MCP| B
    X <-->|Remote MCP| DB
    X <-->|Qualified remote interface| W
    WD <-->|Debugging connection| T
```

The diagram illustrates possible provider placement, not a required number of VMs or a claim that any named repository offers the depicted network transport out of the box. Providers can share a VM; the control system can be split across hosts; static artifacts can be transferred or referenced; a debugger can be on a different machine from its target. Existing providers may themselves use remote engines.

| Placement | Responsibility |
|---|---|
| Central control | Agent orchestration, MCP access, canonical capability management, cross-provider coordination, canonical research sessions and evidence |
| Provider execution environment | Provider-native state, local analysis/debugging resources and execution, provider-specific management |
| Target environment | Actual investigated runtime or system; may coincide with or differ from the provider environment |

The logical six-region model in §2 remains authoritative. This deployment is a placement view across those regions, not a seventh mandatory architectural layer.

---

## 3. Agent Control Layer

### 3.1 Agent Intelligence & Orchestration — PentAGI

The human researcher owns investigation goals, scope and decision authority. The assistant supports goal-directed investigation: proposing what to investigate, why a capability is needed, how evidence changes an interpretation and what action should follow, within delegated scope. Bounded multi-operation assistance may proceed under that scope without requiring a new human approval for every read-only call; consequential effects remain governed by applicable authorization and approval policy.

**Architectural responsibilities and intended features:**

- Researcher-directed goals, tasks, plans, delegation and investigation progress.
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

The Research Domain Server (RDS), also called the Research Domain MCP Server, is the domain-specific MCP service exposed to agentgateway. It comprises the MCP Interface System, Research Domain Core, Provider Integration System, Shared Technical Infrastructure, Server Composition & Lifecycle, and locally applied cross-system governance. The Research Domain Core is the stable semantic authority. It defines the domain-facing meaning of research capabilities, coordinates compatible implementations and maintains canonical research representations. Provider integration components act as MCP clients or other appropriate interface consumers when communicating with downstream providers.

The RDS is not a generic MCP proxy: it owns research semantics and cross-provider coordination while reusing provider-native management and execution. The MCP interface, domain core and adapters are logical responsibilities, not necessarily distinct processes.

#### 4.2.1 Agent-facing MCP Server Interface

Exposes what agents may request and the meaning of returned outcomes as defined by the core. The interface is an actual MCP server boundary in the reference deployment, with an MCP tool catalog/registry, discovery, request parsing, schema validation, handler dispatch, result serialization, protocol-session handling and protocol error processing as applicable. An existing MCP SDK or framework may realize these functions.

The domain core supplies research-specific input validation, applicability and authorization decisions, provider selection, research outcome interpretation and evidence handling. Protocol validation does not establish domain validity; protocol session identity is not research session identity.

The interface projects core-owned operation identities, descriptions, schemas, prerequisites, effects, applicability, availability, result/error semantics and contract versions into MCP representations. It owns protocol naming, registration and delivery, not an independent definition of research semantics. Unsupported protocol features are not assumed.

An agent-facing operation may invoke one provider operation, combine multiple provider operations or execute domain logic without a provider call. The agent-facing interface is not a mechanical copy of the provider tool catalog.

#### 4.2.2 Canonical Capability Model

Within the Capability System (§4.2.9), this model defines the semantic identity, families, dependencies, applicability, effects and compatibility of research capabilities independently of particular software products.

A defined capability, an advertised tool and an available realization are distinct. A domain-local handler may realize an operation without a provider registration; provider-backed operations require an applicable qualified realization. A capability can be defined without an implementation, supported only for certain target types, temporarily unavailable, or available with limited coverage. Discovery must not imply unrestricted permission or successful execution.

Provider-specific capabilities remain explicitly identified when they cannot be faithfully described by a shared abstraction. Canonical capability identity and contract version are distinct from an exposed tool name, provider tool identity and provider implementation version. Semantic support, target applicability, operational readiness and caller authorization are separate dimensions; the term availability denotes their effective combination for a particular request, not an intrinsic provider property.

#### 4.2.3 Research Domain Services

These services are capability implementations and shared operation/state/evidence services within the Core, not a separate subsystem. The following families describe potential domain coverage.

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

These are non-exhaustive capability families, not a mandatory implementation backlog or a guaranteed inventory of existing MCP tools. Families may be extended when justified by research needs. Domain workflows encapsulate bounded, reusable research operations; the assistant supports investigation strategy under researcher direction. See §4.2.10 for incremental catalog development: use qualified existing operations first and add researcher-defined operations later.

#### 4.2.4 Shared Domain Infrastructure

This inherited responsibility is realized by Research State, Evidence Management, Provider Management and Operation Processing within the Core (§4.2.9), not by an additional infrastructure subsystem. It maintains common information and research-state semantics:

- Project, target, artifact, operation, provider and session identity.
- Analysis and runtime session context, native bindings, ownership and validity.
- Artifact references, locations, versions, availability and authorized access.
- Evidence retention, lineage, retrieval, normalized and original observations.
- Correlation records, temporal context, freshness, limitations and uncertainty.
- Persistent research context, isolation between projects and explicit sharing boundaries.

This infrastructure owns canonical representations, not every underlying byte or native object. Artifacts and evidence may be stored or accessed through external resources, provided their identity and provenance remain coherent. Persistent research records are distinct from the agent's temporary context window and from transport-session state.

#### 4.2.5 Provider Management

Resolves the implementation that can satisfy a domain operation within a particular context.

Features: provider registration and identity; capability discovery; applicability and compatibility; provider selection; session binding; provider readiness; provider lifecycle and ownership awareness; limitation reporting; failure isolation; and conformance awareness. Operation Processing coordinates admission, concurrency, cancellation and recovery; Provider Management supplies resource/binding constraints and coordinates provider-specific lifecycle decisions. Provider Integration performs native communication and reports observed health and outcomes. Research State owns canonical session and operation records.

Provider selection respects existing native session bindings. Compatibility is assessed for the requested operation, its required semantics, coverage, effects and context rather than merely for a provider as a whole. A realization may require several compatible providers; selection must preserve their dependencies and binding constraints. Provider discovery and registration do not establish qualification. Equivalent operation names are not enough to establish interchangeability. A provider change may require a new analysis context, explicit state transfer or a new observation; session-bound operations must not silently switch to an unrelated provider.

##### 4.2.5.1 Provider Discovery & Capability Integration

This explicit responsibility within Provider Management transforms remote provider advertisements into usable, qualified research capabilities. It is not a separate mandatory service or autonomous agent.

| Discovery facet | Information and authority |
|---|---|
| Endpoint and provider identity | Configured or admitted endpoint, provider identity/version when known, environment and transport |
| Protocol features | Negotiated MCP features and advertised tools; optional resources, prompts and catalog change support where offered |
| Tool and utility inventory | Tool names, descriptions, input schemas, advertised output schemas where supplied, auxiliary and lifecycle operations |
| Research semantics | Capability family, intended meaning, prerequisites, required context, expected effects and result interpretation |
| Compatibility and limitations | Supported target types, architectures, versions, operation coverage, access requirements and native dependencies |
| Operational availability | Reachability, readiness, session validity, target access, authorization and known limitations |
| Integration mapping | Correspondence to an existing canonical operation, explicitly provider-specific extension or unadmitted functionality |

An MCP client can retrieve the advertised tool catalog through `tools/list`, invoke tools through `tools/call`, and observe catalog-change notifications if supported. Optional resource/prompt discovery supplies additional context only where offered. An endpoint must first be known and authorized; tool discovery is not automatic network-wide provider discovery.

Tool metadata is a provider advertisement, not proof of semantic compatibility, safety, target access, complete feature coverage or readiness. Qualification may use documentation, source inspection, explicit mappings, configuration and controlled tests. AI assistance is optional for classification or integration design; an LLM is not required in the core, and generated mappings are not automatically authoritative. Discovery must not execute arbitrary or state-changing tools merely to infer their semantics.

##### 4.2.5.2 Catalog and registry boundaries

| Logical catalog or registry | Owner | Meaning |
|---|---|---|
| MCP endpoint access configuration | agentgateway | Endpoints accessible to the agent through the gateway |
| Provider inventory and advertised tools | RDS Provider Management (Provider Integration supplies observations) | Downstream endpoints, provider identity, raw tool descriptions and supported protocol features |
| Qualified provider capability registry | RDS Provider Management | Admitted capability realizations, mapping, constraints, version, environment, bindings and qualification evidence |
| Canonical capability registry | RDS Capability System | Stable capability and operation identities, contracts, handlers and admitted provider-scoped operation definitions; canonical semantics remain independent of concrete providers |
| Agent-facing tool registry | RDS MCP interface, governed by the domain core | Exposed canonical operations and explicitly admitted provider-specific tools |

These are logical information responsibilities; a shared implementation or storage system may realize multiple registries. Discovered, qualified, exposed and currently invocable are distinct conditions. Registration alone is not qualification. Availability and authorization must be checked in the relevant context at invocation.

##### 4.2.5.3 Two exposure paths

- **Canonical operations:** the domain resolves an operation to one or more compatible qualified providers, respecting context and bindings. Provider-specific names and schemas are mediated by adapters; adding a compatible realization need not change the agent-facing contract.
- **Provider-specific operations:** useful specialized or not-yet-normalized functionality can be exposed through explicit provider-scoped tools after admission. Their native semantics and constraints remain visible. Controlled forwarding does not bypass domain authorization, session reconciliation, effect or evidence obligations.

An internal utility may remain private to an adapter or domain workflow; discovery does not imply that every tool needs agent-facing exposure. A provider-specific operation can later be promoted to a common capability through governed contract evolution, not silent reinterpretation.

For example, `research.get_function` and `rea.specialized_tool` are illustrative names for the two exposure paths, not assertions about actual provider tool names.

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

#### 4.2.8 Complete server architecture (internal refinement)

This is the logical ownership structure of the complete RDS, not a mandatory package layout or separate process topology. The five-subsystem Research Domain Core is preserved as a nested unit; §4.2.1–§4.2.7 define inherited semantic obligations and are mapped into this structure rather than duplicated as parallel owners.

```text
Research Domain MCP Server
├── 01 MCP Interface System
│   ├── MCP Protocol & Transport
│   ├── Tool Definition & Exposure
│   ├── Tool Registry & Discovery
│   ├── Request Handling & Dispatch
│   ├── Response Processing & Delivery
│   └── Protocol Session & Notification Management
├── 02 Research Domain Core
│   ├── Capability System
│   ├── Operation Processing System
│   ├── Research State System
│   ├── Evidence Management System
│   └── Provider Management System
├── 03 Provider Integration System
│   ├── External MCP Provider Integration
│   ├── Native Software Provider Integration
│   ├── Internal Capability Realizations
│   └── Shared Provider Communication
├── 04 Shared Technical Infrastructure
│   ├── Persistence & Storage
│   ├── Configuration & Secrets
│   ├── Security Infrastructure
│   ├── Logging & Observability
│   ├── Resource Management
│   └── Shared Technical Utilities
├── 05 Server Composition & Lifecycle
│   ├── Component Construction
│   ├── Dependency Wiring
│   ├── Server Initialization
│   ├── Health & Readiness
│   └── Shutdown & Resource Cleanup
└── 06 Cross-System Governance & Assurance
    ├── Architecture & Dependency Governance
    ├── Contract & Compatibility Governance
    ├── Security & Trust Assurance
    ├── Operational Assurance
    └── Testing & Conformance
```

| Subsystem | Responsibility and boundary |
|---|---|
| MCP Interface System | Serve MCP; negotiate transport/protocol; project domain-owned contracts into tool schemas and registration; handle discovery, parsing, protocol validation, dispatch, serialization, errors and notifications. Do not own research semantics, provider selection or research session identity. |
| Research Domain Core | Own capability and provider contracts, operation admission/execution/completion, canonical research state, evidence and semantic provider management. Remain independent of concrete MCP frameworks, provider formats and storage engines. |
| Provider Integration System | Implement domain-owned provider contracts through external MCP adapters, native software adapters or internal realizations. Translate native inputs/outputs and errors, manage technical connectivity and report native context and limitations. Do not independently decide semantic compatibility or canonical state ownership. |
| Shared Technical Infrastructure | Realize persistence, configuration, credentials, identity/security mechanisms, logging, tracing, technical resource bounds and utilities. Core owns semantic rules for records, access, lifecycle and evidence. |
| Server Composition & Lifecycle | Construct and wire services, register configured realizations and capabilities, initialize MCP exposure, monitor readiness, reconcile in-flight work and release only owned resources at shutdown. Optional providers need not prevent unrelated operations from being served. |
| Cross-System Governance & Assurance | Apply §11 and §12 locally through contracts, dependency rules, policy, qualification and conformance tests. This is cross-cutting, not a separate mandatory runtime service. |

The preferred initial realization is a modular monolith with hexagonal (ports-and-adapters) boundaries and independently deployed providers. It is a design preference, not a prescribed programming language or physical deployment. Provider adapters implement core-owned ports; technical infrastructure implements core-owned technical ports where needed; the MCP interface calls the core's application interface; the composition root knows concrete implementations and injects them. Core logic does not construct REA or depend on a particular provider, protocol or persistence engine.

The Provider Integration System realizes the appropriate portion of URCA's region 03 within the RDS application boundary. Region 03 describes logical integration mechanisms, while the RDS structure describes application ownership and placement; they do not introduce two competing adapter systems. Reused components that implement core responsibilities belong to the core rather than being forced into the provider integration system.

#### 4.2.9 Research Domain Core (preserved internal architecture)

```text
Research Domain Core
├── 01 Capability System
│   ├── Capability Definitions & Contracts
│   ├── Capability Registry
│   ├── Capability Implementations
│   └── Provider Contracts
├── 02 Operation Processing System
│   ├── Input Processing
│   ├── Execution Coordination
│   └── Output Processing
├── 03 Research State System
│   ├── Research Identity
│   ├── Research Context
│   ├── Session Management
│   └── Operation State
├── 04 Evidence Management System
│   ├── Observation & Evidence Models
│   ├── Evidence Construction
│   ├── Evidence Registry & Retention
│   ├── Provenance, Correlation & Validity
│   └── Evidence Retrieval & Views
└── 05 Provider Management System
    ├── Provider Registry
    ├── Discovery & Qualification
    ├── Provider Selection & Routing
    └── Provider Bindings & Availability
```

| Subsystem | Components and responsibilities |
|---|---|
| Capability System | Own stable capability identities, versioned operation contracts (typed input/output, prerequisites, effects, applicability and bounds), registry of definitions/handlers, domain-specific implementations and typed provider ports. Capability implementations may invoke providers, compose bounded operations or perform internal computations. |
| Operation Processing System | Provide shared admission, immutable intent, duplicate handling, execution coordination, dispatch, operation/attempt tracking, native-resource concurrency constraints, timeout and cancellation handling, result interpretation coordination, completion, uncertainty and bounded result delivery. Invoke capability-specific logic and evidence/state services; do not duplicate their semantic ownership. |
| Research State System | Maintain canonical project, target, artifact, execution-context, session and operation identities and records. Own session context, lifecycle authority and operation-state representation. Provider Management owns the provider-binding association and its qualification/readiness; Research State references it and owns canonical session lifecycle and validity. Evidence Management owns the validity of individual observations and correlations. Changes in one authority trigger scoped reconciliation in the others, not duplicate authoritative records. Native state remains provider-owned. |
| Evidence Management System | Own shared observation/evidence semantics, evidence construction and validation, original and normalized records, retention, lineage, correlation records, observation/correlation validity and retrieval. Capability System owns the capability-specific input/output types and interpretation rules. Capability-specific logic interprets facts; evidence services enforce common evidence semantics. Correlation algorithms may be capability implementations. Findings and hypotheses remain assistant/researcher interpretations. |
| Provider Management System | Own provider inventory, discovered catalog, qualified realization registry, deterministic selection/routing, native binding associations, readiness and limitations. Use Provider Integration for native communication. Do not duplicate provider-native engine supervision. |

The operation-processing lifecycle is shared but not a single universal research algorithm. Protocol parsing/serialization belongs to the MCP Interface; common domain admission and completion belong to Operation Processing; capability-specific validation, workflows and typed result interpretation belong to Capability System; native request/result conversion belongs to Provider Integration. Evidence Management retains observations and Research State records operation outcomes. A common outcome envelope carries operation/context identity, contract version, execution/effect/retention status, provenance, limitations and evidence references alongside a capability-specific typed payload. It does not flatten every capability into an untyped generic result.

Use a small explicit registry and configured provider instances initially. The four RDS-local catalog authorities in §4.2.5.2 remain distinct (capability registry, provider inventory, qualified provider realizations, and exposed MCP registry); they may share persistence. The agentgateway endpoint access configuration is a fifth, external authority, not an RDS registry. Capability metadata and domain exposure policy are the source for MCP tool projection. Registration is not qualification or readiness. No automatic mirroring of native catalogs is required.

```mermaid
flowchart TB
    A[Assistant / agentgateway] <-->|MCP| M[MCP Interface System]
    subgraph Core[Research Domain Core]
      O[Operation Processing]
      C[Capability System]
      S[Research State]
      E[Evidence Management]
      P[Provider Management]
      O --- C
      O --- S
      O --- E
      C --- P
      P --- S
    end
    M <--> O
    P <-->|Selection and binding| X[Provider Integration System]
    C <-->|Provider contract invocation| X
    X <-->|MCP or native interface| R[Concrete providers]
    T[Shared Technical Infrastructure] -.- Core
    B[Server Composition and Lifecycle] -.- Core
    B -.- M
    B -.- X
```

Links represent logical cooperation, not an obligatory call sequence. Internal computations need not use an external provider. Governance applies across the view. See §9.2 for the invocation sequence and §8 for inherited state/evidence/outcome semantics.

#### 4.2.10 Incremental capability and operation catalog

**The architecture is stable; the capability and operation inventory is deliberately open.** Do not require a comprehensive capability taxonomy or a complete set of operations before building or using the server. The researcher will continue finding and defining useful operations later. Existing operations discovered in REA, other providers or the current RDS are the preferred starting material, rather than designing replacements without a demonstrated gap.

A capability is a semantic family or unit of research functionality. An operation definition specifies an invocable action with a contract; a realization implements it; an operation instance is a particular invocation. A provider-advertised MCP tool is a candidate operation source, not necessarily a canonical operation. A domain handler may reuse an existing operation directly through an admitted provider-specific interface or adapt it to a canonical contract. Do not normalize a useful specialized operation prematurely or silently change its semantics.

| Starting material | Current disposition |
|---|---|
| `artifact_inspect` | Existing file-analysis operation reported in the supplied RDS implementation description. Preserve working semantics and qualify actual contract/implementation against source. |
| Function-analysis operations | Candidate reuse family from REA and existing static-analysis providers. Discover exact operation names, schemas, effects and support before admitting specific entries. `function_analysis` is a capability grouping, not a verified MCP tool name. |
| Runtime status observation | Earlier RDS debugger profile reported by the researcher; preserve or recover the implementation where applicable. `runtime_status` is a proposed grouping/identifier, not a verified exposed tool name. |
| Runtime module observation | Earlier RDS debugger profile reported by the researcher; preserve or recover its implementation where applicable. `runtime_modules` is a proposed grouping/identifier, not a verified exposed tool name. |
| Other discovered native/provider operations | Record exact native identity and source; admit selectively when needed and qualified. |
| Researcher-defined future capabilities and operations | Open extension set; add according to actual research needs. No completeness or exhaustive advance definition required. |

This is a seed inventory, not an authoritative list of implemented or currently callable tools. The current RDS source and deployed provider catalogs were not inspected in this revision. Names used in architecture examples remain illustrative unless independently established.

Catalog evolution: select an existing or discovered operation (or a researcher-defined need) → record source/native identity and version when applicable → assess semantics, prerequisites, effects, bounds and results → choose a proposed canonical mapping, preserved contract, provider-scoped definition or new operation definition → qualify the implementation in the intended context → admit/register the operation and realization as applicable → expose under policy. An existing qualified operation need not be requalified merely because it is reused within its established scope. Unqualified entries remain discoverable inventory rather than executable canonical claims. Admission does not guarantee current availability or authorization. Later researcher definitions can extend existing contracts, introduce new compatible contracts, or explicitly revise them with versioning. This process may be manual, assisted or partly automated; the core does not autonomously invent or approve research operations.

A minimal operation record identifies its capability, operation name/version, source/native mapping if applicable, input/output types, required context, effects, bounds, handler or provider realization, qualification status and exposure policy. Additional metadata is introduced when needed. Maintain this as an evolving catalog separate from the stable architecture; avoid duplicating provider catalogs or creating placeholder implementations for every family in §4.2.3. A useful discovered operation may retain its native schema and explicitly provider-scoped identity, with a thin admitted handler enforcing shared admission, context, effects, outcome and evidence rules. It does not require a new generalized provider port or canonical result taxonomy merely to be usable. Reuse an existing operation contract where faithful; create a new common abstraction when there is a research need, not simply because a native tool exists. Internal operations qualify their handler rather than a fictitious external provider.

For initial use, one working operation and its qualified realization can exercise the shared lifecycle, context, evidence and exposure boundaries. Add capabilities and providers incrementally. Missing optional capabilities do not block unrelated admitted operations; required safety, identity and truthful outcome checks are not optional. The seed inventory does not require a separate implementation of every listed family or a complete catalog before the server can operate.

---

## 5. Extension & Integration Layer

URCA supports the three selected extension mechanisms. The mechanisms differ in the integration boundary, not necessarily the kind of research capability supplied.

### 5.1 A — External MCP Provider Integration

Reuses an existing MCP service as a capability realization. A provider adapter mediates the domain contract and the external MCP interface, including operation mapping, invocation, result interpretation, native session context and provenance.

Candidate examples include REA, x64dbg MCP and other specialized analysis MCP servers. The existing server can remain independently developed and need not adopt URCA internally. Its actual tool coverage and protocol compatibility remain subject to qualification.

#### 5.1.1 Remote provider connectivity

The RDS uses a downstream MCP client and, where needed, a semantic adapter to consume an independently deployed MCP service. This is different from the upstream MCP server interface exposed to agentgateway. Direct downstream connections or separately qualified gateway routes are permitted under §4.1; a remote connection does not require a second agent-facing gateway.

| Provider interface | Integration pattern |
|---|---|
| Network-capable MCP endpoint | Connect using its qualified MCP network transport and authentication mechanism |
| Local stdio MCP process | Use a suitable remote hosting/bridge or remote process connection that preserves the MCP session and lifecycle requirements |
| Native research software without a suitable MCP endpoint | Use a native provider adapter with a qualified remote interface, or an existing supported remote software interface |

Remote adapters translate identity, input, output, error and session semantics when necessary; they do not need to reproduce a provider's internal management or analysis algorithms. A local bridge, when needed, handles transport adaptation and may host the provider process; it does not by itself establish research semantics, target permissions or a generalized worker system. A transport bridge and a semantic adapter are distinct responsibilities even if implemented together.

Provider endpoints, credentials, session lifetimes, transport limits and resource locations must be qualified. Do not assume that a stdio-based MCP server is directly reachable over a network or that a network-capable server is safe to expose publicly.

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

### 7.1 Execution providers and optional worker infrastructure

An execution provider is the concrete service or software that realizes research capabilities. The term **remote execution provider** includes dedicated MCP servers such as REA or x64dbg MCP, as well as native tools accessed through suitable remote interfaces or adapters. A provider may be a unified system with internal management and execution, not merely a stateless tool wrapper.

| Component | Owns | Does not inherently own |
|---|---|---|
| RDS Provider Management | Provider registration, qualification, selection, bindings, cross-provider coordination | Provider-native execution state or VM provisioning |
| REA-like unified provider | Its own supported local management, analysis sessions, engine coordination and execution | URCA canonical cross-provider semantics |
| Debugger provider | Debugger operations and native context as supported by its integration | Global research coordination |
| Execution environment | VM/host resources, isolation and target accessibility | Canonical research state |
| Optional worker infrastructure | Provider process supervision, scheduling, provisioning and resource placement when required | Canonical capability meaning |

The preferred initial design uses independently deployed, reachable providers with configured environments. The RDS does not need a universal execution worker protocol, central process launcher or distributed job scheduler simply to invoke existing remote services. Add generalized worker infrastructure only if requirements such as dynamic provisioning, automatic process recovery, resource scheduling or centralized provider hosting justify it. Provider health and binding awareness remain RDS responsibilities even without a worker system.

REA and x64dbg MCP are candidate execution providers, not verified deployment-ready services for every VM or target. WinDbg/DbgEng is a native debugging facility, not assumed to be an MCP server; it needs an appropriate interface. A provider may delegate to further local or remote engines without changing the top-level URCA ownership boundaries.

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

#### 9.1.1 Remote provider onboarding and ongoing discovery

```mermaid
flowchart TD
    A[Configure or admit provider endpoint] --> B[Connect and identify protocol features]
    B --> C[Discover advertised tools and supported optional interfaces]
    C --> D[Explore documentation and capability requirements]
    D --> E[Qualify semantics, effects, context and version]
    E --> F{Admissible mapping?}
    F -->|Canonical| G[Register qualified realization]
    F -->|Specialized| H[Register explicit provider-specific extension]
    F -->|Not established| J[Retain discovery record; do not expose as qualified]
    G --> I[Expose authorized and applicable tools]
    H --> I
    I --> K[Track catalog changes, health, bindings and constraints]
    K -->|Affected assumptions change| D
```

The workflow is logical rather than an implementation algorithm. Provider onboarding may be partly manual or automated. An existing qualified mapping may be reused when its evidence and version remain applicable. Controlled tests are distinct from passive discovery and require appropriate authorization. Unrecognized tools may be retained as discovery records without being exposed or invoked. The agent-facing tool catalog is derived from domain admission and access policy, not blindly mirrored from downstream providers.

#### 9.1.2 Remote invocation example

For an illustrative request to obtain static function information, PentAGI calls the RDS canonical MCP operation through agentgateway. The RDS validates the research context, selects a qualified REA realization and resolves the relevant artifact and native analysis binding. Its adapter invokes REA over the available remote interface. REA coordinates its own engine and session to obtain the result. The RDS receives the result, preserves the provider context and limitations, interprets the outcome and retains evidence where applicable before returning an MCP response through agentgateway.

A later runtime observation may be fulfilled by an x64dbg MCP provider in a different VM, provided the correct target and session bindings are available. Static-to-runtime correspondence is a domain correlation, not an automatic equivalence between provider-native addresses. Neither operation requires a generalized worker scheduler simply because execution occurs remotely. The example describes an intended cooperation model, not verified tool availability or repository compatibility.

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

The realization can use mechanism A, B, C or a composition. The domain associates admission, execution attempts, constituent outcomes and returned evidence with the research operation identity. It checks applicable authorization and context at the point of execution, not only at catalog discovery. Composed workflows preserve per-operation constraints and partial effects; they do not imply transactionality or automatic rollback. A purely internal domain computation may not require a separate provider. The assistant interprets delivered results through the agent host and proposes or performs follow-up within the researcher-authorized task and effect boundaries. Domain state updates must reflect observed outcomes, including uncertain completion, rather than assume that every request succeeds.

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

Notifications do not automatically initiate a new LLM reasoning cycle. The agent host controls that behavior within the researcher-authorized assistance mode; notifications are not new investigation authority. A transport notification, a research event and a completed operation are distinct. Long-running operations have identifiable status and outcome semantics; cancellation requests do not guarantee that native work or target effects have stopped. Events may be delayed, duplicated, missed or delivered out of order. An event is evidence of what the source reported, not proof of a complete current-state view; a detected gap or reconnect may require a fresh observation before a dependent operation. Event context, access scope and operation association must be preserved where available.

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
| Investigation goals and decisions | Human researcher; delegated assistance in Agent Control | Domain observations and workflows |
| Endpoint access and protocol routing | Capability Access | Agent and domain MCP interfaces |
| Canonical operation semantics | Core Capability System | Provider Management, researcher-defined requirements |
| MCP tool exposure | MCP Interface System (core-governed) | Capability registry, gateway access policy |
| Semantic provider selection | Provider Management | Capability model, sessions, contracts |
| Upstream MCP tool registration and protocol processing | RDS MCP interface | Domain exposure decisions and operation handlers |
| Downstream catalog discovery and connectivity | Provider Integration System (native communication); Core Provider Management (inventory) | MCP clients, provider endpoints, optional bridges |
| Capability qualification and mapping | Provider Management / domain core | Provider documentation, evidence, adapter mappings and canonical contracts |
| Remote provider-native execution | Concrete provider | Native engines and authorized environment |
| Optional worker lifecycle and scheduling | Worker infrastructure if introduced | Environment owners and provider management |
| Research operation coordination | Core Operation Processing System | Capability handlers, providers, state/evidence services |
| Concrete analysis algorithms | Applicable realization | Existing engines or reusable components |
| Native execution and debugging state | Provider / environment | Domain bindings and observations |
| Target, artifact and project identity | Core Research State System | Provider and environment identity evidence |
| Cross-provider correlation | Core Evidence Management (records); Capability System (algorithms) | Research State, provider-specific context |
| Evidence and provenance | Core Evidence Management System | Provider observations, capability interpretation, technical storage |
| Findings and hypotheses | Human researcher / Agent Control | Retained domain evidence |
| Operation identity and constituent outcome tracking | Core Research State (records); Operation Processing (transitions and coordination) | Agent host, provider execution and transport correlation |
| Research authorization | Domain and environment boundary owners | Originating principal, agent delegation and gateway access policy |
| Research data lifecycle and transfer | Core Research State / Evidence Management and authorized resource owners | Technical storage, provider access, environment boundaries and agent context |
| Bounded result delivery | Core Operation Processing (semantic bounds); MCP Interface (protocol delivery) | Gateway transport limits, evidence retrieval, agent integration |
| Technical persistence and resource support | Shared Technical Infrastructure | Core-owned ports and semantic rules |
| Service construction, readiness and shutdown | Server Composition & Lifecycle | MCP Interface, Core, Provider Integration, Technical Infrastructure |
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
| I27 | Remote provider independence | Existing providers may manage and execute their own work remotely without requiring a universal worker runtime or duplicate native management. |
| I28 | Discovery and admission separation | Advertised tools are distinguished from qualified realizations and controlled agent-facing exposure. |
| I29 | Protocol and domain separation | Upstream MCP serving, downstream MCP consumption and semantic qualification remain distinguishable even when co-hosted. |
| I30 | Placement independence | Control, provider and target locations remain explicit; remote connectivity does not imply resource access, session validity or authority. |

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

### 13.2 Repository reuse foundation and component map

The following allocation records the repository investigation and architecture decisions discussed for the RDS. It is a **candidate reuse map**, not proof that the listed components can be extracted, linked or executed together. REA is the primary domain reference because it combines research contracts, application behavior and provider implementations. Reuse its relevant source components and patterns without importing its local engine/session ownership into the centralized RDS by default. REA may independently remain a remote execution provider. ToolHive complements the remote MCP infrastructure; it is not an additional mandatory gateway or the semantic authority.

| Repository | Intended role | Reuse mode |
|---|---|---|
| Existing RDS implementation | Preserve canonical MCP interface, durable dispatch, immutable intent, context/owner checks, timeout, serialization, uncertainty and current operations where working | Preserve/refactor; source inspection pending |
| [REA](https://github.com/morluto/rea) | Primary domain architecture, contracts, workflows, evidence, provider ports, composition and test patterns | Extract/adapt qualified components; reference patterns; also consume as remote provider |
| [ToolHive](https://github.com/stacklok/toolhive) | Downstream MCP backend discovery, client, health, session routing and lifecycle infrastructure | Embed compatible Go packages or adapt patterns; optional, not a second mandatory gateway |
| [Official MCP SDKs](https://github.com/modelcontextprotocol) ([TypeScript](https://github.com/modelcontextprotocol/typescript-sdk), [Go](https://github.com/modelcontextprotocol/go-sdk)) | Standard MCP server and client implementation | Reuse library appropriate to existing language |
| [FastMCP](https://github.com/PrefectHQ/fastmcp) | Higher-level Python MCP server/client, middleware and composition | Alternative library if Python is selected; not mandatory alongside other SDKs |
| [re-mcp](https://github.com/jtsylve/re-mcp) | Multi-backend isolation, backend registration, execution/thread-affinity and local lifecycle patterns | Selective reference/adaptation, principally inside providers |
| [Kubernetes MCP Server](https://github.com/containers/kubernetes-mcp-server) | Modular toolsets, registration and context selection | Selective architectural reference |
| [Reversecore MCP](https://github.com/sjkim1127/Reversecore_MCP) | Research tool organization and case-oriented workflows | Secondary candidate; inspect before extraction |
| [Rei](https://github.com/rootcastleco/Rei-Reverse-engineer) | Artifact/case identity, persistent case storage and evidence-oriented retrieval | Secondary candidate; inspect before extraction |
| [brood-box](https://github.com/stacklok/brood-box) | Example of vMCP embedding and composition | Reference candidate |
| [x64dbg MCP](https://github.com/duty1g/x64dbg-mcp-server), WinDbg/DbgEng integrations | User-mode and kernel debugging functionality | Qualified external/native providers; exact coverage open |

#### 13.2.1 Component-to-source allocation

Source paths and symbols below are investigation leads from the preceding repository assessment. Some were inspected in source, others identified through documentation or architecture discussion. They are not a pinned dependency manifest; confirm repository revision, path, implementation status, interfaces, transitive dependencies, licensing and actual behavior before extraction. No new repository audit was performed during this note revision.

| RDS component | Preferred source / reference | Intended reusable mechanism | Remaining RDS responsibility |
|---|---|---|---|
| MCP protocol, transport, discovery, registration, dispatch | Existing MCP interface; official MCP SDK; FastMCP alternative | Server/client primitives, schemas, protocol errors and notifications | Contract projection, domain error mapping and controlled exposure |
| Capability definitions and registry | REA `src/contracts/`, `src/composition/capabilityDeclarations.ts`; Kubernetes MCP `pkg/toolsets/` | Named contracts, declarative registration, modular toolsets | Own incremental capability catalog and versioned semantics; preserve existing operations |
| Capability implementations and provider contracts | REA `src/application/`, typed domain/provider ports, `AnalysisProvider` | Reusable application operations and provider-neutral interfaces | Choose compatible operations, compose bounded workflows, adapt to runtime/kernel contexts |
| Input and execution processing | Existing RDS; REA application operations (e.g. `ArtifactInspectionExecution`, `DirectAnalysis`); re-mcp local concurrency patterns | Admission, execution coordination, result processing, typed failures | Preserve durable dispatch; generalize provider-specific validation, resource constraints and uncertain completion |
| Output processing | REA `ToolResultDelivery`, typed result/error patterns | Partial result and bounded result delivery | Common outcome envelope and typed capability payloads; separate retention and delivery status |
| Research identity and context | REA `artifactIdentity.ts`, `BinaryTargetResolver`; Rei case patterns | Artifact identification, context resolution, case organization | Canonical cross-provider project/target/artifact/address-space identity |
| Sessions and operation state | REA `BinarySession`, `SessionProviderRouter`, `AnalysisSnapshotCache`; existing RDS operation records | Native-session-aware routing, cache/validity patterns, durable operation state | Separate canonical and native sessions; lifecycle and cross-provider validity |
| Evidence construction and retention | REA `src/domain/evidence.ts`, `src/application/investigation/EvidenceLedger.ts`, `InvestigationRetention`, `InvestigationRecordPort`; Rei case storage | Evidence identity, validation, immutable snapshots, duplicate handling and retention limits | Durable project-scoped storage, multi-provider provenance, correlation and evidence lifetime independent of native sessions |
| Provider registry and semantic selection | REA `AnalysisProviderRegistry`, `AnalysisProviderCandidate`, `SessionProviderRouter`, capability declarations | Deterministic registration, selection and binding | Qualified per-operation remote realizations, explicit selection policy and version-scoped mappings |
| Provider connectivity and discovery | MCP SDK; ToolHive `pkg/vmcp/client`, `aggregator`, `router`, `health`, `session`, `auth` | MCP connection, discovery, health and protocol routing | Semantic admission/qualification, correct native-session binding and target authorization |
| Native/internal provider integration | REA provider adapters; re-mcp backend packages; existing dedicated providers | Native input/output adaptation, engine access and reusable algorithms | Implement domain-owned ports without imposing a universal worker system |
| Persistence and infrastructure | Existing RDS, appropriate database/configuration/security libraries, OpenTelemetry where useful | Storage, configuration, credentials, logging, metrics, resource cleanup | Domain-owned persistence, retention and authority contracts |
| Composition and lifecycle | REA `src/composition/` including `binary.ts`, declarations and factories; ToolHive embedding patterns; existing RDS | Explicit construction, wiring, readiness and shutdown | Remove hardcoded REA construction from core, support independently configured providers |
| Governance and assurance | URCA invariants; REA testing/dependency guard patterns and MCP SDK tests | Module, composition, boundary, acceptance and conformance checks | Verify RDS-specific semantics, cross-provider state, operation continuity and controlled evolution |

Additional source references: [REA capability declarations](https://github.com/morluto/rea/blob/main/src/composition/capabilityDeclarations.ts), [REA evidence model](https://github.com/morluto/rea/blob/main/src/domain/evidence.ts), [REA EvidenceLedger](https://github.com/morluto/rea/blob/main/src/application/investigation/EvidenceLedger.ts), [REA repository](https://github.com/morluto/rea), [ToolHive vMCP library documentation](https://github.com/stacklok/toolhive/blob/main/docs/arch/vmcp-library.md), [re-mcp repository](https://github.com/jtsylve/re-mcp). REA's evidence ledger was reported in the prior assessment as using in-memory storage; it must not be treated as a durable RDS evidence store. ToolHive's Go library embedding was identified as a possibility; compatibility depends on the actual RDS language and dependency constraints. Some REA architectural descriptions concern proposed improvements rather than implemented features.

#### 13.2.2 Reuse and qualification rules

Prefer preserving working RDS functionality, importing appropriate libraries, extracting compatible components, adapting patterns, and implementing only uncovered domain-specific responsibilities. The order is a preference, not an obligation to extract code when a maintained service is a better boundary. Avoid adding multiple runtimes or infrastructure platforms solely for small reusable features. REA's documented license is MIT; confirm the selected revision, required notices and all dependency licenses before copying. Other repository licenses and compatibility remain to be assessed.

For each candidate, distinguish implemented source from documentation/proposals; identify the exact revision and component; inspect dependency closure, semantics and ownership; decide direct library reuse, source extraction/adaptation, reference-only reuse, external consumption, or custom implementation; qualify the result against applicable RDS contracts. Source extraction does not establish runtime interoperability. No code is copied or admitted by this architecture note. Keep REA source reuse and remote REA consumption distinct: extracted shared code must not create a second owner of a remote provider session, duplicate native execution or require importing the complete REA application. ToolHive is optional technical infrastructure; prefer the existing MCP client or gateway route where sufficient, rather than introducing overlapping routing and discovery services. Its Go embedding interface does not establish compatibility with a non-Go RDS. Qualify source dependencies and actual behavior before choosing direct extraction over adaptation or remote consumption.

Retain the known gaps: cross-provider research context, semantic qualification of provider operations, static/runtime correlation, project-scoped durable evidence, remote operation continuity and uncertain effects, and kernel/hypervisor-specific address identities. These remain RDS-owned even when implementations are reused. Do not interpret these gaps as a demand to implement every capability immediately.

---

## 14. Open architectural decisions and qualification boundaries

The architecture deliberately leaves the following decisions open. Resolving them requires actual requirements or evidence from the selected software, not arbitrary commitments in this note.

| Open decision | Architectural question to resolve |
|---|---|
| PentAGI integration | What is the qualified agent-side integration boundary in the actual deployed version or fork? |
| Domain core reuse | Which REA services, models and infrastructure can be reused directly without importing conflicting ownership? |
| Incremental operation catalog | Which discovered or existing operations are useful now, and which new operations will the researcher define later? Exact contracts, native mapping, qualification and exposure are established per operation, not exhaustively in advance. |
| Existing RDS alignment | Which reported working components and operations are confirmed by source inspection and can be preserved while applying the internal boundaries in §4.2.8–§4.2.9? |
| Contract granularity | Which research capabilities deserve common contracts, and which should remain specialized extensions? |
| State persistence and authority | Which components retain authoritative canonical records, and how are external evidence references represented? |
| Session semantics | What session ownership and concurrency guarantees are possible with each provider and shared target? |
| Provider selection | Which capabilities permit interchangeable realizations, and which require explicit binding or user choice? |
| Provider-native access | Under what circumstances may qualified native tools be exposed outside the common capability catalog? |
| Environment and artifact access | What access, identity and isolation boundaries are required across hosts, containers and VMs? |
| Event and operation semantics | Which hosts and providers support events, progress, cancellation and reliable completion observation? |
| Contract and provider compatibility | What supported versions, behavioral guarantees and evidence limitations can be established? |
| Physical topology and technology | Which process boundaries, languages, storage systems and concrete deployments satisfy the centralized-control / remote-provider reference model? |
| Remote provider connectivity | Which provider versions offer qualified network MCP, require stdio hosting/bridging or expose other usable remote interfaces? |
| Discovery and qualification | Which metadata, mappings, documentation and tests establish each provider capability, and how are catalog changes handled? |
| Optional worker infrastructure | Do actual requirements justify provider supervision, scheduling or provisioning beyond independently deployed services? |
| Delegated authority | How can the actual agent host, gateway and providers preserve scoped authority across delegation and composition? |
| Operation continuity | Which execution and recovery semantics can be supported given actual provider guarantees, especially for externally controlled targets? |
| Information lifecycle | What retention, transfer, model-service disclosure and resource policies apply to research data? |

These are unresolved design choices, not missing implementations disguised as completed features. The note does not prescribe a database, plugin loader, SDK, service protocol version, exact VM/process topology or migration sequence. The simplified reference deployment is preferred initially; its concrete realization remains open. Qualification of the actual repositories and interoperability is separate from architectural completeness.

---

## 15. Architecture summary

URCA separates the agent's investigation decisions from communication infrastructure, canonical research semantics and concrete capability realization. PentAGI and agentgateway provide reusable foundations. The Research Domain Server owns the research contracts, domain services, canonical state, evidence and provider coordination. External MCP integration, native software integration and internal implementation extension provide complementary reuse paths.

The stable architecture governs how reusable assets participate, without requiring the system to inherit their entire repository structure or reinvent their existing algorithms. State, identity, effect, evidence, trust and failure models define the consistency that a gateway alone cannot provide.

The preferred initial deployment places PentAGI, agentgateway and the Research Domain Server on the central control side and uses independently deployed remote execution providers in suitable analysis environments. The RDS serves agent-facing MCP tools, consumes provider interfaces, discovers advertised functionality, qualifies and maps capabilities, and coordinates research across providers. Provider-specific management and execution remain with the provider. Generalized worker infrastructure is optional rather than a prerequisite.

The RDS now has an explicit complete server architecture surrounding the preserved five-subsystem Research Domain Core. REA is the primary research-domain reuse reference, complemented by ToolHive for remote MCP infrastructure and the existing RDS and appropriate SDKs for working protocol and operation infrastructure. Capability and operation development is incremental and researcher-directed: qualified discovered operations may be reused now, with additional definitions introduced later. The architecture does not require an exhaustive catalog before use.

**Status:** v0.6-R1 post-audit review candidate. Repository-specific coverage, direct extraction feasibility, dependencies, transport support, implementation conformance and runtime interoperability remain unverified. This note consolidates the design and prior repository investigation; it is not evidence of implemented functionality.

### Revision record — v0.4 to v0.5

- Clarified the RDS as an MCP server with a domain core and downstream MCP client/adapter responsibilities.
- Added the simplified centralized-control / remote-provider placement view, with optional worker infrastructure.
- Made provider discovery, capability qualification, registry distinctions and hybrid exposure explicit.
- Added remote connection patterns and provider-local management ownership.
- Expanded the existing discovery workflow, responsibility map, open decisions and alignment invariants I27–I30.
- Retained the original six logical regions, three extension mechanisms, seven workflow families, cross-system semantic models and I01–I26. No repository compatibility or implementation claims were added.


### Revision record — v0.5 to v0.6

- Refined the RDS into the complete MCP server architecture with five operational subsystems and cross-cutting governance. Preserved the five-subsystem Research Domain Core definition from the architecture discussion.
- Clarified assistant-oriented, request-driven operation and explicit component ownership, dependencies and protocol/domain/provider processing boundaries.
- Added the repository/component reuse map, primary REA reference, complementary ToolHive infrastructure reference and qualification limits.
- Established an incremental, researcher-directed capability and operation catalog using existing/discovered operations first; future capability definitions remain open. Seed entries are not verified callable tools.
- Preserved URCA v0.5's six regions, three extension mechanisms, seven workflow families, reference deployment, cross-system semantic models and I01–I30. No new provider qualification, code extraction, implementation or automatic adoption is claimed.


### Revision record — v0.6 to v0.6-R1

- Aligned agent authority and follow-up behavior with human-directed assistance.
- Reconciled legacy terminology, catalog ownership, provider coordination, session/evidence ownership and the feature map with the established five-subsystem Core and complete MCP Server.
- Clarified qualification before exposure, lightweight reuse of explicitly scoped existing operations, internal handlers and incremental initial functionality.
- Clarified selective REA/ToolHive reuse without duplicating native execution or gateway infrastructure.
- Preserved the six URCA regions, five operational server subsystems plus local governance, five Core subsystems, three extension mechanisms, seven workflow families and I01–I30. No runtime verification, source extraction or new provider qualification was performed.
