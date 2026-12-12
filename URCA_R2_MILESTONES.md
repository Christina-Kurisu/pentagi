# R2 — canonical file-analysis operation

Status: complete for the selected local VM file-analysis profile, 2026-12-11. All milestones passed for one explicitly configured REA/IDA provider and the user-selected VM-local fixture. [Completion](URCA_R2_COMPLETION.md) and [validation](URCA_R2_COMPLETION_VALIDATION.json) record the acceptance. [R1](URCA_R1_COMPLETION.md) supplies concrete contracts and provider evidence; PentAGI/model/UI integration remains R3.

| Milestone | Implementation | Required exit | State |
| --- | --- | --- | --- |
| R2.1 Static-file contract and preserved baseline | Explicit `urca-file-analysis-v1` profile, separate intent prefix, artifact/environment/provider context and declared effects | Strict vocabulary/default/authority tests, sealed operator configuration and R1/U7 source identities | Complete |
| R2.2 Selected remote REA adapter | Existing Go MCP SDK, five selected input schemas, bounded responses and disabled retry mechanisms | Real IDA fact/source evidence; schema/provider/hash refusal controls | Complete |
| R2.3 Owned provider lifecycle | Transactional dispatch fence, serialized provider instance and identity-checked headless cleanup | Existing/busy/changed/GUI/replaced sessions, lost response and cleanup failure checks | Complete |
| R2.4 Canonical execution and retention | Three-tool authenticated domain surface, durable immutable intent, independent outcomes and digest-bound byte paging | Same key/lookup/evidence never re-execute; restart recovery, retained results and failed-source-write tests | Complete |
| R2.5 Real qualification and handoff | Generic MCP client through the domain to actual VM REA/IDA, then owned domain restart | Actual canonical fact/evidence/cleanup, retained restart and negative controls, 16 race-tested packages, 20 source faults and four verifier faults detected | Complete |

The selected lab remains host-loopback HTTP; R2 does not claim encrypted remote deployment. Reuse the user-prepared REA/IDA installation, do not execute the target or control the debugger, and do not shut down the computer. Introduce no universal worker or automatic capability-understanding framework. The additional domain profile uses fixed operator-owned configuration and a private bearer reference; R3 will bind authenticated PentAGI users and flows to it.
