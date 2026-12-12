# D2 Core responsibilities and failure handling

**Completed 12 December 2026 on synthetic fixtures.** The file and observation profiles retain their public catalogs and authority models. D2 corrected queued observation errors, inconsistent duplicate delivery, evidence write failure handling and terminal retention after uncertain dispatch. [Plan](URCA_V06_R1_IMPLEMENTATION_PLAN.md) · [Entry inventory](integrations/urca/evidence/d2/entry.json) · [Run](integrations/urca/evidence/d2/run.txt) · [Mutation results](integrations/urca/evidence/d2/mutations.txt) · [Validation manifest](URCA_D2_COMPLETION_VALIDATION.json)

## D2.1 Decision owners

These are responsibilities within the existing application. No extra daemon, database or queue was added.

| Owner | Decisions and implementation |
| --- | --- |
| Capability System | The [file definition](urca/internal/capabilities/functionanalysis) supplies schemas, normalization and result limits. The [observation catalog](urca/internal/capabilities/runtimeobservation) supplies identity. Observation result schema and coverage interpretation remain in the observation completion path. |
| Operation Processing | [File submission](urca/internal/core/submission.go), [file execution](urca/internal/core/execution.go) and [observation operations](urca/internal/application/operations.go) coordinate admission, dispatch, cancellation, presentation and completion. |
| Research State | The application owns scoped intent, operation identity, transitions and restart rules in [file service](urca/internal/core/service.go) and [observation startup](urca/internal/application/app.go). The [transaction port](urca/internal/ports/ports.go) persists those decisions atomically. |
| Evidence Management | The completion paths associate source bytes, provenance and digest with an operation. [File queries](urca/internal/core/query.go) and [observation reads](urca/internal/application/evidence.go) enforce retrieval scope, validity and page boundaries. |
| Provider Management | [File composition](urca/internal/fileanalysis/deployment.go) binds the reviewed provider. [Observation references](urca/internal/application/references.go) validate associations and App.Resolve checks current qualification, capability, resource and effects before dispatch. Providers own native resources. |

The [verifier](integrations/urca/d2/verify.py) checks the production dependency closure of both capability packages, Core, application, domain and ports. Only those packages, embedded contracts and the existing JSON schema library appear outside the standard library. Direct network and database imports are excluded. Protocol adapters, SQLite and concrete providers remain outside this closure. File v1.0.0 profile copies match the host byte for byte. Observation v0.1.0 catalog and all five active input projections match the host, including the U2 evidence projection. D1 pins protect the remaining unchanged inputs.

## D2.2 Lifecycle comparison

| Step | File | Observation |
| --- | --- | --- |
| Admission | Normalize the selected contract, check fixed owner and sealed context, reject submissions in history mode. | Verify current authority, project and key scope. New work requires the catalog identity, current live grant, rights, effects and binding. |
| Duplicate | Owner, project and client key address the stored intent. Compare canonical bytes and digest. | Issuer, subject, project and client key address the intent. Recheck read access before comparing codec, version and bytes. Historical lookup needs no live provider. |
| Reservation | One provider group per private binding. Save intent, pending operation and reservation together. | Reserve the coordination domain shared by aliases and save the attempt, dispatch data and deadlines atomically. |
| Dispatch | Commit a fence before invoking the typed provider. Start the operation timeout at invocation. | Revalidate authority, qualification, context and queue deadline before committing the fence. The queue consumes the operation budget. |
| Completion | Record selected facts, cleanup, quarantine and retained capture independently. A file source failure preserves known facts and quarantines the resource. | Validate facts and coverage, record known effects, then save evidence with the outcome. A failed evidence write rolls back and makes one facts-only transaction. Provider work stays outside both transactions. |
| Recovery | Pending becomes not started. Fenced uncertainty means unknown execution and unverified cleanup. | Pending becomes cancelled without dispatch. A recovered fence records unknown execution and effects, failed retention and quarantine. Neither profile resubmits work. |
| Cancellation | No public cancel tool. Closing the service cancels local work. Cleanup requires ownership evidence. | Pending cancellation prevents dispatch. After the fence a request records cancellation intent. The provider can still complete. |

