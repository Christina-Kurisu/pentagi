# Simplified remote-provider implementation plan

Status: updated 2026-12-12. R0 planning, R1 direct-provider qualification, R2 canonical file analysis, R3 PentAGI usability and R4 selected deployment repeatability are complete; R5 remains task-driven/deferred. [R4 completion](URCA_R4_COMPLETION.md) records the package, retained restart/rollback and provider-loss/history scope. [R3 completion](URCA_R3_COMPLETION.md) records the real authenticated browser/model/gateway/VM answer and retained follow-up. [R2 completion](URCA_R2_COMPLETION.md) records the additional domain profile and actual canonical VM/restart acceptance. [R1 completion](URCA_R1_COMPLETION.md) records the actual selected local VM acceptance and limitations. This plan is the first remote-provider/file-analysis slice of U8 and supersedes broad future sequencing in [the historical U0–U8 plan](URCA_IMPLEMENTATION_PLAN.md). It does not reopen or relabel completed U0–U7 acceptance. Read [the architecture](URCA_REMOTE_PROVIDER_ARCHITECTURE.md), [audit](URCA_REMOTE_PROVIDER_AUDIT.md) and [current index](URCA_CURRENT.md).

## 1. Delivery objective

Make this real workflow usable first: authenticated PentAGI user asks about one selected VM-local file → domain invokes an explicitly configured REA provider in that VM → an existing analysis provider returns a checkable fact and evidence → PentAGI answers with citations. The user can ask a retained-result follow-up without repeating the analysis.

Use one existing analysis VM, one REA instance, one available analysis provider, one workspace, one benign artifact and one fixed host owner/context. Do not require four VMs, multiple engines, a file-upload UI, automatic tool understanding or a universal worker before delivering the slice. Prefer existing provider setup and transport; install no unrelated toolchain as a side effect.

## 2. Stage order and exits

| Stage | Concrete outcome | Prerequisite and affected owners | Exit evidence | State |
| --- | --- | --- | --- | --- |
| R0 Architecture and source audit | Current provider-based architecture, source-backed gap review and this staged plan | Existing source, user-confirmed design and U7 records; documentation only | Linked documents, preserved-source checks and saved-only U7 verification | Completed by this planning update |
| R1 One guest REA baseline | Existing REA in the selected VM analyzes one local artifact through the selected host-loopback connection | User-prepared Windows REA 7.1.0 and headless IDA; existing provider APIs | Real open/query/retained-evidence/owned-cleanup receipt, expected artifact hash/function fact, missing-file control and selected-tool mapping | Complete for the restricted local VM lab; encrypted/authenticated remote transport remains unqualified |
| R2 One canonical file-analysis operation | Typed file-analysis port, focused REA adapter and explicit `urca-file-analysis-v1` domain profile with durable intent/outcome/evidence | R1's concrete tool contracts and existing domain store/MCP SDK | Actual generic MCP client → domain → VM IDA fact/evidence/cleanup, retained process restart and unchanged observation compatibility tests | Complete for the selected local VM profile; PentAGI/model/UI remains R3 |
| R3 Usable PentAGI answer | Existing authenticated Assistant selects the explicit file profile and answers from retained actual results | R2 and the host/model/UI owners, with preserved predecessor source bytes | Actual browser → current qualified model → agentgateway → domain → VM REA/IDA → cited answer; zero-analysis retained follow-up, refresh and access controls | Complete for the selected local file Assistant profile; first usable release |
| R4 Repeatable selected deployment | Explicit provider-only package/configuration, stable state, compatible rollback and offline canonical history | Working R3 profile, Linux host/runtime and operator-managed Windows REA/IDA | Packaged browser proof, fresh readiness, restart/upgrade/rollback, supervisor recovery, owned-relay loss/uncertainty, sink audit and preserved histories | Complete for the selected host-loopback local VM deployment |
| R5 Additional provider when needed | One additional explicitly mapped provider without rewriting unrelated providers | A concrete research task and R3/R4 experience | Provider-specific real acceptance and compatibility evidence | Deferred, not a prerequisite for usability |

Each implementation stage starts by checking current source/state and writing its immediate milestone details before edits. The smaller milestones below define the initial breakdown. A blocked external prerequisite is reported accurately while independent work proceeds; fixture proof never substitutes for a real provider answer.

## 3. R1 — one guest REA baseline

Completed at the selected single-operator local VM lab scope; see [the five milestone exits](URCA_R1_MILESTONES.md). The user supplied a host-loopback QEMU forward to existing REA/IDA. This scoped first implementation uses unencrypted HTTP with no supplied bearer credential; it does not satisfy a wider encrypted/authenticated remote-deployment claim. R4 must qualify protection before widening that scope. The following bullets retain the original planning criteria; actual evidence and deviations are recorded in R1 completion.

