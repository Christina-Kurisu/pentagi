# URCA U1 milestone plan: contract baseline

Status: U1 complete for the frozen 0.1.0 contract baseline on 2026-12-10. [Completion validation](URCA_U1_COMPLETION_VALIDATION.json) preserves all component and predecessor identities. [All eight U2 milestones](URCA_U2_MILESTONES.md) are complete for the [independent mock core](URCA_U2_COMPLETION.md). U3 is complete for the [private gateway/domain route](URCA_U3_COMPLETION.md), with [validation](URCA_U3_COMPLETION_VALIDATION.json) and a [runbook](integrations/urca/gateway/README.md). U4 is complete for the [external REA local-lab integration](URCA_U4_COMPLETION.md), with [validation](URCA_U4_COMPLETION_VALIDATION.json) and a [runbook](integrations/urca/rea/README.md). U5 host/model integration is next; its smaller milestones must be written before implementation. Real native/model/deployment gates remain open; gateway qualification is limited to the private local profile.

## Objective and entry

Freeze a supported 0.1.0 contract and independent conformance corpus for the first five canonical aliases, two fixture realizations and selected private single-writer profile. Keep canonical meaning, originating authority, research/native/transport identity, retained bytes and independent outcomes intact. This stage creates contract evidence, not a production server or a native/model deployment.

Entry consumes [implementation decisions](URCA_IMPLEMENTATION_DECISIONS.md), [reconciled machine-readable contracts](URCA_CONTRACT_BASELINE.json), [traceability](URCA_U0_TRACEABILITY.md), the frozen [original examples](URCA_INITIAL_CONTRACT_EXAMPLES.json) and [gateway feasibility record](URCA_GATEWAY_COMPATIBILITY.md). No unresolved preference blocks entry. Runtime blockers remain assigned to their owning stages and cannot be marked passed by schema validation.

U1 may create contract-only files under `urca/contracts/v0/`; U2 creates the independent Go module and runtime after U1 exit. The U0.4 module-creation decision is unchanged. Do not alter PentAGI behavior, existing REA profiles, provider labs, historical journals or frozen probe artifacts as contract setup.

This is the active execution plan. U0.5 preserves its initial text in the completion evidence before later units update their status here. The reconciled baseline records the initial entry graph; later progress must not rewrite that historical snapshot or be erased by regenerating it.

## Execution order

| Unit | Focus | Dependencies | Status |
| --- | --- | --- | --- |
| U1.1 | Version identity and exact JSON vocabulary | U0 completion | Complete: [report](URCA_U1_1_VOCABULARY.md), [validation](URCA_U1_1_VALIDATION.json) |
| U1.2 | Research context and shared-resource ownership | U1.1 | Complete: [report](URCA_U1_2_CONTEXT.md), [validation](URCA_U1_2_VALIDATION.json) |
| U1.3 | Authority, grants and private management | U1.1, U1.2 | Complete: [report](URCA_U1_3_AUTHORITY.md), [validation](URCA_U1_3_VALIDATION.json) |
| U1.4 | Submission and immutable intent codec | U1.1, U1.2, U1.3 | Complete: [report](URCA_U1_4_SUBMISSION.md), [validation](URCA_U1_4_VALIDATION.json) |
| U1.5 | Lifecycle, lookup, cancellation and reconciliation | U1.4 | Complete: [report](URCA_U1_5_LIFECYCLE.md) |
| U1.6 | Runtime status capability and provider contract | U1.2, U1.3, U1.5 | Complete: [report](URCA_U1_6_STATUS.md) |
| U1.7 | Module inventory, coverage and coordinates | U1.2, U1.3, U1.5 | Complete: [report](URCA_U1_7_MODULES.md) |
| U1.8 | Evidence identity, representations and pure reads | U1.2, U1.3, U1.5 | Complete: [report](URCA_U1_8_EVIDENCE.md) |
| U1.9 | Gateway profile, end-to-end bounds and sinks | U1.5, U1.6, U1.7, U1.8 | Complete: [report](URCA_U1_9_BOUNDS.md) |
| U1.10 | Independent conformance corpus and checker | U1.6, U1.7, U1.8, U1.9 | Complete: [report](URCA_U1_10_CONFORMANCE.md) |
| U1.11 | Contract closure and U2 milestone breakdown | U1.10 | Complete: [validation](URCA_U1_COMPLETION_VALIDATION.json) |

Follow dependencies; U1.6, U1.7 and U1.8 can be reviewed independently after their shared prerequisites. Each unit needs its own artifact/check evidence and an honest exit; the table is not implementation proof. Do not start U2 runtime code until U1.11 closes the stage and supplies its smaller milestones.

