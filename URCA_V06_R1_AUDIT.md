# Dedicated RDS architecture audit

**12 December 2026** · [Reviewed architecture](URCA_V06_R1_ARCHITECTURE.md) · [Source proposal](URCA_v0.6-R1_Architecture_and_Workflows.md) · [Implementation index](URCA_CURRENT.md)

**Conclusion.** A dedicated server fits the proposal and the existing code. Reuse the independent Go module and start with the working file server. Keep observation support behind its own profile while sharing infrastructure that has equivalent behavior. The biggest compatibility risk is treating identical tool names as identical contracts. The biggest ownership risk is assuming that separate server sessions isolate the same native resource.

The [repository reuse review](URCA_V06_R1_REUSE.md) checks all 11 source groups and 14 component allocations from the original proposal. It distinguishes existing integrations from optional dependencies and identifies separate version constraints for REA and ToolHive.

The proposal is a review candidate. Its revision label R1 is distinct from the project's earlier R1 provider qualification milestone. This audit checks architectural fidelity and selected implementation boundaries. It makes no claim of full runtime conformance.

## 1. What to reuse

The review used the working tree based on `4309718c0`, including the existing uncommitted provider reorganization. The source proposal has SHA-256 `d9b829f4737ba8479bc9376af2036c2a3e54ec31bdfae017dea4a3c049afa9a8`. Its sections 4.2.8–4.2.10 define the ownership model used to interpret the earlier diagrams and terminology.

| Disposition | Evidence in this checkout | Reason and limit |
| --- | --- | --- |
| Reuse the standalone process | [Go module](urca/go.mod), [urcafile](urca/cmd/urcafile/main.go), [file handler](urca/internal/fileanalysis/mcp.go) | It already starts a private MCP server with its own storage, credential, network listener and shutdown. It can load history without a provider. PentAGI can stay a client. |
| Reuse the file operation lifecycle | [Intent](urca/internal/capabilities/functionanalysis/intent.go), [admission](urca/internal/core/submission.go), [execution](urca/internal/core/execution.go), [restart](urca/internal/core/service.go) | The service commits intent and resource ownership, then persists a dispatch marker before invoking the provider. On restart, pending work is classified as unstarted. Work interrupted after the marker is uncertain and quarantined. Keep these semantics. |
| Reuse storage and retained reads within their scope | [SQLite](urca/internal/adapters/sqlite/store.go), [query](urca/internal/core/query.go), [history](urca/internal/core/history.go) | Transactional metadata and blobs, scoped lookup and digest-checked paging fit a private store. A new shared evidence service would still need project access, lineage, retention and validity rules across profiles. |
| Reuse the typed extension point | [Provider port](urca/internal/capabilities/functionanalysis/provider.go), [registry](urca/internal/providers/registry.go), [composition](urca/internal/fileanalysis/deployment.go), [adapter](urca/internal/providers/rea/adapter.go) | The implementation selects a registered factory explicitly. The default file registry contains `rea-ida-v1`. A [second provider fixture](urca/internal/fileanalysis/deployment_test.go) exercises substitution in tests. This supports manual extension within the contract. |
| Reuse the observation application separately | [urcaextend](urca/cmd/urcaextend/main.go), [adoption supervisor](integrations/urca/adoption/supervisor.py), [application](urca/internal/application/operations.go), [authority](urca/internal/application/authority.go) | The adopted observation route includes compatibility ingress, grants, attempt records and shared-resource coordination. [urcad](urca/cmd/urcad/main.go) wires fixtures. [urcaread](urca/cmd/urcaread/main.go) wires a fixed REA path. Command names alone are a poor guide to which behavior to preserve. |
| Adapt the common startup boundary | [File deployment](urca/internal/fileanalysis/deployment.go), [observation registration](urca/internal/adapters/registration/registration.go), [current module guide](urca/ORGANIZATION.md) | Share lifecycle and readiness conventions. Inject the selected profile's handler, store and factories. Avoid rewriting the journals, combining credentials or making an unrelated optional provider a startup dependency. |
| Keep the host outside the server | [Host runtime](backend/pkg/urca/runtime.go), [file integration](backend/pkg/urca/file.go), [MCP client](backend/pkg/urca/client.go) | Conversation management, model tool choice, host authorization, citations and recovery of host turns belong in PentAGI. A second client still needs its own approved delegation model. |

