# S4.1 pinned REA runtime qualification baseline

S4.1 is complete for the Linux qualification harness and the pinned real REA built-in observation below. Stage 4 remains in progress. This milestone establishes the actual host contract before S4.2 admission and S4.3 x64dbg connection work. It does not enable REA in ordinary PentAGI flows or qualify a debugger, Windows, kernel, Hyper-V, live provider or deployment.

The [six Stage 4 milestones](../../IMPLEMENTATION_PLAN.md#stage-4-smaller-milestones) own delivery order. The [validation manifest](mcp-rea-baseline-validation.json), [original observation report](mcp-rea-baseline-observation.json) and [fault proofs](mcp-rea-baseline-mutations.json) own this snapshot. The sibling REA checkout remains unchanged; its existing standalone listener is measured as supplied, not treated as an integrated deployment.

## Pinned inputs and implementation

| Input | Qualified value |
| --- | --- |
| REA source revision | `e77c419922491173d9566151d8a949d2f3a12a97` |
| REA package | `rea-agents` 7.0.0 |
| Node / package manager | 24.22.1 / npm 11.21.3 |
| REA TypeScript MCP server/client SDKs | 2.4.0 / 2.4.0 |
| PentAGI Go / MCP SDK | 1.26.5 / v1.9.0 |
| Negotiated protocol | `2025-11-25` |
| Requested tool families | `session,artifact` |
| Listener | `127.0.0.1`, ephemeral port, `/mcp`, HTTP |
| Fixture | 61-byte text file, SHA256 `7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6` |

[`internal/reaqual`](../internal/reaqual/) is an opt-in qualification package, with no controller, executor or installer wiring. [`profile.json`](../internal/reaqual/testdata/profile.json) commits anchor build inputs and the complete `bridge`, `native`, `scripts` and `src` trees: 6,485 regular files / 61,271,052 bytes. The tree commitment sorts entries encoded as relative path, NUL, decimal byte count, NUL, lowercase file SHA256, newline, then hashes their concatenation. Missing, extra, changed or nonregular inputs refuse before executing Node. The selected root must be absolute. The runner checks the exact Node version and server initialization identity.

These are checks of an explicitly selected, operator-controlled isolated build. They do not attest arbitrary `node_modules`, compiled artifacts, native installations or concurrent filesystem changes. Reproduce from the pinned archive and locked clean install below; do not supply an unrelated build with copied source files. A future deployment needs its own build/package provenance gate.

The Linux host owner launches the documented `scripts/rea.mjs mcp --http --host 127.0.0.1 --port 0` entry. Its environment contains only a fixed executable search path, temporary HOME, requested tool families, disabled output-schema profile, a deliberately unavailable Hopper launcher and `NO_COLOR`. Ambient credentials and Node options are not inherited. No setup, target execution or debugger command is invoked. The ready URL must be literal loopback HTTP at `/mcp`. Startup and shutdown are bounded; the owner retains the unreaped leader with Linux `waitid(WNOWAIT)` until it has signaled the owned process group, then reaps it. This is local child cleanup, not proof of cancellation inside a native debugger.

The probe uses the existing official Go SDK to preserve actual catalog and tool responses, and separately exercises the unchanged PentAGI production client. It calls exactly `binary_session({})` and `inspect_artifact({path: <temporary directory>, detail: "complete"})`. That directory contains only the pinned text fixture; HOME is outside it. Complete tool pagination, duplicate names and bounded catalog/results are checked. Text and structured observation representations must agree. The known answer checks the original producer's operation, confidence, authority, provider, provenance, complete coverage, two graph nodes/two occurrences, exact leaf hash/size/format and its matching nonexecutable verified occurrence.

## Observed contracts and blockers

| Boundary | Actual observation | Next gate |
| --- | --- | --- |
| Initialization | REA 7.0.0 negotiates `2025-11-25`; the production client connects | Preserve exact identity during integrated admission |
| Catalog | 57 tools advertised; 56 input schemas fail PentAGI `portable-object-v1`; catalog refresh refuses `unsupported_schema` | S4.4 narrow compatible semantic schemas; do not weaken the existing profile |
| Built-in inspection | Original observed `inspect_artifact` Evidence from `rea-artifact-graph`, authority `shipped-artifact`, complete fixture inventory | S4.4 preserves producer identity and maps x64dbg observation truthfully |
| Provenance | `_meta.provenance.source=analysis_target`, `untrusted_content=true`; text agrees with structured content | Preserve this boundary through disclosure, export and reports |
| Integrated authentication | Anonymous initialization succeeds with HTTP 200 and valid server identity | S4.2 must reject unapproved principals before initialization and all other listener access |
| Workspace binding | A synthetic wrong bearer and foreign fixed-owner headers also initialize successfully | S4.2 must enforce the independently approved immutable owner; caller headers confer no authority |
| Retention | This runner captures literal original Evidence; restart/reference restoration is unqualified | S4.5 must qualify retained reference resolution or keep it unavailable |
| Cleanup / activation | Owned child is reaped; application activation remains disabled; native readiness remains unverified | S4.6 and Stage 5 own broader lifecycle/downstream readiness |

The anonymous and foreign-scope probes inspect the existing standalone listener. They identify missing integrated-mode requirements; they are not evidence of an upstream authentication bypass in a mode that promises integrated authentication. The report retains the complete SDK-decoded producer result, including its Evidence IDs and temporary paths, serialized without semantic transformation; it is not a capture of the original HTTP response bytes. The paths describe that completed test session and are not durable references. No ID is rewritten, native attestation inferred or cached result presented as a current observation.

## Reproduction

Use a separate trusted absolute directory for the archived REA source. These commands require the pinned Node/npm toolchains on PATH and the existing sibling source revision. They do not modify the sibling checkout. `npm ci` runs the repository's locked installation hooks in this isolated copy; inspect the pinned source before using it in a different environment.

```bash
REA_SOURCE=/absolute/path/to/rea
REA_BUILD=/absolute/path/to/isolated-rea-build
mkdir "$REA_BUILD"
git -C "$REA_SOURCE" archive e77c419922491173d9566151d8a949d2f3a12a97 | tar -x -C "$REA_BUILD"
cd "$REA_BUILD"
node --version
npm --version
HUSKY=0 npm ci
HUSKY=0 TURBO_TELEMETRY_DISABLED=1 npm run build:cached
```

From PentAGI's `backend/`, with Go 1.26.5 and the same pinned Node executable:

```bash
PENTAGI_REA_NODE=/absolute/path/to/node \
PENTAGI_REA_RUNTIME_ROOT=/absolute/path/to/isolated-rea-build \
PENTAGI_REA_REPORT=/absolute/path/to/report.json \
go test -race -tags rea -json ./internal/reaqual ./pkg/mcp/... -count=1 -timeout=120s
```

The `rea` tier is Linux-only and requires both path variables; missing prerequisites fail explicitly. A default `go test ./internal/reaqual` exercises profile refusal and synthetic lifecycle checks without starting REA. The live test deliberately expects the pinned blockers; changing the upstream contract requires reviewing and repinning evidence, not silently accepting a new baseline. The optional report output contains original untrusted data and is written with private creation permissions; select a private new output destination.

## Validation scope

The affected race suites, default harness tier, vet and server/installer builds are recorded in the manifest. Fault injection changes only a throwaway PentAGI copy, one mutant at a time, with passing baseline/restored controls and unchanged source/corpus hashes. The pre-existing transport regression's total-request assertion was replaced with an exact method-count assertion after an intermittent total-request count mismatch; the original extra method was not logged, so its identity is not asserted. The revised test still requires one initialization, one initialized notification and exactly one tool dispatch, and rejects other methods. A deliberate operation replay fails it.

No real x64dbg/plugin-shaped downstream adapter, Windows host, PostgreSQL, Docker daemon, LLM provider, browser or deployment test is claimed here. S4.2 is the next milestone; the observed auth, owner and schema blockers keep normal application activation disabled.

## Source map for the next change

| File | Responsibility | Modification boundary |
| --- | --- | --- |
| [`profile.go`](../internal/reaqual/profile.go) and embedded profile | Source/toolchain/fixture commitments and bounded input verification | Repin intentionally with fresh observed evidence when REA inputs change |
| [`host_linux.go`](../internal/reaqual/host_linux.go) | Temporary environment, loopback startup and owned process cleanup | Qualification only; S4.2 integrated ownership belongs at the actual host admission boundary |
| [`qualifier_linux.go`](../internal/reaqual/qualifier_linux.go) | Real SDK observation, known-answer checks, production-client and admission probes | Keep denied/unqualified gates truthful; never widen application approval here |
| [`qualifier_live_test.go`](../internal/reaqual/qualifier_live_test.go) | Explicit `rea` tier and pinned observed blockers | Update expectations only with a reviewed contract change |
| [Recorded mutation runner](mcp-rea-baseline-mutation-runner.py) | Sequential throwaway fault probes with resource bounds | Uses this workspace's explicit repository/toolchain paths; adjust those paths on another machine |