## U1.1 Version identity and exact JSON vocabulary

Status: complete on 2026-12-10 for the common component, strict JSON profile and exact artifact identity. [The report](URCA_U1_1_VOCABULARY.md) and [validation](URCA_U1_1_VALIDATION.json) record 103 literal vectors, 1,887 matching Python/Go schema decisions, 15 detected mutations and six package controls. No full release or server/runtime is qualified.

Objective: Freeze the first profile identity, strict JSON/value rules, schema dialect and exact-data conventions before capability schemas.

Prerequisites: completed U0 inputs above.

Affected contracts/source: Contract-only files; no go.mod, server runtime, host profile or provider changes.

Deliverables: `urca/contracts/v0/manifest.json`, `urca/contracts/v0/common.schema.json`, `urca/contracts/v0/compatibility.md`.

Reuse: Reuse U0.2 literal numeric/byte vectors, U0.3.2 wire findings and isolated host UseNumber patterns; SDK decoded schema maps are not the oracle.

Validation: Literal boundary vectors cover decimal/hex strings, Unicode, duplicate keys, trailing JSON, unknown controls and raw schema digests; prove checker accepts valid input and rejects deliberate one-token/value changes.

Failure and exit: No accepted schema or runtime claim when exact encoding/dialect behavior is unresolved; block dependent schemas until vocabulary and version rules are explicit.

## U1.2 Research context and shared-resource ownership

Status: complete on 2026-12-10 for closed context records, current/historical access distinctions and shared-resource ownership constraints. [The report](URCA_U1_2_CONTEXT.md) and [validation](URCA_U1_2_VALIDATION.json) record 41 two-engine schema cases, 71 semantic reference cases, 26 detected mutations and six package controls. No native identity, actual lock, provider cleanup or runtime is qualified.

Objective: Specify opaque domain references, live versus historical access, binding revisions, validity and resource correspondence without conflating host/native/transport identity.

Prerequisites: U1.1.

Affected contracts/source: Domain context/provenance contracts; no native provisioning or process ownership acquisition.

Deliverables: `urca/contracts/v0/context.schema.json`, `urca/contracts/v0/context-and-ownership.md`.

Reuse: Reuse U0.1 ownership inventory and U0.2 contexts A/B; keep existing native and host journals external.

Validation: Independent examples reject stale live revisions and unverified native attestation, allow authorized historical reads without live readiness, and distinguish shared resources from binding aliases.

Failure and exit: Unknown native correspondence remains explicit; no exclusive ownership or automatic session migration claim; complete when each reference and revision has an owner and operation-specific applicability.

## U1.3 Authority, grants and private management

Status: complete on 2026-12-10 for closed signed-authority/current-grant, per-tool rights, destination and private-management contracts. [The report](URCA_U1_3_AUTHORITY.md) and [validation](URCA_U1_3_VALIDATION.json) record 128 two-engine schema cases, 146 semantic reference cases, 46 detected mutations and eight integrity controls. Real signatures, sockets, durable authority transactions and revocation races remain unqualified.

Objective: Freeze token/current-grant and management schemas, local operator trust, per-tool control rights and allowed data sinks.

Prerequisites: U1.1, U1.2.

Affected contracts/source: RS256 issuer/public keys, grant/context rights and bounded Unix-socket management wire; no keys, tokens or sockets created.

Deliverables: `urca/contracts/v0/authority.schema.json`, `urca/contracts/v0/management.schema.json`, `urca/contracts/v0/authority-and-management.md`.

Reuse: Reuse signed-origin/current-scope cases and SDK session-binding evidence from U0.3.3/U0.3.4; fixture manage_operations is not a production grant name.

Validation: Vectors deny forged/wrong-audience/expired/stale scope, key URL injection, cross-project record reads and ungranted cancellation; define queued-dispatch and revocation linearization obligations separately from live tests.

Failure and exit: No token exchange, arbitrary delegation or public management support is inferred; required grants, rotation/revocation semantics and trusted UID/socket access must be explicit before dependent operations.

## U1.4 Submission and immutable intent codec

Status: complete on 2026-12-10 for closed status/modules submission envelopes, exact immutable intent encoding and scoped duplicate/reservation rules. [The report](URCA_U1_4_SUBMISSION.md) and [validation](URCA_U1_4_VALIDATION.json) record 89 two-engine schema cases, 25 grammar vectors, 14 full byte/digest vectors, 60 semantic reference cases, 41 detected mutations and nine integrity controls. Durable uniqueness, insertion, dispatch and recovery remain unqualified.

