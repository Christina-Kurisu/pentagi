# Architecture-preserving code organization

The optimization scope is the canonical file-analysis module in `urca/internal/fileanalysis`. PentAGI retains reasoning and flow authorization, agentgateway retains routing, the Research Domain Server retains canonical state and evidence, and the explicitly bound remote provider retains local analysis execution. Public tool schemas, immutable intent encoding, stored records, provider ownership and deployment boundaries remain unchanged.

1. Audit and baseline: preserve the qualified R4 source revisions, inventory responsibilities and measure repeated request validation with allocation benchmarks.
2. Separate responsibilities: retain one domain package and its existing `Service` facade, with lifecycle and recovery in `service.go`, immutable request encoding in `intent.go`, admission and deduplication in `submission.go`, dispatch and atomic retention in `execution.go`, and authorized reads in `query.go`. Move tests with their owning units and prove that moved declarations are unchanged.
3. Optimize fixed contracts: compile embedded JSON schemas once, retain private immutable definitions and return independent schema and identity values to callers. Keep per-request validation and the same numeric decoding semantics. Compile fixed configuration path patterns once.
4. Verify: run race tests, complete domain regression checks, representative package builds, before/after allocation benchmarks and disposable-copy mutations. Verify preserved R4 evidence through an explicit archived-source overlay; keep the previously released package immutable.

The audit found repeated decoding of the complete embedded profile, schema construction and schema resolution on every submission, lookup and evidence read. This is avoidable request overhead, especially for delivery polling. It also found unrelated lifecycle, submission, execution and query responsibilities in the same source file. The refactor uses files within the established package; additional services, registries, provider discovery and execution workers are outside this change.

All four steps are complete. The qualified source snapshots and initial identities are in [entry inputs](integrations/urca/evidence/refactor/entry-inputs.json). The predecessor test file `service_test.go` now retains lifecycle recovery coverage; its submission cases are in `submission_test.go`. The normalization cases from `contract_test.go` are in `intent_test.go`. Historical stage manifests continue to identify the archived original test files.

| Module | Responsibility |
| --- | --- |
| `contract.go` | Embedded definitions, private compiled schemas, independent advertised schema values, capability identity and configuration validation |
| `service.go` | Service dependencies, sealed binding, restart recovery, shutdown and owner/context authorization |
| `intent.go` | Strict input normalization and deterministic immutable intent bytes |
| `submission.go` | Durable admission, deduplication, conflict/resource checks and dispatch admission |
| `execution.go` | Pre-dispatch fence, bounded provider invocation and atomic outcome/evidence retention |
| `query.go` | Authorized operation lookup, bounded result projection and digest-bound evidence paging |
| `rea.go`, `mcp.go`, `history.go` | Existing remote adapter, authenticated MCP interface and offline history facade |

The public `Service`, `FileProvider`, tool schemas, capability identity and SQLite record formats are unchanged. The module retains one serialized provider resource, bounded history and the same uncertain-execution/quarantine rules. The three embedded tool schemas are compiled once per process; there is no dynamically growing schema cache. Schema advertisements remain independent mutable copies, while compiled validation state remains private. Invalid embedded schemas fail during initialization.

The declaration checker confirms that all ten production declarations from the original service file are identical after the move, excluding imports and comments. All 16 tested domain packages passed `go test -race -count=1 ./...`, and the existing host package passed `go test -race -count=1 ./pkg/urca`. Production builds of `urcafile`, `urcad` and `urcaextend` passed. Nine disposable-copy faults were detected, including a one-token declaration change; a comment-only control passed. The new concurrent lookup test exercises valid and rejected requests through `Service.Get` after mutation of a returned schema.

| Microbenchmark, median of three runs | Before | After | Change |
| --- | --- | --- | --- |
| Operation lookup validation | 1,463,399 ns/op | 17,324 ns/op | About 84 times faster |
| Lookup validation allocations | 941,649 B/op; 14,451 allocations | 5,853 B/op; 160 allocations | About 99.4% fewer allocated bytes |
| Immutable request normalization | 1,752,717 ns/op | 96,405 ns/op | About 18 times faster |
| Normalization allocations | 992,934 B/op; 16,579 allocations | 34,278 B/op; 910 allocations | About 96.5% fewer allocated bytes |

These measurements cover in-process request work on the local Linux host. They do not measure VM analysis, network latency or end-to-end throughput. Raw [before](integrations/urca/evidence/refactor/benchmark-before.log) and [after](integrations/urca/evidence/refactor/benchmark-after.log) results are retained. The provider concurrency and capacity limits were deliberately preserved.

Run `python3 integrations/urca/refactor/check.py` for saved successor verification. [The validation manifest](URCA_CODE_ORGANIZATION_VALIDATION.json) pins current source, unchanged architecture/contracts and regression evidence. The checker validates the preserved R4 package and predecessor chain using explicit archived source overrides; it does not describe the refactored source as the original live-qualified build. No live VM analysis, model inference, deployment or shutdown was performed in this refactor. The existing R4 release remains immutable; rebuilt binaries are validation artifacts under `/tmp/urca-refactor-bin`.
