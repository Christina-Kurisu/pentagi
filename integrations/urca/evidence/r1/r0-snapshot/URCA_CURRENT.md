# Current URCA architecture and implementation direction

Updated: 2026-12-11. The current direction is the user-confirmed simplified remote-provider design: reuse existing research MCP servers and native tools where their files and targets reside, with explicit provider bindings and small capability mappings. Deliver one usable file-analysis workflow before developing automatic capability discovery, semantic understanding or generalized provider management.

| Document | Purpose |
| --- | --- |
| [Remote-provider architecture](URCA_REMOTE_PROVIDER_ARCHITECTURE.md) | Current architecture, ownership, deployment placement and minimum first workflow |
| [Remote-provider implementation plan](URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md) | Ordered R0–R5 stages within the first U8 capability-expansion slice; first usable release at R3 |
| [Remote-provider design audit](URCA_REMOTE_PROVIDER_AUDIT.md) | Current-code findings, reuse decisions, remaining gaps and planning validation |
| [Planning validation](URCA_REMOTE_PROVIDER_PLANNING_VALIDATION.json) | Document/source identities, link checks and preserved predecessor verification |
| [U7 completion](URCA_U7_COMPLETION.md) | Qualified local debugger-observation implementation and actual acceptance scope |

The current architecture and plan supersede the future implementation direction in [the v0.4 architecture](URCA_v0.4_Architecture_and_Workflows.md) and [the U0–U8 plan](URCA_IMPLEMENTATION_PLAN.md). Those files remain historical inputs to recorded U0–U7 qualification. Their source/evidence hashes and completion records are preserved rather than rewritten to describe a different design.

R0 is this documentation and source-audit task. R1–R5 are planned, not implemented or deployed. No remote worker system, guest installation, provider invocation, application migration, VM control or computer shutdown is authorized or performed by this planning update.
