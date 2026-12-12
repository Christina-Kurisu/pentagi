# URCA U0.5: reconciled initial contract baseline

Status: reconciled initial draft, `u0.5-reconciled-1`, on 2026-12-10. This baseline consumes the completed U0 evidence and [U0.4 decisions](URCA_IMPLEMENTATION_DECISIONS.md). It supersedes the open implementation choices in the initial draft for forward planning. It does not freeze wire schemas or release `0.1.0`; [U1's smaller milestones](URCA_U1_MILESTONES.md) do that work. U0 is complete in its planning/selection/isolated-feasibility scope; U1 is ready to enter at U1.1.

[The structured baseline](URCA_CONTRACT_BASELINE.json) records five capability candidates, twelve reconciliations, all 50 I/PA/Q obligations, 24 historical cases, twelve added acceptance cases, ten explicit gap dispositions and eleven planned U1 units. [Traceability](URCA_U0_TRACEABILITY.md) assigns concrete contract and runtime acceptance. [The U0 completion record](URCA_U0_COMPLETION_VALIDATION.json) identifies the artifacts and source checks supporting this stage exit.

The [original draft](URCA_INITIAL_CONTRACT_DRAFT.md), [examples](URCA_INITIAL_CONTRACT_EXAMPLES.json), U0.3 focused reports and U0.4 decisions remain immutable historical inputs. Their old next-milestone statements describe their own snapshots. They are not rewritten because later gateway/decision manifests hash them. The new baseline changes forward requirements explicitly instead of upgrading old evidence or silently changing old example meanings.

## Selected first surface

| Semantic ID | MCP alias | Kind and current authority | Context and continuity |
| --- | --- | --- | --- |
| `urca.runtime.status` | `runtime_status_observe` | Research submission under the realization's actual qualified effect grants | Live provisioned context/revisions; required scoped client operation key and durable intent/fence |
| `urca.runtime.modules` | `runtime_modules_observe` | Research submission under the realization's actual qualified effect grants | Live context and inventory prerequisites; required scoped key; no substitute status/provider call |
| `urca.evidence.read` | `evidence_read` | Retained read under `read_retained_evidence` | Current project/record access and immutable historical representation; no live debugger or new observation |
| `urca.operation.get` | `operation_get` | Existing-operation inspection under `read_operation_state` | One selector: operation reference or existing issuer/subject/project-scoped client key; no new research intent |
| `urca.operation.cancel` | `operation_cancel` | Existing-operation control under `request_operation_cancellation` | Scoped operation reference; changes cancellation state without creating another research intent or claiming native stop |

These are selected release targets for U1, not implemented tools. The three research/evidence IDs preserve the draft meanings; two operation-control IDs make U0.4's selected aliases explicit. `manage_operations` in the U0.3 fixture is a synthetic test grant, not the production control-right vocabulary. U1.3 freezes those grants and U1.5 freezes the control envelopes and transitions.

Status/modules are the effect-bearing research submissions. Their keys bind verified issuer/subject/project to immutable semantic intent, resolved context, requested bounds and a versioned codec. Delivery preference, raw credentials and transport IDs do not become semantic intent. U1.4 must supply exact independent byte/digest vectors; the fixture's array/fingerprint encoding is not silently adopted as the production codec.

Retained pages and lookup do not create new research intents or consume the 64-intent capacity. Cancellation updates its existing operation; it is not a pure read, but it also does not create a new target observation. All three retain bounded request/audit bookkeeping and current authorization. A lookup's client key selects an existing operation; it is not a second submission key. Quota exhaustion must not force reobservation or hide known outcomes; actual store corruption or unavailable bytes still produce truthful unavailable errors.

## Reconciled choices

| Item | Forward requirement | U1 contract owner |
| --- | --- | --- |
| R01 Location and timing | Go 1.26.5, SDK v1.9.0, independent `urca/` module and single-writer SQLite selected. U1 can author `urca/contracts/v0/` without creating `go.mod` or runtime code; U2 creates the module/server | U1.1, U1.11 |
| R02 Version and alias identity | Target `0.1.0` after U1; retain `0.1-draft` only as historical input. Semantic, MCP protocol, server, raw schema, codec, store and provider/profile identities stay distinct | U1.1, U1.5 |
| R03 Authority and management | Operator RS256 issuer, five-minute maximum tokens, independent current grants, private Unix management and separate downstream credentials; no header/body identity or shared backend principal | U1.2, U1.3 |
| R04 Durable continuity | Persist immutable intent and dispatch fence, then preserve terminal outcomes or quarantine unknown shared-resource work after restart; no automatic replay/resume/failover | U1.4, U1.5 |
| R05 Reads/control versus submissions | Historical evidence/operation access and cancellation address existing records without allocating another research intent or provider observation | U1.4, U1.5, U1.8 |
| R06 Historical access and control rights | Current record access can authorize old data even when native context changed; separate lookup and cancellation grants from native effects | U1.3, U1.5, U1.8 |
| R07 Representations and digest assertions | Local immutable BLOB read first; input `expected_sha256` versus output `content_sha256`; pin representation/digest after the first page. External references are not automatic materialization authority | U1.8, U1.9 |
| R08 Exact JSON | Preserve raw schemas and exact strings/bytes; downstream parsing cannot recover information discarded upstream. Original duplicate/malformed JSON requires its own ingress gate | U1.1, U1.9 |
| R09 Gateway profile | One stateful target, conditional names, original JWT, no fallback catalog cache, private zero-TTL hints, no automatic retries; transport expiry never owns research/native state | U1.3, U1.5, U1.9 |
| R10 Limits | U0.4's finite quotas are acceptance targets, not all measured guarantees; enforce original client bytes before gateway reserialization and account for full MCP/base64 framing | U1.4, U1.8, U1.9 |
| R11 Sinks | Body telemetry/admin off; later metadata requires an allowlist and marker tests. Operator access does not grant model/memory/unrelated-conversation disclosure | U1.3, U1.9 |
| R12 Provider and cleanup ownership | Two independently shaped fixtures precede external REA; no identity upgrade, hot session migration, provider fallback or cleanup of operator resources by implication | U1.2, U1.5–U1.7, U1.10 |

The selected SQLite driver is still the initial `go-sqlite3 v1.14.24` pin subject to U2 source/native/CGO review and actual durability tests. The pinned gateway still needs actual-server ingress, current-grant/session/cache and telemetry qualification. Selecting these implementations does not close their runtime gates.

All seven U0.4 gateway handoff findings link by their exact source text to reconciliation items, registered gaps, U1 units and later runtime owners in the structured baseline. Callback/sampling/roots and notification-driven synchronization are explicitly unsupported rather than inferred from MCP transport compatibility. The supported first surface also excludes automatic external materialization, execution control and unqualified remote/replicated profiles.

The selected server identity is `urca-research-domain`, with MCP protocol `2025-11-25` explicitly negotiated. Carry the U0.4 targets of 16 KiB control JSON/inline facts, 8/16 KiB decoded evidence pages, 64 KiB complete MCP reply/event, one MiB per representation, 64 MiB logical representation bytes and 64 durable research intents into U1 accounting. Module presentation targets remain 128 default/256 maximum rows. The 15-second client, 10-second gateway and maximum five-second initial operation/provider settings are selected bounds, not measured hard deadline guarantees. Full framing, quota/WAL/disk/memory and model-context accounting remain separate gates.

## Historical data and evidence

Observation calls require live resolved research context. Reads instead resolve current project/record rights and the selected immutable historical snapshot. They do not require an unchanged live binding revision, native readiness or a new provider connection. Optional historical assertions must match the record; untrusted request context cannot redirect a read to another source, URL or filesystem path.

The new structured examples show a project-scoped operation lookup, cancellation by operation reference and an evidence read without live target/binding fields. They are design examples for U1. The old evidence example's full context, reader operation and `content_sha256` input remain historical illustration, superseded by R05–R07 for the first release. U1 must validate exact required/forbidden fields and how omitted/default values enter intent encoding.

The first reader serves one locally retained representation. Missing, denied, deleted or external-only sources remain unavailable or explicitly externally referenced; they cannot trigger status/modules to reconstruct bytes. Qualified external materialization would need a separate effect/authority/continuity contract before support. Preserve raw wire, SDK-decoded text, normalized JSON and supplied fixture bytes as separately named capture kinds; no relabeling makes a fixture/native-shaped record an independently attested native wire capture.

The old 258-byte fixture and digest `73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6` remain unchanged. U1.8 includes split-UTF-8, EOF, wrong digest and full reconstruction controls. Provider A/B use different bindings and provenance even when they yield equal literal facts. Unknown inventory coverage, unverified native generation and context-changed partial results remain explicit.

## Outcome, cancellation and ownership boundaries

Keep admission, execution, semantic result, observation completeness, declared/confirmed/unverified effects, retention and delivery independent. A prepared reply does not prove host receipt. A known provider result with failed retention does not become not-started execution. Fenced unknown work must not acquire invented facts, provider counters or evidence references. The host can inspect stored domain truth after lost delivery but cannot claim that truth before authorized retrieval.

Cancel before the dispatch fence can establish no provider work. After the fence, record requested cancellation and actual known outcomes; no transport close, timeout, service shutdown or expired transport session proves native stop. A resource/binding with uncertain work remains quarantined across new keys, aliases, providers and restart until trusted reconciliation. The actual provider/resource owner retains native cleanup authority; a local lease does not attest exclusivity against human/external changes.

The model is the investigation component in PentAGI, not another mandatory agent inside URCA. Generic standalone operator clients exercise the first server slice. Current host approvals, journals and disclosure restrictions remain intact until separately qualified U5/U7 migration. No native endpoint, model credential or lab state is needed to start U1.

## Selected route and information flow

This is the selected target ownership, not a deployed topology or proof of runtime readiness. U0.3 substituted isolated fixtures for the domain/provider boundaries. U2 supplies the server and two mock realizations, U3 qualifies its actual gateway path, U4 adds real external REA and U5 supplies authorized model-result delivery.

```mermaid
flowchart LR
    O[Trusted operator] -->|private Unix management| D[URCA domain application]
    K[Operator-held signing key] --> J[Scoped originating JWT]
    J --> H[Standalone client or later PentAGI host]
    H -->|canonical MCP and original authority| G[agentgateway: one domain target]
    G -->|private loopback MCP| D
    D --> S[Domain SQLite: context, grants, intents, evidence]
    D --> P[Domain-owned provider contracts]
    P --> F[Two independently shaped mock realizations]
    P -. U4 qualified adapter and private credential .-> R[External REA and actual resource owner]
    D -->|known outcomes and bounded retained data| G
    G -->|authorized result| H
    H -. U5 destination-bound delivery only .-> M[Selected local model]
```

Signing private keys do not enter gateway, domain, browser or model containers. Gateway/domain share the selected private single-host trust boundary, while the domain listener is namespace-loopback only. A direct-test profile applies the same authority checks. Raw providers and management do not join the canonical catalog. Shared namespace, private plaintext and operator UID trust remain explicit profile limitations; remote TLS, replicas and arbitrary delegation are not supported by inference.

## U0 exit and U1 entry

All U0 deliverables now exist at their stated scope: inventory, provisional contracts and literal examples, measured isolated gateway feasibility, implementation/trust selection, this reconciliation, complete obligation ownership and the U1 breakdown. U0 closes planning/selection, not server implementation, native/provider behavior, model result delivery or production deployment. The ten registered gaps are resolved by an explicit selected response, assigned as dependent blockers, or deferred with unsupported behavior stated. None requires a user preference before U1.1 can begin.

Run `python3 integrations/urca/reconciliation/validate.py` for artifact/source integrity, all 50 obligation/24 case mappings, U1 dependency/order/exit checks and preservation of the frozen gateway/decision inputs. `render.py` regenerates the U1 plan and traceability tables from the structured baseline. These are document/source checks; no application code or live service changes in this milestone require application tests.

The U0 completion evidence preserves the exact initial plan/traceability text separately from later execution progress. `URCA_U1_MILESTONES.md` is the active plan; the renderer refuses to overwrite changed execution documents. Updating a later unit's status must not rewrite U0's initial-entry evidence.

Next is U1.1, which must freeze the exact JSON/version vocabulary with its own artifacts and checks. Every U1 unit remains planned. U1.11 must supply U2's smaller milestones before runtime implementation; later U2–U8 stages still require their own breakdowns before their work starts.
