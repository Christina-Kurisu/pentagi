# Current URCA architecture and implementation direction

Updated: 2026-12-12. The current direction is the user-confirmed simplified remote-provider design: reuse existing research MCP servers and native tools where their files and targets reside, with explicit provider bindings and small capability mappings. Deliver one usable file-analysis workflow before developing automatic capability discovery, semantic understanding or generalized provider management.

| Document | Purpose |
| --- | --- |
| [Remote-provider architecture](URCA_REMOTE_PROVIDER_ARCHITECTURE.md) | Current architecture, ownership, deployment placement and minimum first workflow |
| [Remote-provider implementation plan](URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md) | Ordered R0–R5 stages within the first U8 capability-expansion slice; first usable release at R3 |
| [Remote-provider design audit](URCA_REMOTE_PROVIDER_AUDIT.md) | Current-code findings, reuse decisions, remaining gaps and planning validation |
| [Planning validation](URCA_REMOTE_PROVIDER_PLANNING_VALIDATION.json) | Historical R0 identities; original public documents retained in [the R0 snapshot](integrations/urca/evidence/r1/r0-snapshot) |
| [R1 completion](URCA_R1_COMPLETION.md) | Actual Windows VM REA/headless IDA analysis, selected mapping, cleanup and validation |
| [R2 completion](URCA_R2_COMPLETION.md) | Canonical file-analysis profile, immutable intent, retained evidence and real VM/restart acceptance |
| [R3 completion](URCA_R3_COMPLETION.md) | Usable authenticated PentAGI/model/gateway/VM analysis with citations and retained follow-up |
| [R4 completion](URCA_R4_COMPLETION.md) | Provider-only release, repeatable installation, retained restart/rollback and offline history |
| [Code organization](URCA_CODE_ORGANIZATION.md) | Architecture-preserving file-analysis modules, compiled schemas and measured validation overhead |
| [Provider organization completion](URCA_PROVIDER_ORGANIZATION_COMPLETION.md) | Shared core utilities, capability contracts, isolated REA adapter and explicit typed provider registration |
| [U7 completion](URCA_U7_COMPLETION.md) | Qualified local debugger-observation implementation and actual acceptance scope |

The current architecture and plan supersede the future implementation direction in [the v0.4 architecture](URCA_v0.4_Architecture_and_Workflows.md) and [the U0–U8 plan](URCA_IMPLEMENTATION_PLAN.md). Those files remain historical inputs to recorded U0–U7 qualification. Their source/evidence hashes and completion records are preserved rather than rewritten to describe a different design.

R0 planning, R1 direct-provider qualification, R2 canonical file analysis, R3 PentAGI usability and R4 selected deployment repeatability are complete. R1 used the user-prepared Windows REA/IDA installation through a host-loopback QEMU forward and analyzed the selected VM-local benign fixture. Its acceptance is restricted to that local VM lab; encrypted/authenticated remote transport is not qualified. The additional `urca-file-analysis-v1` profile now exposes canonical file analysis and retained reads through the `urcafile` domain executable. The version-2 Assistant host now binds an authenticated owner/flow to that explicit file profile, produces a real cited model answer and uses retained facts for follow-ups. The selected provider-only package, stable private installation, compatible rollback, owned-service recovery and offline canonical history are implemented. R5 remains deferred until a concrete additional provider/task is selected. R2 preserves the R1 document revisions under [predecessor documents](integrations/urca/evidence/r2/predecessor-documents); the R2 saved verifier identifies that historical profile. No universal worker was introduced, and the computer shutdown request remains canceled.

R3 changes the host/UI under a new qualification and preserves predecessor bytes in [the source snapshot](integrations/urca/evidence/r3/predecessor-sources). Use the [R3 saved verifier](integrations/urca/fileassistant/verify.py) for the historical R3 acceptance; historical U7/R1/R2 manifests still identify their original source versions.

[Provider organization verification](integrations/urca/organization/verify.py) is the current successor-aware acceptance entry point. It checks shared core/capability/provider boundaries, current source and regression evidence, then checks [the earlier refactor](integrations/urca/refactor/check.py) and [R4 saved verification](integrations/urca/filedeployment/verify.py) with explicit archived revisions of changed files. The R4 release package is unchanged; old stage verifiers remain tied to their recorded source bytes. See [the module and extension guide](urca/ORGANIZATION.md) for manual provider registration and configuration compatibility.

The user will perform manual acceptance after implementation stages finish. Automated checks continue during development. The [prepared final test cases](URCA_FINAL_ACCEPTANCE_TEST_CASES.md) cover D1–D7 and the explicit D8/D9 decisions. D5 live acceptance and the guest workload portion of [D7 workstation qualification](URCA_D7_WORKSTATION.md) remain pending. The real Qwen model passed integrated synthetic citation checks.

[D8 capability review](URCA_D8_CAPABILITY_REVIEW.md) deferred expansion because the current workflow fits the existing profile. [D9 delegation review](URCA_D9_DELEGATION_REVIEW.md) found no operator step to eliminate. Delegated remains disabled.

The [D7 64K profile](URCA_D7_64K.md) adds opt-in budgets and a larger excerpt control. Manual remains the default. The restored guest instance differs from the saved D5 binding and needs requalification before live acceptance.
