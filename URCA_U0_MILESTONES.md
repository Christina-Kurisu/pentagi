# URCA major stage U0: smaller milestones

Status: U0 complete for architecture/reuse preparation, implementation selection and isolated feasibility on 2026-12-10. [The completion record](URCA_U0_COMPLETION_VALIDATION.json) verifies the declared exits. [The reconciled baseline](URCA_CONTRACT_BASELINE.md) and [traceability](URCA_U0_TRACEABILITY.md) carry the selected contracts and remaining gaps into [the eleven-unit U1 plan](URCA_U1_MILESTONES.md). U1.1 [common vocabulary](URCA_U1_1_VOCABULARY.md) is now complete with [validation](URCA_U1_1_VALIDATION.json); U1.2 [context/ownership contracts](URCA_U1_2_CONTEXT.md) are complete with [validation](URCA_U1_2_VALIDATION.json); U1.3 [authority/grants/private management](URCA_U1_3_AUTHORITY.md) is complete with [validation](URCA_U1_3_VALIDATION.json); U1.4 [submission/immutable intent](URCA_U1_4_SUBMISSION.md) is complete with [validation](URCA_U1_4_VALIDATION.json); U1 is complete for its [frozen contract baseline](URCA_U1_COMPLETION_VALIDATION.json). U2 is complete for the [independent mock core](URCA_U2_COMPLETION.md), with [validation](URCA_U2_COMPLETION_VALIDATION.json) and an [operator runbook](urca/README.md). U3 is complete for the [private gateway/domain route](URCA_U3_COMPLETION.md), with [validation](URCA_U3_COMPLETION_VALIDATION.json) and a [runbook](integrations/urca/gateway/README.md). U4 is complete for the [external REA local-lab integration](URCA_U4_COMPLETION.md), with [validation](URCA_U4_COMPLETION_VALIDATION.json) and a [runbook](integrations/urca/rea/README.md). U5 host/model integration is next; its smaller milestones must be written before implementation. Real native, host/model and adoption gates remain open.

U0.1 [inventory](URCA_SOURCE_REUSE_INVENTORY.md), U0.2 [historical draft/examples](URCA_INITIAL_CONTRACT_DRAFT.md), U0.3 [isolated feasibility](URCA_GATEWAY_COMPATIBILITY.md) and U0.4 [implementation/trust decisions](URCA_IMPLEMENTATION_DECISIONS.md) retain their original scopes and validation records. U0.5 [reconciliation](URCA_CONTRACT_BASELINE.json) closes planning ownership; it does not upgrade fixture evidence into runtime, native/provider, model-loop or production qualification. The [major-stage plan](URCA_IMPLEMENTATION_PLAN.md) and [plan audit](URCA_PLAN_AUDIT.md) remain the architectural/acceptance inputs. Later stages still need their own smaller-milestone breakdown before work begins.

## U0 scope and entry

Establish the smallest defensible architecture/contract/reuse baseline before building the stable MCP server. The user has selected PentAGI, agentgateway, a separate canonical research semantic authority and external REA. Those choices need no repeated confirmation. U0 does not implement the domain server or change the working local lab. Only its explicitly isolated compatibility experiment may execute fixture traffic in U0.3.

Current workspace inputs are PentAGI plus the sibling agentgateway and REA checkouts. The audit is a source-review input; the later U0.1 inventory records actual selected-file identities, local changes, asset dispositions and ownership. Neither source review qualifies a gateway artifact or closes U0.3 runtime acceptance.

## U0.1 Source, reuse-candidate and ownership inventory

Objective: know what exists and which architectural owner can reuse it.

Prerequisites: confirmed target and access to the three checkouts and existing qualification records. Read applicable repository instructions before changing any source; this milestone itself is read-only except its documentation outputs.

Work: record commit/working-tree state and selected source hashes; identify the host MCP/client/model/UI seams, gateway routing/policy/protocol seams, external REA contracts and supporting tests. Classify each asset as keep, adapt, evaluate for reuse or retire only after replacement. Map canonical project/session/evidence authority, host conversation/turn ownership, provider-native resources and transport state. Inventory old profiles/journals by reference without publishing their contents or credentials.

