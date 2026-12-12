# URCA U0.3.4: execution and delivery continuity

Status: complete for the isolated feasibility unit, with measured limitations, on 2026-12-10. [The validation manifest](URCA_GATEWAY_CONTINUITY_VALIDATION.json) records the source/configuration identities, 69 baseline cases, nine retry-comparison cases, independent journals/counters, test proofs and owned cleanup. U0.3 remains in progress; U0.3.5 data sinks, limits, cleanup and consolidated evidence is next. The earlier [wire](URCA_GATEWAY_COMPATIBILITY.md) and [authority](URCA_GATEWAY_AUTHORITY.md) qualifications retain their own scopes.

## Experiment and authority

The gateway is the unchanged U0.3.2 headless release executable at source `51882729b20d7b99d4197551457bce75c2ba89dc`, SHA-256 `b11210c085a4e7a64b7231081d32152ee320c0f1286d3b54fa36c777c2ec9e32`. The [continuity module](integrations/urca/continuity/README.md) reuses Go MCP SDK v1.9.0, Go 1.26.5 and JWT library v5.3.1. Its normal clients actually negotiate `2025-11-25` and identify `urca-continuity-fixture` / `u034-1`. No sibling source or application implementation was changed.

The selected authority baseline has strict signed-origin validation and original-token passthrough, current domain project/context/grant checks, fixture-side SDK user binding, no fallback list cache and private zero-TTL catalog hints. Scoped operation cancellation additionally needs the synthetic `manage_operations` grant. Cross-owner and read-only cancellation are denied. A grant change while a worker is queued is rechecked at dispatch admission and prevents provider dispatch; a revoked caller cannot replay a retained operation, while fresh current authority can retrieve the historical operation without another effect. This is a controlled queued-work check, not proof of atomic revocation during external I/O.

The fixture adds an append-and-sync JSONL intent journal, immutable intent commitments, operation/attempt references, scoped inspection, requested cancellation and retained evidence. Intent keys belong to verified principal/project scopes, independently of HTTP/MCP request IDs. Delivery waiting is excluded from semantic intent; payload, context/version and requested budget are included. The accepted intent precedes provider dispatch in both the synced ledger and independent event order. Failure to write it refuses work before any provider request.

A separate counted HTTP provider is the mock effect boundary. It has its own request/effect ledger and private fixture credential. It can refuse before an effect, increment once and drop its reply, or hold a reply while its HTTP context ends. It is an owned synthetic primitive, not a debugger or real provider. Its private counters do not become canonical facts when the domain lacks a reply. The trusted fixture controls are not part of the proposed production API.

## Counted outcomes

| Case | Client/domain result | Counted provider work |
| --- | --- | --- |
| Normal call and identical new-transport replay | Same operation/attempt; duplicate flag on replay | One effect total |
| Changed payload/budget under the same key | `intent_conflict` | Zero additional effects |
| Same textual key for Bob | Distinct authorized operation in Bob's project | One independent effect |
| Intent-journal write failure | `intent_journal_unavailable`; no operation is found | Zero provider requests/effects |
| Gateway-facing pre-domain HTTP 503 | Client gets unavailable; authorized lookup finds no operation | One fixture receipt, zero provider requests/effects |
| Prepared result lost by closing the upstream connection | Client gets internal-server transport error; scoped inspection finds completed/confirmed/retained state | One effect; inspection, evidence read and duplicate add none |
| HTTP 503 after a prepared result | Client gets unavailable, while the domain retains completed execution | One effect; duplicate adds none |
| Typed provider refusal | Domain records not-started/unavailable/none/not-applicable | One provider request, zero effects |
| Evidence write failure after a known reply | Execution completed, effects confirmed, retention failed, no fictional evidence reference | One effect; duplicate does not reconstruct evidence |
| Provider reply dropped after its effect | Domain records execution/effects/retention unknown and quarantines the affected binding | One counted effect; no fabricated counter or evidence in the domain reply |
| Fresh key/connection after uncertainty | `binding_reconciliation_required`; untrusted context/provider overrides refused | Zero additional effects; the other binding remains usable |

The baseline accepts sixteen protected operations and records twelve protected provider effects. The deliberately unprotected diagnostic adds two effects, for fourteen total. Pending cancellation, pre-dispatch deadline expiry and queued authority revocation account for three accepted operations with no provider dispatch; the typed provider refusal accounts for a dispatched request with no effect. Every protected operation has at most one counted effect. These are in-process fixture semantics, not a gateway exactly-once guarantee.

The baseline's JSONL ledgers, request/cancellation traces, exact synthetic evidence files and results are under [baseline evidence](integrations/urca/evidence/u034/baseline/). The retained representation is the provider-supplied `record_text` decoded from JSON and encoded as UTF-8. Evidence retrieval after lost delivery returns those exact bytes and their digest without another provider request; it is not labeled an original HTTP wire capture.

