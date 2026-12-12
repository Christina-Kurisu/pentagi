# x64dbg lab inputs and owned fixture

Stage 5 starts with an offline candidate baseline. The [milestones](../../IMPLEMENTATION_PLAN.md#stage-5-smaller-milestones), [contract](../../backend/docs/mcp-x64dbg-baseline.md) and [validation receipt](../../backend/docs/mcp-x64dbg-baseline-validation.json) describe current scope. The real endpoint is reachable through explicitly allowed local QEMU forwarding. The [real workflow runbook](REAL_WORKFLOW_TEST.md) and [remediation record](../../backend/docs/mcp-x64dbg-real-lab.md) describe the prepared `rea_lab` test, current observations and remaining deployment/identity gates.

## Files

| File | Purpose |
| --- | --- |
| [lab.pending.json](lab.pending.json) | Partial manifest with operator-reported Windows/debugger labels and explicit missing values |
| [fixture/observe.c](fixture/observe.c) | Owned benign x64 program: changes its own marker, sleeps 30 seconds, exits its own process; no file/network operations |
| [fixture/kernel32.def](fixture/kernel32.def) | Import names used by the freestanding build |
| [fixture/build.py](fixture/build.py) | Generates and hashes the PE without executing it; requires clang and lld-link |
| [fixture/build.json](fixture/build.json) | Reviewed output/source/compiler pins; generated output must match |
| `.local/fixture/` | Ignored local output retained for operator transfer; no binary is committed |

Run `python3 integrations/x64dbg/fixture/build.py /absolute/new/output` from the repository root. It refuses to overwrite an existing directory. The retained artifact is `.local/fixture/pentagi-rea-observe-x64.exe`, SHA-256 `623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1`, 2560 bytes. Two independent builds matched this digest. `execution=not_run` means no Windows behavior has been observed yet.

## Complete the inventory later

Copy `lab.pending.json` into private lab storage. Windows 10 Pro/version 2009/build 19045 and the May 27, 2026 x64dbg date came from the operator. Confirm x64 architecture, full build revision and the actual installed debugger/plugin rather than assuming a download label describes a running process. The candidate plugin is duty1g v1.9 at commit `31c05bc0e3aca39322288bc089d6e2b9062b7141`; its selected `.dp64` digest is `562dbf08c9cf4148711e0eed359553440e53d6db07faa96a7997c2adb2e60c27`. It has not been installed or compatibility-tested by this work.

These read-only PowerShell commands illustrate later inventory collection; replace the explicit file paths with the actual installation paths:

```powershell
Get-ComputerInfo | Select-Object WindowsProductName, WindowsVersion, OsBuildNumber, OsArchitecture
Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion' | Select-Object CurrentBuildNumber, UBR
Get-Item 'C:\lab\x64dbg\release\x64\x64dbg.exe' | Select-Object FullName, Length, VersionInfo
Get-FileHash -Algorithm SHA256 'C:\lab\x64dbg\release\x64\x64dbg.exe'
Get-FileHash -Algorithm SHA256 'C:\lab\x64dbg\release\x64\plugins\x64dbg-MCP-Server.dp64'
Get-FileHash -Algorithm SHA256 'C:\lab\pentagi-rea-observe-x64.exe'
```

For each binary declaration, record its actual Windows drive path, lowercase SHA-256 and byte count. The CLI checks separate local Linux copies named `plugin.dp64`, `x64dbg.exe` and `fixture.exe` under an absolute artifact directory. A Windows path is inventory data, never a host path. Do not replace a mismatching plugin/fixture digest to force a pass; select and review a new baseline instead.

Fill the fixed tenant/user/flow/workspace/instance/generation tuple, guest identifier and actual bind address. Each of the `northbound` and `downstream` endpoint objects has `url`, `credential_ref`, `protection` and `protection_ref`. The protected offline profile accepts literal loopback HTTP URLs with explicit ports: `/mcp` for northbound host REA and `/` for the downstream plugin, through declared `encrypted_tunnel` protection. The separately selected real lab configuration records the explicitly approved direct QEMU TCP exception. References identify operator-owned tunnels and absolute credential files on the relevant serving Linux process; they are not credentials. Actual topology, file privacy and encrypted reachability will be measured in S5.2. Never put bearer token values in JSON, shell arguments, prompts or reports.

## Offline check and operator preparation

Build `backend/cmd/x64dbgqual` as described in the contract, then supply `-manifest /absolute/private/lab.json`, optionally `-source-root /absolute/clean/source` and `-artifact-root /absolute/private/artifacts`. Exit 3 means incomplete inputs; exit 2 invalid/mismatched/unavailable; exit 0 offline input agreement only. All reports retain unverified native identity, no runtime probe and disabled activation.

The operator owns starting the VM/debugger, manually loading this benign executable, selecting a suitable paused state and eventual target closure. The generated program exits after its 30-second sleep if allowed to run; it is not a persistent service. S5.3 will define and verify the exact prepared observation state. Agents receive no load/attach/pause/run/step/stop/command repair capability. Native artifact/process-start/debugger-generation identity still needs S5.4 qualification; this manifest alone cannot establish it.

For a repeatable real-endpoint test or the actual UI setup, use [REAL_WORKFLOW_TEST.md](REAL_WORKFLOW_TEST.md). The generated local lab manifest differs from the protected S5.1 inventory template; it does not manufacture encryption or native identity measurements.