- **R1.1 Select the actual environment.** Identify the existing VM, installed REA runtime or appropriate package, one available analysis provider and one private artifact workspace. Record OS/runtime/provider identities. Reuse existing access; if guest access or an installed analysis tool is absent, identify that exact prerequisite rather than assuming credentials or installing unrelated software.
- **R1.2 Establish one protected provider connection.** Reuse REA's existing transport or a provider-specific supported interface. A verified tunnel to a VM-local endpoint is a candidate, not an already qualified deployment. Keep credentials as private references. Confirm endpoint/service identity and tool availability without treating catalog discovery as approval.
- **R1.3 Select the minimal real workflow.** Manually map `open_binary`, one actual supported read-only analysis tool, required evidence access and owned session cleanup. Record only the relevant named tool/schema versions and effects. Choose a question with at least one known analysis fact, such as a selected import or function fact, in addition to format/architecture. Do not claim function decompilation if only header inspection is available.
- **R1.4 Prove the direct provider case.** Verify the VM-local file's hash and selected path, execute the chosen workflow through the intended remote connection, retain actual result/provenance and confirm supported cleanup. Observe cold-open/query time and output size once to select practical bounds. A missing file or missing tool produces an actionable refusal, not an empty successful result.

Deliverable: a small explicit binding/mapping proposal and direct-provider evidence for the selected fixture. No generic registration service, worker runtime or automatic discovery framework is introduced.

## 4. R2 — one canonical file-analysis operation

Completed through the additional `urcafile` executable and static context/profile; see [the five milestone exits](URCA_R2_MILESTONES.md) and [actual completion](URCA_R2_COMPLETION.md). The existing debugger-only core/adapter contracts remain unchanged. A private fixed-operator bearer reference protects this selected domain endpoint; authenticated PentAGI user/flow binding remains R3. The following bullets retain the stage criteria.

- **R2.1 Define only the missing static-analysis contract.** Finalize the working `artifact_inspect` operation, selected artifact/environment/provider references, expected hash, minimal result facts, effects and evidence/outcome semantics from R1. A static file needs no invented PID or debugger binding. Preserve the original observation schemas/catalog and use an explicit successor profile/version.
- **R2.2 Add the focused remote REA adapter.** Reuse existing MCP transport, bounded parsing, credential-reference and evidence techniques. Validate the selected named tools and relevant schemas; permit unrelated tools to remain unexposed. Do not reuse the old exact-three-tool debugger profile as if it described the full REA server. Keep native analysis logic inside REA.
- **R2.3 Coordinate the provider's real session.** Use one bound provider instance/workspace and serialize its open/query/evidence/close sequence. Preserve provider-local handles with their instance identity. Opening analysis can write project state and launch a provider process; grant and report those effects separately from modifying or executing the target. Release only owned resources through the supported provider lifecycle.
- **R2.4 Connect canonical execution and retention.** Reuse durable intent keys, pre-dispatch recording, operation outcomes and canonical evidence storage where compatible. Introduce the minimum typed file-analysis port/application path rather than forcing it through `Observe` plus `Status`/`Modules` flags. Use capability-specific bounds measured in R1. Distinguish known analysis, failed retention, delivery failure, pending work and uncertain execution.
- **R2.5 Prove domain behavior.** A generic domain client obtains the real selected fact and original evidence provenance. Check wrong artifact/hash, unavailable provider, selected-schema change, duplicate intent and loss after dispatch at the affected boundary. Uncertainty stays explicit; a duplicate or lookup must not silently reopen/re-execute the analysis. Run the affected domain tests and required mutation proof for newly written tests in disposable copies.

Deliverable: one real file-analysis capability through URCA plus focused positive/negative evidence. Existing debugger behavior remains available in its named profile. Future changes to existing source owners receive new source/qualification records and preserved predecessor source/artifacts; old completion manifests are not silently rehashed.

## 5. R3 — first usable PentAGI release

Completed for one explicitly configured owner/flow/artifact/function. [Milestones](URCA_R3_MILESTONES.md) and [completion](URCA_R3_COMPLETION.md) record the actual cited answer, retained follow-up, source preservation and deployment limits. The following bullets retain the stage criteria.

