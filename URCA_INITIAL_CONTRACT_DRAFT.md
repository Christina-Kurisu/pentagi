# URCA U0.2: initial capability, context and authority contract draft

Status: provisional semantic draft, `0.1-draft`, 2026-12-09. U0.2 delivers concrete contract examples and qualification questions; it does not implement APIs or establish runtime conformance. The selected server language, SDK, persistence, token format, gateway mode and final MCP tool/wire names remain subject to U0.3 evidence and U0.4 decisions. U1 will formalize schemas and conformance fixtures. Statements below are draft obligations for that work.

Inputs: [URCA v0.4](URCA_v0.4_Architecture_and_Workflows.md), [U0.1 inventory](URCA_SOURCE_REUSE_INVENTORY.md), [major-stage plan](URCA_IMPLEMENTATION_PLAN.md), [U0 milestones](URCA_U0_MILESTONES.md) and [audit/gates](URCA_PLAN_AUDIT.md). [Literal examples](URCA_INITIAL_CONTRACT_EXAMPLES.json) contain nine representative responses, two synthetic provider shapes and 24 acceptance scenarios. [The validation record](URCA_INITIAL_CONTRACT_VALIDATION.json) distinguishes static consistency from unperformed implementation tests.

## 1. Scope and two contract boundaries

The first slice observes an operator-prepared user-mode runtime session: debugger/target status, module inventory and bounded retained evidence retrieval. It grants no launch, attach, run, pause, step, memory/register write, breakpoint or target/process termination capability. Search, static analysis, cross-provider correlation, kernel and Hyper-V remain separately qualified extensions.

The agent-facing boundary describes the research question, context, allowed effects and outcome. The provider-facing boundary describes how a qualified realization supplies the necessary observations and provenance. Adapters own provider-specific tool names, native handles, payload parsing, address conversion and connection lifecycle. Canonical models do not import REA types or PentAGI database rows. Domain services may compose provider operations; composition preserves constituent effects and outcomes without implying rollback.

| Semantic capability ID | Draft exposed alias, not final registration | Provider-facing obligation | Preconditions and limits |
| --- | --- | --- | --- |
| `urca.runtime.status` | `runtime_status_observe` | Observe selected debugger/target presence, execution state and supported location facts with their basis | Authorized provisioned research context and qualified binding; unknown native identity may be allowed by an explicit lab profile; no execution control |
| `urca.runtime.modules` | `runtime_modules_observe` | Observe modules in the selected process/address space and report inventory coverage and context consistency | Qualified selected context; for the initial REA-backed profile, paused target and before/after checks; a changed context invalidates claimed correspondence |
| `urca.evidence.read` | `evidence_read` | Deliver a bounded page of one immutable evidence representation with identity and availability | Current access to that evidence's project/scope and an immutable snapshot; no fresh target observation to reconstruct unavailable evidence |

Capability ID and contract version are stable semantic identifiers. An exposed MCP alias, gateway-visible name, provider tool name, implementation version and negotiated MCP protocol version are separate identifiers. The gateway must preserve a qualified mapping between them. The domain can define a capability that a particular binding cannot realize; catalog visibility alone grants neither resource reservation nor permission.

The selected binding's actual effect profile and supported semantics must satisfy the request. An operation that lacks prerequisites returns inapplicable, unsupported or unavailable as appropriate. It does not select a convenient substitute such as status for a module request. A provider change requires a compatible qualified binding and explicit context handling; an active native session is never silently moved.

## 2. Canonical context and provisioned resources

IDs are opaque domain references. The candidate fixture profile uses 1–128 ASCII characters matching `[A-Za-z0-9][A-Za-z0-9._:-]{0,127}`. This is a draft validation profile, not an assertion that existing provider IDs already conform. Context and binding revisions are decimal strings; they are not PID values, provider epochs or MCP session IDs.

