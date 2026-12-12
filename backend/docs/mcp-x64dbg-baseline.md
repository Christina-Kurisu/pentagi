# S5.1 x64dbg candidate baseline and offline lab inputs

S5.1 implements the first milestone of [Stage 5](../../IMPLEMENTATION_PLAN.md#stage-5-smaller-milestones): reviewed candidate pins, an owned benign fixture, a partial lab manifest and an independent offline verifier. The [validation receipt](mcp-x64dbg-baseline-validation.json) records executable checks. No VM connection, Windows execution, debugger launch, plugin installation or normal agent activation was performed. S5.2 protected preflight and later live milestones remain pending.

## Components and contracts

| Owner | Contract |
| --- | --- |
| [internal/x64dbgqual](../internal/x64dbgqual/) | Standard-library-only offline verification; no application controller, network client or tool registration |
| [baseline.json](../internal/x64dbgqual/testdata/baseline.json) | Selected candidate source/release/plugin/fixture pins; independently copied by `Baseline()` |
| [VerifySource](../internal/x64dbgqual/baseline.go) | Exact clean source archive: every regular file, byte count, SHA-256 and sorted tree commitment; extra/missing/changed files refuse |
| [Inspect](../internal/x64dbgqual/manifest.go) | Strict bounded JSON, fixed scope and tools, owner tuple, Windows paths, protected endpoint declarations and local artifact verification |
| [Artifact inspection](../internal/x64dbgqual/artifacts.go) | Fixed host filenames; one bounded descriptor snapshot supplies both SHA-256 and PE header checks; executable code is never loaded |
| [x64dbgqual CLI](../cmd/x64dbgqual/) | Absolute manifest/source/artifact paths, bounded regular-file manifest reads, sanitized JSON report and explicit exit codes |
| [Lab template](../../integrations/x64dbg/lab.pending.json) | Operator-reported labels and explicit missing measurements; no invented connection, credentials or ownership |
| [Fixture sources](../../integrations/x64dbg/fixture/) | Reproducible owned Windows x64 PE; generation only, with source/output digest checks |

The API is `Inspect(context.Context, rawManifest, Inputs{SourceRoot, ArtifactRoot}) (Report, error)`. `ErrManifest` identifies invalid declarations, `ErrSource` source drift/unavailability, `ErrArtifacts` artifact failure and `ErrBlocked` incomplete offline inputs. Cancellation propagates. Reports contain fixed status vocabulary, a manifest digest and missing field names; they do not echo raw input, Windows paths, endpoint URLs, owner values or credential references.

Exit 0 means `offline_inputs_verified`; exit 3 means valid but incomplete inputs; exit 2 means invalid, unavailable or mismatched input, or output failure. Every report retains `runtime=not_probed`, `native_identity=unverified` and `activation=disabled`. There is no consumer that turns this utility's report into runtime authority. A matching operator-declared debugger digest establishes local byte agreement only; it does not authenticate the vendor or prove that those bytes are running in the guest.

## Selected candidate pins

The selected release is [duty1g v1.9](https://github.com/duty1g/x64dbg-mcp-server/releases/tag/v1.9), published November 22, 2026, at [commit 31c05bc0e3aca39322288bc089d6e2b9062b7141](https://github.com/duty1g/x64dbg-mcp-server/tree/31c05bc0e3aca39322288bc089d6e2b9062b7141). This is a frozen candidate, not proof of the plugin currently installed in the user's VM. Moving `latest` labels are not accepted as measured build identifiers.

| Input | Bytes | SHA-256 |
| --- | --- | --- |
| [v1.9 release ZIP](https://github.com/duty1g/x64dbg-mcp-server/releases/download/v1.9/x64dbg-MCP-Server-v1.9.zip) | 756367 | `b7d46284190ace5bde7071b98a2aeda970c9588aee5a31ef3e6be1630d34f8ee` |
| Selected ZIP member `x64/plugins/x64dbg-MCP-Server.dp64` | 1061888 | `562dbf08c9cf4148711e0eed359553440e53d6db07faa96a7997c2adb2e60c27` |
| Complete source tree, 21 files | 2058707 | `7b0393e61c27ae92f76e4422d92bb114b34b91d41a43e37f381159d62a623b1e` |
| Owned `pentagi-rea-observe-x64.exe` | 2560 | `623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1` |

The downloaded release digest matched GitHub's asset digest. The selected member was hashed and inspected without installation or execution. The full per-file source sizes, SHA-256 values and Git blob identities are retained in `baseline.json`. The tree digest is SHA-256 over sorted `relative_path + NUL + decimal_bytes + NUL + sha256 + newline` entries. Supply an extracted source archive without `.git` or build output; a working checkout with extra files fails the exact-tree check.

The [license](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/LICENSE) is MIT. The [README](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/README.md) requests Zig 0.16-dev while [build.zig.zon](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/build.zig.zon) declares a minimum of 0.14.0. No exact upstream build toolchain was established and the plugin was not rebuilt. Source-to-release build correspondence and compatibility with the operator-reported May 27 debugger remain unverified.

## Source findings and capability limits

| Capability | Current source evidence | Consequence for real qualification |
| --- | --- | --- |
| Protocol and identity | [mcp_server.zig](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/src/core/mcp_server.zig) declares protocol `2024-11-05`, server `x64dbg-MCP Server`, version `1.9` | S5.2 must measure initialize and both MCP hops; these constants are expectations, not a live negotiation |
| Bind and credentials | [config.zig](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/src/core/config.zig) selects loopback by default and ports 9094/9095; the README's bind example differs; the server handles OPTIONS before authenticated operation routes and supplies no TLS | Qualify actual bind, token enforcement and protected tunnel independently; OPTIONS success is not dispatch authorization |
| Status | [GetDebugState implementation](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/src/mcp/tools.zig) can return ordinary no-target output and PID/state/address/module/SP | No-target remains blocked; matching labels/PID do not prove artifact, process-start or debugger-generation identity |
| Module inventory | [ListModules implementation](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/src/mcp/tools.zig) uses bounded textual output and can stop on a full buffer | Preserve original output and unknown/truncated coverage; known fixture presence does not imply complete module inventory |
| Events | [Global pending event draining](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/src/core/mcp_server.zig) appends consumed events to tool replies | Multiple callers/repeated reads do not establish complete event history or fresh native identity |
| Execution and repairs | The initial requested set is exactly `GetDebugState` and `ListModules` | Loading/attach, pause/resume/step/stop, commands, patching and register/memory edits remain outside agent exposure; the operator prepares the fixture |
| Native identity | The two reads do not supply independent executable digest, process creation time and debugger generation | S5.4 needs qualified independent observations/attestation, or retains an essential blocker; no generic command fallback |

The initially accepted topology is literal-loopback HTTP (`/mcp` northbound, `/` downstream) through operator-declared encrypted tunnels, with separate opaque protection references and Linux credential-file references for each serving process. No DNS, public address, URL credential, query, fragment or alternate route is accepted by this manifest version. This is a narrow candidate profile; it does not claim support for every valid future deployment. Tunnel references are declarations only: existence, ownership, actual encryption, token-file privacy and direct-bypass denial require S5.2 measurements.

## Manifest and artifact boundary

JSON is UTF-8, at most 65536 bytes, with exact case-sensitive keys and no duplicate/unknown members or trailing document. Traversal is bounded to 24 levels/4096 nodes. The selected plugin and fixture digest/size must match reviewed pins. Owner identifiers use bounded canonical positive integers and explicit tenant/workspace/instance/generation. Missing fields remain blocked; additional tools refuse before any operation.

`windows_path` is an absolute drive path with a fixed expected basename. UNC paths, alternate data streams, traversal, reserved device names, control characters and trailing spaces/dots refuse. It is never translated into a local filename. `-artifact-root` is a separate Linux directory containing exactly the selected names `plugin.dp64`, `x64dbg.exe` and `fixture.exe`; unrelated directory entries are not inspected. Each selected final file must be regular. A parent directory opened inside `os.Root` anchors a descriptor-relative `openat` with no-follow/nonblocking flags; `Root.OpenFile` itself resolves internal symlinks even when supplied `O_NOFOLLOW`. The public relative-symlink regression and its fault check pin this distinction. All file verification is qualified on Linux; other operating systems fail closed for file inspection.

PE checks cover bounded DOS/PE32+ headers, AMD64 architecture, executable/DLL role, section-count bounds, image extent and entry RVA. Fixture image size/RVA must match its baseline. These checks are deliberately insufficient to prove loadability or debugger compatibility. They never enumerate imports/symbols or execute code. Each artifact snapshot is at most 64 MiB and its hash/header checks use the same captured bytes.

The partial lab manifest records Windows 10 Pro/version 2009/build 19045 and the operator-reported May 27, 2026 debugger date. The architecture is the selected x64 target, not a measured guest fact. Actual OS revision, installed binary digests/paths, fixture placement, owner tuple, guest identity/bind and both protected connection descriptions remain pending. The [pending report](mcp-x64dbg-lab-pending.json) is blocked even after source verification. The [complete offline control](mcp-x64dbg-offline-control.json) used real selected plugin/fixture bytes with a synthetic debugger header; it is not a VM receipt.

## Build and verification

From the repository root, build the fixture into a new private output directory:

```bash
python3 integrations/x64dbg/fixture/build.py "$PWD/integrations/x64dbg/.local/fixture"
```

The checked fixture was generated twice with clang/LLD 23.1.5 and compared byte-for-byte; compiler digests and source pins are in [build.json](../../integrations/x64dbg/fixture/build.json). The builder refuses an existing output directory, changed source or changed generated artifact. It never runs the PE. The ignored `.local/fixture` output is retained for later operator transfer. See the [operator guide](../../integrations/x64dbg/README.md) before preparing the guest.

From `backend/`, using Go 1.26.5 or the repository-compatible Go toolchain:

```bash
mkdir -p ../integrations/x64dbg/.local/bin
go build -o ../integrations/x64dbg/.local/bin/x64dbgqual ./cmd/x64dbgqual
../integrations/x64dbg/.local/bin/x64dbgqual -manifest "$(cd .. && pwd)/integrations/x64dbg/lab.pending.json"
```

The last command intentionally exits 3. Add `-source-root /absolute/clean/source` and `-artifact-root /absolute/private/artifacts` only when those inputs are prepared. Copy the pending template to private storage before adding real topology, binary inventory and owner data; never put token contents in the manifest. Protect completed manifests according to their lab inventory sensitivity.

Run default units with `go test -race ./internal/x64dbgqual ./cmd/x64dbgqual`. The full selected-source/artifact tier also sets `PENTAGI_X64DBG_SOURCE_ROOT`, `PENTAGI_X64DBG_PLUGIN_FILE` and `PENTAGI_X64DBG_FIXTURE_FILE`; the CLI positive control additionally uses `PENTAGI_X64DBG_COMPLETE_MANIFEST` and `PENTAGI_X64DBG_ARTIFACT_ROOT`. These optional tests skip without their inputs; the recorded S5.1 run supplied all inputs and records skips explicitly. Positive debugger controls are synthetic and cannot satisfy live stage acceptance.

The [mutation runner](mcp-x64dbg-baseline-mutation-runner.py) records its exact scratch input layout. It runs faults sequentially in throwaway hardlinked backend copies with atomic replacement, bounded process families and source-integrity controls. Its scratch dependencies must be recreated from the declared pins before rerunning; retained logs are evidence, not an automatic setup/deployment script. The [fault receipt](mcp-x64dbg-baseline-mutations.json) distinguishes actual test failures from build errors and restored controls.

S5.1 does not qualify real endpoint protocol handling, plugin/debugger compatibility, guest loading, process identity, live Evidence/reporting, native cleanup, Docker, PostgreSQL, external models, IDA, WinDbg, kernel, Hyper-V or bounty workflows. Continue with S5.2 once the promised guest connection and measured inventory are available.

## Recorded offline result and next implementation boundary

Seven root Go tests and 50 subtests pass with `-race`, with no selected-tier skips; targeted `go vet` passes. All 15 selected behavioral faults are detected, and the baseline/restored controls pass within the declared family bounds. Isolated fixture source and binary drift refuse publication, with matching control/restored builds. These are selected regressions, not an exhaustive mutation score or full application regression run.

The relative-symlink test first reproduced an accepted in-root symlink in the implementation. Opening the selected basename with kernel `openat` relative to the already-open parent fixes it; removing `O_NOFOLLOW` now fails that public test. The original absolute-link case was insufficient because root confinement rejected it independently. No working production file was mutated for these proofs.

When connectivity is available, begin S5.2 by completing private inventory and recording the actual tunnel/bind/token-file ownership for each hop. Reuse Stage 4's `debugger-audit` source commitment and owned runtime; do not enable `rea_mock` for a real plugin. Add an explicit candidate preflight path with fixed read-only approvals, and measure denied/allowed initialize and protocol behavior before authorizing observations. S5.2 must retain source-to-release build uncertainty and cannot infer native identity from a successful preflight. Runtime profile activation and the assisted report remain later milestones.

The [real-lab follow-up](mcp-x64dbg-real-lab.md) fixes hop-specific endpoint paths and adds an independently selected, explicitly authorized direct-QEMU lab profile. S5.1 protected inventory semantics remain intact; the new profile does not convert plaintext forwarding into encrypted transport or offline byte agreement into native attestation. Earlier S5.1 receipts retain their historical source hashes.