Delivered: [URCA_SOURCE_REUSE_INVENTORY.md](URCA_SOURCE_REUSE_INVENTORY.md), with verified source pointers, candidate versions/licenses/dependencies, owners, uncertainties and a first dependency map. [The manifest](URCA_SOURCE_REUSE_INVENTORY_MANIFEST.json) records 26 asset groups, 127 selected source files and the pre-output working-tree snapshot. Completion is limited to inventory and documentation; dependency/reuse qualification and runtime behavior remain later work.

Validation: every current-source claim has an owning path/identity; prototype and historical runtime evidence are labeled; local edits are distinguished from commits; no entire repository is classified as one semantic component by default. The inventory does not silently equate a PentAGI flow with a URCA project or claim an added gateway directory is a deployed service.

Exit: enough ownership/reuse information exists to draft the first context contracts without choosing a framework blindly. No implementation source or runtime changes are needed. If a source is unavailable, record the limited claim and finish independent inventory work.

## U0.2 Small capability, context and authority drafts

Objective: define what the first server slice must mean and what the gateway probe must preserve.

Prerequisite: U0.1 ownership map; independent reading may overlap but owner-dependent decisions follow that map.

Work: draft status/module observation and bounded evidence retrieval. Define canonical capability/version versus tool name, project/target/artifact/context identity, research/native binding, operation/attempt correlation, declared effects, prerequisites, bounded data and evidence availability. Separate execution, effects, coverage, retention and delivery outcomes. Specify principal/project/target/effect authority across host, gateway, domain and provider, including untrusted caller headers and external resource ownership.

Delivered: [URCA_INITIAL_CONTRACT_DRAFT.md](URCA_INITIAL_CONTRACT_DRAFT.md), with [literal examples](URCA_INITIAL_CONTRACT_EXAMPLES.json), nine representative responses, 24 acceptance scenarios and two synthetic provider shapes. [The validation record](URCA_INITIAL_CONTRACT_VALIDATION.json) records static consistency and full I01–I26/Q01–Q10 mapping. Completion is provisional drafting only; no implemented API, gateway behavior or adapter conformance is claimed.

Validation: map I01–I26 to the applicable obligations and Q01–Q10 to test questions. Check that an independently shaped fixture fits without REA types in the core, that an empty result does not imply complete absence and that a lost reply does not imply no effect. Record unresolved gateway behavior for U0.3.

Exit: a concrete probe specification and small contract surface exist. Final persistence, SDK and wire/tool naming choices stay open where probe evidence can affect them.

## U0.3 Reuse assessment and isolated gateway probe

Objective: measure the selected gateway/client path before finalizing the implementation profile, while identifying existing software that can satisfy the contracts.

Prerequisites: U0.1 identities and U0.2 probe questions. Use existing upstream test/fixture assets where suitable. Any new fixture must remain bounded and minimal, with a counted deterministic effect for replay tests. No live debugger, local model or production credentials are needed.

Reuse assessment: compare the existing MCP SDK/client and applicable gateway/REA/components/tests against the draft responsibilities. Record version, license, dependency, semantic/lifecycle fit, customization and maintenance burden. The gateway's Rust implementation does not select the domain server's language. Its pinned Rust toolchain and Git patches affect artifact reproducibility and must be assessed.

Probe setup: select a build or immutable image tied to a known identity, keep its configuration/artifacts outside sibling source modifications, use isolated loopback ports and private fixture-only credentials, and avoid the current lab endpoints. Record process/container ownership and cleanup. Do not mount the host Docker socket or reuse privileged execution simply to run a gateway probe. If the available build or image cannot be obtained, record the blocker without calling source inspection runtime proof.

Probe checks: negotiate the actual supported protocol on both hops; compare direct and proxied server/tool/schema/resource identity, paging, opaque evidence and literal numeric values; test two callers and contexts; verify forged authority rejection and selected token forwarding; exercise session reuse/expiry, cache policy, configuration reload, denied calls and request/response limits. Count dispatches across failures before sending and after a fixture effect but before reply delivery. Inspect the selected logging/tracing/admin configuration for private markers. Probe retries and cancellation without equating a canceled transport with stopped native work.

