# Real x64dbg local lab preparation and remediation

Status: the controlled `rea_lab` path is implemented and exercised through PentAGI's production controller, local scripted performer and executor, the compiled source-pinned host REA runtime, and the real Windows duty1g plugin. The [live receipt](mcp-x64dbg-real-lab-live.json) records a benign fixture observation with original Evidence. The qualification harness uses a context-aware database double; deployed PostgreSQL/Docker/UI acceptance remains unexecuted. Follow the [operator runbook](../../integrations/x64dbg/REAL_WORKFLOW_TEST.md) to repeat the controlled test or configure the actual application.

The user explicitly approved direct unencrypted QEMU forwarding for local lab tests only. That selection is represented by `rea_lab` and `acknowledge_plaintext_lab=true`; it does not satisfy the protected-channel gate or enable ordinary agent/provider automation. The canonical Docker-hosted application architecture remains in place. The supplied Linux host-network Docker override is a lab configuration, while the directly exercised controller qualification runs on the host.

## Audit findings and fixes

| Gap | Concrete failure | Remediation and evidence |
| --- | --- | --- |
| Run-lock interpretation | The real v1.9 producer reports a stopped target as `LOCKED`. The adapter required `paused`, and appended paused state could become a false contradiction | Additive `real-lab-v1.patch` normalizes the reviewed native run lock to semantic paused, retains literal raw data and a limitation, and rejects contradictory flags/location/PID fields. Parser, public adapter and compiled-boundary tests cover the producer dialect |
| Mock-only activation and attribution | Existing controller, disclosure, durable invocation and UI paths selected only `rea_mock`; reusing them would label a real debugger as mock | Add a distinct mounted `rea_lab` policy/readiness/report scope, explicit `LabExecution`, a profile-checked real runner and operator UI labels. The legacy mock invocation entry refuses the real profile. Catalog/schema/receive-bound and owner checks remain shared |
| Missing operator bootstrap | The REA observation factory existed programmatically, with no prepared real endpoint launcher or complete private application files | Add strict `X64dbgLabRuntime`, a source-pinned launcher, separate hop credentials, exact process selection, explicit plaintext acknowledgement, a fresh-state initializer and configuration preparer |
| Wrong northbound URL | The initial offline endpoint profile required `/` on both hops; actual host REA serves `/mcp`, while the plugin serves `/` | Correct generated application URLs and enforce distinct hop paths in the offline verifier. Public manifest and preparation regressions reject swapped paths |
| Container loopback reachability | A default bridge-network PentAGI container cannot reach the host's loopback listener by connecting to its own loopback | Supply a Linux host-network lab override, loopback-only UI binding, host-published PostgreSQL address, private read-only configuration and writable state submount. Compose configuration is validated; deployment remains unqualified |
| Test handoff | Ad-hoc direct endpoint reads did not exercise PentAGI's complete invocation/Evidence/report route | Add a repeatable real-endpoint workflow command and a UI runbook; verify the actual controller route, private report delivery, original source closure, repeated request exclusion, owner/generation/policy denials, halt and log reconciliation |

The source findings behind run-lock normalization are retained in the [direct native smoke record](mcp-x64dbg-native-smoke.md). Its original observation and mapping gap remain historical receipts; the current additive profile and validation below supersede the open implementation status. The target still retains unverified artifact/process/debugger identity.

## Components and contracts

| Owner | Responsibility |
| --- | --- |
| [debugger-lab apply profile](../../integrations/rea/apply.py) | Verify the frozen audited source, apply the additive real-lab patch/overlay, then verify the complete new source commitment; older profiles remain reproducible |
| [LabProfile](../internal/reaqual/profile.go) and [pins](../internal/reaqual/testdata/lab-profile.json) | Independent source/build input copies and a complete source-tree commitment |
| [real-lab overlay](../../integrations/rea/real-lab-overlay/) | Private fixed-owner configuration, separate token references, explicit loopback/QEMU/plaintext/PID selection, owned startup and checkpoint closure |
| [qualification policy](../pkg/mcp/qualification.go) | Admit exactly the three pinned REA semantic schemas and require the qualified receive bound for both REA profiles |
| [disclosure policy](../pkg/mcp/disclosure/policy.go) | Permit metadata/results only to the mounted controlled local model path and private operator destination; deny ambient transcript/log/summary/memory/export/native-tool sinks |
| [durable invocation](../pkg/mcp/invocation.go) | Recheck current owner, approval, schema, budget and request identity before effects; preserve typed outcomes without replay |
| [controller](../pkg/controller/mcp.go) and [script](../pkg/providers/mcp_rea.go) | Select real versus mock profile explicitly; preserve stable mock request identity, separate lab request identity, original Evidence/source closure and truthful report scope |
| [operator UI](../../frontend/src/features/flows/mcp/flow-mcp.tsx) | Distinct lab preparation/investigation labels, matching readiness, raw retained-result access and durable halt |
| [mcpstate](../cmd/mcpstate/) | Initialize only fresh private journal state without network or admission effects |
| [prepare_lab.py](../../integrations/x64dbg/prepare_lab.py) | Verify reviewed source and fingerprint pins, create private owner/config/credential files and empty state, and refuse overwrites |
| [test_workflow.py](../../integrations/x64dbg/test_workflow.py) | Start an isolated real host runtime, run the compiled controller qualification against the real plugin, check the fixture label, retain private output and finalize owned host processes |
| [Docker lab override](../../docker-compose-x64dbg-lab.yml) | Build modified application source and provide explicit Linux host networking and private mounts for an operator-deployed UI test |

