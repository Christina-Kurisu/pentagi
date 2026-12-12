# A dedicated Research Domain MCP Server for URCA v0.6-R1

**Design review · 12 December 2026** · [Implementation plan](URCA_V06_R1_IMPLEMENTATION_PLAN.md) · [Original proposal](URCA_v0.6-R1_Architecture_and_Workflows.md) · [Architecture audit](URCA_V06_R1_AUDIT.md) · [Repository reuse map](URCA_V06_R1_REUSE.md) · [Current implementation](URCA_CURRENT.md)

**Build the Research Domain Server (RDS) as an independently runnable MCP service in the existing [`urca/` Go module](urca/go.mod).** Give it its own start and shutdown lifecycle, private configuration, operation journal and evidence store. PentAGI consumes its public research contracts through agentgateway. The server can answer an authorized client and recover its records with no model or PentAGI process running. This is the recommended implementation direction for this checkout.

In the Unified Research Capability Architecture (URCA), the researcher sets the goal and limits. PentAGI decides what to request within those limits. The RDS decides what the request means and which implementation can fulfill it. The provider performs the work. The researcher and assistant interpret the evidence.

Sections 1–6 explain the proposal and identify the existing example. [Section 7](#7-dedicated-server-design-for-this-checkout) recommends how to apply it to the current code. [Section 8](#8-low-autonomy-on-one-workstation) defines the workstation constraints. [Section 9](#9-researcher-workflow-and-project-continuity) defines the proposed interaction model. The existing remote-provider deployment remains the implementation baseline.

## 1. Follow one question

Suppose a researcher asks, “What does the selected function return, and what supports that answer?” In the existing file profile, the model can request `artifact_inspect` with empty arguments. The PentAGI host supplies the configured function, artifact context, bounds and operation key. The gateway routes the request to the RDS. A single domain operation can involve several native calls in the analysis VM. The result can be cited and revisited even after the native session closes.

```mermaid
flowchart TB
    H["Researcher · question and delegated scope"] <--> A["PentAGI · reasoning and MCP host"]
    A <-->|MCP| G["agentgateway · access and routing"]
    subgraph R["Research Domain Server"]
        M["MCP server · approved tool catalog"]
        subgraph D["Research Domain Core"]
            C["Contracts, operation processing and provider choice"]
            S["Canonical research state and evidence"]
            C <--> S
        end
        X["Provider integration · clients and adapters"]
        M <--> C
        C <--> X
    end
    G <-->|MCP| M
    subgraph V["Analysis environment · example"]
        P["REA · provider-owned analysis session"]
        E["Headless IDA and the selected artifact"]
        P <--> E
    end
    X <-->|Downstream MCP| P
```

The arrows show requests and results. A retained read can finish inside the RDS. A new analysis may reach a provider. A follow-up can use the host's retained facts without another analysis. The current host still checks the gateway catalog before each model round.

The [recorded file workflow](URCA_R3_COMPLETION.md) answered that question for the benign fixture `FixtureProbe`. Its answer cited a specific operation and evidence record. The follow-up used the same records. That distinction matters when the provider is offline or the file has since changed.

## 2. Six regions of the system

| Region | Responsibility | Boundary |
| --- | --- | --- |
| 1. Agent Control | PentAGI supports planning, reasoning, interpretation and reporting. Its host manages discovery, tool calls, results and supported notifications. | The researcher owns goals, scope and consequential decisions. Delegated work stays within that scope. |
| 2. Stable Architectural Foundation | agentgateway controls endpoint access and routing. The RDS defines research operations, coordinates implementations and keeps canonical records. | Permission to reach a service is separate from permission to perform a particular operation. |
| 3. Extension & Integration | Adapters and reusable components connect implementations to the responsibilities they serve. | When the RDS hosts an adapter, this region describes that same adapter from the perspective of reuse. |
| 4. Concrete Implementation | MCP services, native engines, libraries, reused code and custom components perform work. | Providers control their native sessions, engine state and resources. |
| 5. Research Execution Environment | Hosts, VMs, containers, files, processes and other resources hold the actual research subjects. | The environment enforces its own access and isolation. A path belongs to a particular environment. |
| 6. Cross-System Governance & Assurance | Contract ownership, software reuse, trust, evidence, operational limits and compatibility apply across every region. | Each boundary enforces its part throughout the request and data lifecycle. |

**Preferred placement.** PentAGI, agentgateway and the RDS form the control side. Independently managed providers run where their engines and resources are accessible. The target may live elsewhere. A provider can use a qualified direct connection or a separately qualified gateway route that cannot loop back into the same canonical endpoint. A local stdio service may need a bridge to preserve its transport and session lifecycle. The adapter still owns semantic translation. VM count, language, storage and hosting remain deployment choices.

The RDS can start as one modular application. Its job is to execute bounded requests and compositions. PentAGI retains the reasoning loop. General workflow engines, an RDS model, universal workers, VM provisioning and a distributed scheduler are unnecessary for this arrangement.

## 3. Inside the Research Domain Server

The server has **five operational subsystems plus local governance**. The second subsystem, the Research Domain Core, contains **five systems of its own**. This is a map of ownership. Multiple responsibilities can share a package or store.

| Server subsystem | What it owns |
| --- | --- |
| MCP Interface System | Serves the Model Context Protocol (MCP) upstream. Projects approved domain contracts into tools, handles discovery, protocol validation, dispatch, serialization, protocol errors, sessions and supported notifications. |
| Research Domain Core | Defines contracts, admits work, chooses compatible implementations and maintains the meaning of research records. See the five owners below. |
| Provider Integration System | Implements Core-defined interfaces. Calls downstream MCP or native interfaces, converts requests, results and errors, and reports observed health, native context and limitations. Can also host internal realizations. |
| Shared Technical Infrastructure | Provides storage, configuration, secrets, identity mechanisms, logging, tracing and technical resource controls. The Core sets the rules governing the records. |
| Server Composition & Lifecycle | Constructs and connects components, registers configured implementations, initializes exposure, checks readiness, coordinates recovery and releases owned resources. Optional provider failures affect dependent operations. |
| Cross-System Governance & Assurance | Applies the system-wide rules locally through policy, dependency checks, qualification and conformance tests. |

### The five owners inside the Core

| Core system | Decision or record it owns | Example from the question |
| --- | --- | --- |
| Capability System | Capability identities, versioned operation definitions, typed inputs and outputs, effects, prerequisites, bounds, handlers, domain algorithms and provider contracts | Defines what counts as an inspection of one function and how to interpret its fields. |
| Operation Processing System | Common admission, immutable intent, duplicates, attempts, concurrency, execution, cancellation, recovery, completion and bounded delivery | Recognizes a duplicate request and returns the original operation. |
| Research State System | Canonical project, target, artifact, execution context, session and operation records, including session lifecycle and validity | Records which artifact and context the completed operation described. |
| Evidence Management System | Observation validation, source and normalized records, derivations, retention, provenance, correlation records, validity and retrieval | Retains the observation, its coverage and a reference that the answer can cite. |
| Provider Management System | Provider inventory, qualification, selection, binding associations, readiness, constraints and limitations | Determines whether the configured provider can satisfy this contract for this artifact and native context. |

**How the owners cooperate.** Operation Processing coordinates transitions. Research State records them. Provider Management owns the association to a particular native context. Research State references it when assessing a canonical session. Evidence Management determines which observations remain valid when the binding changes. A capability may calculate a correlation while Evidence Management retains its basis and limits. The provider remains the authority on its own engine.

**Dependency direction.** The upstream MCP interface calls the Core. The Core defines the provider and storage interfaces it needs. Adapters implement those interfaces. Startup code chooses and connects concrete implementations. The Core can therefore express an operation without constructing REA, importing a transport or choosing a database. The source's “Research Domain Services” and “Shared Domain Infrastructure” describe work distributed across the five Core systems.

## 4. How an operation becomes available

A **capability** describes research functionality. An **operation definition** gives one action a name, version and contract. A **realization** is an implementation that can fulfill it. An **operation instance** is one request with its own identity and history. A provider's advertised tool is potential input to this design.

Two contracts meet in the Core. The **agent-facing contract** states what the caller may ask and how to understand the result. The **provider-facing contract** states what an implementation must deliver, including coverage, effects, identity, ownership and limitations. One agent action can use zero, one or several provider calls.

| Catalog or configuration | Owner | Question answered |
| --- | --- | --- |
| Gateway endpoint access | agentgateway, outside the RDS | Which service can this caller reach? |
| Provider inventory | Provider Management, using observations from Provider Integration | What does the known endpoint advertise? |
| Qualified realizations | Provider Management | Which mappings have supporting evidence for this version, operation and context? |
| Capability registry | Capability System | Which contracts and handlers does the domain define, including admitted specialized definitions? |
| Exposed MCP tools | MCP Interface under Core policy | Which operations does the RDS present to this caller? |

PentAGI may narrow the tools further for a task. **Visibility never reserves a resource or grants execution authority.** At invocation, check semantic support, applicability to the subject, current readiness and binding validity, and caller authorization. A local handler can satisfy the operation without provider registration.

### Incremental admission

1. Start with a researcher need or existing operation. For a known, authorized endpoint, inspect advertised capabilities, schemas and supported protocol features. Treat descriptions and outputs as untrusted data. Discovery alone authorizes no experimental calls.
2. Record the source and version. Establish prerequisites, actual effects, limits, result meaning, coverage and ownership from documentation, source and authorized tests. Reuse valid qualification within its established scope.
3. Choose a shared contract where the meaning fits. Preserve specialized behavior under an explicit provider-scoped identity when useful. Leave unsupported or unreviewed entries private or in inventory. Internal computations qualify their handler directly.
4. Register the admitted definition and applicable realization, then expose it under policy. Both exposure paths enforce the same context, effect, evidence and authorization obligations. Reassess affected assumptions when versions, permissions, schemas or bindings change.

A small manual registry is sufficient. Keep the evolving operation inventory separate from the architecture. A useful record contains the identity and version, source mapping, input and result types, required context, effects, limits, handler or realization, qualification evidence and exposure policy. The architecture can serve one operation before a broader catalog exists.

### Three ways to extend the system

| Mechanism | Reuse boundary | Example |
| --- | --- | --- |
| A. External MCP provider | Consume a complete service through an MCP client and appropriate adapter. | The selected REA service retains control of its own analysis engine. |
| B. Native software provider | Use a supported library, SDK, application API, executable or other native interface. | A compatible engine can fulfill a provider contract through its existing API. |
| C. Internal implementation | Place a reused or custom component with the responsibility it serves. | An evidence validator can live inside Evidence Management. |

These choices can coexist. They are independent of whether the agent sees a common or provider-scoped operation. REA is both a possible remote provider and the primary reference for domain patterns. Keep its native session ownership in one place. Preserve working RDS mechanisms first. Consider ToolHive vMCP for a demonstrated connectivity gap and an appropriate SDK for protocol work. Any source reuse requires checking the actual revision, implemented behavior, dependencies, license, trust and maintenance obligations.

## 5. What survives an operation

**Identity.** A project scopes targets, versioned artifacts and execution contexts. An analysis or runtime session can refer to several provider bindings. Multiple sessions may share one native resource. Coordinate conflicting work at that resource, account for external owners and release only resources under lifecycle authority. Protocol sessions belong to the communicating clients, servers and gateway. Reconnecting requires checking any native state on which a new request depends.

**Evidence.** An observation records what a source reported. A retained observation or derived representation becomes evidence with identity and provenance. Keep source, normalized and derived forms distinguishable. Record the producing operation, applicable contract, implementation and version when known, target, context, time, transformations, coverage and uncertainty. A finding or hypothesis belongs to the researcher and assistant. Evidence may support or contradict it.

**Validity.** A past observation remains historical evidence. A fresh claim about live state needs an applicable observation. Reassess affected bindings, observations and correlations after external changes or event gaps. For static and runtime correspondence, identify the artifact version, loaded module, execution instance and location system. Matching names or numbers alone leave the relationship unresolved.

**Authority and data.** Check originating authority over the project, target, resource and effects. A delegation or composed operation can only stay within that authority. Apply relevant changes or revocations to subsequent work and continuing access. Provider credentials serve a separate purpose. Govern references, transfers, model disclosure, retention, sharing and release. If an external object is missing, report that loss. Never silently replace it with different content.

### Execution and failure

Each admitted operation has an identity independent of the MCP request. Bind the immutable intent, scope, contract, selected realization, attempts and any constituent outcomes to it. Coordinate at the shared resource and account for time, compute, storage, result and model-context budgets across attempts. Preserve an operation's actual effects, including session changes, workspace writes or resource creation during an apparent read.

The proposed common result carries the operation and context, contract version, typed payload, provenance, limitations and evidence references. Report execution, effects, completeness, retention and delivery separately. Empty, absent, unknown and unobserved convey different information.

| What happened | What the caller should learn |
| --- | --- |
| Request rejected, unsupported, inapplicable or unavailable | Give the specific reason. An alternative requires compatible semantics, authorization and valid bindings. |
| A constituent completes and the next fails | Report completed effects and useful partial observations. Preserve uncertainty about remaining work. Rollback needs separate evidence. |
| Communication fails after possible dispatch | Look up the original operation. Keep uncertain effects unresolved until reconciled. Avoid automatic replay or silent provider changes. |
| Analysis succeeds but storage fails | Report the known execution and failed retention. Only issue references for records actually retained. |
| The response exceeds a limit or never arrives | Preserve bounded status, limitations and existing references for retrieval where possible. Delivery can fail after successful retention. |
| Cancellation is requested | Distinguish the request, the host turn ending, provider acknowledgment, actual termination and cleanup. |

## 6. Seven workflows as review cases

| Workflow from the proposal | What a correct design preserves |
| --- | --- |
| 9.1 Discovery and exposure | A newly advertised tool stays outside execution until reviewed, qualified and admitted. Current availability is checked again. |
| 9.2 Invocation and result delivery | The host supplies context, the gateway routes, the Core admits and coordinates, the realization produces observations, and the RDS records and returns a bounded outcome. |
| 9.3 Sessions and artifacts | Reopening a project restores records. Native resources and access are revalidated separately. An external session can be unbound without closing it. |
| 9.4 Static and dynamic observations | Independently retained observations can be correlated with an explicit basis and a verified, limited or unresolved conclusion. The assistant evaluates what that means. |
| 9.5 Events and asynchronous work | Correlate events with the operation and session. Account for gaps, duplicates, delays and reordering. Use notifications where supported or explicit status reads. The host controls further reasoning within scope. |
| 9.6 Failure and recovery | Preserve partial results, uncertain effects and prior evidence. Isolate failures while accounting for shared dependencies. |
| 9.7 Reuse and expansion | Select a component for a demonstrated need, check provenance and conformance, and admit only the supported version and scope. |

## 7. Dedicated server design for this checkout

The [existing design](URCA_REMOTE_PROVIDER_ARCHITECTURE.md) already places providers beside their files and tools. The code also has standalone server entry points. The design work is to give them a consistent application boundary while preserving their contracts. The following choices are recommendations for this project. The source leaves physical topology and migration open.

### 7.1 One server application with explicit profiles

Use a **profile** to select a compatible set of contracts, authority rules, provider bindings, budgets and retained record formats at startup. Initially run one profile per server instance. A deployment that needs both can route to separate instances backed by separate private stores. When two instances could touch the same native resource, require proven coordination or keep the resource exclusive to one owner. Separate databases alone cannot protect it.

```text
Dedicated RDS process
├── Composition and lifecycle
│   ├── Private configuration, selected profile and provider factories
│   └── Startup recovery, readiness, shutdown and owned cleanup
├── Upstream MCP interface
│   ├── Authenticated caller and profile-specific discovery
│   └── Schema validation, dispatch and bounded delivery
├── Research Domain Core
│   ├── Capability System           definitions, handlers, typed provider ports
│   ├── Operation Processing        intent, coordination, attempts, completion
│   ├── Research State              identities, sessions, operation records
│   ├── Evidence Management         observations, retention, lineage, retrieval
│   └── Provider Management         qualification, selection, bindings, readiness
├── Provider Integration            MCP clients, native adapters, internal work
└── Technical infrastructure        private storage, security, limits, telemetry

Governance and assurance apply to each branch.
```

The host depends on the published profile contract. It never needs the server's private storage, native handles or provider configuration. Keep operator configuration, credentials, binding changes and resource administration outside the research tool catalog. Preserve any required ingress compatibility checks on the route to agentgateway. Keep model calls, user conversations and human approval coordination in PentAGI.

**Server lifecycle.** At startup, validate the configuration against the stored binding, reconcile interrupted work and publish the selected profile. Track readiness for retained reads separately from readiness for provider execution. During shutdown, stop admitting new work, allow bounded completion or cancellation, preserve unresolved operation records and release only owned resources. A provider outage should leave independent retained reads usable.

### 7.2 Start from the working server paths

Use the [repository reuse map](URCA_V06_R1_REUSE.md) before implementing any component. It follows the original proposal's 14 component allocations and identifies existing code, source references and remaining domain decisions. Preserve both forms of REA integration. The local TypeScript component path uses REA 7.0.0. The selected file provider runs REA 7.1.0 independently. A change to one requires checking the affected mapping.

| Concern | Code to build on | Design choice |
| --- | --- | --- |
| Server process | [File entry point](urca/cmd/urcafile/main.go) and [observation entry point](urca/cmd/urcaextend/main.go) | Start with the file server. Share construction and lifecycle where behavior matches. Keep existing commands usable as profile entry points. |
| Upstream MCP | [File handler](urca/internal/fileanalysis/mcp.go) and [observation handler](urca/internal/adapters/mcp/server.go) | Keep profile-specific authentication, schema projection, metadata, visibility and limits. Factor out common transport code only where compatible. |
| Definition and execution | [Function contract](urca/internal/capabilities/functionanalysis/provider.go), [runtime catalog](urca/internal/capabilities/runtimeobservation/contract.go), [file service](urca/internal/core/service.go) and [observation application](urca/internal/application/operations.go) | Let each capability supply its typed interface and interpretation. Preserve each profile's authority checks and intent encoding. |
| State and evidence | [Storage interfaces](urca/internal/ports/ports.go), [SQLite adapter](urca/internal/adapters/sqlite/store.go), [file reads](urca/internal/core/query.go) and [observation reads](urca/internal/application/evidence.go) | Share technical persistence. Keep journal ownership, evidence formats and lookup rules explicit. Introduce cross-profile references only with defined access and validity checks. |
| Provider management and integration | [File composition](urca/internal/fileanalysis/deployment.go), [typed registry](urca/internal/providers/registry.go), [REA adapter](urca/internal/providers/rea/adapter.go) and [observation registration](urca/internal/adapters/registration/registration.go) | Keep reviewed registrations and explicit bindings. The registry constructs adapters. Domain policy decides whether a particular operation can use one. |

The Go package named `internal/core` covers part of the logical Core. The capability packages and the observation application also implement Core responsibilities. Keep these boundaries in one application wherever practical.

### 7.3 First end-to-end server contract

| Operation record | Existing file profile |
| --- | --- |
| Public identity | `urca-file-analysis-v1` exposes `artifact_inspect` for `urca.artifact.inspect` version `1.0.0`. |
| Input and scope | The domain accepts a procedure within an owner-bound project, artifact, environment and binding revision. The current Assistant supplies its configured procedure. |
| Realization | The default `rea-ida-v1` adapter implements the typed inspection interface. It checks the selected REA instance, native schemas, artifact identity and headless engine binding. |
| Effects and limits | The provider may start an analysis process, write a workspace and change session state. Target execution and debugger control are outside this contract. The current host requests up to 180 seconds of work and 8 KiB of inline results. |
| Outcome | One function's facts with coverage and limitations, an operation reference and an evidence reference if saved. Source capture identifies SDK results and selected lifecycle data. |
| Continuity | `operation_get` resolves the original request. `evidence_read` serves bounded, digest-checked pages. History mode refuses fresh submissions and needs no provider connection. |
| Qualification | [Recorded local VM result](URCA_R4_COMPLETION.md) for one selected workflow. [Current module verification](URCA_PROVIDER_ORGANIZATION_COMPLETION.md) separately covers code boundaries and fixtures. |

### 7.4 How to tell whether the dedicated server works

1. **Run independently.** A compatible MCP client through the approved gateway can discover the expected profile, submit a benign fixture request and retrieve its outcome without an LLM. Reject a wrong owner or context before execution.
2. **Prove continuity.** Repeating identical intent under the same scoped key returns one operation. Changing intent under that key conflicts. After interrupted dispatch, recover uncertainty without reissuing work. Verify evidence by digest after restart with the provider offline.
3. **Preserve the second profile.** Check runtime observation separately, including restricted discovery, grants, shared resource coordination, cancellation semantics and historical reads. Identical tool names across profiles do not establish schema compatibility.
4. **Prove compatibility at the host.** Verify both exact catalog checks, the narrower model actions, a cited answer and a follow-up without duplicate work. Use a separately recognized profile for a changed catalog unless the host and server negotiate compatibility explicitly.

These checks define acceptance for a future implementation. The [audit](URCA_V06_R1_AUDIT.md) separates existing evidence from work still to qualify.

## 8. Low autonomy on one workstation

**Design target.** The researcher chooses when to collect fresh evidence. PentAGI helps explain evidence and suggest the next question. The RDS runs a bounded operation and records what happened. Every turn ends by returning control to the researcher. These are proposed host defaults for the stated hardware. The server architecture and existing MCP contracts can stay intact.

**Target workstation.** Run OpenUncensored/Qwen4-35B-A3B-Uncensored-GGUF Q4_K_M on the host with mixed CPU and GPU placement alongside exactly one QEMU guest with 4–6 GiB of RAM. Keep that guest running throughout the research session. The [memory estimate and qualification plan](URCA_V06_R1_AUDIT.md#qwen4-and-qemu-memory-budget) explain the dependency on lazy loading. The earlier 4B workflow remains historical evidence.

```text
Linux host · i5-12400 · 32 GB RAM · RTX 3060 with 12 GB VRAM
├── PentAGI Assistant ── on-demand explanations ── local Qwen4
├── PentAGI MCP client ── agentgateway ── dedicated Go RDS
│                                       ├── local evidence store
│                                       └── provider adapter
└── One QEMU guest · 4–6 GiB RAM
    └── Configured provider, analysis software and local artifacts
```

The provider adapter connects to the existing guest endpoint. Keep the model, gateway, RDS and journal on the host. File analysis and runtime observation are logical profiles. If both refer to resources in the same guest, use one at a time until coordination is demonstrated. Switching profiles requires no additional VM.

### Three actions for the researcher

| Action | Who initiates work | Model calls | Fresh research operations |
| --- | --- | --- | --- |
| View a result, status or citation | The host reads authorized records and renders them directly. | 0 | 0 |
| Ask about existing evidence | The host sends the question and a selected evidence excerpt to the model with no execution tools. If evidence is missing, explain the gap and offer a specific next step. | At most 1 | 0 |
| Run a selected operation | The researcher sees the subject, operation, provider, scope and expected effects. Selecting Run authorizes that one request within existing policy. The host submits it directly, shows its outcome and offers Explain. | 0 to run, optionally 1 to explain | At most 1 |

For example, “What supports that answer?” should use the previous observation. “Has it changed?” requires a fresh observation or an explicit statement that current state is unknown. Offer the relevant action and wait. An ordinary chat message, a provider event or a timeout cannot silently start another investigation step.

**Enforcement.** Put the decision in the PentAGI host. Bind the selected action to the authenticated user, current scope, operation key and immutable intent. Recheck permissions at dispatch. The RDS still enforces its own limits and authorization. A single approved operation may require several already-declared provider calls. Status checks, cleanup and evidence paging stay bounded and require no model reasoning. If the outcome is uncertain, recover by the original key and display the uncertainty. A failed explanation must never resubmit analysis.

### Resource policy

- **One active generation.** Use one local model and one inference slot shared across URCA conversations. If other applications also use that endpoint, coordinate there as well. Keep status, cancellation and history accessible while the slot is occupied. Never hold an inference slot while waiting on a provider.
- **One heavy analysis at a time initially.** Let the guest finish CPU-intensive work before starting an explanation. Keep the VM available for its normal session. Both model weights and guest allocations can remain resident between calls. If memory pressure persists, keep the result available and defer inference. Release the model through its serving process if necessary. Never suspend or stop the guest as an automatic recovery action.
- **Bound the serving process.** Start the Q4_K_M trial with one slot, a 4,096-token total context, a 768-token output allowance within that context, text only and no extra prompt cache. Use memory mapping and lazy embedding reads. Leave room on the GPU for runtime buffers and the desktop. Tune partial CPU placement from the measured split. Recheck the actual client and server token settings together before enabling the profile.
- **A short working context.** Keep the complete journal on disk. Build each new explanation from the question, selected facts, exact references, time, coverage and limitations. Count the rendered input with the serving tokenizer and reserve room for output and required reasoning. Preserve complete tool exchanges when needed. Page through additional evidence on request. Avoid an extra model call just to summarize the journal.
- **No background reasoning.** Keep the ordinary agent planner, specialist fan-out, automatic retries, reflection, model-driven discovery and event-triggered generation out of this interaction. Use the configured bindings and a small approved catalog. Start only the profile needed for the task.

### Acceptance for this mode

Check that viewing evidence works with inference unavailable, an explanation dispatches no research, and a selected operation still returns a usable result if generation fails. With two conversations, verify that only one generation runs and that status and cancellation remain responsive. Verify that a missing fact or oversized result cannot trigger fresh work. Measure under actual VM and desktop load before widening context, adding models or raising concurrency. See the [hardware and autonomy review](URCA_V06_R1_AUDIT.md#5-workstation-and-autonomy-review).

## 9. Researcher workflow and project continuity

**Start from the project.** Opening it should show the selected subject, last known state, evidence and outstanding work before the researcher opens a chat. A conversation can end without ending the project. A saved observation should still be identifiable after the model, provider or application restarts. Its original capture time and limitations remain visible.

### Modes and actions

A mode determines who may initiate work. An action determines what happens once. Switching modes never grants more access than the current user, project and environment allow.

| Mode | What the researcher can do | Stopping point |
| --- | --- | --- |
| Manual | Select an admitted operation, choose Run, check status, view results and follow citations with the model unavailable. | Render the recorded outcome and wait. |
| Assisted, preferred when qualified | Use every manual action. Ask the model to explain selected evidence, identify uncertainty or suggest a next action. | Show the answer or suggestion. A separate Run decision is required for fresh work. |
| Delegated, optional future evaluation | Consider only an explicitly authorized, small sequence with a fixed subject, allowed actions, effect limits, cost and expiry. | Stop at the agreed bound, revocation, cancellation, uncertainty or any need to expand scope. Remain disabled in the initial release. |

The host presents three independent paths. An unavailable model leaves authorized manual work usable. An unavailable provider leaves retained evidence readable when the relevant store and authorization are available.

```text
View     → authorize read → retrieve the selected records → show source and limits
Ask      → authorize disclosure → select evidence → explain once → cite and stop
Run      → review scope and effects → confirm once → execute → retain → show outcome
```

For example, an answer about an earlier result may cite the evidence and suggest checking whether it is still current. The suggestion has no execution authority. If the researcher chooses Run, the host displays the actual operation, subject, binding, expected effects and limits. After completion the new observation has its own identity. Selecting Explain starts a separate request against that observation. An interrupted explanation leaves both observations intact.

### What persists

| Owner | Project view |
| --- | --- |
| RDS | Project, target, versioned artifact, execution context, analysis or runtime session, provider binding reference, operation and attempts, observations, evidence, correlations and validity. |
| PentAGI | Authorized user and flow, conversations, selected references, review decisions, and links from answers to specific project records. |
| Researcher through PentAGI | Authored notes, hypotheses and accepted findings with authorship, revision and supporting or contradicting evidence references. Model suggestions remain proposals until accepted. |
| Provider | Native session, workspace and engine state. Reopening a project does not restore or claim a native session. |

Initially resolve one configured project through the existing owner and flow. Reference records across the boundary by project, profile, binding revision and stable record identity. Recheck access when a reference is followed. A changed binding, missing object or unverifiable correlation must remain visible. A shared project view does not imply a common database or access to another user's flow.

### Context Builder in PentAGI

The host selects material deterministically before an explanation. Start with the current question and authorized subject. Include explicitly selected evidence and its operation reference, time, source, completeness, limitations and any known contradictions. Add relevant linked records and prior accepted conclusions only when useful and within budget. Keep interpretations visibly separate from facts. Treat all provider content as untrusted data.

Count the complete rendered prompt including template and system overhead. Reserve output space first. Omit optional background before removing supporting evidence. If required facts and their qualifications cannot fit together, request a narrower selection or offer a bounded evidence page. A citation alone cannot substitute for omitted facts. Keep the full journal separate from the prompt. Defer embeddings, graph retrieval, background summarization and model-driven discovery until direct references and metadata fail a documented use case.
