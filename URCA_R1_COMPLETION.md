# R1 completion — existing REA inside the Windows VM

Completed on 2026-12-11 for the selected single-operator local VM lab. All five [R1 milestones](URCA_R1_MILESTONES.md) passed at that scope. Existing REA 7.1.0 inside the user's Windows VM analyzed the selected local executable using headless IDA, returned a source-checkable function fact, served retained evidence and acknowledged release of the owned analysis session. [The manifest](URCA_R1_COMPLETION_VALIDATION.json) records source/evidence identities; [saved verification](integrations/urca/evidence/r1/verification.json) can be repeated without contacting the VM.

## Actual provider and file

The user prepared REA/IDA and supplied `http://127.0.0.1:8765/mcp`. The observed host listener belongs to the existing QEMU VM and binds to `127.0.0.1:8765`. MCP initialization identified REA 7.1.0, protocol 2025-11-25, SDK 2.4.0 and Windows x64 provider paths. IDA was registered in headless/stdio mode. No guest software was installed by this implementation. The REA package build commit and actual IDA engine version remain unknown; the upstream IDA MCP server reports version `20261207.0.1`, which is not an IDA engine version.

The selected connection uses unencrypted HTTP with no supplied bearer credential. Acceptance covers the existing restricted host-loopback VM lab. TLS, an encrypted tunnel, authenticated wider remote deployment and independent guest attestation are not qualified. This is an explicit reduction of the original R1 protected-connection aspiration, sufficient for the user-selected local prototype; protection must be qualified before expanding its deployment scope.

The user selected `C:\Users\test\Downloads\pentagi-rea-observe-x64.exe`. REA reported SHA-256 `623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1`, matching the independently built 2,560-byte [fixture baseline](integrations/x64dbg/fixture/build.json) and [source](integrations/x64dbg/fixture/observe.c). IDA analyzed a private temporary copy with the same hash, using backend `idat`.

## Actual result and lifecycle

At static virtual address `0x140001000`, `FixtureProbe` returns its 32-bit argument XOR `0x51A1`. IDA produced the following pseudocode and instructions; inferred decompiler types are not asserted to reproduce the original source prototype exactly.

```c
__int64 __fastcall FixtureProbe(int a1)
{
  return a1 ^ 0x51A1u;
}
```

```text
0x140001000: mov     eax, ecx
0x140001002: xor     eax, 51A1h
0x140001007: retn
```

The accepted sequence was `binary_session` → `open_binary` with `provider_id: ida` → `binary_session` → `analyze_function` → `inspect_analysis_view` on the returned evidence ID → ownership check through `binary_session` → `close_binary` → final `binary_session`. It performed one analysis with no retry. Evidence `ev_877dc9a3b572e5dd818dfc5bd4aa2f3de5c225ee42e48f1a409f937ec7ceab7a` was read back through the retained-evidence interface and its parent links were checked.

The initial session was closed. Before cleanup, its path/hash still matched the owned target. `close_binary` returned canonical null and the final session reported `open: false` and `cleanup_pending: false`. No target execution, debugger control or attached IDA GUI database save/close was requested. Cleanup is confirmed by the provider API; independent inspection of every guest process and temporary file was not performed. The canceled computer-shutdown request remains canceled.

A separate, single missing-file attempt returned `target_unavailable`, an `ENOENT` message and `retryable: false`; the session remained closed with no pending cleanup. [The control receipt](integrations/urca/evidence/r1/missing-file.json) retains that response.

## Measurements and limitations

| Phase | Observed elapsed time | Saved SDK result size |
| --- | --- | --- |
| Open selected file | 35 ms | 716 bytes |
| First function analysis | 2,335 ms | 25,186 bytes |
| Retained evidence summary | 11 ms | 15,393 bytes |
| Owned close | 352 ms | Recorded in acceptance capture |
| Final complete session status | 40 ms | 260,549 bytes |

These are one accepted run's phase observations, not general maximums. Lazy provider startup may be included in the first query; cold IDA startup was not isolated. Complete session diagnostics are much larger than the selected function result, so R2 should use bounded projections and request complete diagnostics only when needed. Callers, CFG, comments and typed references are unavailable in this selected result; relationship coverage remains `unknown`, and missing arrays do not establish absence.

## Implementation and validation

The focused [runner and instructions](integrations/urca/remote/README.md) reuse the existing MCP client SDK and only five named provider tools. The runner requires the known owned fixture, an initially closed session and headless IDA; it records dispatch/results, retains failures and releases only a matching owned target. The saved checker independently verifies the fixture fact, captured response hashes, evidence links, coverage limitations and supported cleanup. No universal worker, generic command dispatcher or automatic capability-understanding system was introduced.

- Seven isolated MCP runner tests passed, covering the successful workflow, existing-user-target refusal, wrong hash, changed ownership, analysis failure without retry, canonical null and endpoint restrictions.
- Three saved-checker tests passed, including eleven semantic negative cases with recomputed response hashes and a changed-bytes control.
- Seven runner faults and eight checker faults were detected as assertion failures in bounded disposable copies. Production files were not mutated.
- The strict saved-only U7 verifier passed, preserving 1,753 inherited commitments and its protected sources/evidence. Historical R0 public documents are retained in [the R0 snapshot](integrations/urca/evidence/r1/r0-snapshot); the original planning validation was not silently rehashed.
- Only twelve selected benign-fixture SDK capture files were admitted to public acceptance. Credential/session identifier checks passed; private connection state and whole private directories were not archived. These captures are SDK result serializations, not original HTTP wire bytes.

Run `python3 integrations/urca/remote/verify.py` to verify the saved R1 manifest, actual evidence and predecessor preservation without new provider observations. The [binding handoff](integrations/urca/evidence/r1/provider-binding.json) records the selected schemas, provider/path/hash, arguments, effects, provenance and measured phase times for R2.

R1 is a direct-provider baseline. Canonical domain static analysis is R2, and the actual PentAGI/model/UI file-analysis loop is R3; neither is claimed implemented here. The existing debugger observation implementation is preserved. No model calls were made for R1.