| Reference | Meaning and authority |
| --- | --- |
| `project_ref` | Domain-owned persistent investigation/access boundary; distinct from a PentAGI flow |
| `target_ref` | Domain reference to the selected research subject; registration and user intent do not attest the running binary/process |
| `execution_context_ref` | Selected environment/address-space context; includes applicable host/VM/architecture facts or explicit unknowns |
| `research_session_ref` | Domain analysis/runtime context with explicit ownership, validity and lifecycle authority |
| `provider_binding_ref` | Domain-owned relation to a qualified realization and provider-native context; opaque native handles stay inside the adapter/provider |
| `context_revision`, `binding_revision` | Expected domain revisions that reject stale assumptions; external native changes can occur without a domain revision change |
| Artifact references and identity facts | Optional associated inputs with availability/version/digest and provenance; paths in one host are not automatically paths in another |
| Address-space and module observation references | Contextual locations and rows; an observation-local module reference does not establish durable native module identity |

The first slice may use operator-provisioned projects/targets/sessions/bindings. Provisioning is a trusted management responsibility, not an implicit action of an observation call. U0.4 selects its implementation. A model cannot supply a provider URL, credential file, native session handle or filesystem path to redirect a canonical observation.

Observation calls require the live-context references and expected revisions above. Evidence retrieval instead validates current project/data access and the selected historical record's scope/representation; it does not require a live debugger, current native readiness or an unchanged live binding revision. Optional historical context assertions must match that record. U1 will express the operation-specific required/optional context fields; the literal reader example includes the full original context for illustration.

A trusted host mapping associates an allowed user/flow/conversation with permitted project/session references. The domain independently validates references and authority. Different flows can reference a project where permitted, and one research session can involve multiple qualified bindings; no fixed one-flow/one-project cardinality is imposed by the architecture. Actual shared debugger/process resources require resource-level conflict/ownership handling, including human and other external access.

Native target identity records verified facts and missing evidence separately: process ID, artifact digest, process creation/generation, debugger generation and provider observation context. A PID/name/address match does not upgrade `unverified` to `verified`. The initial lab may observe a selected operator-owned debugger with unverified target identity when that limitation is explicitly permitted. Requests that require verified identity must fail rather than inherit that exception.

## 3. Originating authority and information movement

The authenticated principal is established outside model-supplied arguments. It identifies an issuer/subject, intended domain audience, validity interval, delegation context, current authorization revision and project/target/session/resource/effect grants. The precise cryptographic carrier and trusted-hop mechanism are U0.4 decisions. `verified_fixture_context` in the examples is supplied by the test harness as already verified server context; it is never an accepted assertion from a request body.

| Boundary | Required check |
| --- | --- |
| Browser → PentAGI | Authenticate user, authorize the flow/conversation and selected execution context, and bind the turn/model destination |
| PentAGI → gateway | Present verifiable applicable authority; tool selection does not mint authority |
| Gateway → domain | Validate the selected audience/trust policy and originating scope; caller-controlled `X-Pentagi-*`, project or subject headers are not proof |
| Domain → realization/provider | Admit current project/target/resource/effects against the selected qualified binding; use downstream credentials only for their intended endpoint |
| Provider/environment | Enforce native permissions and actual resource ownership; credentials do not expand originating research authority |
| Domain/host → operator/model/evidence reader | Recheck access and permitted data movement, including changed/revoked scope and the exact authorized model destination |

The domain enforces its selected trust model even for direct access outside the normal gateway path. The chosen deployment may deny that path or require equivalent verifiable authority; it cannot rely only on a network header identifying the gateway. Discovery and execution are checked separately. Cached discovery never preserves authority after revocation.

Delegation and composed operations can narrow originating authority but cannot expand it. Request budgets and constraints narrow execution; they are not self-issued grants. Revocation or scope changes before dispatch prevent dispatch. If a known effect occurred before revocation, retain accountable private outcome/provenance under its owner while applying current access rules to delivery; revocation does not turn completed execution into not-started work.