Only `observe_debugger_status`, `observe_debugger_modules` and `read_debugger_evidence` are exposed northbound. The downstream connection permits only `GetDebugState` and `ListModules`, with empty arguments. The model never receives the plugin's full 80-tool catalog or an arbitrary command dispatcher. Northbound protocol `2025-11-25` and downstream protocol `2024-11-05` remain separately checked.

The real report is `rea-lab-observation-v1`, scope `rea_lab`, with native verification false. Exact native records, retained phases and producer limitations remain available. Matching PID/labels, complete source closure, a parsed inventory and successful transport are separate facts. The existing `rea_mock` report, fixture profile, configured approvals and idempotency identity remain distinct.

## Executed real workflow

The Windows fixture was reloaded after the VM restart. A status observation through the production controller and host REA reported semantic paused state with PID `9052`; original producer data retained the `LOCKED` representation. The host runtime then selected that explicit PID. A module investigation completed with four parsed module rows, including `pentagi-rea-observe-x64.exe`, and four original parent/source records. Coverage remained unknown and identity unverified. Native execution/mutation operations were not dispatched.

The same public controller qualification rejects missing approvals, incomplete approval sets, foreign user/flow ownership, stale generation and policy revision; verifies current report attribution and source closure; excludes repeated request identity; checks sanitized native logs; and exercises halt and reconciliation. The [actual northbound denial checks](mcp-x64dbg-real-lab-boundary.json) additionally measure 401 for missing/wrong credentials and 403 for foreign owner/stale generation before semantic calls. Earlier [downstream denials](mcp-x64dbg-endpoint-preflight.json) record the native listener's missing/wrong-token behavior.

The independently repeatable command also completed successfully using fresh owner labels and a fresh host listener, with the explicit database-double label and private report retained under `integrations/x64dbg/.local/`. Its own host runtime closed with a checkpoint. The application Docker image and deployed UI were not started; the Docker daemon and a running application/database were unavailable here. The built backend, built frontend, private preparation utility and validated Compose override are ready for that operator test.

## Validation and behavioral proof

The [validation manifest](mcp-x64dbg-real-lab-validation.json) records exact source/build/receipt hashes, test counts, skips, real observations and unexecuted gates. Broad race-enabled Go checks, targeted REA source and compiled-boundary tests, UI tests/build/typecheck/lint, source-pin reproduction and private preparation checks are recorded. Full REA `check:fast` passes in the freshly applied archive; running it under ignored `.local` causes the upstream linter to skip all files, so that path is not used as a lint verdict. Existing Docker-dependent and optional source/artifact tiers are identified explicitly rather than counted as exercised.

The [isolated fault sweep](mcp-x64dbg-real-lab-mutations.json) detects 18 selected faults with baseline/restored controls across parser, appended-state handling, plaintext acknowledgement, token privacy/separation, profile admission/disclosure, real report attribution, execution flags, mock-entry rejection, source pins, endpoint paths, state initialization, UI readiness and setup roles/routes. Tests run sequentially with 60-second/1 GiB process-family bounds. The [controller fault proof](mcp-x64dbg-real-lab-controller-fault.json) and its [runner](mcp-x64dbg-real-lab-controller-fault-runner.py) separately routes the real lab into the mock-only script and demonstrates a failing public controller test with passing controls. All mutations occur in throwaway copies; production source remains unchanged by the proofs.

A fresh `debugger-lab` application, repeated application refusal and source drift refusal are retained in the [reproduction receipt](mcp-x64dbg-real-lab-reproduction.json). The [Compose receipt](mcp-x64dbg-real-lab-compose.json) checks configuration without dumping environment credentials or contacting the Docker daemon. The original sibling REA checkout remains unchanged.

## Remaining qualification gates

Independent guest binary hashes, full Windows revision, exact installed debugger/plugin build measurements, process creation identity and debugger generation remain pending. Native inventory completeness and event-history completeness remain unknown. Direct QEMU TCP is the authorized local lab exception, not encrypted production transport. Actual Docker/PostgreSQL/UI operation, ordinary model/provider activation, real interruption/restart recovery and remaining Stage 5 acceptance are not claimed by these results. IDA, WinDbg, Windows kernel, Hyper-V and bounty research remain separately staged work.