**Reuse test.** Before extracting a shared component, compare accepted inputs, authorization and identity, side effects, failure reporting and retained records. If they agree, preserve the existing behavior and its tests. If they differ, share the mechanism behind profile-specific interfaces. Leave unrelated working paths alone.

## 2. Compatibility findings

| Boundary | File analysis | Runtime observation |
| --- | --- | --- |
| Server profile | `urca-file-analysis-v1` | `urca-u2-first-representation-v1` |
| Registered upstream aliases | `artifact_inspect`, `operation_get`, `evidence_read` | `runtime_status_observe`, `runtime_modules_observe`, `operation_get`, `operation_cancel`, `evidence_read` |
| Model actions in this host | Only `artifact_inspect` before the first recorded step. Follow-ups use retained facts. | The two observation actions. The host handles operation lookup separately. |
| Authority and intent | Fixed domain owner and sealed context. The host binds user and flow. Keys are scoped by owner and project. | Principal, grants and live context. Keys are scoped by issuer, subject and project. |
| Provider interface | `functionanalysis.Provider.Inspect` for one selected function | `ports.Provider.Observe` plus qualification for supported observations |
| Evidence reads | Bound context, expected digest, offset and limit | Project and grant checks, representation selection and byte paging |
| Cancellation | No file MCP cancellation tool | A request can prevent pending dispatch. After dispatch the request alone cannot establish native termination. |

Checked the [file schemas](urca/internal/capabilities/functionanalysis/profile.json), [runtime catalog](urca/contracts/v0/catalog-u2.json), [runtime exposure](urca/internal/adapters/mcp/server.go), [scope filtering](urca/internal/application/catalog.go) and [runtime evidence reader](urca/internal/application/evidence.go) against the handlers and clients above. The proposal's `function_analysis`, `runtime_status` and `runtime_modules` labels describe families. Use the actual aliases in the table for this checkout.

### Findings that change the implementation design

1. **A combined catalog breaks the current host.** The file verifier expects exactly three entries and the observation verifier expects five. Both check schemas and metadata. Runtime discovery may return fewer names for a restricted principal. Preserve the profile boundary, including the current host's refusal of an unexpected catalog. Any future negotiated subset needs explicit compatibility tests.
2. **The host's discovery check is distinct from provider discovery.** The [REA client](urca/internal/providers/rea/adapter.go) verifies the selected subset of [native schemas](urca/internal/providers/rea/tools.json). Extra downstream tools confer no authority. A compatible provider behind an existing contract can leave the upstream catalog unchanged. A new public operation changes what the host must recognize.
3. **The current function contract has a real semantic minimum.** The [result validator](urca/internal/capabilities/functionanalysis/result.json) requires nonempty pseudocode. A supplier that reports only assembly cannot satisfy the current successful result contract. Preserve a specialized operation or intentionally revise the contract if that need arises.
4. **Readiness and visibility can differ.** The same file handler registers three aliases in history mode. [History loading](urca/internal/core/history.go) permits retained reads, while [submission](urca/internal/core/submission.go) refuses fresh work. Preserve this behavior for existing clients. A future readiness view should distinguish history availability from execution availability.
5. **Shared persistence does not settle common semantics.** The file lifecycle uses a sealed binding and a provider group. Observation has its own grant checks, coordination groups and attempt references. A combined coordination model needs native resource identity and authority across instances. Neither separate journals nor an MCP session proves exclusivity.
6. **Some outcome distinctions need more work.** In the [observation dispatch check](urca/internal/application/operations.go), an expired deadline and a failed context resolution can both produce `not_authorized`. The [file response](urca/internal/core/execution.go) records declared effects, execution and cleanup without a general per-constituent effects ledger. Keep known limits visible when designing a common outcome contract. Preserve existing wire behavior until a compatible change is defined.

## 3. Second pass against the proposal

The architecture preserves six system regions, five operational RDS subsystems with local governance, five systems within the Core, three extension mechanisms, two exposure paths, four RDS catalog responsibilities plus gateway configuration, and all seven workflow families. These are overlapping views of one system. For example, an external MCP adapter belongs to server integration and implements extension mechanism A.