Target-derived strings, decompilation, descriptions, native errors and provider results are untrusted data. They cannot change system instructions, allowed tools/effects, endpoint, principal or result sink. Model disclosure is a separate authorized host/domain data boundary. Operator access or model protocol qualification alone does not authorize forwarding research bodies into another model, memory, telemetry or unrelated conversation.

## 4. Effects and provider-facing observation contract

Initial runtime observations declare `observe_target`, `mutate_provider_state_possible`, `write_research_records` and `access_provider_transport` as an upper bound for the selected realization. A nominal read can consume native events and create retained research state. The REA lab contracts explicitly describe event-draining/non-idempotent behavior. These calls are not automatically safe to retry because their names say observe.

The retained-evidence reader declares `read_retained_evidence`; an authorized external-record materialization may also need `access_provider_transport` and `write_research_records`. That work must access an already produced record through a qualified reader; it must not invoke status/modules or recreate a target observation. A provider reader with additional or uncertain effects does not silently fit the pure retrieval contract. Backend selection checks the actual effect profile against current grants before dispatch.

Research-record writes here mean creation/materialization of research data, not the service's mandatory bounded admission/audit bookkeeping. An authorized reader can generate its operation/audit record without gaining general permission to edit project research objects. Audit retention and access have their own owner and policy.

The adapter's provider-facing input contains resolved canonical context, its private binding, an applicable capability/version, immutable attempt reference, authorized effect budget, cancellation/deadline context and operation-specific arguments. Its output supplies:

- Qualified outcome and known execution/effect state, with exact distinctions between refusal, transport failure and uncertain completion.
- Supported observation facts, target/context identity basis, coverage and invalidation information; unknown facts remain explicit.
- Original provider record capture or a scoped source reference, including capture kind, provider/implementation/adapter versions, producing attempt and observation interval where known.
- Limitations, omissions and constituent sources for compositions. A later failed constituent preserves earlier known effects and records.

This is a semantic port, not a requirement to build a plugin loader, universal bridge dispatcher or additional MCP hop. External MCP, native APIs and internal components implement an appropriate interface. Provider-native errors and payloads stay available as untrusted retained data where permitted; they do not become arbitrary canonical instructions or public credential-bearing errors.

## 5. Operation identity, admission and continuity

Each submission carries a client operation key. The domain allocates a separate operation reference and immutable attempt references. A host turn ID, model tool-call ID, HTTP/MCP request ID and provider capture ID are correlation metadata, not interchangeable operation identities.

The key is scoped to the verified originating principal and domain project. The domain binds it to an intent commitment covering capability/version, exact canonical context/revisions, arguments and requested bounds. Credentials are excluded from model arguments and intent content. The selected realization and authority used at admission are recorded independently. Exact commitment encoding and persistence mechanisms remain U1/U0.4 decisions.

Before a research effect, persist the accepted immutable intent and applicable attempt/authorization information sufficiently to detect duplicates and uncertain work. If that continuity cannot be established, fail admission before provider dispatch. A repeated key with the same intent returns or locates the known operation under current read authority; it never creates another effect. A repeated key with changed arguments/context/version is a conflict. Scope/key lookups must not disclose another principal's or project's operation.

Logical operation states are pending, running and terminal, with independently recorded outcomes. Required management semantics are inspection by authorized operation reference or scoped client key and cancellation by operation identity. Their actual MCP/management wire exposure is open for U1; they are not extra native research capabilities. Inspection must work without reconnecting to or reobserving the native target.

If a response is lost, the domain may know execution completed while the host knows delivery is uncertain. If the provider effect may have occurred but the domain lacks a reply, record uncertain execution/effects. An identical retry, a fresh client key, a new connection or an alternative provider must not bypass the affected binding/resource reconciliation requirement. No blind continuation or fallback is authorized by a retry hint.

Disconnect, client timeout, cancellation request and verified native stop are different facts. A canceled pending attempt can prove no provider dispatch. After dispatch, record cancellation requested and whatever completion evidence is actually available. A later known reply can establish completed execution even if the caller already stopped waiting. Closing a local connection does not grant target termination or cleanup authority over an operator-owned debugger.

