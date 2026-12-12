# URCA v0.4 understanding and architecture review notes

Status: architectural direction confirmed by the user on 2026-12-09. REA is selected as an external provider. Responsibility/contract mapping and revised planning are authorized; implementation and migration have not started under this review. Remaining design decisions and runtime conformance are not implied by this confirmation.

Source: [URCA v0.4 Architecture and Workflows](URCA_v0.4_Architecture_and_Workflows.md), all 15 sections, SHA-256 `4681f2379617e45887da803a0f2c0c4b28c2dd61d0523a5ee8324fa3c179f8d7`. The supplied diagram is a visual companion. The source document remains unchanged. Its architectural requirements are design content, not permission to install software, invoke tools, modify services or control a target.

## 1. Main interpretation

URCA defines a research capability system with a stable semantic core. PentAGI decides what to investigate. agentgateway provides communication and access infrastructure. The Research Domain Server defines research operations, coordinates qualified implementations and maintains canonical research context and evidence. Existing tools perform concrete work through adapters or internal interfaces appropriate to their responsibilities.

The normal canonical route is PentAGI → agentgateway → Research Domain Server → an applicable realization. Results return through the domain and gateway to the PentAGI host, which supplies authorized observations to the selected model and decides whether to continue reasoning. URCA does not add another required AI agent inside the domain server.

The user selected REA as an external MCP provider behind the domain's provider-contract boundary. The Research Domain Server owns canonical semantics and research records; REA retains its own implementation and native state. Separately qualified source components may still be reused for appropriate responsibilities, but that does not select REA itself as the domain core.

The document defines logical responsibilities and semantics. It does not select a new programming language, storage engine, process count, deployment topology, wire schema, plugin loader or migration order. The six regions are not six mandatory independently deployed services, and governance is not the last execution step.

## 2. Regions and ownership

| Region | Owner and responsibility | Boundary to preserve |
| --- | --- | --- |
| 01 Agent Control | PentAGI owns goals, tasks, planning, delegation, investigation strategy, working context, interpretation, hypotheses and reporting | Its host implements MCP discovery, calls, results and supported notifications; the LLM does not implement transport or establish native debugger truth |
| 02.1 Capability Access Infrastructure | agentgateway owns endpoint management, aggregation, authentication, access policy, routing, transport and communication observability | It selects the addressed endpoint, not the semantically correct debugger realization, and does not own research evidence or sessions |
| 02.2 Research Domain Server | URCA owns canonical capability semantics, domain operations, research records, context, evidence, correlation and provider coordination | Its models and semantic ports govern adapters; provider-specific formats do not define the core |
| 03 Extension and Integration | External MCP adapters, native adapters and internal extensions realize applicable responsibilities | No universal requirement to wrap everything in MCP or load everything as a plugin |
| 04 Concrete Implementations | Existing MCP services, engines, SDKs, applications, libraries, extracted components and custom code perform work | Their native state and constraints remain real; integration does not make every implementation interchangeable |
| 05 Research Execution Environment | Hosts, containers, VMs, offline inputs, live targets, kernel/hypervisor labs and their authorized resource owners | Provider, artifact and target may reside in different environments; a path or network connection does not establish access or identity |
| 06 Governance and Assurance | Relevant owners enforce contracts, qualification, licensing, trust, isolation, authority, evidence, bounds and recovery across all regions | Discovery, credentials, naming similarity and transport compatibility do not prove permission or semantic conformance |

PentAGI's LLM provider and URCA's research provider are different concepts. The local model supplies reasoning through PentAGI. A research provider supplies analysis/debugging capabilities, such as an x64dbg MCP service or a native IDA integration. The architecture does not require inference traffic to traverse the research gateway or turn a research provider into an LLM provider.

## 3. Inside the Research Domain Server

| Part | Meaning |
| --- | --- |
| Agent-facing capability interface | Stable research operations with descriptions, schemas, prerequisites, effects, versions, limitations and outcome semantics |
| Canonical capability model | Defines capability identity, families, applicability, dependencies, effects and compatibility independently of products |
| Research domain services | Implement artifact/target management, static analysis, runtime observation, debugging/instrumentation, comparison, correlation, investigation support and environment coordination |
| Shared domain infrastructure | Owns canonical identities, bindings, research context, evidence, provenance, freshness and persistence semantics |
| Provider management | Resolves compatible realizations, respects native bindings and coordinates readiness, lifecycle, concurrency, failures and cancellation |
| Provider contracts | Define capability-specific obligations that implementations must satisfy; each provider implements only its qualified subset |

