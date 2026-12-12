# Real x64dbg direct observation smoke test

On December 9, 2026, the operator reported loading the binary after the authenticated endpoint preflight. A direct Linux-host diagnostic used the existing private token-file reference and QEMU TCP forwarding to `http://127.0.0.1:9094/`. Only `GetDebugState` and `ListModules` were eligible native calls. No load, attach, execution, pause, step, patch, register/memory write, breakpoint edit or debugger cleanup was performed.

## Observed result

The [first receipt](mcp-x64dbg-native-smoke.json) records a successful `GetDebugState` reply with `isDebugging=true`, `isRunning=false`, `status=LOCKED` and PID `6084`. The current paused-only adapter rule prevented a module call in this first diagnostic. It did not trigger an execution-state repair or automatic replay.

After checking upstream lock semantics, a separate explicit diagnostic retained the literal `LOCKED` label and required the same observed PID with `isDebugging=true` and `isRunning=false`. The [non-running observation receipt](mcp-x64dbg-nonrunning-observation.json) records `GetDebugState`, `ListModules`, then `GetDebugState`, all HTTP 200. This bounded manual diagnostic does not change the production REA adapter's readiness policy or authorize normal agent tools.

| Check | Observed result |
| --- | --- |
| Process | PID `6084`, debugging active and not running |
| Before/after state | Literal `LOCKED` in both replies; parsed status/location fields unchanged |
| Module output | Five parsed rows, zero malformed rows; completeness remains unknown |
| Expected fixture label | One `pentagi-rea-observe-x64.exe` row |
| Fixture load mapping | Reported base `0x7FF71BE30000`, size `0x4000`, matching the selected fixture's expected image size |
| Execution/mutation calls | Zero |
| Guest artifact/session attestation | Unverified |

The raw decoded native results are retained under private, ignored `integrations/x64dbg/.local/evidence/` files, with transport credentials masked. Their relative paths and SHA-256 values are in the receipts; private files use mode 0600. Public receipts contain bounded facts and response digests rather than complete producer text, event data or guest paths. The initial blocked observation and subsequent diagnostic are distinct requests, not an automatic retry of an unknown call. All four native replies were received successfully.

## Confirmed readiness mapping gap

The [pinned duty1g v1.9 status handler](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/src/mcp/tools.zig#L1000-L1029) selects `RUNNING` first, then `LOCKED` when `DbgIsRunLocked` is true, otherwise `PAUSED`. Its [bridge wrappers](https://github.com/duty1g/x64dbg-mcp-server/blob/31c05bc0e3aca39322288bc089d6e2b9062b7141/src/core/bridge.zig#L414-L419) call the native SDK functions.

The inspected [x64dbg SDK bridge](https://github.com/x64dbg/x64dbg/blob/e77968e1d34efdda59ca50260a4d1dcfdfbca5fa/src/bridge/bridgemain.cpp#L1414-L1419) exposes the run lock, and [DbgIsRunning](https://github.com/x64dbg/x64dbg/blob/e77968e1d34efdda59ca50260a4d1dcfdfbca5fa/src/bridge/bridgemain.cpp#L1507-L1510) returns its inverse. The [debugger implementation](https://github.com/x64dbg/x64dbg/blob/e77968e1d34efdda59ca50260a4d1dcfdfbca5fa/src/dbg/_exports.cpp#L1320-L1323) reads `WAITID_RUN`. The [official threading explanation](https://x64dbg.com/blog/2016/10/20/threading-model.html) describes the lock held while waiting at a paused debug event. Consequently, a normal stopped target can be reported as `LOCKED`; for the reviewed complementary SDK implementation, the plugin's non-running `PAUSED` branch is unreachable. This reviewed SDK commit is not an attestation of the operator's installed debugger build.

The current [status parser](../../integrations/rea/x64dbg-overlay/src/providers/x64dbg/parseX64dbgObservation.ts) retains `LOCKED` as `locked`, while the [observation adapter](../../integrations/rea/x64dbg-overlay/src/providers/x64dbg/X64dbgObservationAdapter.ts) requires `paused` before reading modules. Appended `[state] PAUSED` text can also conflict with a literal primary `LOCKED` label. The current implementation therefore needs a source-pinned producer-specific normalization fix before its real integrated workflow can qualify. This is an adapter compatibility issue; running or stepping the prepared target is not an appropriate way to obtain the currently expected label.

The remediation belongs to the producer parser and its existing tests: normalize the reviewed non-running run-lock representation to semantic paused state while retaining original producer data and an explicit limitation, reconcile consistent appended paused state, and continue rejecting contradictory running/debugging/PID/location data. Keep expected-PID checks, target-change detection, replay exclusion, unknown native identity and complete Evidence provenance. Re-pin through an additive REA source profile and prove the changed public adapter/Evidence paths with behavioral regressions before using it in the real performer workflow. No production source or historical profile was changed by this smoke test.

## Qualification limits and continuation

These observations show the real endpoint can return status and fixture-shaped module data. A filename, load address, expected image size and matching bracketing PID do not establish the guest file's SHA-256, process creation time, debugger generation, atomic snapshot or complete inventory. Tool reads can consume plugin events. Direct QEMU TCP remains unencrypted; the protected-channel gate, northbound PentAGI-to-host REA path, native identity, real-profile reporting and cleanup/fault acceptance remain unqualified. S5.2/S5.3 are not complete.

Continue with the parser/adapter compatibility fix and its regression qualification, measured guest binary inventory and protected two-hop integration. Preserve these diagnostic observations as original receipts rather than presenting them as native REA Evidence or a passing full PentAGI investigation.