Objective: Freeze the research submission envelope, principal/project/key uniqueness, codec version and exact commitment inputs.

Prerequisites: U1.1, U1.2, U1.3.

Affected contracts/source: Status/module research submissions only; pure retained reads/control requests do not allocate a new research intent.

Deliverables: `urca/contracts/v0/submission.schema.json`, `urca/contracts/v0/intent-codec.md`, `urca/contracts/v0/fixtures/intent-vectors.json`.

Reuse: Reuse scoped intent/conflict/lost-reply cases; keep transport IDs and fixture fingerprint encoding outside the normative codec.

Validation: Independent literal byte/digest vectors show identical intent matches, changed payload/context/version/budget conflicts, credentials/wait preferences are excluded and a codec change cannot reopen a known key.

Failure and exit: Ambiguous canonical encoding blocks operation submission; never use implementation-computed expectations as the only oracle; exit with exact inputs, encoding and cross-version lookup policy.

## U1.5 Lifecycle, lookup, cancellation and reconciliation

Objective: Specify dispatch fencing, independent outcomes, restart handling, scoped operation_get/operation_cancel and management reconciliation.

Prerequisites: U1.4.

Affected contracts/source: Domain lifecycle/control/error contracts; actual SQLite recovery and remote stop are outside U1.

Deliverables: `urca/contracts/v0/operation.schema.json`, `urca/contracts/v0/errors.schema.json`, `urca/contracts/v0/operation-state-machine.md`.

Reuse: Reuse counted U0.3.4 journals/faults, without inheriting single-process JSONL as durability proof.

Validation: A deterministic transition corpus distinguishes pending interruption, fenced unknown, known completion, retention failure, lost delivery and cancellation before/after fence; new key/binding/provider cannot bypass resource quarantine.

Failure and exit: No native-stop/exactly-once claim; an unsafe transition or unowned cleanup obligation blocks the lifecycle contract; actual process-kill/restart/concurrency proofs remain U2/U4.

## U1.6 Runtime status capability and provider contract

Objective: Freeze status request/result, actual effect upper bounds, identity basis and provider-facing normalized status facts.

Prerequisites: U1.2, U1.3, U1.5.

Affected contracts/source: Canonical status and semantic provider port only; no REA implementation or debugger call.

Deliverables: `urca/contracts/v0/runtime-status.schema.json`, `urca/contracts/v0/provider-status.md`, `urca/contracts/v0/fixtures/status-vectors.json`.

Reuse: Reuse frozen status response/provider A/B facts and C01/C05/C06/C10/C22; preserve producing-source differences.

Validation: Literal A/B vectors distinguish paused/running/no_target/unknown, absent target from transport failure, unverified identity, scoped authority and incompatible realization effects.

Failure and exit: Unsupported/inapplicable returns cannot call a substitute capability; no native identity upgrade; exit with exact facts, errors and qualified prerequisites.

## U1.7 Module inventory, coverage and coordinates

Objective: Freeze module request/result, max_items, coverage/omission and address-space/value semantics with source consistency rules.

Prerequisites: U1.2, U1.3, U1.5.

Affected contracts/source: Module semantics/provider port; stable retained result paging cannot observe the target again.

Deliverables: `urca/contracts/v0/runtime-modules.schema.json`, `urca/contracts/v0/provider-modules.md`, `urca/contracts/v0/fixtures/module-vectors.json`.

Reuse: Reuse two literal module rows, hex/decimal mappings and C02/C03/C04/C10/C18; no production adapter supplies expected results.

Validation: Independent A/B vectors preserve exact uint64 coordinates and decimal sizes, complete versus unknown empty inventory, before/after context changes and partial returned rows without broad absence claims.

Failure and exit: A lossy conversion, false complete inventory or silent reobservation for pagination blocks the module contract; exit with bounded presentation and honest examined-scope semantics.

## U1.8 Evidence identity, representations and pure reads

Objective: Freeze evidence/provenance/availability, local immutable representations and byte paging under current historical-record access.

Prerequisites: U1.2, U1.3, U1.5.

Affected contracts/source: First reader serves locally retained BLOBs; external references can be unavailable without target work.

Deliverables: `urca/contracts/v0/evidence.schema.json`, `urca/contracts/v0/evidence-read.schema.json`, `urca/contracts/v0/fixtures/evidence-vectors.json`.

Reuse: Reuse frozen 258-byte evidence and U0.3.2 paging, labeling supplied/decoded records honestly; REA UTF-16 offsets are not byte offsets.

Validation: Exact supplied bytes/digests cover split UTF-8 pages, EOF, wrong representation/digest, denied/missing/deleted records and source closure; read adds zero observation effects or research intent rows even at intent capacity.