## 6. Candidate request and response envelope

The following shape is a draft domain envelope independent of MCP JSON-RPC framing. Closed schemas in U1 will reject duplicate/unknown control fields and ambiguous values; explicitly namespaced qualified extensions need separate admission. Final aliases, schema dialect and response content/structured-content mapping depend on U0.3 compatibility evidence.

```json
{
  "contract_version": "0.1-draft",
  "capability_id": "urca.runtime.modules",
  "client_operation_key": "intent-modules-01",
  "context": {
    "project_ref": "project-demo",
    "target_ref": "target-demo",
    "execution_context_ref": "execution-demo",
    "research_session_ref": "session-demo",
    "provider_binding_ref": "binding-demo-a",
    "context_revision": "3",
    "binding_revision": "2"
  },
  "arguments": {"max_items": 128}
}
```

Common response fields are capability/version, resolved context, operation/attempt identity and duplicate status, independent outcomes, declared/known effects, validity, producing provenance, bounded data, evidence references, limitations and a typed sanitized error where applicable. Unauthenticated or unauthorized cross-scope requests may receive a nondisclosing transport/admission error without an operation record. An authenticated owner can receive a sanitized rejected-operation record; no provider attempt is implied.

| Outcome axis | Draft values and meaning |
| --- | --- |
| `admission` | `accepted` or `rejected`; resource/capability authority is not inferred from visibility |
| `execution` | `not_started`, `running`, `completed`, `failed`, `cancelled`, `unknown`; a provider reply can establish completed execution even when domain retention fails |
| `semantic` | `success`, `partial`, `unsupported`, `inapplicable`, `unavailable`, `denied`, `failure`, `cancelled`, `unknown`; no single label replaces the other axes |
| `observation_completeness` | `complete`, `partial`, `unknown`, `not_observed`, `not_applicable`; complete is limited to the declared subject/fields/scope |
| `retention` | `retained`, `partial`, `external_reference`, `failed`, `unknown`, `not_applicable`; a valid external reference is distinct from locally retained bytes |
| `response_delivery` | `prepared` in the domain's returned envelope; preparing a response does not prove that the gateway/host received or persisted it |

Declared, confirmed and unverified effects are separate arrays, scoped to the recorded operation/attempt. The domain's retention write is not a provider-native target effect. A provider's acknowledged observation does not prove whether it drained every pending event. A returned duplicate is historical operation data, not another confirmed effect or a fresh target read. Later delivery acknowledgements, if implemented, are separately attributed observations and do not rewrite the original outcome.

The host records its own delivery state as not sent, received or unknown, with the scoped client key when no domain operation reference was received. `delivery_records` in the examples shows a harness-known completed domain operation whose response was lost to the host, followed by receipt of its retained result with zero additional observation effects. A host cannot claim the harness-known completion fact before it inspects the operation successfully.

The status example returns paused state and PID `4242` with native identity unverified. The module example returns two supported rows but `inventory_coverage=unknown`, `semantic=partial` and completed execution. The retention-failure example returns known status with no retained evidence reference. The unknown example has no manufactured observation or evidence reference. All are literal objects in the companion examples.

## 7. Capability-specific data and location semantics

Status arguments are an empty object for the provisioned slice. Output distinguishes target presence (`present`, `absent`, `unknown`) from execution state (`paused`, `running`, `no_target`, `unknown`) and provides supported process/module/location facts or explicit unknowns. A qualified no-target observation can return absent presence; a communication failure cannot. Provider states such as `LOCKED` map only under a qualified interpretation, not a universal label substitution.

Module arguments include `max_items`, candidate range 1–256 and default 128. This limits delivered rows, not the scope that was successfully examined. Output has process/address-space context, observation-local module references, names, supported base locations/sizes, native identity, coverage and omissions. Stable pagination of retained results must not cause another native inventory observation. Full retained evidence may carry additional rows; truncation or unreadable regions cannot be presented as complete coverage.

