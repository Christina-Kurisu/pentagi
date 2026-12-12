# Simplified remote-provider architecture and plan audit

Recorded: 2026-12-11. Scope: source-backed audit and planning update for the user-confirmed design. This is a documentation/source review and saved-evidence verification, not a new runtime qualification of VM-local file analysis. No model request, provider call, guest installation, VM control or deployment change is part of this task.

Current outputs are [the architecture](URCA_REMOTE_PROVIDER_ARCHITECTURE.md), [implementation plan](URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md), [current index](URCA_CURRENT.md) and [planning validation](URCA_REMOTE_PROVIDER_PLANNING_VALIDATION.json). Historical architecture, plans, source and completion records remain unchanged.

## 1. Design decisions checked

| User direction | Resolution in the updated design |
| --- | --- |
| Keep the existing central architecture | PentAGI, agentgateway and Research Domain Server retain their responsibilities and central canonical route |
| Treat existing MCP servers and native tools as remote execution providers | The domain uses focused clients/adapters and explicit provider bindings; REA/tool implementations retain local execution/session ownership |
| Keep analysis with its files and tools | The first provider runs inside the selected VM with an admitted local artifact; path and content identity remain distinct |
| Simplify before building a universal system | No universal execution worker, fleet scheduler or general job protocol is required |
| Defer discovery, semantic understanding and general registration | Manual provider/tool mappings are sufficient; discovery only checks the selected mapping and never automatically exposes or approves a tool |
| Make it usable, then find gaps | R3 delivers one real browser/model/file-analysis answer before R4 broadens repeatability from observed issues; R5 and automatic capability management are deferred |

## 2. Current-code findings and minimal response

| Finding | Owning source and observed behavior | Impact and planned response |
| --- | --- | --- |
| Qualified code is a debugger-observation slice | [U7 completion](URCA_U7_COMPLETION.md) and [real verification](integrations/urca/evidence/u7/real-verification.json) record 22 actual x64dbg/model/Docker cases | Reuse that qualified baseline. Do not label it full REA file-analysis acceptance; R1–R3 add the missing vertical slice |
| Existing external REA adapter pins a three-tool lab catalog | [REA profile](urca/internal/adapters/rea/profile.json) lists status/modules/debugger-evidence; [client](urca/internal/adapters/rea/client.go), `New`, requires exactly three matching tools | A full REA server is not a drop-in endpoint. R2 adds a selected-tool file-analysis adapter/profile without weakening the old debugger guard |
| Provider abstraction is observation-specific | [Provider port](urca/internal/ports/ports.go) has `Observe` and qualification `Status`/`Modules` flags | Add only the typed file-analysis boundary needed by the first operation. Do not introduce a universal worker or encode file analysis as a fake debugger observation |
| Host model/catalog admission is fixed to the current observation profile | [Host client](backend/pkg/urca/client.go) verifies five canonical tools and offers two observation aliases; [runtime](backend/pkg/urca/runtime.go) rejects other tools and nonempty model arguments | R3 needs a named static-analysis profile, small tool projection and server-bound artifact selection. Installing REA remotely does not alone make the UI capable of file analysis |
| REA opens provider-local artifacts | [Local path contracts](../rea/src/contracts/sessionLifecycleInputs.ts), [open contract](../rea/src/contracts/openBinaryToolContract.ts), [file source](../rea/src/resources/ArtifactFileSource.ts) and [tool binding](../rea/src/server/serviceToolBindings.ts) use local absolute paths and filesystem handles | Run the chosen analysis runtime with its file/tool environment. R1 verifies a real VM-local file/hash; do not translate a Windows drive path into a Linux host path |
| The proposed file open has real lifecycle effects | [REA open contract](../rea/src/contracts/openBinaryToolContract.ts) declares session mutation, filesystem writes, process launches, network access and possible discarded session data | Read-only target analysis still needs explicit session/effect ownership. R2 uses REA lifecycle and releases only owned resources, including respecting attached IDA GUI ownership |
| Current deployment mandates both provider kinds | [Configuration](integrations/urca/adoption/configuration.py), `load`, requires an internal component and external contributor; [composition root](urca/cmd/urcaextend/main.go) requires at least one component | R4 adds a simple provider-only profile. Keep the mixed recipe optional; do not force a second REA path into each deployment |
| Existing supervision assumes a local REA child | [Supervisor](integrations/urca/adoption/supervisor.py), `serve`, launches the bundled Linux Node/REA lab runner and checks local ports | A guest service needs provider-specific external ownership and setup. R1/R4 use an operator-managed existing provider; no universal remote process supervisor is needed |
| Current endpoints and payload are local-lab/Linux-specific | [REA client](urca/internal/adapters/rea/client.go) and [configuration](integrations/urca/adoption/configuration.py) admit literal loopback lab URLs; [U7 report](URCA_U7_COMPLETION.md) qualifies Linux host ABI | Preserve the old profile. Qualify the new protected provider connection and guest package independently; a tunnel candidate does not confer remote deployment qualification |
| Observation time budgets do not establish analysis readiness | [Submission schema](urca/contracts/v0/submission.schema.json) caps operations at 5000 ms; [host client](backend/pkg/urca/client.go) requests 5000 ms and [runtime](backend/pkg/urca/runtime.go) gives a turn 180 seconds | R1 checks real cold-open/query behavior. R2/R3 use bounded capability-specific behavior and retained pending-operation lookup, not global timeout expansion or repeated analysis |
| Native resource sharing is narrower than canonical session identity | [Composition assessment](URCA_U6_REUSE_ASSESSMENT.md) records domain-only coordination and unverified native identity; REA's [HTTP entry](../rea/src/main/mcpHttpArguments.ts) describes one local client | Start with one controlled provider instance/workspace and serialize its lifecycle. Separate transport sessions or user IDs do not prove isolated analysis sessions |
| Recovery foundations are reusable | [Domain operation core](urca/internal/application/operations.go) retains intent/dispatch/outcomes; [host recovery](backend/pkg/urca/runtime.go), `Recover`, looks up known keys | Preserve non-replay and truthful uncertainty. A paused VM or lost reply cannot be interpreted as proof of non-execution |

