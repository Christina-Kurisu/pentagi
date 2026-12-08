# Deterministic MCP mock harness

Stage 1 S1.3 provides [`internal/mcptest`](../internal/mcptest/) for integration tests. It serves a small MCP Streamable HTTP subset that interoperates with the pinned official Go SDK through PentAGI's client. The default endpoint identifies itself as `pentagi-mcp-mock` version `1.0.0`, with protocol `2025-11-25`. It is a controlled synthetic endpoint, not a deployed REA server, a Windows debugger, or a replacement for either. There is no executable, production startup hook, external listener option or native tool invocation.

## Source ownership

| Source | Responsibility |
| --- | --- |
| [`server.go`](../internal/mcptest/server.go) | Loopback listener, authenticated RPC framing, session checks, scenario routing, operation lifecycle and teardown |
| [`gate.go`](../internal/mcptest/gate.go) | Explicit phase entry/release and cancellation-aware waits |
| [`corpus.go`](../internal/mcptest/corpus.go) | Embedded corpus, bounded manifest/file reads, recorded size/hash validation and immutable caller copies |
| [`testdata/manifest.json`](../internal/mcptest/testdata/manifest.json) | Independent fixture identity, expected bytes/digests, origin, tool approval examples and scenario expectations |
| `server_test.go`, `gate_test.go`, `corpus_test.go` | Public-boundary tests for their source owners |
| `fixtures_test.go` | Shared test client, endpoint, filesystem-copy and bounded-wait helpers |

## Fixture identity and provenance

The benign artifact is a 61-byte text file, `artifact.txt`, with fixture ID `synthetic-x64-001` and SHA-256 `7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6`. It is not an executable. The fixed `mock-instance-001` and `mock-workspace-001` labels describe synthetic test identity; they are not authenticated REA workspace or native process identities. Known-answer tests assert literal bytes, digest and metadata rather than deriving their expectations from the response generator.

The manifest records 19 fixture entries. `DefaultCorpus()` loads the embedded files; `LoadCorpus(fs.FS)` validates a supplied test filesystem. Loading rejects unsupported manifest identity/version, unknown fields, invalid paths, duplicate IDs/paths, missing required files, unsupported kinds, byte-count mismatches and SHA-256 mismatches. Manifest reads are capped at 256 KiB, individual files at 1 MiB and entries at 32. `Manifest()` and `Read(id)` return copies. Changing fixture bytes requires an intentional manifest update and review of the literal known-answer tests; updating a digest does not automatically change those expectations.

Northbound fixtures live under `testdata/northbound/`. Metadata and summary replies declare their mock origin and synthetic status. The summary is a separate labeled derivative and does not overwrite the metadata original. These are synthetic MCP results, not an implementation or qualification of REA's Evidence schema.

Downstream fixtures live under `testdata/x64dbg/` and are available through the corpus API only. `Options.Result` refuses downstream fixture IDs. Their format was checked against immutable source blobs in `duty1g/x64dbg-mcp-server`: `src/core/mcp_server.zig` blob `75ff6d55ea38d6e89c0cfff35de3629df91d26b5` and `src/mcp/tools.zig` blob `5f10c0399e5dc7f9d23d4fe1f6130dfb1b25f28d`. These are authored synthetic examples with invented PIDs, addresses and module paths, not captured debugger traffic or a selected plugin binary. They cover paused/running/locked/no-target status, module text with appended event/state blocks, an unmarked partial inventory, a plugin-reported error, malformed JSON and malformed content. Expectations retain unknown identity/coverage, operator ownership and untrusted hints. No parser, REA adapter or automatic response to those hints is implemented here.

## Endpoint and scenario contract

`Start(Options)` creates an owned HTTP server at an ephemeral `127.0.0.1` port and `/mcp`. A nonempty printable ASCII synthetic token is required; it is checked before every route, including GET, DELETE and OPTIONS. The mock accepts POST and session DELETE, refuses GET/legacy SSE, requires the fixed session ID after initialize and rejects session replacement while active. These checks support local denial tests; they do not implement M02's principal/tenant/flow authorization or durable workspace admission.

