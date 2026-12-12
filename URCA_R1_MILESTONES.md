# R1 — REA inside the VM analyzing a local file

Status: complete for the selected local VM provider baseline, 2026-12-11. The user authorized R1 implementation and completion of its milestones. This breakdown was written before implementation; its state and exits below reflect actual acceptance. See [completion](URCA_R1_COMPLETION.md) and [verification](URCA_R1_COMPLETION_VALIDATION.json). Domain integration and the PentAGI model/UI loop remain R2/R3.

| Milestone | Deliverable | Exit evidence | State |
| --- | --- | --- | --- |
| R1.1 Environment and preserved baseline | Identify the existing analysis VM, REA/runtime and installed providers; retain predecessor source/evidence identities | Windows x64 REA 7.1.0 identity, existing QEMU loopback forward and strict saved-only U7 preservation check | Complete |
| R1.2 Existing guest REA and selected connection | Reuse the user-prepared Windows REA/IDA installation and selected local VM connection | Actual MCP initialization, SDK 2.4.0, protocol 2025-11-25 and headless IDA availability | Complete for host-loopback local lab only; no encrypted/authenticated remote transport qualification |
| R1.3 Explicit artifact and operation mapping | Select one VM-local benign file, one analysis provider, named open/query/evidence/cleanup tools and schemas | User-selected absolute path, independent fixture hash/source and five-tool schema/effect mapping | Complete |
| R1.4 Actual open/query/evidence/cleanup | Execute the selected workflow, retain actual results and verify the expected fact | Real IDA pseudocode/assembly, retained evidence, phase times/output sizes, missing-file refusal and provider-confirmed owned cleanup | Complete; cold-start cost is not independently isolated |
| R1.5 Handoff and validation | Publish repeatable qualification tools, scoped checks, completion and R2 binding input | Seven runner tests, three checker tests, fifteen source-fault detections, acceptance hashes and predecessor verification | Complete |

Use the existing REA MCP server and its analysis providers. Introduce no universal worker, automatic capability registration, arbitrary command interface or target execution/debugger-control capability. Keep the running debugger and unrelated VM resources under their existing ownership. The computer shutdown request remains canceled.

Initial discovery found only the debugger port and no usable guest shell. The user subsequently prepared REA connected to IDA and supplied `http://127.0.0.1:8765/mcp`, then selected `C:\Users\test\Downloads\pentagi-rea-observe-x64.exe`. Reusing that existing installation removed the need for guest deployment access or a new package install. The selected QEMU listener is bound to host loopback; HTTP is unencrypted and no bearer credential was supplied. Wider network deployment, independent guest attestation and complete process/filesystem cleanup remain unqualified.
