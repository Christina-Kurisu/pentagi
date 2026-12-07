# Stage 1 qualification and lifecycle record

Stage 1 covers the isolated Go MCP client, bounded catalog/schema admission and a synthetic loopback harness. Its completion does not activate MCP in PentAGI, register model tools, qualify a Windows endpoint or satisfy the full distributed workflow. M02 is the next implementation stage: production configuration, approval and exclusive workspace admission.

The [post-completion audit](mcp-stage1-audit.md) adds stricter wire/result/identity validation and records remaining risks. Its [validation addendum](mcp-stage1-audit-validation.json) owns the remediated source hashes. The S1.5 evidence and counts below describe the original qualification snapshot.

## Implementation and lifecycle contract

S1.5 adds complete synthetic workflows through initialize, paginated catalog review, one explicit fixture call and bounded session close. Failure workflows exercise loss after dispatch, caller cancellation/deadline, queued calls, late completion, endpoint loss, late initialization and concurrent close waiters. A new `late-completion` mock fault deliberately gives simulated native work a server-owned context, observes the HTTP cancellation, then completes only when the test releases it. The network write still uses the cancelled request context and must return cancellation without reporting a written result. `RequestCancelled` distinguishes this observed disconnect from the later cancelled delivery; it is a fault observation, not a claim that native work stopped.

The client changes address four lifecycle boundaries:

- Expired operations cannot send detached background POSTs. SDK cancellation notifications can retain context values while detaching deadlines, so every POST needs its original operation owner and must respect that owner's cancellation. Session DELETE retains a separate bounded cleanup context. Local cancellation does not claim that a remote cancellation notification was delivered or confirmed.
- A failed DELETE during SDK-owned initialization cleanup remains visible even when initialization returns no session pointer. Transport failure state is retained and `Close` reports `remote_close_unconfirmed` instead of silently replacing it with success.
- Close drains the operation slot and closes idle connections before session DELETE. This prevents HTTP/1 connection reuse from queuing DELETE behind a handler whose reply completed while remote cleanup remains pending. Session close still cannot settle, interrupt or authorize cleanup of a debugger/debuggee.
- Text content requires an explicit string `text` field. Missing/null/mistyped text is rejected before SDK normalization can turn it into an empty successful observation. Other content remains subject to SDK decoding and later destination/consumer policy; this stage does not qualify every media/resource consumer.

`Close(ctx)` owns one teardown. A cancelled waiter receives `cleanup_pending` while teardown continues; concurrent or later callers await that same attempt. A failed remote cleanup retains an unknown outcome. Repeating `Close` re-awaits/reports the attempt and never automatically replays DELETE. Resolving an unconfirmed remote session or native cleanup requires an explicit recovery owner in M02–M04. Normal tool-call cancellation closes local HTTP work; it cannot convert an unreceived late result into successful analysis.

An uncertain call retires the client, blocks dependent calls and catalog refresh on that client, and makes retained catalog history noncurrent. An explicit replacement is a new client and requires fresh initialize/discovery. The qualification test uses a different isolated mock endpoint and checks changed contract identity without resending the lost invocation. This is not automatic same-workspace recovery, durable journaling, exactly-once execution or authorization to reuse an unresolved real target.

## Workflow evidence

Tests remain with their source owners: [`client_test.go`](../pkg/mcp/client_test.go), [`http_test.go`](../pkg/mcp/http_test.go), [`catalog_test.go`](../pkg/mcp/catalog_test.go), [`schema_test.go`](../pkg/mcp/schema_test.go) and [`server_test.go`](../internal/mcptest/server_test.go). Shared client/harness helpers remain in their packages' `fixtures_test.go`.

| Workflow | Required result |
| --- | --- |
| JSON/SSE normal metadata, synthetic summary and tool error | Literal fixture identity/origin preserved; exactly one operation; known result/error classification; one session DELETE; settled mock cleanup |
| Disconnect, malformed JSON or missing content after dispatch | Unknown outcome, one started/produced operation, no dependent work or implicit replay, noncurrent catalog history |
| Deadline/cancellation followed by late completion | Caller remains unknown with nil result; server can still complete once; cancelled response is not written or accepted; no readiness revival |
| Close with active and queued calls | Active caller is unknown/cancelled; queued caller is not dispatched; new admission is sealed; one DELETE |
| Initialization failure plus failed internal DELETE | Initialize fails honestly and repeated close retains unconfirmed cleanup without replay |
| Session close while operation cleanup is pending | Session DELETE can finish while remote cleanup stays pending under its own owner |
| Endpoint loss and explicit replacement | Old client stays retired; cleanup uncertainty stays visible; replacement discovers fresh identity and performs no replay |
| Late initialization and concurrent close waiters | Late work cannot revive readiness; cancelled waiters do not release ownership; all live waiters share one bounded teardown |
| Synthetic downstream corpus | All nine input shapes preserve raw text/block ordering or reject malformed data; no target-control call is triggered |
| Detached SDK notification | An expired operation with a detached context makes zero outbound requests |

The downstream corpus is delivered through explicitly synthetic fixture endpoints under the qualified `2025-11-25` client transport. This tests content delivery only. The actual plugin's advertised older protocol, actual binary/runtime, both MCP hops, target identity, readiness, normalization and coverage are unqualified. In particular, normal `NO_TARGET` text is preserved as raw data without an automatic `LoadBinary` call; running/locked state is not converted to readiness; a partial module list is not labeled complete. These states still need the real REA observation adapter and workflow policy before their semantic use.