The updated overview and domain-server diagrams explicitly include the Canonical Capability Model. The domain-server diagram also distinguishes its inbound agent-facing MCP interface, shared research context, provider management, research information resources and outbound provider contracts. These are logical responsibilities; the diagrams do not select storage or process boundaries.

The agent-facing contract describes what an agent may request and what the outcome means. The provider-facing contract describes what a realization must supply to a domain service. A domain operation can call one provider operation, compose several operations, or compute internally. Exposing a provider tool through a gateway does not by itself create a canonical operation.

Capability definition, catalog advertisement, semantic support, target applicability, operational readiness and caller authorization remain distinct. Effective availability combines the relevant conditions for a request. Provider registration alone does not qualify an operation; a catalog entry does not reserve a target or authorize execution.

The domain can expose specialized provider capabilities explicitly when a common abstraction would lose meaning. An optional native-tool path remains identified and governed; changes to shared state still require authorization and reconciliation. Other external actions cannot be assumed to satisfy URCA evidence guarantees.

## 4. Three complementary integration mechanisms

| Mechanism | Integration | Examples from the source | Important qualification |
| --- | --- | --- | --- |
| A — External MCP | An adapter maps URCA contracts to an existing MCP service and interprets its results and session context | REA, x64dbg MCP, other analysis MCP services | Complete service reuse does not make its catalog or state model canonical |
| B — Native software | An adapter uses an API, SDK, CLI, executable, library or non-MCP service | IDA/Ghidra interfaces, DbgEng, Capstone, LIEF, Frida | Preserve actual resource ownership and software constraints; an artificial MCP hop is unnecessary |
| C — Internal extension | Source components or custom code implement a suitable internal responsibility | Algorithms, parsers, evidence models, workflows and supporting infrastructure | Reused code can belong in the domain core or shared infrastructure; it need not be a provider or plugin |

These are integration patterns, not exclusive labels for entire repositories. One capability can combine A, B and C. An MCP wrapper may use a native SDK internally. An imported library may supply a native capability or support internal domain logic depending on its role. Reuse preserves provenance, license obligations, dependency constraints and maintenance responsibility.

## 5. State, identity and information

| State | Authority |
| --- | --- |
| Goals, plans, agent conversation/context and investigative interpretations | Agent layer |
| Canonical project, target, artifact, operation, research session, binding, evidence and correlation records | Research Domain Server |
| Actual debugger, analysis database, instrumentation and native resources | Concrete provider |
| Actual process, memory, kernel/hypervisor or other target state | Target and environment |
| MCP connections, protocol sessions and transport routing | Respective host/client/server and gateway |

A stored research record describes native state; it does not establish that state is still true. A restored record or reconnected transport does not prove a debugger binding remains valid. Human actions, other agents, external tools and target execution can change state outside the system's requests.

The conceptual entities are Research Project, Target, Artifact, Execution Context, Analysis Session, Runtime Session, Provider, Provider Binding, Capability, Operation, Observation, Evidence, Correlation, Finding and Hypothesis. This is not a selected database schema or fixed set of table cardinalities. A PentAGI flow must not silently be equated with a URCA project or research session without a mapping decision.

A research session can coordinate multiple qualified native contexts. Multiple agents or sessions may refer to one native resource. Coordination and exclusion must apply at that actual shared resource boundary. A separate flow or canonical session does not establish exclusive native control. Binding to an externally created session does not confer authority to close the debugger, stop the target or release externally owned resources.

Identity and location are distinct. A PID or module name alone does not prove artifact/version/execution identity. File offsets, static addresses, RVAs and runtime virtual addresses are different coordinate systems. Correlation records must retain the matching artifact/build, loaded module, relevant process/thread/address space, mapping basis and limitations. An IDA observation and an x64dbg observation are not automatically about the same binary or runtime instance.

Original observations preserve what was reported. Normalized observations preserve compatible meaning and limitations. Derived evidence records transformations and sources. Findings and hypotheses express interpretations. Historical evidence can remain valid evidence of an earlier context while being unsuitable as proof of current state.

