# REA debugger lifecycle and retained Evidence continuity

S4.5 qualifies the explicit Linux local runtime, scoped checkpoint/restore and resource recovery on the pinned REA fork. The [source commitment](../internal/reaqual/testdata/lifecycle-profile.json), [validation manifest](mcp-rea-lifecycle-validation.json), [fresh-process observations](mcp-rea-lifecycle-observation.json) and [reproduction record](mcp-rea-lifecycle-reproduction.json) define the tested scope. Stage 4 remains in progress; S4.6 owns the complete PentAGI runtime/performer/disclosure/operator/report workflow.

## Source ownership

| Owner | Responsibility |
| --- | --- |
| `src/main/DebuggerObservationRuntime.ts` | Trusted port/server/file ownership, startup, admission sealing, request drain, checkpoint publication, independent cleanup and explicit retry |
| `src/application/DebuggerCheckpoint.ts` | Original native bundle plus a scope record, binding validation and complete source closure |
| `src/application/DebuggerObservationService.ts` | Fresh-investigation restore, active-operation admission for checkpointing and retention of original records |
| `src/server/createDebuggerObservationServer.ts` | A factory accepting the existing investigation service; scoped recovery names the exact reader already advertised |
| `src/server/EvidenceMcpServerCore.ts` and `retainedEvidenceResource.ts` | Registration-owned optional recovery for large or missing retained resources, with the native default preserved |
| `src/server/http/integratedAdmission.ts` | Immutable owner/workspace identity exported without its token or credential digest |
| Existing `EvidenceBundleFiles`, `EvidenceLedger`, `ArtifactResourceScope`, `OwnedStagedOutput`, HTTP drain and SDK connection owners | Native integrity, file sync/publication, retained cleanup leases and protocol lifetimes |

The [additions](../../integrations/rea/lifecycle-overlay/) and [patch](../../integrations/rea/lifecycle-v1.patch) form the separate `debugger-lifecycle` profile. The [apply tool](../../integrations/rea/apply.py) verifies the base and each preceding profile before applying it. Earlier admission/observation/semantic profiles retain their own source commitments and behavior. The sibling checkout remains unchanged.

## Runtime contract

Construct `DebuggerObservationRuntime` with a trusted DebuggerObservationPort, provider identity and loaded IntegratedAdmission. Construction acquires no debugger target or listener. `start({port?, restorePath?}, signal?)` runs once: validate and restore a selected checkpoint, connect/discover the downstream, then bind fixed-owner loopback HTTP. Invalid, foreign, stale, malformed, public, missing or symlink checkpoint selections refuse before downstream initialization. The same runtime cannot reconnect after a failed or completed start.

`state()` reports `new`, `starting`, `failed`, `ready`, `closing` or `closed`, the endpoint, a detached checkpoint receipt and unfinished close stages. `ready` means the HTTP listener is serving; it does not establish native readiness or target identity. `pending` describes finalization stages, not debugger processes. Original Evidence remains available through the owning investigation even when a connection is sealed or cleanup needs retry.

`close({checkpoint?: {path, overwrite}, signal?})` seals new startup/admission, cancels pending startup with an owner reason, joins startup, and drains HTTP tool handlers and response ownership before snapshotting. A checkpoint path is absolute trusted operator input. The first close fixes its destination and overwrite policy. Concurrent closes share one attempt. Later retries retain that selection; repair the selected location before retrying a failed publication.

After drain, close writes the checkpoint when requested and independently releases the downstream connection and listener/server. Completed peers are skipped on subsequent retries. File owners remain retained after failed publication or staging cleanup; a failed save does not seal the file scope needed to retry it. A confirmed published receipt survives subsequent cleanup failure or cancellation. A later retry cleans the retained owners and does not rewrite that published checkpoint. Multiple failures retain their original causes, and cleanup completion follows the remaining owners rather than the first successful peer.

Cancellation before publication leaves the investigation intact and publishes no file. Cancellation during post-publication staging cleanup preserves the actual receipt and original records. The caller receives the cancellation and can explicitly finish close. No close/reset path clears investigation records or replays debugger tools. Closing releases local HTTP/SDK/file resources; it does not stop the operator-owned debugger or target.

## Checkpoint and restore

A checkpoint is a canonical native Evidence bundle containing all original records and a native `debugger_checkpoint_scope` record. That scope record uses the internal checkpoint provider/version and links the original record IDs. Its normalized value contains version 1 and the exact fixed listener identity: profile, tenant, user, flow, workspace, instance and configured generation. Transport credentials, their digests and the ambient environment are excluded.

The checkpoint writer reuses REA's native Evidence authentication, file sync, atomic publication, overwrite refusal and staging cleanup leases. A published file has mode 0600. It is a restart checkpoint in an operator-owned location; this does not promise recovery from an uncheckpointed process exit, lost parent directory or host power failure. Publication and cleanup are separate facts, represented separately on errors and in runtime state.

