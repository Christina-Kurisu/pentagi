# R1 direct VM-local REA/IDA baseline

R1 uses an existing REA MCP server inside the user's Windows VM. It opens the exact selected benign fixture, analyzes `FixtureProbe` through the configured headless IDA provider, reads retained Evidence and releases only the REA session it opened. This is a direct provider qualification tool, not a remote worker, arbitrary tool dispatcher or R2/R3 domain/model integration.

The selected endpoint is `http://127.0.0.1:8765/mcp`, served through a QEMU listener bound to host loopback. The observed server is REA 7.1.0 on Windows x64, with IDA registered in headless/stdio mode. The connection is a single-operator local VM lab boundary: HTTP is unencrypted and no transport bearer credential was supplied. No TLS, SSH tunnel, independent guest attestation or remotely accessible deployment is qualified. Keep the provider loopback-only at the control host; wider network protection needs separate affected qualification.

## Selected fixture and operation

The caller selected `C:\Users\test\Downloads\pentagi-rea-observe-x64.exe`. Its reported SHA-256 matches the independently built [fixture baseline](../../x64dbg/fixture/build.json): `623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1`. Its [source](../../x64dbg/fixture/observe.c) defines `FixtureProbe(value) = value ^ 0x51a1`; the executable is not run by this workflow.

The five manually selected MCP tools are `binary_session`, `open_binary`, `analyze_function`, `inspect_analysis_view` and `close_binary`. The other advertised tools are not automatically approved or dispatched. The runner requires an initially closed REA target, the known fixture hash and headless IDA; it refuses an existing target or pending cleanup. If target identity changes, it retains the capture and refuses automatic close of that changed state.

`close_binary` releases only the supported owned headless analysis session. No save/close of an attached IDA GUI database, debugger control or debuggee execution is requested. A provider-confirmed clean state is not an independent inspection of every Windows process or temporary file. The actual IDA engine version and database revision remain unknown where the provider reports null.

## Run and inspect

The host client reuses `@modelcontextprotocol/client` 2.4.0 from the existing qualified REA runtime. It defaults to `integrations/x64dbg/.local/rea-lab/node_modules/@modelcontextprotocol/client`; `--sdk /absolute/path/to/@modelcontextprotocol/client` selects another explicit installation of that same version. It does not download dependencies or install guest software. The user prepared REA/IDA inside the VM.

Use a new output directory. Captures contain the selected artifact's facts, code and provider paths; keep the directory private.

```sh
node integrations/urca/remote/run.mjs --endpoint http://127.0.0.1:8765/mcp --target 'C:\Users\test\Downloads\pentagi-rea-observe-x64.exe' --output /absolute/new/private-capture
python3 integrations/urca/remote/check.py /absolute/new/private-capture --target 'C:\Users\test\Downloads\pentagi-rea-observe-x64.exe'
```

The runner is intentionally limited to the owned fixture. A failed request is retained with its dispatch/result records and is not automatically retried. A successful workflow has exactly one open, one function analysis, one retained-evidence read and one owned close, plus session-status checks. If analysis execution or cleanup becomes uncertain, preserve that directory and inspect provider state before another attempt.

The saved checker makes no network or analysis calls. It checks the known file identity, IDA mode, pseudocode and instruction fact, original metadata, evidence links, unknown coverage, captured response hashes and supported cleanup. Successful full results live under [R1 actual evidence](../evidence/r1/actual); [the verification receipt](../evidence/r1/actual-verification.json) gives the observed fact and phase timings. Captures are SDK tool results, not original native HTTP wire bytes.

## Validation and handoff

```sh
node --test --test-reporter=tap integrations/urca/remote/run.test.mjs
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s integrations/urca/remote -p '*_test.py' -v
python3 integrations/urca/remote/mutations.py
python3 integrations/urca/remote/check_mutations.py
```

Node tests use isolated synthetic MCP servers and need the declared client SDK, not a VM or IDA installation. `R1_SDK_DIR` selects that installation for the tests. Python tests use the selected published benign-fixture captures. Semantic negative controls update the affected capture checksums so they cannot pass merely because a stale checksum detected every change. Source mutants run only in disposable copies with explicit process limits.

See [R1 milestones](../../../URCA_R1_MILESTONES.md) and [completion](../../../URCA_R1_COMPLETION.md). R2 should consume the named tool schemas and explicit binding in [the handoff](../evidence/r1/provider-binding.json). The existing debugger-only URCA adapter is unchanged and does not yet accept this full REA server or expose static analysis to PentAGI.