Artifacts and evidence can be retained locally or referenced externally. Access, transfer, sharing, model-service disclosure, retention and release are governed boundaries. A reference to missing or inaccessible content must remain unavailable rather than silently resolving to another version. Agent memory may reference authoritative research records without replacing their ownership.

## 6. Operations, effects and continuity

A domain operation identity is independent of an HTTP request, MCP message ID, model tool-call ID or individual execution attempt. Its attempts and constituent operations retain associations with the intent, realization, contract, context, authority, effects and outcomes. A transport retry must not silently become another research action.

Effects can include observation, computation, domain-state mutation, provider-state mutation, execution control, target modification and resource creation/release. An operation can have several effects. A nominal read can drain events, update an analysis database or consume resources. Compositions aggregate effects and constituent outcomes; a later failure does not undo a completed earlier step.

Unsupported, inapplicable, unavailable, denied, failed, partial, canceled and uncertain outcomes remain distinct. Empty, absent, unknown and unobserved also remain distinct. Successful provider execution, complete observation, successful evidence retention and successful response delivery are separate facts. Evidence retention failure must not produce a fictional evidence reference. Cancellation acceptance does not prove native work stopped, and an interrupted mutation does not prove no effect occurred.

Delegation preserves the originating principal's project, target, resource and effect authority. Gateway authentication, provider credentials, agent delegation and native OS permissions are separate authorities. Authorization must be checked where applicable at execution and continuing-access boundaries, including after relevant revocation or context changes.

## 7. Seven workflows understood

| Source workflow | Interpretation |
| --- | --- |
| 9.1 Discovery and exposure | Provider information informs domain applicability and qualified exposure; gateway access policy and the PentAGI host produce the caller's usable catalog |
| 9.2 Invocation and result delivery | Domain validates context/effects/authority, resolves a compatible binding, executes, records actual outcomes and evidence as applicable, and returns a bounded canonical result |
| 9.3 Sessions and artifacts | Establish project/target/artifact context, resolve authorized access and native bindings, distinguish persisted records from live resources, and release only resources actually owned |
| 9.4 Static–dynamic investigation | Agent develops a question/hypothesis; providers supply observations; domain correlates explicitly matched contexts; agent evaluates evidence and uncertainty |
| 9.5 Events and asynchronous work | Preserve supported progress/events with operation and session context, ordering gaps and access scope; the host decides whether an event starts another model turn |
| 9.6 Failure and recovery | Preserve partial effects and evidence, distinguish communication failure from unknown execution, reconcile affected bindings, and avoid unsafe replay or incompatible fallback |
| 9.7 Reuse and expansion | Start from a required architectural responsibility, assess available assets, qualify semantics/dependencies/license/trust, and admit only the demonstrated scope |

The diagrams do not require provider-pushed discovery notifications, reliable event streams or cancellation support from every provider. Downstream MCP providers may be reached directly by the domain or through qualified gateway routes. Routing must not recurse into the same canonical endpoint. In-process work needs no gateway hop.

## 8. Example user workflow

For an illustrative request to inspect a selected executable, observe its loaded modules and explain the evidence, the intended sequence is:

1. The web UI submits the request to PentAGI. Its selected local model reasons over the permitted context and visible capabilities.
2. The PentAGI host invokes a canonical operation through agentgateway with the applicable research context and authority.
3. The Research Domain Server checks project/target/session applicability, effects, permissions and bounds, then selects or retains a compatible provider binding.
4. A qualified realization uses an external MCP service, native API or internal implementation to perform the applicable work. No debugger control is implied by an observation request.
5. The domain preserves the original observation, compatible normalized meaning, provenance, context, uncertainty and independently known execution/retention outcomes.
6. Results or evidence references return through the gateway and host. Under the applicable data-disclosure policy, PentAGI supplies bounded observations to the selected local model.
7. The model interprets the evidence and decides whether to ask another question, invoke another capability or deliver a final answer. The host retains the conversation/turn lifecycle; the domain retains the research records it owns.

The example illustrates responsibilities, not an implemented tool name, guaranteed operation sequence or completed end-to-end feature. Search, debugging control, kernel analysis and Hyper-V each still need their own qualified capabilities and target contexts.

## 9. Relationship to this checkout and previous plans

The source comparison here is selective: the existing architecture/assistant plan, `controller/mcp.go`, `controller/mcp_model.go`, `controller/mcp_web.go`, the A1.3 record, and the REA observation service/contracts/adapter overlays were inspected. This is not a full implementation audit or a fresh runtime check. The existing validation manifest records historical execution evidence, not present endpoint availability.

