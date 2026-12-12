# S4.3 narrow x64dbg observation adapter

S4.3 is complete for the pinned local fork's provider port against a plugin-shaped HTTP mock. Stage 4 remains in progress. S4.4 owns named semantic MCP contracts, REA Evidence mapping and production tool routing; no new public REA/PentAGI tool or ordinary agent activation is introduced here. Real Windows/plugin/debugger qualification remains Stage 5.

The [source overlay](../../integrations/rea/x64dbg-overlay/), [source commitment](../internal/reaqual/testdata/x64dbg-profile.json), [validation manifest](mcp-rea-x64dbg-validation.json), [compiled-port observation](mcp-rea-x64dbg-observation.json) and [fault proofs](mcp-rea-x64dbg-mutations.json) own this snapshot. The sibling REA checkout and original synthetic corpus remain unchanged. The [admission profile](mcp-rea-admission.md) stays independently reproducible through the apply command's default profile.

## Scope and contracts

| Boundary | Implemented contract |
| --- | --- |
| Construction | Trusted operator-selected literal loopback HTTP URL, dedicated downstream credential, positive deadline and fixed expected PID or explicit unknown selection |
| Transport | Existing MCP SDK 2.4.0 and owned-client primitive; explicit legacy negotiation; exact source-format server name/version/protocol checks; no redirect, OAuth fallback, standalone SSE request or automatic read replay |
| Discovery | Explicit tools/list page requests; duplicate/cyclic/excessive catalogs refuse; both named empty-argument read schemas must qualify; unrelated advertised tools confer no authority |
| Allowed native reads | `GetDebugState` and `ListModules` only, always with empty arguments; one active connection operation and one active adapter operation |
| Status | Paused/running/locked/no-target facts normalized once from primary text; appended events/state retained separately; hints cannot trigger actions |
| Module observation | Status before, ListModules, status after; reported paused state and matching configured PID required before ListModules; other states or unknown/mismatched selection return blocked without a module read |
| Identity | One local connection generation; native process generation, debugger generation and artifact identity remain unverified; matching PID/name is not attestation |
| Coverage | Module rows retain exact hexadecimal strings and source paths; invalid/overflowing rows retain valid neighbors with partial coverage; even fully parsed output has unknown completeness |
| Interruption | Ambiguous transport/protocol failure seals the owner; no automatic reconnect or replay; malformed normalized status seals it too; a returned module reply is retained in error diagnostics if the final status read fails |
| Cleanup | Existing analysis cleanup lease owns only local SDK client/transport; failed close remains incomplete until a successful explicit retry; no debugger stop/detach/termination |

The constructor is a programmatic composition seam, not model input or an operator deployment UI. The downstream credential is separate from the northbound fixed-owner credential. It is never obtained by forwarding caller headers, initialization instructions or tool arguments. Future composition must load the approved credential reference and bind a fresh adapter to the existing immutable workspace owner. Remote plaintext listeners, HTTPS/tunnel deployment and private credential provisioning are not qualified by this mock-only profile.

The public port has `connect`, `status`, `modules` and `close`. It has no arbitrary command, load, attach, pause, resume, step, patch, register/memory write or target-stop method. The low-level connection also checks its exact two-read allowlist at the HTTP attempt boundary. It does not own or invent a `BinarySession` or a launched-debugger PID. Unrelated debugger process ownership registries are not used for a process the operator already owns.

## Producer format and interpretation

The [format-source record](mcp-rea-x64dbg-source-format.json) records the same immutable plugin source blobs used by the existing authored [synthetic corpus](../internal/mcptest/testdata/manifest.json). The source blobs were fetched from GitHub's public blob API and verified with Git's blob object encoding before inspection. They pin a text format, not a selected plugin commit/release/binary or a successful Windows execution.

The mock returns the source-format identity `x64dbg-MCP Server` / `1.9` / protocol `2024-11-05`. REA's northbound profile remains `2025-11-25`; the hops are separate. An incompatible identity or negotiated protocol refuses rather than silently selecting another transport. The pinned SDK was exercised against the authored HTTP peer. This does not establish that the Zig server, its complete JSON writer, TLS topology or an installed plugin is interoperable.

`GetDebugState` may return ordinary no-target text without `isError`. That is blocked readiness, not success requiring an automatic LoadBinary. Reported running and locked states are also unsuitable for this slice. PID parsing is canonical positive Windows-width decimal. Address and size parsing uses integer-safe hexadecimal strings and BigInt range checks; it does not round through JavaScript numbers. Module paths and labels are preserved as producer data, not converted to host paths or evidence of artifact identity.

The source ListModules handler writes module-shaped memory-map rows into a fixed output buffer and can stop without a completeness marker. A trailing newline or a valid last row proves no inventory total. A single valid row therefore remains unknown coverage. A malformed/truncated row yields partial coverage while keeping the valid rows and decoded producer response. Appended state never substitutes for the primary result; disagreement with the bracketing observations marks the compound observation changed. Matching observations still do not prove an atomic snapshot or rule out PID reuse.

The plugin can append and drain pending event notifications during these reads. These are read-side effects on the plugin's event queue, not debuggee execution authority. Their literal text is untrusted. Initialization instructions and event/hint strings cannot add tools or request readiness repair. Automatic replay would also lose event attribution, so failed/ambiguous reads seal the connection and require a separate explicit owner rather than retrying inside it.