| Option | Default | Alternatives |
| --- | --- | --- |
| `Framing` | `json` | `sse`; finite reply frames with known lengths |
| `Catalog` | `single` | `paged`, `cycle`, `duplicate`, `invalid-schema` |
| `Result` | `metadata` | `summary`, `tool-error` |
| `Fault` | `none` | `rpc-error`, `malformed-json`, `missing-content`, `disconnect`, `late-completion` |
| `Protocol` | `2025-11-25` | `2024-11-05` for a deliberately incompatible peer |
| `WithoutTools` | `false` | Omit tools capability and refuse calls |
| `BeforeStart`, `BeforeResult`, `BeforeWrite`, `BeforeCleanup` | nil, proceed immediately | A `NewGate()` instance pauses that phase |

The normal catalog advertises `fixture_metadata`, `unapproved_read` and `unapproved_command`. Only `fixture_metadata` with exactly `{"fixture_id":"synthetic-x64-001"}` can start synthetic work. The other names have no operation implementation, even when read-only hints are present. Raw plugin names cannot dispatch. This fixed harness allowlist is not production approval policy.

Paging requires explicit cursor requests; invalid cursors return an RPC error. Faulty catalog scenarios intentionally contain duplicates, cycles or an invalid schema. Serving those inputs does not validate them. S1.4's [catalog implementation](mcp-catalog.md) consumes these scenarios to qualify complete bounded discovery and wire/SDK inventory comparison; production approval remains separate. The harness does not publish a model-visible approved catalog.

Requests have a 16 KiB body limit, a 16 KiB HTTP header setting and finite header/read/write deadlines. At most the first 512 received requests are admitted to route processing. Admitted calls have a 10-second operation deadline; simulated cleanup has a separate 5-second deadline. A retained event history is capped at 4,096 entries; `DroppedEvents` records overflow. Request counts include rejected traffic. These bounds apply to the test server and are distinct from the configured client budgets.

## Gates, counters and cleanup

Create gates with `NewGate()`. `WaitEntered(ctx)` observes entry; `Release()` is idempotent. Tests use explicit entry/release signals rather than timing sleeps. Operation gates honor request cancellation by default. The explicit `late-completion` fault starts one simulated operation under the server lifetime, waits for request cancellation, then uses the result gate to model late work. Its HTTP write still respects the cancelled request context; it cannot report a written result. Cleanup uses a server-owned context, so cancellation of a call does not falsely settle cleanup; releasing `BeforeCleanup` completes it, while server close or its cleanup deadline records interruption.

`Snapshot()` returns copied counters and ordered events. `Wait(ctx, predicate)` waits for a copied state without polling. Predicates must return promptly. Events contain only local sequence/request numbers and fixed phase labels; token values, arguments, remote text and raw RPC request IDs are not recorded.

| Counter | Meaning |
| --- | --- |
| `Received`, `Rejected` | HTTP request observed; request denied before an operation starts |
| `Started` | Admitted synthetic operation crossed the start gate |
| `Produced` | The synthetic result was produced, even if a later fault prevents delivery |
| `Written` | The full response write/flush returned successfully; not proof of client receipt or semantic success |
| `Cancelled` | The operation observed cancellation; it can coexist with a produced result |
| `CancellationNotifications` | Explicit MCP cancellation notification received; distinct from a socket/request-context cancellation |
| `RequestCancelled` | The late-completion fault observed HTTP cancellation while simulated native work still retained its own owner |
| `CleanupStarted`, `CleanupSettled`, `CleanupInterrupted` | Cleanup entered, completed, or stopped without completion |
| `SessionDeletes` | A valid session DELETE was handled; not debugger/debuggee cleanup |