| Existing work or assumption | URCA interpretation and required reassessment |
| --- | --- |
| Docker-hosted PentAGI and local-model binding | Useful agent-host and model-qualification work; full tool/result reasoning and host lifecycle remain necessary |
| PentAGI → host REA → x64dbg baseline | A qualified narrow baseline under the earlier design; the canonical URCA path introduces agentgateway and an explicit domain authority |
| Modified REA as the required primary semantic server | Replaced by the user's selection of REA as an external provider; preserve the domain's canonical ownership and explicit references to REA-owned observations |
| MCP client, approvals, owner checks, invocation journal and outcome handling | Candidate reusable infrastructure; map each responsibility to host, gateway or domain before moving or duplicating it |
| REA `DebuggerObservationService`, operation contracts and x64dbg observation adapter | Candidate domain-service, evidence and realization assets; assess semantic fit, ownership, persistence and dependencies before reuse |
| Current one-tool web planner | Existing source still plans at most one tool and its web execution keeps `ShareResults: false`; it does not implement the intended result-bearing assistant |
| Existing fixed flow/workspace binding | A conservative implementation profile; URCA additionally requires explicit project/session/resource relationships and coordination of genuinely shared native resources |
| Historical A1 qualification | Retain its actual local-model/browser evidence; it does not qualify a gateway, new canonical contracts or cross-provider domain behavior |
| Previous A2–A8 assistant plan | Preserve its requirements and receipts, then revise ownership and dependencies against URCA before implementation; conversation ownership belongs to the agent, canonical research state to the domain |
| IDA, WinDbg, Windows kernel, Hyper-V and bounty goals | Retained research direction; each extension must be qualified for its actual operations, context, effects and evidence semantics |

The existing `INTEGRATION_ARCHITECTURE.md` and `IMPLEMENTATION_PLAN.md` are preserved as the earlier baseline. This review does not silently rewrite their historical statuses, continue their next milestone, relocate code or change running services. A revised implementation plan should follow the sanity check and a responsibility/contract mapping.

## 10. Alignment criteria carried forward

All 26 invariants remain applicable. I01–I08 protect domain authority, separate decisions, qualified contracts, provider independence, the three integration mechanisms, appropriate interfaces, dependency direction and faithful normalization. I09–I13 protect distinct state owners, research identity, evidence integrity, temporal validity and explicit session continuity. I14–I20 protect authorized effects, truthful outcomes, bounded recovery, systematic reuse, controlled evolution, governed native exposure and honest completion claims.

The v0.4 additions I21–I26 explicitly require domain operation/attempt continuity, delegated authority continuity, awareness of external state changes, independent execution/effect/retention/delivery outcomes, governed information lifecycle and operation/context/version-scoped qualification. They materially affect future conversation, journal, event, recovery, provider selection and evidence-delivery designs.

The image agrees with the six-region placement. The document supplies the finer rules: logical association does not mandate a process/network hop, research and transport sessions differ, effects may occur during observation, and reusable components can contribute directly to appropriate core responsibilities. Those rules must survive any simplified diagram.

## 11. Decisions deliberately left open

This table records the architecture source's open design areas. [U0.4](URCA_IMPLEMENTATION_DECISIONS.md) selects the initial implementation and trust profile for the affected areas; it does not claim that their later runtime qualification is complete.

| Decision from source section 14 | What must be resolved before the affected implementation |
| --- | --- |
| PentAGI integration | How the actual fork implements full host discovery, scoped calls, result delivery and background conversation turns |
| Domain core reuse | REA's service role is settled as external; assess suitable existing components for domain responsibilities without importing conflicting ownership |
| Contract granularity | Initial canonical capability families and explicit specialized extensions |
| Persistence and authority | Authoritative records, external evidence references and mapping between flows, projects and research sessions |
| Session semantics | Native ownership, shared-resource concurrency, external actions and validity guarantees per provider |
| Provider selection | Interchangeable realizations versus pinned sessions, dependencies or user-selected providers |
| Native-tool access | Whether an exceptional provider-specific path is needed and its governance |
| Environment/artifact access | Host/container/VM access, artifact identity, path resolution, transfer and isolation |
| Events and operations | Actual progress, notification, ordering, cancellation and completion guarantees |
| Compatibility | Versions and behavioral qualification for each relevant operation and context |
| Physical topology and technology | Service/process boundaries, languages, storage and deployment after logical ownership is clear |
| Delegated authority | Representation and enforcement of originating scope through host, gateway, domain and providers |
| Operation continuity | Domain identity, attempts, partial execution, retry and reconciliation under actual provider guarantees |
| Information lifecycle | Retention, disclosure to model services, sharing, deletion/release and unavailable evidence semantics |

