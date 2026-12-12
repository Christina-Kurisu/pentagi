# REA debugger semantic contracts and original Evidence

S4.4 qualifies an explicitly composed local debugger catalog on REA `7.0.0`, based on revision `e77c419922491173d9566151d8a949d2f3a12a97`. The [source profile](../internal/reaqual/testdata/semantic-profile.json), [validation manifest](mcp-rea-semantic-validation.json), [compiled observations](mcp-rea-semantic-observation.json) and [Go workspace-client observations](mcp-rea-semantic-go-observation.json) record its scope. Stage 4 remains in progress.

The analyst already has an operator-prepared debugger and a fixed expected PID. The two observation tools answer its reported state and module inventory without starting, attaching, resuming, stepping, changing breakpoints or forwarding arbitrary plugin commands. Native process/debugger generations, loaded-artifact identity and complete module coverage remain unverified. The downstream is the [S4.3 authored plugin-shaped mock](mcp-rea-x64dbg.md), using the real pinned SDK and connection owner.

## Source ownership

| Owner | Responsibility |
| --- | --- |
| `src/contracts/debuggerObservationContracts.ts` | Exact named contracts, canonical validators, effects and untrusted-content declarations |
| `src/application/DebuggerObservationService.ts` | Local capture labels, original native Evidence, contributing sources, retained failures and exact JSON paging through the existing `EvidenceLedger` |
| `src/server/serviceToolBindings.ts` | Named status, module and retained-reader service bindings |
| `src/server/contractToolBindings.ts` | The existing registration/handler loop accepts an explicit trusted local registry, retaining canonical admission, logging and delivery; duplicate names and unbound handlers refuse |
| `src/server/createDebuggerObservationServer.ts` | Explicit factory around `EvidenceMcpServerCore`, native retained resources and the local registry; caller owns connection and cleanup |
| `DebuggerObservationPort` and the S4.3 x64dbg provider | Existing typed observations, source normalization, cancellation and downstream connection ownership |
| `backend/internal/reaqual/semantic_linux.go` | Controlled lab qualification through the unchanged production Go workspace/catalog/approval client |

The [semantic patch](../../integrations/rea/semantic-v1.patch) extends the two existing binding owners. The [overlay](../../integrations/rea/semantic-overlay/) adds the contracts, application service, factory and owning tests. The [apply tool](../../integrations/rea/apply.py) selects `--profile debugger-semantic` on a fresh isolated pinned archive. S4.1–S4.3 profiles retain their independent source commitments. The sibling REA checkout is unchanged.

The local factory is an explicit embedding seam. Standard CLI composition, the standalone catalog, BinarySession, optional-provider factories, ordinary PentAGI flows and deployment configuration acquire no new debugger activation. The host's trusted caller connects the port, supplies provider identity, serves the factory behind S4.2 fixed-owner admission, drains the listener and closes its owned connection. S4.5 qualifies the remaining lifecycle stages; S4.6 qualifies the complete owned runtime and investigation/report path.

## Catalog and input contracts

| Tool | Input | Result and effects |
| --- | --- | --- |
| `observe_debugger_status` | Exact empty object | Original observed Evidence containing readiness, labels, original plugin reply, connection provenance and explicit unknown identity |
| `observe_debugger_modules` | Exact empty object | Original derived parent Evidence with before/inventory/after source links when those observations exist; blocked observations retain their available source |
| `read_debugger_evidence` | `evidence_id`, `offset`, `limit` | Exact retained JSON text page, next offset or null, and explicit `utf16-code-units`; no debugger contact |

The observation schemas accept no PID, endpoint, credential, command, downstream tool name or detail/summary argument. The trusted port constructor fixes the selected endpoint and expected PID. Plugin event draining is declared through `mayDiscardData: true` and `idempotent: false`; observation annotations therefore do not invite automatic retries. All three result paths carry native untrusted-content provenance, including failures and retained text pages.

The reader accepts an Evidence identifier of 1–128 characters, a nonnegative safe-integer offset and an integer limit from 1 to 16384. Canonical Zod refinements enforce those bounds. Its portable advertisement uses string/number fields and describes the refinements; it does not declare JSON Schema minimum/maximum or length keywords that PentAGI's current profile refuses. Invalid bounds still fail canonical input admission before the application reader. PentAGI's `PortableObjectV1` projector, catalog fingerprinting, authorization and workspace checks are unchanged. This establishes compatibility with that conservative profile, not live LLM-provider conformance or a strict-output profile.

## Evidence semantics

Evidence records use the existing native format 2 constructor, semantic digest, immutable ledger and delivery owner. They preserve raw decoded producer replies after the downstream owner's explicit credential redaction. The new service performs no name-based secret inference. The fixed upstream owner token and separate downstream token do not appear in retained observations.