Restore requires a fresh investigation and a private regular checkpoint owned by the serving Linux user. Native bundle authentication verifies content IDs and manifests; the checkpoint owner then requires the matching fixed binding, one matching scope record and complete original source closure. A failed restore changes no investigation state. Scope metadata and content hashes are not a cryptographic authorization signature; the selected path and fixed admission remain trusted operator inputs.

The scope record is excluded from the restored investigation. Parent and source Evidence retain their original IDs, raw decoded producer values, subject, authority, confidence, coverage, limitations and old connection provenance. Native process/debugger generations remain unknown. The configured workspace generation is a binding label, not a native target-generation attestation. Restore connects/discovers a fresh downstream connection but performs no debugger observation until an explicitly requested tool call.

A module observation interrupted during its final status check remains failed/unknown partial Evidence with its returned before and module replies. Session replacement and shutdown preserve that fact; a late reply cannot turn it into a verified snapshot or alter an already published checkpoint. Protocol-session replacement does not reconnect a sealed downstream owner. Previously retained references remain readable when the investigation still owns them; unavailable references fail truthfully.

## Complete-record resource recovery

Native retained resources in this scoped catalog describe `read_debugger_evidence`. An oversized resource refusal supplies `next.operation` with that advertised tool name and the exact identifier, zero offset and a page limit selected from the response budget. Missing-resource advice names the matching-checkpoint recovery rather than tools absent from this catalog. The ordinary native catalog retains its existing `inspect_analysis_view` recovery.

The page is JSON-escaped in text and also carried in structured content; recovery reserves envelope space and bounds page expansion. The public HTTP regression uses an explicit 4096-byte laboratory delivery budget, follows the supplied continuation to completion and reconstructs byte-identical original JSON. The normal runtime retains REA's default response budget. This qualifies server-side overflow recovery at the stated budget; the full S4.6 route must align its client and server receive bounds.

A page is not a complete record. Follow `next_offset` until null and concatenate text in order. The exact reader preserves its separate approval contract, canonical bounds, UTF-16 units and untrusted provenance. Retrieval and restore cause no debugger reads.

## Qualification

The source tests cover retained references and stale/foreign access, close during a held handshake, active handover/shutdown, late replies, final-status partial results, fresh-only restore, scope/generation/content/source-closure failures, private-file selection, checkpoint overwrite refusal, cancellation before and during publication cleanup, mixed cleanup failures, healthy-peer completion, detached state receipts and explicit retry. The client-side RPC whose reply is suppressed is explicitly canceled after the transition; this distinguishes unknown delivery from native handler drain and prevents the test from waiting for an unrelated SDK timeout.

The compiled boundary launches two independently owned Node processes against the actual SDK and authored plugin-shaped peer. The first observes and checkpoints; the second restores and reads the same original records. Their owners exit with closed state. Exactly GetDebugState, ListModules, GetDebugState reaches the downstream, all in the capture process. The selected broader regression also runs the existing compiled REA/Go approved-workspace client path, source adapter/admission tests and native HTTP/stdio controls.

Apply and build a fresh pinned archive:

```bash
python3 integrations/rea/apply.py /absolute/isolated/rea --profile debugger-lifecycle
```

Use Node 24.22.1, npm 11.21.3 and locked dependencies in that archive; run `npm run check:fast` and `npm run build:cached`. Run the focused source and compiled tests there:

```bash
npm run test:run -- src/application/DebuggerCheckpoint.test.ts src/main/DebuggerObservationRuntime.test.ts src/server/retainedEvidenceResource.test.ts tests/boundary/mcp/debuggerLifecycle.test.ts
```

Optional `PENTAGI_REA_LIFECYCLE_REPORT=/absolute/path/report.json` saves the compiled observation. The existing S4.4 tagged Go test binary is still required for `tests/boundary/mcp/debuggerSemantic.test.ts`; see its [reproduction instructions](mcp-rea-semantic.md#qualification-and-reproduction). Default Go regression: `go test -p 1 -race ./internal/reaqual ./pkg/mcp/...`.

The [fault runner](mcp-rea-lifecycle-mutation-runner.py) expects `.s45-work/rea`, pinned Node/npm/Go under `.s45-work/toolchains`, and the workspace Go cache prepared by those checks. It uses disposable hardlinked copies, atomically replaces mutated files, runs one fault at a time, enforces 60 seconds/1 GiB per process family and checks both source integrity and restored controls. The [manifest](mcp-rea-lifecycle-validation.json) records 226 REA tests, 103 default Go race tests/420 subtests, the tagged Go boundary and 21 selected behavioral faults.

S4.6 remains next. Ordinary PentAGI flow activation, live LLM-provider consumption, full operator/report/disclosure qualification, deployed packaging and real Windows/x64dbg build/native identity are separate gates. No real Windows endpoint was contacted.

The [Stage 4 audit](mcp-stage4-audit.md) found that the original restore privacy check preceded opening the selected path. Current qualification uses the additive `debugger-audit` profile, which also admits the actual opened descriptor and rejects permission, inode or symlink changes before reading. This earlier lifecycle receipt does not cover that additional race protection; see the [audit validation manifest](mcp-stage4-audit-validation.json).