The confirmed separation is that URCA governs canonical semantics, PentAGI governs agent investigation, and agentgateway governs access/transport. REA is an external provider. The next authorized planning work maps existing assets, ownership and contracts before revising implementation milestones.

## 12. Confirmed reuse-first direction

The user clarified that the central goal is a stable Research Domain MCP Server with its own architecture and contracts, using the Extension & Integration Layer to absorb the differing architectures of existing open-source tools. Stable agent integration also follows from that boundary. The updated ecosystem diagram makes reuse broader than installing MCP servers: reusable assets include complete services, engines/SDKs, algorithms, analysis features, domain models, parsers/data structures, infrastructure and verification assets. They can contribute both capability realizations and architectural components.

| Confirmed decision | Consequence |
| --- | --- |
| PentAGI → agentgateway → Research Domain Server → qualified realizations | Preserve the separation between investigation, communication/access, canonical semantics and concrete execution |
| REA is an external provider | Integrate through applicable provider contracts and an MCP adapter; do not adopt its repository structure as URCA's core architecture |
| Map project/session ownership and existing code before revised milestones | Identify authoritative records and reuse candidates before writing replacement implementations or relocating responsibilities |
| Stable MCP server architecture | Preserve canonical operations, domain ownership and compatible provider contracts while adapters mediate external repository differences |
| Stable agent architecture | Provider-specific endpoint details, API mappings, payload interpretation and native handles belong below the agent-facing contract boundary; compatible provider changes should not require rewriting agent orchestration |
| Reuse before custom implementation | Evaluate complete services, native interfaces and reusable components first; write only the missing integration, semantic coordination or capability behavior justified by an actual gap |

Stability applies to responsibilities and compatible versioned contracts. New research semantics may still require deliberate capability or contract evolution. It does not freeze the catalog, make incompatible providers interchangeable or remove the need to complete PentAGI's host-side model/tool/result loop.

The Research Domain Server is an integration and semantic coordination responsibility, not a requirement to rebuild decompilers, debuggers, parsers, databases or every infrastructure facility. Existing libraries and services can implement its parts under explicit ownership and qualification. Custom code should be justified against an assessed gap, with the chosen reuse route and maintenance burden recorded.

For each required responsibility, the planning record should identify the existing asset and version, its semantic fit, access and ownership constraints, dependency/license obligations, missing behavior, integration mechanism, destination responsibility and validation evidence. This is a proposed planning method following the confirmed direction, not a completed repository qualification or a new implementation commitment.

For example, adding a qualified analysis backend should primarily add or configure a provider realization, its contract mapping and conformance checks. PentAGI continues to request stable research capabilities and interpret results. A genuinely specialized feature remains explicitly identified rather than being forced into a misleading common abstraction.

## 13. Implementation planning

