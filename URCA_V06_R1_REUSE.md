# Repository reuse for the dedicated Research Domain MCP Server

**12 December 2026** · [Architecture](URCA_V06_R1_ARCHITECTURE.md) · [Design audit](URCA_V06_R1_AUDIT.md) · [Original mapping, sections 13.2–13.2.2](URCA_v0.6-R1_Architecture_and_Workflows.md#132-repository-reuse-foundation-and-component-map)

**Use the existing Go RDS as the application, REA as the primary research implementation and design reference, and agentgateway as the access layer.** Keep the existing host, MCP SDK, SQLite adapter and qualified provider integrations. The first dedicated server can build on these without adding another framework. The main work is connecting existing components under consistent contracts while preserving profile-specific behavior.

The tables below follow the original mapping in order. “Keep” identifies code already in the checkout. “Consume” uses an existing service or library. “Adapt” identifies a design or test case worth transferring after compatibility review. “Defer” identifies an optional dependency with no demonstrated gap in the first profile.

## 1. Source and version boundaries

| Source | What was checked | Reuse decision |
| --- | --- | --- |
| PentAGI and URCA at `4309718c0` plus current working changes | [Host](backend/pkg/urca/runtime.go), [independent Go module](urca/go.mod), [server organization](urca/ORGANIZATION.md), [local license](LICENSE) | Keep the host and domain in separate modules. The uncommitted provider organization is part of this review. HEAD alone does not reproduce it. |
| agentgateway at `51882729b20d7b99d4197551457bce75c2ba89dc` | [Router](../agentgateway/crates/agentgateway/src/mcp/router.rs), [license](../agentgateway/LICENSE), [selected file route](integrations/urca/filedeployment/deploy.py), [observation ingress](urca/internal/adapters/gateway/ingress.go) | Consume the existing executable. Preserve the file route's credential forwarding and zero retries, and the observation route's separate compatibility handling. |
| Local REA at `e77c419922491173d9566151d8a949d2f3a12a97` | [Package version 7.0.0](../rea/package.json), [license](../rea/LICENSE), [dependency notices](../rea/THIRD_PARTY_NOTICES.md) and TypeScript sources below | Reuse selected components where already integrated. Keep the remaining source as a reference until an extraction has a specific consumer. |
| Windows REA in the recorded file workflow | [Recorded provider qualification](URCA_R1_COMPLETION.md) and [adapter checks](urca/internal/providers/rea/adapter.go) | Consume the qualified 7.1.0 service for the selected environment. The local 7.0.0 checkout is a different version. Substituting it would fail the adapter's identity checks. |

Relative links into `../rea` and `../agentgateway` refer to the sibling checkouts. The selected deployment and the source tree are separate evidence. Any copied component needs its exact revision, dependency closure, applicable notices, compatibility tests and a maintenance owner.

### Two existing REA reuse paths

- **Service reuse.** The file server uses the [Go REA adapter](urca/internal/providers/rea/adapter.go) and [reviewed native schemas](urca/internal/providers/rea/tools.json). REA retains native engine management. The RDS checks the mapping and keeps the operation and evidence records.
- **Component reuse.** The [existing component worker](integrations/urca/extensions/component-worker.mjs) loads selected compiled REA observation and serialization modules through a private process boundary. The [U6 assessment](URCA_U6_REUSE_ASSESSMENT.md) records the rationale and limits. Preserve this integration where required by the observation profile. The file profile has no dependency on that worker.

This split avoids rewriting the TypeScript application in Go or introducing a second owner of an existing session.

## 2. Disposition of the 11 repository groups in section 13.2

| Original group | Decision for the dedicated server |
| --- | --- |
| Existing RDS implementation | **Keep.** Use [urcafile](urca/cmd/urcafile/main.go) for the first application boundary. Preserve [urcaextend](urca/cmd/urcaextend/main.go) as the observation reference and compatibility path. |
| REA | **Consume and adapt.** Preserve both working paths above. Use the local evidence, capability and selection designs selectively. |
| ToolHive | **Defer embedding.** Its [vMCP package guide](https://github.com/stacklok/toolhive/blob/main/docs/arch/vmcp-library.md) identifies separable client, health, session, auth, aggregation and routing packages. Evaluate a package only against a demonstrated connectivity gap. |
| Official MCP SDKs | **Keep.** The [Go SDK](https://github.com/modelcontextprotocol/go-sdk) is already pinned at v1.9.0 in the [domain](urca/go.mod) and [host](backend/go.mod). Use the [TypeScript SDK](https://github.com/modelcontextprotocol/typescript-sdk) only within an appropriate TypeScript component. |
| FastMCP | **Defer.** [FastMCP](https://github.com/PrefectHQ/fastmcp) is a Python option if a separate component needs it. The current server already has Go protocol support. |
| re-mcp | **Reference only.** [Repository](https://github.com/jtsylve/re-mcp). Examine provider-local lifecycle and isolation only if a concrete provider needs them. No backend compatibility or thread guarantees are established here. |
| Kubernetes MCP Server | **Adapt the registration idea.** Its [toolset registry](https://github.com/containers/kubernetes-mcp-server/blob/main/pkg/toolsets/toolsets.go) groups and validates named toolsets. Group RDS operations by explicit profile while retaining local immutable registration and policy. |
| Reversecore MCP | **Reference only.** Its [project overview](https://github.com/sjkim1127/Reversecore_MCP) describes tool organization and result handling. No additional server runtime or storage layer is selected. |
| Rei | **Reference only.** Its [case workflow](https://github.com/rootcastleco/Rei-Reverse-engineer) provides examples of case verification, reporting and export. Revisit for portable evidence if requested. |
| brood-box | **Reference only.** ToolHive's [embedding guide](https://github.com/stacklok/toolhive/blob/main/docs/arch/vmcp-library.md) points to [brood-box](https://github.com/stacklok/brood-box) as an embedding example. It supplies no required URCA runtime. |
| x64dbg MCP, WinDbg/DbgEng integrations | **Preserve the recorded observation scope.** [U7 evidence](URCA_U7_COMPLETION.md) covers a particular local integration. The [upstream x64dbg MCP project](https://github.com/duty1g/x64dbg-mcp-server) and other native interfaces require their own scope checks for any additional mapping. |

**ToolHive compatibility finding.** The RDS module declares Go 1.26.5 and MCP Go SDK v1.9.0. [ToolHive v0.78.1](https://github.com/stacklok/toolhive/blob/v0.78.1/go.mod) declares Go 1.27.0 and SDK v1.9.1. Direct adoption of that tag would change the build baseline. If many providers later require shared health or session management, compare a pinned candidate against the existing SDK client using the same fixtures. Verify toolchain, dependency changes, identity propagation, session isolation, timeouts and duplicate prevention. Keep semantic qualification in the Core regardless of client library.

## 3. Cross-check of the 14 component mappings in section 13.2.1

| RDS component | Existing implementation or reference to reuse | Work specific to the RDS |
| --- | --- | --- |
| MCP protocol, transport, discovery, registration, dispatch | Keep the Go SDK and [file](urca/internal/fileanalysis/mcp.go) and [observation](urca/internal/adapters/mcp/server.go) handlers. | Project profile-specific names, schemas, authority and results. Preserve both host catalog checks. |
| Capability definitions and registry | Keep [function schemas](urca/internal/capabilities/functionanalysis/contract.go) and [runtime definitions](urca/internal/capabilities/runtimeobservation/contract.go). Adapt [REA declarations](../rea/src/composition/capabilityDeclarations.ts) and the toolset grouping idea. | Link each definition to its handler, contract version, effects and exposure policy. Keep provider advertisements separate. |
| Capability implementations and provider contracts | Keep the [inspection port](urca/internal/capabilities/functionanalysis/provider.go) and [observation port](urca/internal/ports/ports.go). Consult [REA's provider interfaces](../rea/src/ports/AnalysisProvider.ts). | Decide the minimum facts and guarantees for each operation. Keep useful provider-specific distinctions. |
| Input and execution processing | Keep [immutable admission](urca/internal/core/submission.go) and [dispatch](urca/internal/core/execution.go). Use [REA inspection](../rea/src/application/ArtifactInspectionExecution.ts) and [direct analysis](../rea/src/application/DirectAnalysis.ts) as provider-side references. | Preserve authority, resource conflicts, attempts and uncertain outcomes across composition. |
| Output processing | Keep [bounded projection](urca/internal/core/query.go). Adapt overflow and continuation cases from [ToolResultDelivery](../rea/src/server/ToolResultDelivery.ts). | Distinguish successful work from failed delivery and preserve references when retained. |
| Research identity and context | Keep [binding checks](urca/internal/core/types.go) and [reference validation](urca/internal/application/references.go). Consult [REA artifact identities](../rea/src/domain/artifactIdentity.ts) and [target resolution](../rea/src/application/BinaryTargetResolver.ts). | Distinguish content identity from a particular occurrence, environment, owner and execution context. |
| Sessions and operation state | Keep [file recovery](urca/internal/core/service.go) and [observation recovery](urca/internal/application/app.go). Study [BinarySession](../rea/src/application/binary/BinarySession.ts), [SessionProviderRouter](../rea/src/application/binary/SessionProviderRouter.ts) and [snapshot validity](../rea/src/application/binary/AnalysisSnapshotCache.ts). | Record binding validity independently of transport and native state. Revalidate affected claims after change. |
| Evidence construction and retention | Keep [durable reads](urca/internal/application/evidence.go). Adapt [evidence validation](../rea/src/domain/evidence.ts), [ledger rules](../rea/src/application/investigation/EvidenceLedger.ts) and [read/write separation](../rea/src/application/investigation/InvestigationRecordPort.ts). | The ledger uses in-memory maps. Preserve durable RDS storage, project access, lineage, historical availability and correlation validity. |
| Provider registry and semantic selection | Keep the [typed factory registry](urca/internal/providers/registry.go). Consult [REA candidate selection](../rea/src/application/binary/AnalysisProviderRegistry.ts) and [routing](../rea/src/application/binary/SessionProviderRouter.ts). | Track qualification per operation and version. Keep readiness and target support distinct. Honor existing native bindings. |
| Provider connectivity and discovery | Keep [the downstream MCP client](urca/internal/providers/rea/adapter.go). Evaluate the optional vMCP client and health packages only if needed. | Compare advertised schemas to approved mappings and limit discovery to authorized endpoints. |
| Native/internal provider integration | Keep [component integration](urca/internal/adapters/component/component.go) and [existing composition](urca/internal/adapters/composition/composition.go). | Keep resource ownership, contributor outcomes and provenance explicit. |
| Persistence and infrastructure | Keep [storage ports](urca/internal/ports/ports.go), [SQLite](urca/internal/adapters/sqlite/store.go) and [platform utilities](urca/internal/platform). | Preserve storage limits and private data boundaries. Define any additional retention or sharing semantics in the domain. |
| Composition and lifecycle | Keep [explicit provider construction](urca/internal/fileanalysis/deployment.go) and the existing commands. Consult [REA factories](../rea/src/composition/binary.ts). | Wire the selected profile, reconcile interrupted work and distinguish read readiness from execution readiness. |
| Governance and assurance | Keep [the organization verifier](integrations/urca/organization/verify.py) and [extension tests](urca/internal/fileanalysis/deployment_test.go). Adapt cases from [REA ledger tests](../rea/src/application/investigation/EvidenceLedger.test.ts) and [result delivery tests](../rea/src/server/ToolResultDelivery.partialRetention.test.ts). | Test profile compatibility, conflicting submissions, partial evidence, revoked access, interrupted delivery and historical reads. |

## 4. Where to write new code

1. **An existing operation fits.** Use the working path unchanged if the profile, provider version, authority, effects and evidence guarantees still match.
2. **A new provider fits an existing operation.** Reuse the public contract and lifecycle. Implement only the missing adapter, reviewed binding and conformance tests. The [fixture integration](urca/internal/fileanalysis/deployment_test.go) demonstrates this boundary.
3. **A new action has different semantics.** Reuse the transport, journal and evidence mechanisms. Define the narrow operation contract and compatibility policy that are missing. For example, an assembly-only result cannot satisfy the current [required pseudocode field](urca/internal/capabilities/functionanalysis/result.json).
4. **A question spans providers.** Keep the observations separate. Add the minimum identity, access, validity and provenance rules needed to support a justified relationship. Leave an unresolved relationship explicit.

The first implementation task should exercise an existing profile through an independent MCP client with a fixture, then verify duplicate handling and offline history. Use that result to identify missing application wiring before introducing new dependencies. External sources above were reviewed at the level indicated. No new library was installed, source copied, provider executed or general compatibility certified by this review.