## Retry observations

[The comparison configuration](integrations/urca/evidence/u034/retry/config-initial.json) requests one HTTP retry on 503. Each tested per-tool failure still reaches the fixture once before returning unavailable; no automatic retry is observed on these paths. This does not establish that every discovery, stream or other backend path ignores or honors the same setting.

The nine comparison cases then perform explicit replays. A pre-domain refusal can be retried with one resulting effect because no operation was admitted initially. A post-effect protected replay returns the retained duplicate with zero added effects. Replaying the post-effect unprotected diagnostic produces a second effect. The comparison records four effects across two protected operations and the two diagnostic invocations.

The baseline also repeats the unprotected tool with the same JSON-RPC ID `9001` and the same transport handle: it produces two effects. Request IDs and sessions therefore cannot replace a scoped immutable operation key. Retry safety in this experiment comes from the fixture's intent/attempt/outcome handling, not from a generic HTTP status or transport identity. No alternate target or provider is configured, so actual failover remains unqualified; a caller-supplied provider override is refused rather than treated as fallback authority.

## Deadlines and cancellation

An already-cancelled client context still causes the SDK to construct a request, but the HTTP transport rejects it with `context canceled`; no observation request reaches the fixture and no operation is admitted. Request construction, fixture receipt, provider dispatch and effect are measured separately.

Cancelling a queued operation under its scoped identity returns cancelled execution with no effect. Releasing its gate cannot start it afterward. A queued operation whose budget expires returns `deadline_before_dispatch`; a queued operation whose grant changes returns `authority_changed_before_dispatch`. Both have zero provider requests/effects. Cross-owner cancellation and the read-only token's attempt are refused before state changes.

A 200 ms client wait and the selected gateway timeout each lose delivery after one provider effect. Inspection still sees the domain worker running; release produces known completed/confirmed/retained state. A cancellation request after dispatch records `cancellation_requested=true` and `native_stop=unverified`; it does not turn the already-started operation into not-started work. Its eventual completion retains the requested-cancellation fact. Duplicate submission adds no effect.

An explicit `notifications/cancelled` message is forwarded with the matching request ID and fixture session/origin fingerprints. The gateway acknowledges it with `202`, and the original wait returns `context canceled`. The domain's independent worker continues and completes after release with one effect and no implicit domain-operation cancellation flag. This qualifies that selected MCP wait-cancellation path, not automatic native stop or every client timeout path.

A provider-request deadline after an effect ends the domain's HTTP wait and yields unknown execution/effects/retention. The mock provider observes its request context ending, but its held work does not become verified stopped; the binding remains quarantined, including against a fresh key. Both unknown bindings stay quarantined at the end of the baseline.

The gateway request/backend/response-idle settings are one second, the operation budget is bounded to five seconds, and the mock provider's hold watchdog is six seconds. Measured phase durations include SDK connection setup and teardown, so they are not assertions of a hard per-request deadline. Neither timeout, cancellation acknowledgment, a closed stream nor removal of an owned probe container is evidence of stopping an operator-owned native target.

## Validation, scope and handoff

[The independent validator](integrations/urca/continuity/validate.py) checks literal results/counter deltas, immutable intent commitments, commit→dispatch→effect ordering, scoped identity, original-token admission, exact retained bytes, cancellation correlation and provider/operation journals. Both profiles return `passed_with_measured_limitations`. Public HTTP tests pass with `-race` in `America/Los_Angeles`, `Asia/Shanghai` and `Pacific/Kiritimati`, and `go vet` passes. Ten deliberate mutations in disposable, memory/time-bounded containers are detected: intent commit, deduplication, intent conflict, scope lookup, dispatch authority, pending deadline, uncertainty quarantine/outcome, retention axes and cancellation after start. The working source is never mutated by that proof.

The journal is appended and synced in one running process; this fixture has no recovery loader, restart replay, multi-process transaction protocol or crash/failover qualification. Its management aliases, commitment encoding and parameter limits are provisional. The diagnostics are not canonical production capabilities. No production persistence, domain language/SDK choice, native identity, real-provider idempotency or native-stop guarantee follows from these results.

All traffic stays in owned nonroot containers sharing a private loopback-only namespace, without host ports, production credentials, host Docker socket, debugger, VM or model endpoint. The runner removes owned containers and temporary private signing/token/session/provider-key material. Public fixture-only evidence, identified executables and ordinary ignored build caches remain. The earlier U0.3.2/U0.3.3 source and frozen evidence are preserved.

Next is U0.3.5: selected sink-marker checks, remaining boundary limits, cleanup accounting and the consolidated compatibility record. The local cleanup here does not close that unit. U0.4 still owns implementation/trust decisions, and U0 plus the U0.3 group remain incomplete.