A random local capture label distinguishes repeated observations with identical returned content. It is not a native process identity, debugger generation, verified timestamp or atomic-snapshot proof. Subjects remain `unknown`; authority is `external-service`. A status record is `observed`. The bracketed module parent is `derived`, and its ordered `evidence_links` resolve to original before, inventory and after records. Each source preserves its phase, raw reply, connection provenance, identity limitations and source limitations. Blocked reads retain their available before record and dispatch no module request.

Normal module completeness remains `unknown`; malformed neighboring rows retain valid rows with `partial` coverage. This inventory coverage lives in `normalized_result.observation.data.inventory.data.coverage`. The native `relationship_coverage` field describes a different relationship contract and remains null. A changing state/PID/address/module/stack-pointer bracket preserves `changed`; matching labels retain `observed_unverified`.

Typed failures remain tool errors. Their available diagnostics become retained native partial Evidence with `failed_or_unknown`, rather than a successful snapshot. A failed final state read preserves the original before and module replies in that record's diagnostics. The service does not invent normalized child observations that the port did not return. Native delivery publishes a retained reference only after ledger recording succeeds.

Each complete retained record is accessible through `read_debugger_evidence`, without another downstream read. Concatenate `text` in offset order and follow `next_offset` until it is null. A page, a parent identifier or a summary is not the complete record. Offsets count UTF-16 code units, including possible page boundaries within a surrogate pair; concatenation reconstructs the original JSON text. Missing identifiers and offsets past the record refuse. Native `rea://evidence/{evidence_id}` resources are also qualified for records that fit one response. The paging tool is the full-record route for larger records; oversized native-resource recovery remains a later qualification item.

The observation contracts expose complete Evidence and no summary-selection argument. The parent and its sources are retained independently. The local factory supplies a continuation naming the registered exact reader for Evidence delivery overflow. Retention remains in memory for this factory owner's lifetime; restart checkpoint/export/restore and stale-reference continuity are S4.5 work.

## Qualification and reproduction

The source tests exercise actual SDK calls against the authored peer, known status/module answers, blocked/partial/changed cases, retained finalization failure, repeated capture identity, Unicode paging, strict input admission, canonical paging bounds, duplicate/unbound registries, native resources and untrusted provenance. The compiled test imports `#dist` runtime owners and serves fixed-owner HTTP admission before running a race-enabled Go qualification binary.

The Go probe adopts explicit synthetic lab approvals for exact discovered contract fingerprints. It checks local denials for unapproved status/modules/reader, a foreign flow or role and stale policy/workspace generations. It then dispatches each individually approved model tool name and reads the original module record. The compiled peer observes exactly the expected native read sequence; rejected calls and Evidence retrieval add no debugger reads. This is production workspace-client routing, not an agent-selection evaluation or the full S4.6 runtime/operator workflow.

Apply the profile to a fresh absolute archive of the pinned REA revision without `.git`:

```bash
python3 integrations/rea/apply.py /absolute/isolated/rea --profile debugger-semantic
```

In that archive, use the pinned Node `24.22.1`, npm `11.21.3` and locked dependencies, then run `npm run check:fast` and `npm run build:cached`. In PentAGI `backend/`, compile the tagged race-enabled qualification binary:

```bash
go test -p 1 -race -tags rea -c -o /absolute/scratch/semantic.test ./internal/reaqual
```

Select that binary for the REA compiled test:

```bash
PENTAGI_REA_SEMANTIC_GO_TEST=/absolute/scratch/semantic.test npm run test:run -- src/application/DebuggerObservationService.test.ts src/server/createDebuggerObservationServer.test.ts src/server/contractToolBindings.test.ts tests/boundary/mcp/debuggerSemantic.test.ts
```

The compiled test creates private synthetic owner configuration and independent upstream/downstream credentials in a temporary directory. Optional `PENTAGI_REA_SEMANTIC_REPORT` and `PENTAGI_REA_SEMANTIC_GO_REPORT` paths save native observations. The tagged Go test requires the live endpoint/token variables supplied by that harness; do not run the entire `rea` test tier with missing endpoint inputs. Default regression command: `go test -p 1 -race ./internal/reaqual ./pkg/mcp/...`.

The [mutation runner](mcp-rea-semantic-mutation-runner.py) expects a prepared `.s44-work/rea` runtime and `.s44-work/semantic.test` binary. It copies source/runtime into disposable trees, atomically replaces every mutated file, caps each process family at 60 seconds/1 GiB, runs faults sequentially and checks source hashes plus restored controls. The validation manifest records the actual proof and artifacts.

## Remaining gates

S4.5 owns connection handover/drain, cancellation during finalization, late results, failed-close retry and retained Evidence checkpoint/export/restore. S4.6 owns the full PentAGI runtime, performer, disclosure, operator visibility and report route through the real REA host plus authored downstream mock, with native Docker-tool regressions. Stage 5 owns real Windows, the pinned duty1g plugin/debugger build, a prepared benign executable and native identity/readiness evidence. No real Windows endpoint or debugger was contacted here.