| Source sections | Review result |
| --- | --- |
| 1–3, 4.1 | Researcher direction, delegated assistance, host integration and gateway access are separate. The reference deployment remains optional. |
| 4.2.1–4.2.7, 10 | The MCP interface projects definitions. Capability handlers interpret typed facts. Provider Management owns semantic selection and binding associations. Adapters report native behavior. |
| 4.2.8–4.2.10 | The Core sits inside the complete server. The earlier domain services and shared domain infrastructure are distributed responsibilities. Manual incremental admission fits the proposal. |
| 5–7, 13 | A/B/C are reuse mechanisms. A provider adapter can belong to the RDS and realize region 3 once. REA may also supply reference patterns. ToolHive and other candidates require separate evaluation. |
| 8–9 | The architecture covers all ten semantic topics and seven workflows, including asynchronous gaps, historical validity, recovery and reuse. A static and runtime comparison remains an example. |
| 11–12 | Governance applies across all paths. The table below maps each invariant to a check on the written design. |
| 14–15 and revision record | The checkout-specific recommendations remain distinct from the proposal and recorded qualification. The open questions are grouped below. |

### All 30 alignment checks

The section numbers refer to the [reviewed architecture](URCA_V06_R1_ARCHITECTURE.md). Each row describes a design check, not a runtime test result.

| Source ID | Sections | What the design must preserve |
| --- | --- | --- |
| I01 | 3–4 | A provider upgrade cannot silently redefine a canonical operation. |
| I02 | 1–3 | The host chooses a research action, the gateway routes and the domain selects a realization. |
| I03 | 4 | Qualification is scoped to the requested contract. Specialized behavior is explicit. |
| I04 | 3–4, 7 | A compatible provider can be substituted behind a typed interface. |
| I05 | 4 | External MCP, native integration and internal reuse remain available. |
| I06 | 4 | Internal components can use ordinary application interfaces. |
| I07 | 3, 7 | Adapters depend on domain contracts. Concrete wiring belongs at startup. |
| I08 | 5, 7 | Typed interpretation preserves source distinctions, missing facets and coverage. |
| I09 | 2–3, 5 | Host, domain, native, target and protocol state retain separate authorities. |
| I10 | 5 | Project, target and execution context identify the subject of each observation. |
| I11 | 5 | Evidence carries provenance and lineage. Findings remain interpretations. |
| I12 | 5–6 | Earlier evidence cannot by itself establish a current observation. |
| I13 | 5–6 | A reconnect requires native binding and ownership checks before dependent work. |
| I14 | 4–5 | Effective permissions cover actual effects, including incidental resource changes. |
| I15 | 5 | Unsupported, partial, failed and uncertain outcomes remain distinguishable. |
| I16 | 5, 7 | Recovery preserves uncertain work without blind replay or incompatible fallback. |
| I17 | 4 | Reusable components belong with their actual responsibility. |
| I18 | 4, 7 | Contract changes and exposure require an explicit compatibility decision. |
| I19 | 4 | Provider-scoped actions undergo the same admission and evidence checks. |
| I20 | 1, 6–7 | Working examples, proposed workflows and future acceptance remain distinct. |
| I21 | 5 | Operation identity survives transport changes and tracks attempts and constituents. |
| I22 | 2, 4–5 | Delegated, composed and alternative paths cannot expand the original scope. |
| I23 | 5–6 | External changes and event gaps can invalidate state and exclusivity assumptions. |
| I24 | 5 | Execution, effects, completeness, retention and delivery can diverge. |
| I25 | 5 | Data movement, disclosure, release and inaccessible references respect scope. |
| I26 | 4 | Qualification applies to particular semantics, versions and contexts. |
| I27 | 2–4 | Providers manage their own execution without a universal worker. |
| I28 | 4, 6 | Advertisement, qualification, exposure and current invocability are separate. |
| I29 | 3–4 | Upstream serving, downstream communication and domain decisions stay distinct. |
| I30 | 2, 5 | Control, provider and target may be on different machines with different permissions. |

### Open decisions from source section 14