Failure and exit: No fetching model URLs, unqualified external materialization or reobservation to replace missing bytes; exit with immutable snapshot, digest pinning and independent retention/outcome rules.

## U1.9 Gateway profile, end-to-end bounds and sinks

Objective: Write the exact qualified-profile requirements, original-body/JSON gates, budgets/quotas, cache/session rules and permitted information sinks.

Prerequisites: U1.5, U1.6, U1.7, U1.8.

Affected contracts/source: Static gateway/SDK/host boundary contract; no network, config reload, issuer or model deployment.

Deliverables: `urca/contracts/v0/gateway-profile.json`, `urca/contracts/v0/limits-and-sinks.md`, `urca/contracts/v0/fixtures/boundary-cases.json`.

Reuse: Reuse pinned gateway schema, existing buffering facilities and all U0.3 findings; do not build another proxy or assume metadata logs are safe.

Validation: Check static configuration shape and full reply/base64/duplicate-content accounting; catalog controls and origin passthrough are explicit; list padded/chunked/duplicate/malformed/overload/log-marker acceptance for U3, without marking it passed.

Failure and exit: Original ingress enforcement blocks U3 deployment until measured; unsupported maxima/streams/remote TLS remain explicit; complete contract/profile requirements do not qualify a running route.

## U1.10 Independent conformance corpus and checker

Objective: Assemble schema/transition/mapping corpus for both differently shaped realizations and every required failure case.

Prerequisites: U1.6, U1.7, U1.8, U1.9.

Affected contracts/source: Contract-level checker/reference transformations only; actual provider adapters and server behavior remain U2/U4.

Deliverables: `urca/contracts/v0/conformance/manifest.json`, `urca/contracts/v0/conformance/cases.json`, `urca/contracts/v0/conformance/README.md`, `integrations/urca/contracts/check_conformance.py`.

Reuse: Reuse existing SDK/host/provider fault scenarios and original examples by immutable reference; no live endpoint or implementation-generated expected outcome. Build release envelopes explicitly from the reconciliation while preserving legacy literal facts; do not validate 0.1-draft envelopes as if they were the new release.

Validation: All C01-C24 and reconciliation additions have literal independent expected facts/outcomes/counting scopes; positive and negative schema cases pass their expected verdicts, and altered values/digests/transitions are detected in throwaway copies.

Failure and exit: A schema checker passing cannot close runtime behavior gates; missing case/source, undetected semantic mutation or reliance on one provider-specific oracle blocks the corpus.

## U1.11 Contract closure and U2 milestone breakdown

Objective: Freeze the supported 0.1.0 contract identity only after U1 evidence exists, close traceability and write the U2 implementation milestones.

Prerequisites: U1.10.

Affected contracts/source: Readiness/release records and U2 plan only; later U3-U8 breakdowns wait until their own stage entry.

Deliverables: `URCA_U1_COMPLETION_VALIDATION.json`, `URCA_U2_MILESTONES.md`, `urca/contracts/v0/RELEASE.md`.

Reuse: Reuse this U0 closure discipline and protected host/provider baselines; retain historical profiles and all U0 measurement scope.

Validation: Verify all U1 outputs/hashes, case and obligation coverage, every limitation/gate disposition and selected dependency/build obligations; U2 plan has small units, reuse, tests, failures, dependencies and exits.

Failure and exit: Do not mark U1 complete or begin runtime module work with missing owning evidence; unresolved U3/U4/U5 gates may remain explicit without being mislabeled passed.

## Stage exit and deferred behavior

U1 closes only when all eleven units have their required artifacts and checks, the release manifest commits exact schemas/vectors/codec/profile identities, every I/PA/Q obligation and C01–C24 case has an owner, and the U2 milestone plan is reviewable. Changes to one schema or vocabulary require rechecking affected dependents and examples before release. Preserve provisional and historical artifacts by version rather than silently changing their meaning.

Actual Go/SQLite/native builds, current-token admission, crashes, concurrent duplicates, gateway buffering/session/cache/telemetry behavior and real provider/native cleanup remain U2–U4/U7 acceptance. Host model-result delivery/delegation remains U5. Real native/internal additions remain U6. Remote/multi-host, replicas, arbitrary delegation/failover, callbacks/sampling, execution control and automatic session migration remain unsupported until their own qualified contracts and smaller milestones exist.

Later U2–U8 plans are not fixed by this contract outline. U1.11 writes U2's breakdown from the then-current evidence; each later stage receives its own objective, prerequisites, reuse choice, deliverable, validation, failure behavior and exit before work begins. No additional permission gate is created for work already authorized by the user.