## Shared acceptance criteria audit

Acceptance IDs span multiple milestones. The table distinguishes the Stage 1 component evidence from the remaining integrated gates; it does not mark a full shared test passed because one library portion passed.

| ID | Stage 1 evidence | Work remaining |
| --- | --- | --- |
| T01 | Disabled-aware bounded configuration, invalid/missing credentials, no I/O on disabled load and sanitized library errors | M02 production env/Compose/installer/API wiring and credential/disclosure boundaries |
| T02 | Exact protocol/tools negotiation, bounded operations, late initialization, owned/concurrent close and retained cleanup failure | Actual REA/plugin transport/deployment qualification |
| T03 | Complete raw/SDK-checked pagination, total limits, cycle/duplicate rejection and atomic current/history snapshots | M02 production approval publication and flow/workspace scope |
| T04 | Explicit stable mappings, long/punctuation/server-alias/native-name collision tests and deterministic ordering | M03 actual provider/native registry registration and provider-specific restrictions |
| T05 | Explicit conservative non-strict DTO profile, independent intersection validation, unsupported dialect/ref/keyword rejection, no schema network resolution, optional output schema | Actual selected model adapters, broader schema support and strict/live provider conformance in M03/M04 |
| T11 | Synthetic metadata/summary attribution and raw downstream block preservation | Full REA Evidence/parent IDs, authority/confidence/profile/limitations/coverage and native delivery |
| T12 | Distinct RPC/HTTP/transport/tool/malformed text outcomes and raw partial-input preservation | Semantic normalization, disclosure and operator-visible disposition through executor/REA |
| T13 | Client/mock dispatch counters prove one execution and no client replay after loss/timeout | Scripted-agent argument-fixer/retry-loop proof in M03 |
| T14 | Predispatch rejection, queued/active cancellation, late completion/initialize, owned waits and unknown cleanup retained | Flow/journal/native cleanup recovery and actual endpoint cancellation/ownership in M02–M04 |
| X01–X06 | Source/corpus inputs and synthetic protocol/result/failure cases recorded | All real endpoint gates remain open; no Windows process/plugin/VM, target observation, assisted report or Docker-live regression was run |

M01's exit applies to its owned client/harness portions of the shared IDs above. Production policy, model adapters, full Evidence semantics and real endpoint gates retain their original owners. All discovered tools remain inert; read-only hints and successful RPC replies do not grant permissions or establish native readiness. Ordinary PentAGI application startup still imports neither the client library nor the mock helper.

## Reproduction and evidence

Use the repository's Go 1.26.5 toolchain with permission to bind isolated loopback ports:

```bash
go test -race -count=1 ./pkg/mcp ./internal/mcptest ./pkg/server/auth
go vet ./pkg/mcp ./internal/mcptest
go build -trimpath -o /tmp/pentagi-stage1-check ./cmd/pentagi
```

The [Stage 1 validation manifest](mcp-stage1-validation.json) records exact source/dependency/corpus/notice hashes, selected mutation faults, raw test report pointers, passed commands and unexecuted tiers. Earlier milestone reports remain historical evidence with their original hashes; this manifest owns the original S1.5 implementation hashes. The synthetic [fixture manifest](../internal/mcptest/testdata/manifest.json) retains independent expected bytes/digests and immutable plugin source-format blob references. The reported mock identity is a fixed fixture label; implementation hashes distinguish the qualified harness revision.

Original S1.5 validation on 2026-12-07 passed with 45 MCP tests/169 subtests and 17 harness tests/37 subtests under the race detector: 62 tests and 206 subtests in total. Authentication race regressions, affected-package vet, gofmt and the application build passed. The selected late-result/detached-context/close group passed five repeated race runs. Seventeen selected lifecycle mutations produced failing tests in a throwaway tree; baseline/restored controls passed with source hashes unchanged. Each mutation ran sequentially under a 60-second / 1 GiB process-family bound. This is targeted behavior evidence, not an exhaustive mutation score. The raw final report is [`mcp-stage1-race.jsonl`](mcp-stage1-race.jsonl).

The qualification is limited to local mocked library behavior. Live databases/Docker, frontend, actual model providers, REA standalone regression and real Windows/kernel/Hyper-V/bounty workflows were not exercised. Credential file access assumes operator-controlled regular files; network deadlines do not bound a stalled host filesystem. No deployment, installation, UI control, generated API, migration or REA source change is part of Stage 1.

Subsequent implementation: [S2.1 contract approval](mcp-policy.md) extends the shared client call entry. Its [validation manifest](mcp-policy-validation.json) qualifies that client/policy revision and reruns the Stage 1 component regressions. This record and its audit addendum remain historical Stage 1 snapshots.

The [S2.4 recovery manifest](mcp-recovery-validation.json) and [race report](mcp-recovery-race.jsonl) qualify the current client/binding/journal/recovery/mock snapshot, including earlier component regressions and SIGKILL during in-flight synthetic native work. The [recovery contract](mcp-recovery.md) limits this to the Linux host-local profile; no real native cleanup verifier or endpoint compatibility is inferred.

S2.5 [deployment admission](mcp-deployment.md) now wires default-disabled startup, mounted operator configuration, explicit fresh-state provisioning and installer controls without connecting or exposing agent tools. The [deployment manifest](mcp-deployment-validation.json) qualifies the current source; this milestone record retains its historical scope. M02 is complete for applicable local/mock admission; Stage 3 / M03 and real endpoint/native verification remain pending.