| Decision group | What is settled locally and what remains open |
| --- | --- |
| PentAGI integration, existing RDS alignment, physical topology and technology | Existing standalone Go processes, SDK, SQLite and Assistant routes provide a starting point. A common application entry point and deployment topology remain choices. |
| Domain core reuse, incremental operation catalog, contract granularity, provider-native access | Preserve working contracts. Further source extraction, new operations and any specialized exposure need a concrete use case and scoped review. |
| State persistence and authority, session semantics, provider selection | Private journals and explicit bindings work for selected profiles. Shared target locking, interchangeable providers and cross-profile state remain unresolved. |
| Environment and artifact access, remote provider connectivity, optional worker infrastructure | The file adapter is restricted to a [loopback HTTP endpoint](urca/internal/providers/rea/config.go) in the selected lab. Broader remote transport, isolation, artifact movement and provider supervision need separate decisions. |
| Event and operation semantics, operation continuity | Existing lookup and restart handling cover selected failures. Event delivery, cancellation guarantees and partial effects across multiple providers depend on each provider. |
| Contract and provider compatibility, discovery and qualification | The selected mappings have concrete checks. A general change policy, new provider versions and new catalog negotiation require new evidence. |
| Delegated authority, information lifecycle | Current owner and grant models differ. Additional clients, model disclosure, sharing, retention and deletion across projects need explicit policy. |

## 4. Evidence and limits

The [organization verifier](integrations/urca/organization/verify.py) passed against current source identities and saved evidence for five milestones, including the preserved predecessor checks. It checks the dependency inventory and matching schema projections. The [U7 observation record](URCA_U7_COMPLETION.md), [R3 Assistant record](URCA_R3_COMPLETION.md) and [R4 deployment record](URCA_R4_COMPLETION.md) describe previous runs in their selected environments.

The review did not launch a VM, model, provider or server, rerun the live suites, extract third-party code or change application behavior. It does not establish general provider interchangeability, cross-provider correlation, production remote transport, complete event delivery or a deployed unified server.

## 5. Workstation and autonomy review

