# URCA v0.6-R1 implementation plan

**Planned on 12 December 2026. D1 through D4 completed on fixtures.** [Architecture and recommendations](URCA_V06_R1_ARCHITECTURE.md) · [Design audit](URCA_V06_R1_AUDIT.md) · [Reuse decisions](URCA_V06_R1_REUSE.md) · [Existing release history](URCA_CURRENT.md)

**Goal.** A researcher can open a project, run one reviewed operation through the dedicated Research Domain MCP Server (RDS), inspect evidence and resume work with the model offline. When local inference is available, the researcher can ask for an explanation and receive a cited answer without starting another analysis. Control returns to the researcher after each action.

**D5.1–D5.4 are implemented. [D6 fixture acceptance](URCA_D6_ASSISTED_RESEARCH.md) passed with assistance opt-in.** The [manual workflow and browser fixtures](URCA_D5_MANUAL_RESEARCH.md) passed. D5.5 still needs a live signed-in check on the selected running guest. See [D1](URCA_D1_COMPLETION.md), [D2](URCA_D2_COMPLETION.md), [D3](URCA_D3_COMPLETION.md) and [D4](URCA_D4_COMPLETION.md) for earlier evidence. D1–D7 deliver the requested workstation workflow. D8 is driven by a real capability need. D9 concluded with delegation deferred. Neither blocks the low-autonomy release.

## Delivery order