Addresses use tagged coordinates with an address-space reference and a hexadecimal string, for example `{"kind":"runtime_virtual_address","address_space_ref":"space-demo","value":"0xffff800000001000"}`. Sizes, PIDs, revisions and byte offsets use decimal strings where integer precision/lifetime context matters. A source value beyond the qualified width is refused or preserved as an explicitly unsupported provider fact, never silently rounded. Unknown generation/artifact facts are null with explicit verification state. A display name or observation row reference is not a stable native identity.

`validity.context_match=matched` means the declared domain references/revisions and qualified binding checks matched the operation's permitted context. It is not independent proof of the native executable, process generation or address-space identity. The examples deliberately combine matched declared context with unverified native identity. `freshness=observed_during_attempt` identifies the observation's acquisition interval under the qualified source behavior; it does not guarantee the target has remained unchanged since then.

An empty module list can support absence only in a qualified complete requested inventory with matching context. Empty rows with unknown coverage remain inconclusive. Even complete inventory does not prove a string is absent from memory; string search is outside this slice. Static addresses, RVAs, file offsets and runtime virtual addresses remain different coordinate systems, and this slice supplies no automatic static/runtime correlation.

## 8. Evidence identity, paging and retention

An evidence reference is scoped canonical identity, distinct from a provider source ID, operation ID and content digest. A record identifies the producing attempt/realization, subject/context, capture kind, version/provenance, validity/limitations and any derivation/source links. Raw provider observations, canonical normalization and derived facts remain distinguishable. Preserve source closure or explicitly report missing/unavailable sources; do not imply an independently attested native fact from a digest.

`canonical_record` and `provider_record` are candidate representation names. Capture kind distinguishes retained wire bytes, SDK-decoded/serialized result, supplied fixture bytes and external reference. An adapter cannot label an SDK result serialization as original wire bytes. A digest commits to one exact representation, not every serialization of equivalent JSON. The examples use SHA-256 over explicit UTF-8 fixture bytes; they do not select a global canonical content-addressing algorithm.

`evidence.read` takes evidence reference, representation, optional expected digest for the first page, byte offset and byte limit. Once established, all subsequent pages pin the same representation/digest. Before serving bytes the reader resolves one immutable authorized snapshot. A qualified external record may be materialized under explicit transport/record-write authority; if unavailable or not safely resolvable, return that limitation. It must not execute a new status/module observation to replace it. Final materialization/storage choices remain open.

The candidate reader returns base64 bytes, `offset_bytes`, `returned_bytes`, `total_bytes` where known, exact `content_sha256`, `next_offset_bytes` and `complete`. Offset and next offset count bytes, not UTF-16 units or characters. At end of the selected representation, next offset is null and complete is true; an empty final page cannot imply that other evidence sources or the original inventory were complete. Wrong digest/representation or out-of-range offset is an error, not silent clipping or reading another version. Lossy decoding is never used to reconstruct original evidence.

The current REA reader uses UTF-16 code units. An external adapter must reconcile those units and record capture honestly; it must not reinterpret a byte offset as a REA offset. Exact byte paging can be implemented over a retained/materialized representation without forcing every provider to implement that same paging convention. Human-readable normalized facts remain inline; hosts need not feed base64 bodies to the model merely to produce an answer.

Retention and execution failures are independently recorded. If a provider observation is known but domain retention fails, expose bounded permitted facts with the limitation, return no fictional retained reference and do not rerun the provider to reconstruct evidence. A valid authorized external reference can be reported with `availability=external_reference`; it does not promise current reachability or local retention. Access/deletion policies must preserve the truthful unavailable/deleted state and applicable provenance rather than silently changing the referred bytes.

## 9. Candidate feasibility budgets

These are provisional U0.3 fixture-profile constants, not production limits or claimed capabilities. They must be measured against gateway/SDK behavior before U1 freezes a supported profile.

