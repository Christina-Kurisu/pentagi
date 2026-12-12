# URCA architecture v0.5: simplified remote research providers

Status: current design, 2026-12-11; runtime changes are planned. This document follows the user-confirmed remote-provider diagram and supersedes the future direction of [v0.4](URCA_v0.4_Architecture_and_Workflows.md). Document version 0.5 does not change an implemented capability contract, protocol version or release identity. See [the current index](URCA_CURRENT.md), [implementation stages](URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md) and [source audit](URCA_REMOTE_PROVIDER_AUDIT.md).

## 1. First make one workflow usable

The first new outcome is a real PentAGI answer about a selected file that remains inside an analysis VM. An existing REA MCP server in that VM opens the file, invokes one supported analysis workflow and supplies evidence. A small URCA adapter maps that workflow into one canonical operation. PentAGI receives bounded facts and evidence references and answers the user's question.

Existing MCP servers and native research tools are remote execution providers. Each implementation retains its own local execution model, tool dependencies and session lifecycle. The first version uses explicit configuration and a small reviewed mapping for the operations needed by that workflow.

Automatic provider discovery, semantic interpretation of arbitrary tools, automatic capability registration, generalized provider management, a universal execution worker, worker enrollment, fleet scheduling and a new general execution protocol are deferred. `tools/list` may verify the names and schemas of manually selected tools; it does not infer their semantics, grant authority or expose the complete provider catalog to the model.

## 2. Architecture and placement

```mermaid
flowchart TB
    subgraph Central[Central control machine]
        P[PentAGI: reasoning and investigation]
        G[agentgateway: MCP access and routing]
        subgraph Domain[Research Domain Server]
            M[Research MCP interface]
            C[Domain core: capabilities, sessions, operations and evidence]
            I[Remote provider integration: clients, adapters and bindings]
            M --> C --> I
        end
        P <-->|MCP| G
        G <--> M
    end
    subgraph StaticVM[Analysis VM]
        R[Existing REA MCP server]
        T[Installed analysis providers]
        A[(VM-local artifacts and projects)]
        R <--> T
        R <--> A
    end
    subgraph DebugVM[Debugging environment]
        X[Existing x64dbg MCP server]
        D[x64dbg and selected process]
        X <--> D
    end
    subgraph OtherVM[Additional environment: later]
        O[Dedicated MCP server or native adapter]
        N[Research software and local targets]
        O <--> N
    end
    I <-->|Protected provider connection| R
    I <-->|Qualified provider connection| X
    I -.-> O
```

The diagram shows logical responsibilities and example locations. It does not require a separate VM for every provider. Multiple providers may share an environment when their resource ownership and access permit it. The implemented original-wire ingress remains part of the central canonical route where its compatibility behavior is required; the diagram does not remove that shim or move canonical traffic around the gateway.

REA belongs beside the files and tools needed for its selected workflow. For the intended Windows-file workflow, its runtime and appropriate dependencies run inside the Windows VM. A Linux analysis environment is also a valid provider location for compatible tools and admitted artifact copies. Paths are local to the serving provider; network reachability does not grant filesystem access.

## 3. Responsibility boundaries

| Component | Owns | First-version implementation direction |
| --- | --- | --- |
| PentAGI | User/flow authorization, investigation, conversation, model calls and interpretation | Reuse the current URCA Assistant entry and add the selected file-analysis profile |
| agentgateway | MCP transport, access policy, authentication and routing | Preserve the central route; add downstream routing only when actually needed |
| Research MCP interface | Named canonical contracts, input validation and bounded output | Expose the small manually configured capability set; retain existing debugger profile compatibility |
| Research Domain Core | Canonical identity, capability meaning, research sessions, operation coordination, evidence and normalization | Extend only what the selected file workflow requires; reuse durable intent and outcome handling |
| Remote provider integration | Explicit provider bindings, selected tool/schema checks, input/output mapping and native session references | Add a focused full-REA file-analysis adapter beside the existing debugger adapter |
| Existing provider | Local file admission, analysis engine sessions, projects, tool processes and provider evidence | Reuse existing REA, MCP, SDK, API or CLI behavior rather than rebuilding it |
| Operator/environment owner | Provider installation, VM lifecycle, file placement and installed tool availability | Start with a documented provider-specific setup and an admitted sample |

Operation coordination means deciding which explicitly bound provider may perform the requested operation, checking context and access, coordinating a shared provider session/resource, tracking the outcome and reconciling known state. It does not introduce worker placement, a scheduler or a new remote job system. A provider binding selects an endpoint or supported interface directly.

Native software can use an existing remote API, an existing MCP bridge or a small provider-specific adapter. An SDK or CLI that is accessible only inside a VM needs an interface there. It does not need a universal worker implementation or an artificial MCP wrapper when an appropriate existing remote interface already exists.

## 4. Minimum explicit provider binding

These are design obligations, not a new implemented JSON schema. R1 selects the concrete provider tools; R2 defines only the fields needed by that selection, reusing existing domain references where applicable.