Every admitted call owns cleanup, including a call cancelled before its operation starts. Replies have explicit lengths and are flushed so result delivery can be observed while cleanup remains pending. `Close(ctx)` seals admission, cancels owned operations and cleanup, closes the listener and waits for serving/handler goroutines. A cancelled close wait leaves teardown owned by that server; repeated `Close` waits for the same work. Interrupted cleanup is reported explicitly and never counted as settled cleanup. This closes synthetic resources only.

## Validation and remaining work

Run from `backend/` with Go 1.26.5 and permission to bind loopback ports:

```bash
go test -race -count=1 ./internal/mcptest ./pkg/mcp
go vet ./internal/mcptest ./pkg/mcp
go build ./internal/mcptest
```

S1.3's harness tests pass with 16 top-level tests and 37 subtests. The existing S1.1/S1.2 client suite also passes. Twenty-six selected mutations were detected in a throwaway copy with passing baseline/restored controls and unchanged repository source; each ran sequentially with a 60-second / 1 GiB process-family cap. This is targeted fault evidence, not an exhaustive mutation score. Fixture mutations update the throwaway manifest too, demonstrating that independent known-answer checks still fail. Commands, mutations and hashes are in [structured validation evidence](mcp-mock-validation.json); the [raw race report](mcp-mock-race.jsonl) is retained alongside it.

Stage 1 client/catalog/mock qualification is complete through S1.5; see the [final lifecycle/shared-criteria audit](mcp-stage1-qualification.md). Production integration and real workflow acceptance remain pending. The mock is not connected to application startup or agents. Actual REA/x64dbg negotiation, Windows execution, native identity, Evidence normalization, real deployment and X01–X06 remain unqualified. Later adapter tests can consume the downstream corpus without forwarding its content as northbound Evidence.

S1.5 extends the harness with a cancellation-aware late-completion fault and a public HTTP-handler test proving that cancelled writes return without emitting a response even when simulated native work finishes. The reported `1.0.0` identity remains a fixed synthetic fixture label; the final Stage 1 source/corpus hashes identify the qualified implementation revision. S1.3 validation counts and hashes above are historical evidence.

## S2.3 authenticated workspace profile

`Options.Access` opts into the synthetic `fixed-owner-v1` profile defined in [access.go](../internal/mcptest/access.go) and the [binding contract](mcp-binding.md). The main token maps to one fixed tenant/user/flow, while up to 16 copied alternate credentials identify other principals denied that workspace. Every route checks credential ownership and six exact scope headers before MCP session or operation handling. Authorized responses acknowledge the fixed profile/scope; protocol session IDs are distinct, and stale session DELETE cannot clear a replacement. Nil Access preserves the original unbound fixture profile. This is a declared test extension and not actual REA/x64dbg support. The [S2.3 manifest](mcp-binding-validation.json) records changed harness/client hashes and regressions; older evidence remains historical.

The [S2.4 recovery manifest](mcp-recovery-validation.json) and [race report](mcp-recovery-race.jsonl) qualify the current client/binding/journal/recovery/mock snapshot, including earlier component regressions and SIGKILL during in-flight synthetic native work. The [recovery contract](mcp-recovery.md) limits this to the Linux host-local profile; no real native cleanup verifier or endpoint compatibility is inferred.

S2.5 [deployment admission](mcp-deployment.md) now wires default-disabled startup, mounted operator configuration, explicit fresh-state provisioning and installer controls without connecting or exposing agent tools. The [deployment manifest](mcp-deployment-validation.json) qualifies the current source; this milestone record retains its historical scope. M02 is complete for applicable local/mock admission; Stage 3 / M03 and real endpoint/native verification remain pending.

S3.3 adds the `disclosure` northbound result fixture with independent synthetic result/meta sentinels, original/parent Evidence labels, partial output, producer omissions and an exact 64-bit number. It is included in the hashed corpus manifest and selectable only as another response of the same synthetic `fixture_metadata` operation. This does not add a native operation or debugger. Read the [disclosure contract](mcp-disclosure.md) and [validation evidence](mcp-disclosure-validation.json).