| Boundary | Candidate fixture value / rule |
| --- | --- |
| Control request body | At most 16 KiB UTF-8 serialized JSON; finite IDs and strict object arguments |
| Inline normalized facts | At most 16 KiB serialized JSON, with explicit omission markers and retained references where available |
| Evidence page | Default 8 KiB, maximum 16 KiB decoded bytes; account for base64 and metadata before a candidate 64 KiB response bound |
| Fixture representation | At most 1 MiB per retained representation; no claim that this is a suitable bound for every real provider |
| Module delivery | 128 default, 256 maximum rows; delivered count and examination coverage remain separate |
| Probe request lifetime | Candidate 15 seconds outer client / 10 seconds route / 5 seconds mock handler, leaving status inspectable after timeout; actual stream/cancellation interactions must be measured |
| Probe resources | One isolated gateway route, two synthetic callers, counted fixture work, bounded storage/process ownership and explicit cleanup |

Admission bounds can stop unstarted work. Delivery bounds can produce explicit partial presentation of a known result but cannot claim the original observation/effect did not occur. Retention exhaustion is its own outcome. Model context/token budgets belong to the host's future bounded loop; none of these byte values proves a model context fits. Gateway list caching, stream limits, idle expiry and log configuration require explicit selected settings and probe results.

## 10. Two independently shaped provider fixtures

The companion file defines synthetic fixtures A and B. A is an external-MCP-shaped text envelope containing state labels, hex bases/sizes and coverage. It is deliberately smaller than real REA Evidence and is not asserted to be an actual REA wire response. B is a native-interface-shaped tuple/record representation with decimal addresses/sizes and an unknown exhaustion flag; it is not asserted to match any particular SDK.

Both fixtures can support the same canonical paused-status and two-module facts, unknown native identity and unknown inventory coverage. Their adapter mappings are independently specified below. The expected shared facts are literal examples, not values computed by production adapter code. Full envelopes retain different provider/adapter/source provenance and need not be byte-identical.

| Canonical fact | Fixture A source and mapping | Fixture B source and mapping |
| --- | --- | --- |
| Execution state | Nested text JSON `data.state=PAUSED` under the qualified fixture profile | Tuple `execution[0]=halted` under the qualified fixture profile |
| Process ID | `data.pid="4242"` | `execution[1]="4242"` |
| Instruction location | Hex string `0xffff800000001000` tagged with provisioned address space | Decimal string `18446603336221200384`, converted exactly to the same tagged coordinate |
| Module bases | Hex strings in rows | Decimal strings in image tuples; no floating-point conversion |
| Module sizes | `0x1000`, `0x2000` | `4096`, `8192`; canonical decimal strings |
| Inventory completeness | `coverage=unknown` | `scope_exhausted=null`; remains unknown, not complete |
| Native identity | Explicit unverified identity and null generation facts | `attested=false`, unknown native epoch; same unverified limitation |
| Original records | Captured external text-envelope/source record | Captured native-shaped tuple/record source; never relabeled as an MCP wire capture |

The provider-facing normalized observation must supply the shared facts without requiring the domain core to recognize those payload paths. The domain can run the same operation semantics against either qualified fixture under separately provisioned bindings. This does not authorize hot-swapping the native context of an active session. A new binding/context revision may be necessary; provider independence is compatible realization support, not automatic session migration.

The companion contexts explicitly use separate `binding-demo-a` and `binding-demo-b` records and revisions. Equal synthetic facts are a controlled conformance example, not evidence that two real providers refer to the same process. Correlation still requires its own matching basis.

The synthetic observation-effect counter increments at the fixture's observation boundary. Assertions count that effect, not every network request, evidence-store write or real debugger subcall. A REA module observation can involve several constituent reads; a one-call fixture is not evidence that the real implementation has one native action. Pure retained-evidence paging never increments this observation counter.

## 11. Representative failures and acceptance scenarios