| Binding information | Purpose |
| --- | --- |
| Provider reference and supported profile/version | Identify the manually reviewed implementation and mapping |
| Endpoint/interface and protected connection reference | Reach the intended service without embedding credentials in model input |
| Credential reference where the chosen interface needs it | Keep secrets in private serving-process configuration |
| Environment, workspace and provider-instance reference | Distinguish files and local sessions across machines and restarts |
| Selected artifact reference, provider-local absolute location and expected content hash | Bind the operation to the intended bytes; avoid host/guest path substitution |
| Selected tool names, relevant schemas and mapping | Admit only the operations used by the first workflow |
| Ownership, serialization and bounds | Define which local session may be opened/released and the permitted operation limits |

The first provider can be fixed to one tenant/user/flow, one workspace and one artifact. Manual configuration is sufficient. A UI artifact browser, automatic file transfer and automatic registration are not prerequisites. If a file must be copied, copying and destination hash verification are explicit setup actions; they are not implicit path resolution.

A full REA server can advertise many unrelated tools. The new adapter checks the manually selected subset by name and relevant schema rather than requiring the old three-tool debugger catalog or approving everything returned by discovery. A changed selected schema/profile requires a mapping update; unrelated catalog additions do not automatically add agent capabilities.

## 5. First end-to-end file-analysis workflow

1. The operator starts one existing REA instance in the analysis VM, verifies one installed analysis provider and selects a small benign file in an admitted local workspace. R1 records the actual supported analysis tool and expected fact to test; it does not assume Ghidra or IDA is already available.
2. The provider is reachable through a protected, explicitly configured connection. A VM-local loopback endpoint through a verified tunnel is a simple candidate. REA's HTTP mode alone is not treated as a new remote multi-user authority boundary.
3. The user asks about the selected artifact through PentAGI's URCA Assistant. The host supplies the artifact/context binding and operation key; the model does not choose credentials, endpoint, arbitrary paths or generic commands.
4. One canonical selected-artifact analysis operation, with working name `artifact_inspect`, maps to existing REA session opening, one selected read-only analysis request and bounded evidence retrieval. The final name and result contract are established in R2. It must produce at least one independently checkable analysis fact, not merely echo a filename or hash.
5. REA validates its local artifact and invokes its existing provider. Opening analysis can create project files, launch a tool and change provider session state even when target bytes are not modified. The mapping declares those effects and releases only resources owned by this workflow. It must not save or close an externally owned IDA GUI database.
6. URCA retains the operation outcome, artifact identity, provider/profile, normalized facts, limitations and original provider evidence or an explicitly available reference. Private provider handles remain scoped to their provider instance; canonical references remain owned by URCA.
7. PentAGI receives bounded facts marked as untrusted data and produces a readable answer citing the actual operation and evidence. A follow-up about retained facts reads the existing result without starting another analysis.

REA continues to interpret its native engine output. The integration maps its existing structured facts and preserves provenance; it does not duplicate REA's binary parsers or analysis algorithms. Raw captures and analysis databases are not automatically inserted into model context or copied to the control host.

## 6. Minimum continuity and failure behavior

Retain the existing durable intent, operation-key and outcome distinctions. A lost connection or paused VM does not establish that analysis never started. An uncertain operation is reconciled through known operation/provider state where supported, or remains explicitly uncertain; it is not automatically reissued or moved to another provider.

Canceling an Assistant turn, requesting provider cancellation, releasing a provider session and stopping a target are different outcomes. Report the actual supported behavior. A changed provider instance invalidates its old native handles while retained canonical evidence remains historical evidence.

The implemented observation contract limits operation time to five seconds, and the current host turn to 180 seconds. File analysis cannot inherit those budgets without checking a real cold open and query. R1 measures the selected small workflow; R2/R3 choose bounded capability-specific behavior. If a valid operation outlives delivery or a turn, retain its reference and expose pending/unavailable status with later lookup; do not repeat `open_binary` or extend all legacy timeouts globally.

A full REA server's shared session is a real resource. The first binding uses one controlled provider instance and serializes its open/query/close workflow. It does not infer independent native sessions from separate MCP transport sessions, flow IDs or users. Multi-user provider sharing and cross-provider correlation follow observed needs.

## 7. Compatibility and subsequent iteration

U0–U7 remain qualified for their recorded debugger-observation scope. The current five-tool catalog, observation port, live/PID-bound context, fixed debugger adapter and local supervisor are reuse candidates, not proof that full-REA file analysis already works. Add a versioned static-analysis profile and the minimum typed boundary needed by it; do not use dummy PIDs, overwrite old contracts or silently weaken existing catalog checks.

The mixed internal/external REA recipe remains an optional qualified composition example. A simple remote REA file provider does not require a host-side component worker, a debugger endpoint or both provider kinds in its deployment. The new deployment profile must support an externally managed provider without starting or stopping that provider as a local Linux child.

Additional providers such as x64dbg directly, WinDbg/DbgEng or a dedicated research server are separate, need-driven integrations. Kernel, Hyper-V, target execution, arbitrary commands, fleet management and automatic capability understanding are outside the first file-analysis slice. Broader capability discovery and registration are revisited after the first usable workflow exposes concrete gaps.