- **R3.1 Bind the existing Assistant to the new profile.** Reuse authenticated user/flow checks and explicit model-result permission. Add a named catalog/profile selection that leaves the current five-tool observation profile intact. The host supplies the approved artifact/context/endpoint/bounds; the model receives only the small selected canonical capability set.
- **R3.2 Complete the tool/result/model loop.** Persist the operation key before dispatch and known result/evidence before the next model call. Deliver bounded structured facts, provenance and limitations. Preserve private reasoning handling and existing model guards; do not send the full REA catalog, credentials or analysis database to the model.
- **R3.3 Make the existing UI sufficient.** Show the configured provider/artifact label, operation state, readable answer and actual evidence references. Manual artifact configuration is enough. Refresh reads the same turn; a retained-result follow-up creates no fresh analysis. If analysis outlives the turn, expose the retained operation and later lookup rather than submitting it again.
- **R3.4 Run the real vertical slice.** Through the actual authenticated browser and local model, ask the selected file question and verify the expected analysis fact and citations against the provider result. Refresh and ask one follow-up using retained evidence. Check relevant user/flow denial and preserve the ordinary Assistant/Docker path. Record exactly the tested provider, artifact, configuration, deadlines and limitations.

Deliverable: a working operator-testable file-analysis workflow and short setup/use instructions. This is the first usable release. Broader discovery, additional providers and a fleet architecture do not block it.

## 6. R4 — scoped repeatability after use

Completed through [five scoped milestones](URCA_R4_MILESTONES.md). [The completion record](URCA_R4_COMPLETION.md) identifies actual package/fresh-installation/lifecycle/rollback evidence and the boundaries that remain unqualified. Provider replacement uses explicit review and fresh state while the original state can be served read-only; quarantine is not automatically cleared. The criteria below remain the stage intent.

- **R4.1 Use a simple provider-only deployment.** Support an operator-managed remote provider without requiring both internal/external REA contributors or starting a Linux REA child. Separate control-host configuration from guest-local paths and dependencies. Preserve the existing local mixed profile as a compatible optional example.
- **R4.2 Exercise the observed lifecycle boundaries.** Test provider disconnect, VM pause/resume and provider-instance replacement where applicable. Preserve canonical history, identify invalid local handles, and reconcile the original operation without automatic replay. Report cleanup that the provider cannot confirm. Do not manufacture a general remote job system to cover unsupported provider behavior.
- **R4.3 Package and audit the selected profile.** Record the control-host and guest package/tool identities separately. Inspect the affected actual logs/results and credential handling; verify start/stop ownership and documented rollback. Preserve user services, original journals and the debugger-observation lane. Reuse U7 tooling where its assumptions apply rather than copying the Linux payload into Windows.
- **R4.4 Close the slice.** Publish scoped completion evidence, practical configuration and remaining observed gaps. Run affected checks once; expand verification only for changed owners, failures or unresolved concerns. Do not describe this as universal Windows/provider parity.

Deliverable: a repeatable selected installation and an evidence-backed gap list from real use. The R4 scope may be reduced or expanded based on concrete R3 findings; a broad production platform is not a prerequisite for trying R3.

## 7. R5 and explicitly deferred work

Select the next provider from an actual task: direct x64dbg MCP, a WinDbg/DbgEng interface, another REA analysis provider or a dedicated research MCP server. Reuse the provider's supported execution interface. Write that provider's own small mapping and acceptance stages; use MCP only where it fits. Do not implement all diagram examples simultaneously.

Automatic discovery/understanding/registration, universal provider schemas, dynamic semantic inference, worker enrollment, scheduling, general command dispatch, automatic VM provisioning, arbitrary file browsing/transfers and global resource ownership remain deferred. Revisit an item only after a working workflow identifies a concrete gap and the user selects that work.

## 8. Minimum release checks and stop conditions

| Check | Required observation |
| --- | --- |
| Correct file and provider | Selected VM-local path/hash and provider instance match the approved binding; host/guest paths are not substituted |
| Actual analysis | A known fixture fact comes from the real selected analysis tool; a model statement or a mock planner is not evidence |
| End-to-end usability | The authenticated browser receives a real model answer citing the actual operation/evidence; history and retained follow-up remain usable |
| Truthful failure | Missing prerequisites, schema mismatch, provider failure, incomplete coverage and uncertain execution remain distinguishable |
| No ambiguous repeat | Duplicate intent, refresh, timeout, pause/resume and reconnect do not silently repeat an uncertain analysis |
| Scope and ownership | Only the selected files/tools and owned resources are used or released; no target execution/control capability is implied by static analysis |
| Compatibility | Affected existing observation and ordinary Assistant behavior remains valid; changed source/profile qualification is recorded explicitly |

R4 is complete for the selected profile. R5 is deferred until a concrete additional provider/task is selected; no general worker/discovery system is required. R3 connects the explicit R2 profile to the authenticated Assistant/model/UI loop and preserves the earlier debugger profile. Current source changes are qualified under R3 with archived predecessor bytes; original completion manifests retain their historical identities. R1 added only focused direct-provider qualification tools and evidence; it reused the user-prepared guest installation and did not execute the target, introduce a worker system or change the existing domain/model/UI implementation. R0 documents are preserved under [the R0 snapshot](integrations/urca/evidence/r1/r0-snapshot); their original validation remains historical rather than being rehashed to describe later implementation.