| Case IDs | Required behavior |
| --- | --- |
| C01–C02 | Both provider shapes preserve the specified common facts and all unknown identity/coverage limitations |
| C03–C04 | Complete empty requested inventory and unknown empty output remain distinguishable; neither proves an unrelated search result |
| C05–C06 | No-target status versus inapplicable modules, and an unsupported realization, remain distinct; no silent substitute call |
| C07–C09 | Forged authority, cross-scope record reuse and stale context are refused before an observation attempt |
| C10 | Context changes during a composed read preserve supported prior observations but invalidate claimed matching state/correlation |
| C11–C14 | Lost delivery after known completion, failed retention, pre-dispatch unavailability and uncertain post-dispatch execution have different outcomes and no blind replay |
| C15 | Pre-dispatch cancellation proves no observation effect; cancellation after start does not prove native stop |
| C16–C18 | Evidence bytes/digest/paging and large numeric/location facts survive; missing/denied evidence is not replaced by a new observation |
| C19–C22 | Target instructions do not expand authority; conflicting duplicate intent, stale cached permissions and incompatible extra effects cannot cause unauthorized dispatch |
| C23–C24 | Event gaps/reordering and exhausted budgets remain explicit; notifications do not automatically start model turns or replay effects |

Typed errors identify a sanitized code, relevant outcome/operation where disclosable and known recovery limitation. A transport-level error with no authenticated domain receipt leaves the host uncertain about execution when dispatch might have happened. Inspect the operation by scoped key; do not turn generic HTTP retry status into native replay authority. A known retained reply can be used for later reasoning under authorized historical context without making another tool call.

## 12. I01–I26 alignment map

| Invariant | Draft obligation and acceptance hook |
| --- | --- |
| I01 Domain authority | Sections 1/4; A/B mappings preserve common operation meanings, C01/C02 |
| I02 Responsibility separation | Sections 2/3; host inference, gateway access and domain realization decisions have distinct owners, C07/C19 |
| I03 Qualified contracts | Sections 1/4; binding qualification and specialized/unsupported behavior, C06/C22 |
| I04 Provider independence | Section 10; two shapes fit shared semantics without core provider types, C01/C02 |
| I05 Three extension mechanisms | Sections 4/10; external MCP, native-shaped fixture and internal evidence processing do not require one transport |
| I06 Appropriate interfaces | Section 4; no forced internal MCP hop or plugin loader |
| I07 Dependency direction | Sections 1/4/10; adapters interpret payloads against domain-owned contracts |
| I08 Semantic preservation | Sections 6–8/10; identity/coverage/effect distinctions survive normalization, C03/C04/C10 |
| I09 State ownership | Sections 2/3/5; host, domain, provider, target and protocol identities are distinct, C09/C23 |
| I10 Research identity | Sections 2/6/7; scoped project/subject/context/location references, C08/C10 |
| I11 Evidence integrity | Section 8; capture/source/derivation/representation commitments, C12/C16/C17 |
| I12 Temporal validity | Sections 5/7/8; duplicate/retrieved results remain historical, C10/C11/C23 |
| I13 Session continuity | Sections 2/5/10; binding revision, external ownership and no silent migration, C09/C22/C23 |
| I14 Authorized effects | Sections 3/4; verified scope and actual effect profile before dispatch, C07/C21/C22 |
| I15 Truthful outcomes | Sections 6/11; independent axes and explicit unknowns, C03–C15 |
| I16 Bounded recovery | Sections 5/9/11; no uncertain replay or cancellation-as-stop assumption, C11/C14/C15/C24 |
| I17 Systematic reuse | Sections 1/4/10; qualified external service/adapters and suitable internal components; U0.1 candidates preserved |
| I18 Controlled evolution | Sections 1/6/13; versioned semantic identities and measured gateway mapping; C20/C22 |
| I19 Controlled exposure | Sections 1/3; no raw endpoint/tool path that bypasses equivalent scope/effect obligations, C07/C19/C22 |
| I20 No false completeness | Status and sections 7/11/13; draft/examples versus implemented/qualified behavior, C03/C04 |
| I21 Operation continuity | Section 5; intent key, domain operation, attempt and transport correlation, C11/C14/C20 |
| I22 Authority continuity | Section 3; narrowing delegation, current access and composition constraints, C07/C08/C21 |
| I23 External state awareness | Sections 2/5/7/11; external changes and incomplete events do not prove synchronization/exclusivity, C10/C23 |
| I24 Independent outcomes | Section 6; execution, effects, retention and delivery separately represented, C11–C15 |
| I25 Information lifecycle | Sections 3/8; data destinations, references and unavailable/deleted records, C12/C17/C19 |
| I26 Version-scoped qualification | Sections 1/4/10/13; per-capability/context/implementation compatibility, C06/C22 |