## 3. Reuse and scope audit

Reuse the existing authenticated Assistant, local-model connector, central gateway/ingress, domain context/authority, durable journals, operation identity and evidence techniques. Reuse REA's actual file admission, parsed facts, provider selection, native tool adapters and ownership-aware cleanup. A new integration does not justify rebuilding its parsers or native engines.

Extend the small set of owners that actually block the new slice: selected provider binding, static operation/profile and typed port, full-REA named-tool adapter, host model/catalog admission and externally managed provider configuration. Exact source interfaces must be finalized against R1's selected real tool; current hardcoded debugger assumptions are not generalized by assertion or name alone.

Keep U0–U7 source/artifact records and the existing running profile intact during this planning task. The historical implementation plan is fingerprinted in U7 entry commitments; overwriting it would make the old saved-only verifier fail for a documentation change. Current successor documents therefore live at new paths linked through `URCA_CURRENT.md`. This preserves qualification meaning while making the new design authoritative for future work. Future runtime changes need explicit successor source/profile qualification and preserved predecessor artifacts; no old receipt is silently edited to claim the new behavior.

## 4. Usability and dependency audit

The minimum path is one configured provider, one local artifact, one real analysis operation and one model answer. Provider setup in R1 precedes canonical mapping in R2; R3 completes the user-facing loop. R4 follows real use rather than delaying the first answer for a generic deployment platform. Additional provider integrations and automated semantic capability management are not prerequisites.

The first query and engine are deliberately selected from actual installed support in R1. No current evidence establishes that REA, Ghidra or IDA is installed and ready inside the guest. A usable result must include an independently checkable analysis fact from that tool, not only connectivity, a filename, an artifact digest or a model assertion. Fixtures can develop failure handling but cannot close real acceptance.

A file may already be present in the VM. Explicit local selection is enough for the first version; artifact upload UI, generalized file transfer, automatic VM provisioning and unrestricted filesystem access are excluded. If a transfer is needed, document the one selected transfer and verify the resulting content rather than making shared-path assumptions.

## 5. Audit conclusion and validation

The simplified design is compatible with the existing ownership model and directly addresses the missing file-locality boundary. Its implementation remains planned. The largest concrete changes are the new static-analysis contract/port, a focused full-REA adapter, host profile admission and provider-only deployment; these are visible stages rather than hidden prerequisites behind an endpoint change.

Planning validation checks source/document identities, local links, stage and scope consistency, preserved tracked working-tree state and the existing strict U7 saved-only verifier before and after the update. It does not claim to have installed REA in Windows, run a file-analysis provider, tested a new tunnel or produced a new model answer. The validation record names exactly which checks completed.