A host turn ending, a disconnected client or a cancellation request cannot confirm a native stop. The observation cleanup record can explicitly retain an unverified stop. The file contract exposes declared effects and cleanup. It has no general per-step effects ledger. Native call counts below are fixture observations and cannot prove rollback.

D2 shares presentation between observation lookup and duplicate submission through App.present. Both apply the original inline budget to a copy and respect continuity failures. This fixes duplicate responses leaking omitted facts. Each profile retains its own key scope, authority checks, evidence encoding and cancellation behavior.

## D2.3 Deadline and refusal semantics

The existing [error schema](urca/contracts/v0/errors.schema.json) supports all required codes. An expired deadline with valid authority returns non-retryable `timeout`. Resolution errors take precedence. Revoked authority returns `not_authorized`, a changed target returns `stale_context`, and recognized qualification or availability failures retain their codes. Unexpected internal errors map to `unavailable`. No provider invocation occurs for these refusals. No schema or contract version changed.

## D2.4 Failure matrix

The [observation tests](urca/internal/application/operations_ext_test.go), [process recovery tests](urca/internal/application/app_ext_test.go) and [file tests](urca/internal/fileanalysis/service_test.go) use disposable journals. Counts are per scenario. Delivery remains `not_confirmed` even when facts are available. A missing reference means no evidence is claimed.

| Fixture or fault | Observed calls | Execution, effects and cleanup | Facts, retention and delivery |
| --- | --- | --- | --- |
| Observation deadline, stale context, revoked grant | 0 each | Not started, no effects | Unavailable, retention inapplicable, distinct refusal codes |
| Observation cancellation before and after fence | 0 then 1 in separate cases | Before dispatch no effects. After dispatch initially unknown, then completed with effects | No evidence before dispatch. Later completion retained complete facts. |
| Observation process killed pending or fenced | 0 or 1 external effect markers, 0 calls after restart | Not started or unknown and quarantined | Fenced recovery has failed retention and no evidence reference. |
| Observation provider outcome unknown | 1 initial call, 0 through replacement alias | Unknown, shared quarantine | Failed retention. No automatic replay. |
| Observation blob write fails with changed context | 1 including duplicate | Completed, effects occurred | Partial validated facts survive. Retention failed, no reference. |
| Observation terminal journal write fails | 1 | Durable fence and quarantine, execution unknown | Continuity failure. A failed terminal commit cannot certify successful completion. |
| Observation one-byte inline budget | 1 including duplicate and lookup | Completed | Partial presentation, omitted inline result, retained reference preserved. |
| File shutdown pending or fenced | 0 or 1 typed invocations | Not started or unknown, fenced resource quarantined | Same key recovers original record without replay. |
| File source write fails | 1 typed invocation | Completed, cleanup confirmed in fixture | Known fact survives, retention failed, no reference. |
| File cleanup fails after valid facts | 1 open, 1 analysis, 1 close attempt | Completed, cleanup unverified, resource quarantined | Selected-function facts and evidence survive. Same key returns original outcome, fresh work refused. |

The file cleanup case uses the archived benign fixture. No live guest, provider, model, host UI or workstation benchmark was involved.

## Verification and rollback

Run from the repository root with the local Go toolchain, offline module cache and D1 release dependencies. The first command checks saved identities, predecessor evidence, catalogs and the current dependency graph. The second runs focused fixtures, the D1 gateway check, the full race suite, vet and D1 mutations. The third applies eight separate production faults in temporary copies.

```sh
python3 -B integrations/urca/d2/verify.py
bash integrations/urca/d2/run.sh
bash integrations/urca/d2/run.sh --mutations
```

All 20 packages with tests passed under the race detector. Go vet passed. The tests caught all eight D2 mutations and all three D1 mutations. The saved check uses [five archived source files](integrations/urca/evidence/d2/predecessor-sources) when validating D1. Running the old verifier against current sources will report drift.

The rollback point is the [D1 working baseline](URCA_D1_COMPLETION.md). Stop only the owned writer, preserve the journal and restore the five prior files in an isolated D1 checkout. No schema migration is needed. Verify operation identity, quarantine and evidence digests before allowing new work. Keep unresolved work quarantined and avoid duplicate submissions on the older build because its inline limit was inconsistent.