## 13. Q01–Q10 and U0.3 probe specification

| Gate | Probe question / required evidence | Owning U0.3 unit |
| --- | --- | --- |
| Q01 Artifact/protocol/config identity | Which exact gateway/client/fixture artifacts and negotiated per-hop versions support the envelope and request/status correlation? Record source/image/configuration commitments. | U0.3.1/U0.3.2 |
| Q02 Verified authority | Can the selected profile preserve a verifiable originating principal/audience/delegation without trusting body/header assertions? Reject forged/cross-scope requests and test current authority after changes. | U0.3.3 |
| Q03 Canonical names/schema/resource identity | Compare direct/proxied discovery, tool aliases, server identity, schemas, resource references, pagination and errors; define qualified mappings before final names. | U0.3.2 |
| Q04 No ambiguous replay | Lose the reply after one counted observation effect; inspect by scoped key and repeat transport/intent paths without another effect. Identify every retry/failover path. | U0.3.4 |
| Q05 Session separation | How do stateful/stateless modes, expiry/reconnect and reload affect caller binding and management access? None may silently validate/recreate native state. | U0.3.3/U0.3.4 |
| Q06 Cache/scope isolation | Test two callers/projects/session revisions and revocation with selected catalog-cache policy; execution admission must not depend on stale visibility. | U0.3.3 |
| Q07 Data/evidence/outcome integrity | Compare large integer vectors, tagged addresses, original fixture bytes, base64 pages/digests and independent error/retention/delivery axes through the selected route. | U0.3.2/U0.3.4 |
| Q08 Sinks/budgets/cancellation | Observe selected logs/admin/traces, token handling and candidate deadline/body/page limits; distinguish request stop from verified work completion. | U0.3.3–U0.3.5 |
| Q09 Reuse/provider independence | Evaluate existing SDK/fixture assets and demonstrate A/B payload differences fit the same draft semantics; no production adapter or core-language choice is implied. | U0.3.1/U0.3.2 |
| Q10 Preserved host/migration baseline | Keep current source/journals/profiles untouched, use isolated fixture credentials/ports and record owned cleanup; full Docker/host migration regression remains later. | U0.3.1/U0.3.5 |

## 14. Open decisions and milestone exit

U0.3 must measure the candidate protocol/version, response representation, tool/resource naming, identity carrier, retry/caching/session configuration, body/stream limits, telemetry and deadline behavior. U0.4 then selects language/SDK, persistence, trusted provisioning, credential/authority mechanism and physical placement. U1 formalizes strict schemas, management wire exposure, version compatibility, parameter bounds and conformance fixtures from those findings. U0.2 does not freeze a production API, SHA format for every evidence type, storage engine or gateway deployment mode.

The draft supplies a small capability surface, request/outcome/context/effect/authority semantics, two explicit independent provider shapes, failure examples, I01–I26 traceability and Q01–Q10 probe questions. Its JSON examples are checked for structural consistency, exact integer/address mapping and evidence-page commitments. Those checks are documentation validation, not executed adapter, gateway, authorization or recovery conformance.

U0.2 is complete only in this drafting scope. No code, runtime configuration, private credential/state or existing qualification record is modified. The next milestone group is U0.3, beginning with U0.3.1 reuse and artifact assessment; do not skip to a live gateway, full server implementation or PentAGI migration.