The [URCA implementation and migration plan](URCA_IMPLEMENTATION_PLAN.md) records how the existing PentAGI changes affect the transition, what remains reusable, what requires adaptation, the ownership map and the U0–U8 delivery sequence. [U0.1 source/responsibility inventory](URCA_SOURCE_REUSE_INVENTORY.md) and [U0.2 initial contracts](URCA_INITIAL_CONTRACT_DRAFT.md) are complete in their documentation scopes. U0.3.1 [reuse/artifact assessment](URCA_REUSE_ASSESSMENT.md) is complete in its source/selection scope, with [the artifact specification](URCA_PROBE_ARTIFACT_SPEC.json) and [validation](URCA_REUSE_ASSESSMENT_VALIDATION.json). U0.3.2 [executable build and isolated route/wire measurement](URCA_GATEWAY_COMPATIBILITY.md) is complete with measured limitations and [validation](URCA_GATEWAY_COMPATIBILITY_VALIDATION.json). U0.3.3 [authority/context isolation](URCA_GATEWAY_AUTHORITY.md) is complete with two-caller, revocation, scoped catalog/cache, session and live-reload evidence plus [validation](URCA_GATEWAY_AUTHORITY_VALIDATION.json). U0.3.4 [execution/delivery continuity](URCA_GATEWAY_CONTINUITY.md) is complete for the counted fixture with [validation](URCA_GATEWAY_CONTINUITY_VALIDATION.json) and explicit retry/cancellation/restart limitations. U0.3.5 [sinks/limits/consolidation](URCA_GATEWAY_SINKS.md) is complete with [validation](URCA_GATEWAY_SINKS_VALIDATION.json), selected stdout/OTLP/admin and limit measurements plus consolidated cleanup. U0.3 is complete for isolated feasibility with measured limitations; U0.4 [implementation/trust decisions](URCA_IMPLEMENTATION_DECISIONS.md) is complete for selection with [validation](URCA_IMPLEMENTATION_DECISIONS_VALIDATION.json); U0.5 [reconciliation](URCA_CONTRACT_BASELINE.md), [traceability](URCA_U0_TRACEABILITY.md) and [U1 plan](URCA_U1_MILESTONES.md) complete U0 at its declared planning/selection scope; [validation](URCA_U0_COMPLETION_VALIDATION.json) records the exit. U1.1 [common vocabulary](URCA_U1_1_VOCABULARY.md) is complete with [validation](URCA_U1_1_VALIDATION.json); U1.2 [context/ownership contracts](URCA_U1_2_CONTEXT.md) are complete with [validation](URCA_U1_2_VALIDATION.json); U1.3 [authority/grants/private management](URCA_U1_3_AUTHORITY.md) is complete with [validation](URCA_U1_3_VALIDATION.json); U1.4 [submission/immutable intent](URCA_U1_4_SUBMISSION.md) is complete with [validation](URCA_U1_4_VALIDATION.json); U1 is complete for its [frozen contract baseline](URCA_U1_COMPLETION_VALIDATION.json). U2 is complete for the [independent mock core](URCA_U2_COMPLETION.md), with [validation](URCA_U2_COMPLETION_VALIDATION.json) and an [operator runbook](urca/README.md). U3 is complete for the [private gateway/domain route](URCA_U3_COMPLETION.md), with [validation](URCA_U3_COMPLETION_VALIDATION.json) and a [runbook](integrations/urca/gateway/README.md). U4 is complete for the [external REA local-lab integration](URCA_U4_COMPLETION.md), with [validation](URCA_U4_COMPLETION_VALIDATION.json) and a [runbook](integrations/urca/rea/README.md). U5 host/model integration is next; its smaller milestones must be written before implementation. Real native, host/model and adoption gates remain open. This work does not start the previous assistant milestone, revert code or alter running services.

After adding the sibling agentgateway checkout, the user clarified that U0–U8 are major stages and each stage must be broken into smaller milestones before its work begins. The [plan audit](URCA_PLAN_AUDIT.md) incorporates the inspected gateway's protocol, namespace, authentication, retry, cache/session and telemetry behavior into required qualification. [U0's smaller milestones](URCA_U0_MILESTONES.md) are planned; no runtime stage was completed by this audit.

The later U0.1 inventory closes only source/ownership preparation. It distinguishes the clean REA base from pinned integration overlays, preserves existing PentAGI changes and historical journals, and identifies internal components as candidates rather than selected implementations. U0.3.1 records dependency/reuse assessment, static component footprints and a pinned source/builder recipe. U0.3.2 records the built artifact and synthetic route/wire measurements, including SDK schema precision loss and gateway cache-metadata/capability transformations. U0.3.3 records the selected original-token authority profile, two current domain scopes and cache/session limitations. U0.3.4 records counted intent/replay/outcome/quarantine and cancellation/deadline observations. U0.3.5 records sink/limit checks and consolidated gateway evidence, including body/token/session telemetry exposure, admin reachability and the original-client-body enforcement gap. U0.4 selects the independent Go module, measured SDK, SQLite ownership, originating authority and private gateway profile, without claiming implementation or runtime qualification.

U0.5 preserves the initial draft, examples, focused probe reports and U0.4 decisions as historical inputs. The reconciled baseline adds explicit operation-control semantics, pure retained-read/intent-capacity separation and owned runtime blockers. No U1 schema or runtime gate is completed by closing U0; the active U1 plan records subsequent progress.
