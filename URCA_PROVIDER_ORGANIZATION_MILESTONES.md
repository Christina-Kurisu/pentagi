# Research Domain Server organization milestones

The architecture remains PentAGI → agentgateway → Research Domain Server → existing remote providers. The server keeps its existing file-analysis and debugger-observation MCP profiles, input schemas, immutable intent codecs, private state, uncertainty handling and ownership boundaries. This work changes internal organization and adds explicit provider registration; it introduces no worker, scheduler or automatic tool interpretation.

| Milestone | Deliverable | Acceptance |
| --- | --- | --- |
| O1 Baseline and preservation | Preserve changed source revisions and record existing acceptance | Saved predecessor verification passes; current architecture and public contract identities are recorded |
| O2 Core and capability modules | Provider-independent operation lifecycle, evidence utilities and binding; function-analysis contracts and runtime-observation definitions | Shared core contains no REA/IDA protocol assumptions; existing canonical tools and intent bytes remain compatible |
| O3 Provider isolation and registration | REA/IDA adapter owns native configuration, schemas, lifecycle and translation; explicit typed registry and composition | Existing flat configuration still works; explicit adapter selection works; unknown/duplicate/unsupported registrations are refused before dispatch |
| O4 Capability output validation and extension proof | Function-analysis owns normalized result validation; a second test-only MCP adapter uses the same capability and core | Public MCP tests cover canonical input/output, evidence, deduplication, restart, offline history and invalid output without REA-shaped responses |
| O5 Compatibility and closure | Race tests, builds, meaningful disposable-copy faults, preserved acceptance and operational documentation | Both existing profiles remain compatible; no live qualification or deployment is claimed from fixtures; completion evidence records actual scope |

Each milestone will be marked with its observed result in the completion document. The second provider in O4 is an isolated test fixture and adapter registered only in tests. It proves extensibility without inventing a production provider protocol or claiming a new real-provider qualification. Existing debugger provider admission stays in its qualified profile; its canonical capability definitions move behind a focused module without merging its authorization model with the file profile.