| Stage | Depends on | Deliverable | Exit decision |
| --- | --- | --- | --- |
| [D1](#d1-standalone-server) | Current checkout | Independently runnable RDS baseline | A fixture client completes one request and recovers its evidence with PentAGI and the model absent. |
| [D2](#d2-five-core-responsibilities) | D1 | Explicit ownership and truthful operation outcomes | Both profile contracts and interruption behavior survive the changes. |
| [D3](#d3-persistent-research-project) | D2 | Project records and continuity | An authorized user can reopen the same records independently of a conversation. |
| [D4](#d4-capabilities-and-provider-registration) | D2, D3 | Reviewed catalog and provider mappings | A fixture can replace a compatible realization without changing public tools. |
| [D5](#d5-manual-research) | D3, D4 | **First usable release with no model dependency** | Run, View, lookup and recovery work from the UI with inference unavailable. |
| [D6](#d6-assisted-research) | D5 | Assisted interaction behind an opt-in setting | An explanation cites existing evidence. A suggestion cannot dispatch work. |
| [D7](#d7-context-and-workstation-qualification) | D6 | **Target workstation release** | Real Qwen4 and one running QEMU guest pass the functional and resource checks. |
| [D8](#d8-demand-driven-expansion) | D7 and a concrete need | One additional operation or realization | Its specific version and environment pass independent qualification. |
| [D9](#d9-optional-delegation-review) | D7 and a demonstrated benefit | Decision to defer or trial limited delegation | Manual and Assisted remain independently usable. Delegation stays off by default. |

Each milestone below is a unit of implementation and verification. Start with its named test or observable behavior. Record which existing code already satisfies it. A passing baseline can close a milestone without a refactor. Before the next stage, record changed files, test results, negative controls, unresolved limits and the last compatible rollback point.

## Decisions that apply throughout

- **Placement.** Keep PentAGI, agentgateway, the dedicated Go RDS, its private SQLite journal and local Qwen4 inference on Linux. Exactly one QEMU guest with 4–6 GiB runs the selected provider and holds its local resources. Initially use one profile per RDS instance and one active profile for a shared guest resource. The program never automatically pauses, resizes or stops the guest.
- **Control.** PentAGI owns the conversation, action review and Context Builder. The gateway enforces route access. The RDS checks operation authority, coordinates work and retains evidence. The provider owns native state. No model runs inside the RDS. Keep the ordinary PentAGI agent workflow independent.
- **Reuse.** Check the [14 component mappings](URCA_V06_R1_REUSE.md#3-cross-check-of-the-14-component-mappings-in-section-1321) before adding code. Prefer working URCA code, an existing service or library, compatible source extraction, then a design or test pattern. Write custom code for the remaining gap. Record revision, dependency and license review, runtime ownership and conformance evidence for new reuse.
- **Scale.** Keep one modular server application, configured providers, explicit typed registration, on-demand status reads and simple limits. Defer additional gateways, workers, schedulers, plugin loaders, automatic registration, vector or graph services and background model work. The [ToolHive assessment](URCA_V06_R1_REUSE.md) explains the current dependency tradeoff.
- **Compatibility.** Keep the file and observation catalogs, permissions, credentials, presentation limits, intent encodings and journal formats distinct. Protect existing consumers with versioned changes. Preserve existing host checks when adding a separate model-independent path. A common name such as `evidence_read` does not imply compatible input or authority.
- **Scope.** Start with the selected benign file fixture and existing local connection. Preserve the [U7 observation scope](URCA_U7_COMPLETION.md) separately. Wider remote connectivity and multi-user provider sharing require independent qualification.

## Existing work to carry forward

[U0–U7](URCA_IMPLEMENTATION_PLAN.md) and [R0–R4](URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md) are historical stage identifiers. The file profile already has an independent executable, durable operation keys, provider integration, retained reads, an Assistant workflow and a packaged local deployment. The [provider reorganization](URCA_PROVIDER_ORGANIZATION_COMPLETION.md) adds explicit typed factories and tested extension points. R5 remains deferred and corresponds to the additional-provider branch of D8. The D stages describe incremental work on top of these results.

The working tree includes uncommitted changes. Preserve its actual inputs before modifying files covered by the [organization manifest](URCA_PROVIDER_ORGANIZATION_VALIDATION.json). The existing [saved verifier](integrations/urca/organization/verify.py) checks predecessor evidence and source identities. Keep archived revisions available for historical checks and verify changed files separately. Never silently rehash a historical release as a new acceptance.

## D1 Standalone server

**Outcome.** Establish a repeatable client-to-server test independent of the Assistant. Start with [urcafile](urca/cmd/urcafile/main.go), [file composition](urca/internal/fileanalysis/deployment.go), the [existing test provider](urca/internal/fileanalysis/deployment_test.go) and [MCP handler tests](urca/internal/fileanalysis/mcp_test.go). Keep [urcaextend](urca/cmd/urcaextend/main.go) as the observation reference. The command named [urcad](urca/cmd/urcad/main.go) currently wires fixtures.

- [x] **D1.1 Capture the baseline.** Record Git revision, tracked and untracked inputs, contract digests, build versions and the organization verifier result. Preserve referenced predecessor files. Inventory the three file tools and five observation tools, their versions and host checks. Use disposable state and synthetic identities only.
- [x] **D1.2 Prove program independence.** Reuse a generic SDK client with the approved gateway route and a counted benign provider fixture. Start the domain without PentAGI, a model endpoint or a VM. Check the approved catalog, submit once, look up the operation and read evidence pages to a verified digest. Use zero automatic operation retries.
- [x] **D1.3 Prove continuity and refusal.** Replay the same scoped key and identical intent, then try changed intent, stale context and the wrong owner. Restart with retained state and the fixture unavailable. Verify history access, denial of new work in history mode and no additional provider invocation.
- [x] **D1.4 Close only observed lifecycle gaps.** Separate readiness for history and execution while preserving existing tool names. Check shutdown during pending work and after the durable dispatch marker. Release only owned resources. Keep required gateway compatibility behavior.

**Exit evidence.** A reproducible fixture transcript, profile and build identities, operation count, provider invocation count, retained digest, refusal outcomes and restart result. One canonical operation can include multiple native calls. Count invocations at the typed provider boundary separately from individual native calls.

## D2 Five Core responsibilities

**Outcome.** Establish one owner for each decision without forcing a package migration. Use the [Core ownership map](URCA_V06_R1_ARCHITECTURE.md#the-five-owners-inside-the-core), [file lifecycle](urca/internal/core), [observation application](urca/internal/application) and [typed ports](urca/internal/ports/ports.go).

- [x] **D2.1 Pin boundaries.** Capability System owns typed definitions and interpretation. Operation Processing coordinates admission and transitions. Research State records identity and lifecycle. Evidence Management owns provenance, validity and retrieval. Provider Management owns semantic qualification, selection and binding associations. Verify that provider-specific types, protocol implementation and database choices stay outside shared semantic rules.
- [x] **D2.2 Compare the two lifecycles.** Trace validation, duplicate detection, scope checks, resource reservation, dispatch, completion, recovery and cancellation in each profile. Share only equivalent behavior. Preserve grant checks, fixed-owner checks, profile key scopes and externally owned resources.
- [x] **D2.3 Correct misleading outcomes.** Cover the [observed deadline classification issue](URCA_V06_R1_AUDIT.md#findings-that-change-the-implementation-design). Exercise expiry with valid authority separately from denial. Preserve truthful internal reasons and use a compatible response or a versioned contract if the current schema cannot express the distinction.
- [x] **D2.4 Exercise fault cases.** Track execution, effects, completeness, cleanup, retention and delivery separately. Interrupt before and after dispatch, fail evidence storage, truncate delivery and fail a later constituent. Verify retained partial facts, no invented reference, no assumed rollback and no replay of uncertain work.

**Exit evidence.** Both profile suites, dependency checks, public catalog comparisons and a failure matrix showing the operation records and actual provider call counts. Closing a host turn must never be presented as a confirmed native stop.

## D3 Persistent research project

**Outcome.** Provide a project view that survives chat and model changes. Start from [binding identity](urca/internal/core/types.go), [SQLite storage](urca/internal/adapters/sqlite/store.go), [history](urca/internal/core/history.go), [host storage](backend/pkg/urca/store.go) and the [project ownership rules](URCA_V06_R1_ARCHITECTURE.md#what-persists).

- [x] **D3.1 Define the minimum project.** Start with one authorized owner, flow and configured project. Map existing project, target, versioned artifact, environment, session, provider binding, operation, observation and evidence identifiers. Leave unavailable identity fields unknown. Do not invent runtime identities for file inspections.
- [x] **D3.2 Resolve retained records.** Add only missing project lookup and paging behavior. Use scoped references, profile and binding revision, source identity and digest. Preserve capture time where known, provenance, coverage and validity. If a new public operation is necessary, design a separate versioned profile before registration in D4.
- [x] **D3.3 Keep interpretations separate.** Store authored notes, hypotheses and accepted findings in the host with revision, author and evidence links. Link conversations to the project. Record correlations only with an explicit basis, limitations and validity. A suggested conclusion requires researcher acceptance.
- [x] **D3.4 Prove restoration.** Using a host integration test, close a fixture conversation, restart the host and RDS, then resolve the project from a different authorized conversation without starting the provider. Test wrong owner, revoked access, changed binding, missing evidence and an old observation presented alongside new data. Check migration and rollback on disposable copies of prior records.

**Exit evidence.** The same authorized references and byte digests resolve after restart. Reopening cannot claim that a native session still exists. New notes cannot overwrite evidence. A changed subject or inaccessible record cannot silently substitute another result.

## D4 Capabilities and provider registration

**Outcome.** Preserve a small reviewed catalog. Reuse the [typed registry](urca/internal/providers/registry.go), [function contract](urca/internal/capabilities/functionanalysis/provider.go), [observation catalog](urca/internal/capabilities/runtimeobservation/contract.go) and [REA mapping](urca/internal/providers/rea/adapter.go).

- [x] **D4.1 Document existing operations.** For each profile record public identity, version, input and result types, prerequisite context, effects, budgets, handler or provider mapping, source version, proof and exposure policy. Derive projections from the owning definitions wherever possible.
- [x] **D4.2 Separate discovery from admission.** Keep the gateway route, observed provider inventory, qualified mappings, domain definitions and exposed tools distinct. Check only configured endpoints. Unknown tools remain private. Reject drift in required identity or schemas before using the affected mapping.
- [x] **D4.3 Preserve both exposure paths.** Use a common contract when the behavior fits. Keep specialized semantics explicit and subject to the same scope, effect, evidence and availability checks. Internal handlers need no invented provider. Keep native names and credentials inside the integration boundary.
- [x] **D4.4 Test substitution.** Use the existing alternate fixture to show identical public behavior for a compatible realization. Reject incomplete registrations, incompatible results, unrelated native contexts and unauthorized fallback. Verify both exact host catalogs. Keep local REA 7.0.0 components distinct from the selected 7.1.0 service.

**Exit evidence.** A reviewed catalog comparison and adapter conformance cases, including a negative case for missing required facts. A fixture proves the extension mechanism only. Adding another real provider belongs to D8.

## D5 Manual research

**Outcome.** Deliver the first researcher-facing release. A signed-in user can run one configured operation and inspect it without configuring or loading a model. Reuse the [host controller](backend/pkg/controller/urca_assistant.go), [binding checks](backend/pkg/urca/file.go), [runtime](backend/pkg/urca/runtime.go), [REST service](backend/pkg/server/services/urca.go) and [Assistant panel](frontend/src/features/flows/urca/flow-urca-assistant.tsx).

- [x] **D5.1 Separate readiness.** Design a versioned host configuration for manual access. Current file configuration requires model credentials and disclosure permission. Separate project access, retained reads, fresh execution and explanation readiness. Preserve user, tenant, flow, edit rights, context, domain credentials and binding checks. Missing model settings must never imply permission to disclose results.
- [x] **D5.2 Add View.** Open the selected project without creating a model conversation. Show subject, source, capture time if known, operation status, coverage, evidence references and limitations. Page authorized records directly. Distinguish an unavailable provider from an unavailable store and distinguish historical from current facts.
- [x] **D5.3 Add Run.** Present the selected action, artifact, provider, binding, limits and effects. One deliberate confirmation authorizes one immutable request. The host supplies the approved arguments and persists the scoped key before dispatch. A changed selection invalidates the review. Preserve existing file conversations and their one-step limit. Link a new manual operation to the project independently.
- [x] **D5.4 Handle interruptions.** Reuse the original key on refresh and lost replies. Show pending, partial, uncertain and retained outcomes. Keep lookup, supported cancellation and history accessible during work. Prevent double clicks and concurrent conflicting activity at both the host and the actual resource boundary.
- [ ] **D5.5 Exercise the browser workflow.** With inference unavailable, open the project, Run once, refresh, View the outcome, restart and follow its citation. Repeat with stale revision, denied access, history mode and an interrupted response. Check the ordinary PentAGI Assistant still works independently. Use the selected local benign fixture for the real release check after fixture tests.

**Exit evidence.** Browser and API records show zero model factory or generation calls, exactly one accepted analysis for the confirmed action and no additional analysis for any View, refresh or recovery. A manual release can ship while model qualification remains open.

## D6 Assisted research

**Outcome.** Add assistance as an optional capability of the same project. Start with a deterministic model double and a single bounded evidence excerpt. Use the [model adapter](backend/pkg/urca/model.go), [file host](backend/pkg/urca/file.go), [runtime tests](backend/pkg/urca/runtime_test.go) and [UI tests](frontend/src/features/flows/urca/flow-urca-assistant.test.tsx). D7 qualifies the real workstation before Assisted becomes the preferred mode.

- [x] **D6.1 Add mode selection.** Offer Manual and Assisted with visible availability and a reason when inference is unavailable. Keep Manual available independently. Only the assisted path may open a model client after authorization and disclosure checks. Keep Delegated disabled.
- [x] **D6.2 Add Ask and Explain.** Give the model the question and selected evidence with no execution tools. Enforce at most one generation per request. Reject unexpected tool calls and truncated answers. Check cited references against evidence actually provided. If facts are missing, report the gap or offer a narrower selection.
- [x] **D6.3 Add reviewed suggestions.** Present any recommendation as a proposal. The host resolves it to an admitted operation for display. Never execute model-provided endpoints, arbitrary arguments or instructions embedded in evidence. Only a separate Run decision can dispatch. A second Explain is optional after completion.
- [x] **D6.4 Prove the stopping rules.** Test ordinary chat, a request for current information, incomplete evidence, false citations, cancellation, provider events, model timeout and model outage. Every path returns control. No implicit tool loop, automatic retry, specialist delegation or background generation is allowed.

**Exit evidence.** A cited answer, an explicit uncertainty response, a rejected fabricated citation and a successful manual result after a failed explanation. Confirm each action count against the matrix below. Keep the new assisted path opt-in pending D7.

## D7 Context and workstation qualification

[64K implementation and acceptance](URCA_D7_64K.md) covers configurable input, output and timeout limits, cancellation, monitoring and long evidence. The original [workstation report](URCA_D7_WORKSTATION.md) records the implemented host controls and measured Qwen trials. D7.4 remains partial pending guest measurements under real provider work. D7.5 retains Manual pending signed-in acceptance and live rollback verification.

**Outcome.** Qualify the actual local model with exactly one running guest. Follow the [workstation design](URCA_V06_R1_ARCHITECTURE.md#8-low-autonomy-on-one-workstation), [memory budget](URCA_V06_R1_AUDIT.md#qwen4-and-qemu-memory-budget) and [existing qualification approach](integrations/urca/fileassistant/README.md). The old 4B receipts remain historical.

- [x] **D7.1 Build the host Context Builder.** Select the current question, scoped subject, requested evidence, provenance, time, coverage, limitations and known contradictions first. Add relevant linked facts and accepted conclusions only when useful. Keep the complete journal outside the prompt. Count rendered tokens including template overhead. If required facts and qualifications cannot fit together, narrow or page the selection. Do not use another generation for summarization.
- [x] **D7.2 Enforce resource limits.** Permit one active generation across conversations and one resource-intensive operation at a time. Initially serialize the two on this workstation. Hold no inference slot while waiting for a provider. Make busy state explicit. Keep status, authorized history and cancellation usable. Coordinate the shared model endpoint if other clients use it. No automatic VM lifecycle actions.
- [x] **D7.3 Qualify the new binding.** Use the i5-12400 host with 32 GB RAM, RTX 3060 with 12 GB VRAM and OpenUncensored/Qwen4-35B-A3B-Uncensored-GGUF Q4_K_M. Start with partial CPU placement, mapped lazy embeddings, text only, one slot, 4,096 total tokens and 768 tokens reserved for output including reasoning. This leaves at most 3,328 rendered input tokens. Check the actual model digest, serving build, placement, reasoning behavior, disclosure settings, timeout and harmless protocol probe. Record the settings that work. The hardware trial can begin as soon as a representative fixture is available. Final acceptance uses the integrated D6 path.
- [ ] **D7.4 Measure the shared workstation.** Compare baseline desktop and guest, loaded model, a short and long explanation, a representative benign operation and a follow-up. Start with the actual 4–6 GiB allocation. Compare the other endpoint of that range only as a separate planned configuration if needed. Record peak VRAM, minimum available host RAM, guest paging, swap activity, disk stalls, time to first token, answer time, token counts and citation accuracy. Use repeated cold and warm trials. Keep the same single guest.
- [ ] **D7.5 Decide release readiness.** Verify two simultaneous requests never generate concurrently. Confirm the guest stays usable, no out-of-memory failure or sustained paging stalls occur, required answers cite the correct evidence and the tested requests finish within the recorded budgets. Test over-budget input, missing data and inference failure. If unsuitable, keep Manual available and record the limiting resource before retuning. Verify restart, compatible rollback and continued access to prior evidence.

**Exit evidence.** A scoped workstation report with actual settings, resource measurements, response samples, access controls and rollback results. Enable Assisted as the preferred mode only for a qualified binding. On loss of readiness, offer Manual with the existing records intact. File size and idle memory snapshots alone cannot close D7.

## D8 Demand-driven expansion

**Deferred after the [D8 capability review](URCA_D8_CAPABILITY_REVIEW.md).** The current workflow fits the existing contract. The milestones below apply when the entry condition is met.

**Entry condition.** A researcher identifies a concrete question that an existing operation cannot answer or an implementation that can supply an existing contract. Additional-provider work also satisfies the intent of [R5](URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md) when its original acceptance criteria are met.

- [ ] **D8.1 Define one gap.** Record a representative benign input, expected facts, acceptable limitations, effects and access. Check existing contracts and the reuse map before designing anything new.
- [ ] **D8.2 Choose the smallest change.** Reuse an external MCP service, an existing native interface or an internal component. Keep a compatible replacement behind the same contract. For new semantics, choose an explicitly scoped operation or a versioned common contract. Give changed catalogs a compatible host path.
- [ ] **D8.3 Qualify and isolate.** Compare the mapping against fixtures and the intended environment. Check capability drift, provider loss, effect reporting, evidence integrity, resource conflicts and existing project recovery. Disable the addition without invalidating retained history.

**Exit evidence.** Version- and operation-specific acceptance plus the unchanged baseline checks. When no gap is identified, leave D8 deferred.

## D9 Optional delegation review

[Review completed on 2026-12-12](URCA_D9_DELEGATION_REVIEW.md). The fixed sequence saved no operator action. Delegated remains disabled.

**Entry condition.** Repeated manual use demonstrates a specific benefit from a bounded sequence. D8 is independent. Remaining in Assisted mode is a valid final decision.

- [x] **D9.1 Evaluate the need.** Compare a saved manual procedure and a bounded domain composition before considering any additional model calls. Record the expected benefit, extra resource cost and failure modes.
- [x] **D9.2 Define limits before a trial.** Require explicit opt-in for a fixed subject, permitted actions, effects, maximum steps, inference budget, expiry and stop conditions. Recheck scope at every step. Preserve constituent outcomes and return control on ambiguity, change, denial or cancellation.
- [x] **D9.3 Decide from fixture results.** Compare the same benign task against Manual and Assisted. Test expiry, duplicate requests, partial success, cancellation and attempts to exceed scope. Record a go or defer decision. Any production enablement is a separate decision.

**Exit evidence.** A reasoned decision with measured benefit and bounded behavior, or a documented deferral. No independent goal pursuit, automatic enrollment, open-ended planning or VM control is implied.

## Acceptance matrix

Count model generations and fresh canonical submissions using independent counters. Operation lookup, evidence paging and owned cleanup are separate from fresh work. For recovery, also verify that accepted operations and provider effects have not multiplied.

| Scenario | Model generations | Fresh operations | Observable result |
| --- | --- | --- | --- |
| View, status, citation or refresh | 0 | 0 | Authorized records or a precise availability reason |
| Confirm Run with the model offline | 0 | 1 | One durable key and an outcome or pending reference |
| Duplicate confirmation or lost response | 0 | 0 additional | Same key, lookup or explicit uncertainty |
| Ask about retained evidence | At most 1 | 0 | Cited answer or a stated limitation |
| Ask for an unobserved current fact | At most 1 | 0 | Explain uncertainty and wait for a Run decision |
| Ask, confirm Run, then choose Explain | At most 2 total | 1 | Separate decisions with a new cited observation |
| Explanation fails after successful Run | At most 1 for Explain | 0 additional | Existing result remains inspectable |
| Wrong owner, stale approval or denied disclosure | 0 for the denied action | 0 | Refusal before the prohibited work |
| Background event or unsolicited model tool call | 0 additional | 0 | No automatic follow-up |

## Verification and rollback

1. **Before editing a stage**, inspect current changes, record the previous working state and run the applicable saved checks. The starting command for the D5 fixture baseline from the repository root is `python3 -B integrations/urca/d5/verify.py`. It verifies saved evidence and cannot replace a live acceptance run.
2. **During implementation**, follow [repository test guidance](AGENTS.md). Test through public entry points. Prove new assertions against deliberate faults only in disposable copies. Use the pinned Go toolchain and `go test -race -count=1 ./...` from `urca/` for domain changes. For host changes, run the affected suites from `backend/`, including `go test -race -count=1 ./pkg/urca ./pkg/controller ./pkg/server/services` when those packages change.
3. **For UI changes**, run the focused Assistant tests, `pnpm run typescript`, lint, formatting, build and relevant browser cases from `frontend/`. Reuse [the existing browser scenario](frontend/e2e/tools/urca-r3-live.mjs) where applicable. Record fixture, real provider, real model and packaged deployment results separately.
4. **Before release**, keep redacted receipts for the source and contract identities, settings, observed counters, failure cases, skipped checks and limitations. Keep credentials, private conversations and raw research data out of public evidence. Check predecessor compatibility using preserved revisions.
5. **If a stage fails**, disable the new path and return to the last compatible profile. Stop only owned writers before switching. Verify record compatibility, operation state and evidence digests. For incompatible formats, preserve the original state for history and isolate the new store. Never clear an unresolved operation, replay a request, rewrite old evidence or stop the guest to make rollback pass.