Deliverables: `URCA_GATEWAY_COMPATIBILITY.md` and a credential-free validation manifest with source/image/config/client/fixture identities, measured results, observed limitations, resource cleanup and unverified cases. Reused upstream tests and new fixture evidence remain distinguishable.

Validation: each required probe outcome is measured through the configured route, with literal expected results and bounded resources/time. A single successful `tools/list` is insufficient. No claim of exact-byte transparent proxying, delegated authority or safe retries is made without its owning test.

Exit: the evidence supports a minimal single-URCA route and candidate client/server profile, or identifies a concrete gap requiring a revised candidate/contract. Fix or change only the isolated experiment where authorized; changing production, source repositories or the canonical architecture is not an implicit consequence of a failed probe. U3 still qualifies the actual domain-server route later.

### U0.3 execution units

U0.3 is a milestone group. Execute the following smaller units sequentially where evidence depends on the preceding result; finish the group only when their required evidence is available. A failed feasibility result can conclude a unit truthfully but blocks dependent implementation choices until it is resolved or the candidate is changed.

| Unit | Concrete output | Focused acceptance | Dependency |
| --- | --- | --- | --- |
| U0.3.1 Reuse and artifact assessment | Complete for [assessment](URCA_REUSE_ASSESSMENT.md) and [pinned artifact recipe](URCA_PROBE_ARTIFACT_SPEC.json); source archive prepared and builder manifest verified | Source/version/license/dependency/customization assessment recorded; executable build and runtime feasibility remain unverified | U0.1 and U0.2 questions |
| U0.3.2 Isolated route and wire compatibility | Complete with limitations: [report](URCA_GATEWAY_COMPATIBILITY.md), [validation](URCA_GATEWAY_COMPATIBILITY_VALIDATION.json), counted fixture and both-hop transcripts | Pinned gateway built; protocol, identities, schemas, pagination, numeric/evidence values measured using fixture traffic; SDK schema rounding and gateway metadata/capability mappings explicit | U0.3.1 |
| U0.3.3 Authority and context isolation | Complete with limitations: [report](URCA_GATEWAY_AUTHORITY.md), [validation](URCA_GATEWAY_AUTHORITY_VALIDATION.json), two signed callers and scoped/no-fallback cache comparisons | Forged/cross-scope/stale authority and denied effects checked; original-token passthrough, current grant/context, retained records, session reuse/idle and live reload measured; cache revocation and session-management limits explicit | U0.3.2 |
| U0.3.4 Execution and delivery continuity | Complete with limitations: [report](URCA_GATEWAY_CONTINUITY.md), [validation](URCA_GATEWAY_CONTINUITY_VALIDATION.json), operation/provider journals and counted pre-/post-effect failures | Scoped intent/replay, independent execution/retention/delivery, quarantined uncertainty, queued authority/deadline/cancellation and forwarded MCP cancellation measured; no native-stop or restart guarantee | U0.3.2 and relevant U0.3.3 authority |
| U0.3.5 Data sinks, cleanup and consolidated evidence | Complete with limitations: [report](URCA_GATEWAY_SINKS.md), [validation/consolidation](URCA_GATEWAY_SINKS_VALIDATION.json), three sink profiles and owned cleanup | Stdout/OTLP/admin and selected byte/argument/operation limits measured; body/token/session exposure and original-body enforcement gaps explicit; earlier frozen artifacts verified | U0.3.2–U0.3.4 |

These are bounded feasibility checks for U0 decisions. Full gateway/domain runtime qualification remains U3, and real native/provider behavior remains U4 and later.

## U0.4 Implementation and trust decisions

Status: complete for selection on 2026-12-10; [the decisions](URCA_IMPLEMENTATION_DECISIONS.md) and [validation](URCA_IMPLEMENTATION_DECISIONS_VALIDATION.json) select the independent Go module, SQLite ownership, originating authority, gateway/trust profile and later qualification gates. No runtime implementation is claimed.

Objective: choose a concrete implementation from the contract and reuse evidence.