The retained raw value is the complete SDK-decoded JSON result where available, with only the explicitly configured transport credential masked. It is not an HTTP byte capture. Invalid JSON, invalid UTF-8 or an SDK-rejected envelope can fail before a decoded result exists; such errors do not invent producer data. Parsed tool errors remain typed returned failures, separate from unknown transport outcomes. When the final status fails after a module reply, error diagnostics retain `retained_before` and `retained_modules` and mark the overall result unknown; they do not publish a verified snapshot.

## Source map

| Source | Responsibility |
| --- | --- |
| [`debuggerObservation.ts`](../../integrations/rea/x64dbg-overlay/src/domain/debuggerObservation.ts) | Provider-neutral status, module, scope, identity and coverage types |
| [`DebuggerObservationPort.ts`](../../integrations/rea/x64dbg-overlay/src/ports/DebuggerObservationPort.ts) | Four-method observation/connection lifecycle boundary |
| [`X64dbgMcpConnection.ts`](../../integrations/rea/x64dbg-overlay/src/providers/x64dbg/X64dbgMcpConnection.ts) | Authenticated bounded HTTP, page admission, exact read allowlist, one active RPC, cancellation/sealing and retryable local cleanup ownership |
| [`parseX64dbgObservation.ts`](../../integrations/rea/x64dbg-overlay/src/providers/x64dbg/parseX64dbgObservation.ts) | Single text-envelope parser, state consistency, integer-safe rows and honest incomplete coverage |
| [`X64dbgObservationAdapter.ts`](../../integrations/rea/x64dbg-overlay/src/providers/x64dbg/X64dbgObservationAdapter.ts) | Fixed PID selection, readiness gate, status bracketing and retained data on failed final observation |
| [Shared peer/fixtures](../../integrations/rea/x64dbg-overlay/tests/fixtures/) | Authored plugin-shaped endpoint and copies of the existing immutable synthetic cases |
| [Compiled boundary test](../../integrations/rea/x64dbg-overlay/tests/boundary/mcp/x64dbgObservationAdapter.test.ts) | Compiled provider port → actual SDK → loopback HTTP peer known answer |

Do not register these raw downstream names through PentAGI. S4.4 must bind named REA semantic contracts at the existing server/application owners, preserve original child/parent Evidence and untrusted provenance, qualify schema projection, and apply existing approved individual-tool/disclosure gates. No public catalog or optional-provider factory is extended in this milestone.

## Reproduction

Use a fresh isolated archive of REA `e77c419922491173d9566151d8a949d2f3a12a97` with Node 24.22.1 and npm 11.21.3. The verified dependencies remain REA 7.0.0 / MCP SDKs 2.4.0; PentAGI profile checks use Go 1.26.5 and its existing MCP SDK v1.9.0. Source commitments cover adapter/test inputs, not arbitrary dependency installations, compiled binaries or hostile concurrent filesystem edits.

```bash
PENTAGI_SOURCE=/absolute/path/to/pentagi
REA_SOURCE=/absolute/path/to/rea
REA_BUILD=/absolute/path/to/isolated-x64dbg-profile
mkdir "$REA_BUILD"
git -C "$REA_SOURCE" archive e77c419922491173d9566151d8a949d2f3a12a97 | tar -x -C "$REA_BUILD"
python3 "$PENTAGI_SOURCE/integrations/rea/apply.py" "$REA_BUILD" --profile x64dbg-observation
cd "$REA_BUILD"
HUSKY=0 npm ci
HUSKY=0 TURBO_TELEMETRY_DISABLED=1 npm run build:cached
npm run check:fast
npm run test:run -- src/providers/x64dbg/parseX64dbgObservation.test.ts src/providers/x64dbg/X64dbgMcpConnection.test.ts src/providers/x64dbg/X64dbgObservationAdapter.test.ts tests/boundary/mcp/x64dbgObservationAdapter.test.ts
```

`PENTAGI_REA_X64DBG_REPORT=/absolute/private/new-report.json` optionally records the compiled-port test result. The report's activation/native/Evidence fields are scope annotations, not application control-plane qualification. All endpoint identities, PIDs, addresses and paths in this test are synthetic. No Windows debugger, plugin binary or real target is contacted. The recorded fault runner uses local toolchain/build paths from the validation manifest; recreate those builds or adjust the paths on another machine.

The default `python3 integrations/rea/apply.py <fresh-root>` still produces the admission-only S4.2 profile. Both fresh application modes and refusal of repeat application without writes are checked. A partial/failed application is not a qualified build; recreate the isolated root. Source/profile drift refuses. Existing normal PentAGI startup remains unchanged and disabled for this real endpoint.

## Validation and remaining work

The manifest records source and compiled-provider tests, existing admission/HTTP/stdio regressions, Go race checks, REA build/type/lint/architecture checks, exact source/corpus hashes and selected sequential behavioral fault proofs. Faults run in throwaway copies with atomic replacement of edited hardlinks, bounded test process families, failing assertion events and passing baseline/restored controls. These are selected faults, not an exhaustive mutation score or a real-provider certification.

S4.4 is next. Native Evidence creation, public semantic schemas, primary-agent/tool routing, retained references after restart, full workflow lifecycle, real endpoint credentials/topology and real Windows observations remain unqualified. IDA, WinDbg, kernel, Hyper-V and bug bounty workflows retain their later roadmap stages.