The researcher wants low autonomy on 12 GB VRAM and 32 GB system RAM. The [recommended interaction](URCA_V06_R1_ARCHITECTURE.md#8-low-autonomy-on-one-workstation) keeps the RDS model-free. The main changes belong in PentAGI's dedicated Assistant path. A small model can still start too much work, and a single long generation can still exhaust a memory budget. Limit delegated actions and inference resources independently.

| Current behavior | Why it matters | Recommended change |
| --- | --- | --- |
| [File tools](backend/pkg/urca/file.go) permit a model-selected analysis before the first recorded step. The [runtime loop](backend/pkg/urca/runtime.go) permits up to four observation calls in a turn for the observation profile. | A request for explanation can lead to fresh work. The file limit then requires a new conversation for another inspection. | Make evidence-only questions the default. Let a deliberate Run action select one operation. Keep the current file profile's one-step limit and use a new bound conversation for a new inspection until a broader profile is reviewed. |
| [Submit](backend/pkg/urca/runtime.go) allows four active turns across conversations and one per conversation. | This permits overlapping requests. The actual number of concurrent GPU generations depends on the serving process and other clients. | Limit inference to one shared slot and show a busy state. Keep the research operation and model budgets independent. |
| [History](backend/pkg/urca/runtime.go) includes prior messages up to 48,000 serialized bytes. The [model adapter](backend/pkg/urca/model.go) carries reasoning and tool exchanges forward. | A byte limit protects transport size but cannot guarantee a fit in the model's token context. It also forces a new conversation at the limit. | Construct a bounded evidence view for each explanation. Keep the journal intact. Test the actual rendered token count, reasoning behavior, citation accuracy and overflow handling. |
| [The host](backend/pkg/controller/urca_assistant.go) checks a pinned model binding. The runtime creates a model client for conversation creation and execution, and checks gateway discovery even for tool-free model rounds. | Independent RDS history already exists. Fresh host submissions still rely on model configuration. A provider outage, a gateway outage and a missing model affect different paths. | Separate the authorized Run and View paths from inference. Preserve current user, flow, context and disclosure checks. Any new retained-only path must independently establish current access. |
| [Delivery](backend/pkg/urca/client.go) can omit a large result. [File projection](urca/internal/core/query.go) can also remove inline facts. | A citation alone may leave too little information to answer. | Display the omission and retention status. Offer a bounded authorized excerpt if available. Never ask the model to infer missing data or automatically repeat the operation. |

### Evidence and sizing limits

The [recorded model probe](integrations/urca/evidence/r3/model-qualification.json) and [file Assistant settings](integrations/urca/fileassistant/README.md) cover Qwen3.5-4B Q8_0, preserved reasoning and a 4,096-token output ceiling. Those results do not qualify the planned Qwen4 deployment. The changed model binding and generation settings need a matching qualification before use in the current host.

### Qwen4 and QEMU memory budget

The budget includes exactly one running guest. The two rows below represent alternative memory allocations for that guest.

The selected [OpenUncensored Q4_K_M](https://huggingface.co/OpenUncensored/Qwen4-35B-A3B-Uncensored-GGUF) is about 36.0 GB on disk, or 33.5 GiB. The publisher identifies a roughly 20-billion-parameter n-gram embedding table stored as Q5_0 in this variant. With [llama.cpp's Q5_0 block layout](https://github.com/ggml-org/llama.cpp/blob/master/ggml/src/ggml-common.h), 22 bytes per 32 values gives roughly 12.8 GiB for that table. Subtracting it leaves around 20.7 GiB of other model data. These are approximate file accounting figures. Active parameters per token do not measure memory use.

With [llama.cpp memory mapping and lazy loading](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md), supported embedding rows are read as needed. Those pages still compete with QEMU and other tasks for RAM and disk bandwidth. A read-only check of the installed `llama-server` reported build 12977, support for lazy mode and CPU placement, and CUDA detection of the RTX 3060. This verifies available options only.

**Illustrative calculation.** Linux reported 30.7 GiB total and 22.8 GiB available in one snapshot. For the calculation only, use 22.8 GiB as a hypothetical pre-guest, pre-model baseline. Assume 9 GiB of the non-lazy data lands in VRAM and 11.7 GiB in host RAM. Check actual placement in the loader report. The remaining amounts below must also cover QEMU overhead, newly started services, CPU-side buffers, the host portion of the context cache and active file pages.

| Guest memory budget | Illustrative remaining host RAM |
| --- | --- |
| 4 GiB | 22.8 − 4 − 11.7 ≈ 7.1 GiB |
| 6 GiB | 22.8 − 6 − 11.7 ≈ 5.1 GiB |

If using actual available RAM with the guest already running, subtract only its expected additional growth. Each GiB moved from GPU to CPU costs roughly another GiB of host capacity for weights. Keeping all experts on the CPU may exhaust this margin. Without lazy loading, a 9 GiB GPU split would leave roughly 24.5 GiB of model data on the host before guest and runtime costs, so full residency is unlikely in this scenario.

**Initial trial, not an installed configuration.** Use one model slot and test `--load-mode mmap --lazy-mode on --parallel 1 --ctx-size 4096 --cache-ram 0 --fit on --fit-target 1536 --no-mmproj` with the standalone main GGUF and no optional draft head. These options are present in the installed server. The fit target is a GPU margin in MiB. It cannot enforce the host RAM budget. Reserve 768 tokens for generation including any reasoning, leaving at most 3,328 tokens for the entire rendered request. Validate citations, incomplete evidence, truncation and the required harmless host protocol probe with the new binding. Adjust output and context using actual results.

Start at 4 GiB if the guest workload fits and repeat at 6 GiB under realistic load. Keep the guest allocation that avoids guest paging and leaves responsive host operation. Watch host and guest paging, repeated disk reads, time to first token and steady generation. Persistent disk stalls can occur without swap growth. Prefer fast local storage for the GGUF, particularly if the guest disk shares the device. The pass condition is a responsive guest and accurate cited answers under sustained use. No Qwen4 benchmark or guest resize was performed.

### Earlier 4B workflow measurements

| Saved browser run | First turn with one analysis | Follow-up without analysis |
| --- | --- | --- |
| [R3](integrations/urca/evidence/r3/browser/follow-up.json) | 70.5 s | 56.9 s |
| [R4](integrations/urca/evidence/r4/browser/follow-up.json) | 21.1 s | 14.5 s |

Durations use each turn's finish time minus its start time. These two examples show variable end-to-end latency. They cannot isolate inference cost or predict throughput. An [earlier timeout](integrations/urca/evidence/r3/model-timeout-retention.json) also left a completed analysis and retained evidence after the answer failed. This supports making results visible independently of model completion.

A read-only host check found an RTX 3060 with 12,288 MiB total and 11,143 MiB free at 0% GPU utilization. This single snapshot says nothing about peak use under load. No live model, provider or VM workload was started for the review.

For sizing, measure the normal desktop baseline, loaded model, longest expected explanation, provider work with the VM active and a follow-up. Record peak VRAM, minimum available host RAM, swap activity, actual input and generated tokens, latency and successful citations. Compare the same fixture with and without explanation. Keep the smallest context that returns complete cited answers with capacity for the desktop and VM. Do not infer safe parallelism from the idle snapshot.