Prerequisites: U0.2 drafts and U0.3 assessment/probe findings. Unresolved blockers that affect an implementation choice must remain explicit.

Work: decide server repository/package location, language and MCP SDK, reusable components, persistence/reference ownership, initial process/network placement, contract version policy, gateway single-target/name/session/cache/retry profile, authority validation and private credential boundaries. Define direct-test access versus deployed gateway-only access according to the selected trust model. Keep raw provider endpoints outside the canonical catalog unless separately governed.

Deliverable: `URCA_IMPLEMENTATION_DECISIONS.md`, with alternatives, actual evidence, chosen scope, remaining questions and consequences for PentAGI and external REA. Decisions identify gaps that justify new code rather than requiring a wholesale subsystem rewrite.

Validation: dependencies point from adapters toward domain contracts, and existing gateway facilities are configured rather than reimplemented. Domain authority does not depend on PentAGI rows, REA-native handles or spoofable identity. Data retention, budgets, uncertain execution and external cleanup responsibilities have an explicit owner.

Exit: choices are concrete enough to implement one bounded server slice and preserve its compatibility. No physical choice is represented as an architectural requirement of the source document.

## U0.5 Contract reconciliation and U1 milestone plan

Status: complete on 2026-12-10 for [reconciled initial contracts](URCA_CONTRACT_BASELINE.md), [structured ownership/gap records](URCA_CONTRACT_BASELINE.json), [I/PA/Q traceability](URCA_U0_TRACEABILITY.md) and [the U1 breakdown](URCA_U1_MILESTONES.md). [Completion validation](URCA_U0_COMPLETION_VALIDATION.json) keeps runtime gates and historical input scope explicit.

Objective: finish stage U0 with a reviewable contract-driven backlog and the required breakdown for the next major stage.

Prerequisites: U0.1–U0.4 deliverables and applicable unresolved-issue disposition.

Work: reconcile drafts with measured gateway behavior and implementation decisions; carry PA01–PA14 and Q01–Q10 into owning stage/milestone acceptance. Create `URCA_U1_MILESTONES.md`, with small independently testable contract/conformance work units, dependencies, source responsibilities, reuse decisions, validation and explicit deferred behavior. Confirm the route and data-flow diagrams match the selected ownership without erasing historical test scope.

Deliverable: updated stage status/traceability, reconciled initial contracts and the U1 milestone breakdown. Later U2–U8 breakdowns are written before their own stages start rather than being prematurely treated as fixed implementation tasks now.

Validation: every unresolved issue is resolved, deferred with a truthful capability limitation, or explicitly blocks its dependent milestone. All U0 exits are supported by their artifacts. U1 entry lists what it consumes and what it must prove. No stage is closed from an inspection report or an unavailable runtime test.

Exit: mark U0 complete only when the required milestone evidence exists, then follow the U1 breakdown within the user's authorized scope. Preserve fixture artifacts and actual cleanup/outcome records; no user lab journal or active flow is reset as a planning convenience.

## Status and execution rule

| Milestone | Status | Main dependency |
| --- | --- | --- |
| U0.1 | Complete for source/document inventory; evidence linked above | Architecture and plan audit |
| U0.2 | Complete for provisional contract drafting; evidence linked above | Completed ownership inventory |
| U0.3 | Complete for isolated feasibility with measured limitations; U0.3.1–U0.3.5 evidence linked above | Completed inventory and draft probe contract |
| U0.4 | Complete for [implementation/trust selection](URCA_IMPLEMENTATION_DECISIONS.md); runtime gates remain with owning stages | Contracts plus measured reuse/probe evidence |
| U0.5 | Complete for [contract reconciliation](URCA_CONTRACT_BASELINE.md), [traceability](URCA_U0_TRACEABILITY.md) and [U1 entry plan](URCA_U1_MILESTONES.md) | Prior milestone evidence and decisions |

Before every later major stage, apply the same objective/prerequisite/deliverable/validation/exit discipline to its smaller milestones. A milestone that spans independent decisions or cannot produce a focused acceptance result must be split further. This process does not create a new permission gate for work already authorized by the user.
