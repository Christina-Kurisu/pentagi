# Research context and shared-resource ownership revision 1

Status: U1.2 context component frozen for dependent contract work; full `0.1.0` release and server/runtime qualification remain pending. [context.schema.json](context.schema.json) is a definitions library, not an admitted tool request at its root. It imports the exact common revision 1 recorded by [context-manifest.json](context-manifest.json); [the common component](manifest.json) is unchanged. The strict JSON profile and offline package/reference rules remain applicable.

## Reference ownership

| Reference or revision | Authoritative owner | Meaning and applicability |
| --- | --- | --- |
| `installation_ref` | Domain installation | Scope for project and canonical resource identities; selected by trusted endpoint/authority configuration, not an agent context field |
| `project_ref`, `project_revision` | Domain store/management | Investigation and current data-access boundary; a PentAGI flow, tenant row or model conversation is not this identity |
| `artifact_ref`, artifact digest/availability | Domain descriptor; original bytes retain their actual owner | Associated input/provenance, possibly unavailable or external; naming a file/digest does not attest a running executable |
| `target_ref`, `target_revision` | Domain store/management | Intended research subject and descriptor revision; enabled registration is not native target presence |
| `execution_context_ref`, `execution_revision` | Domain store/management | Selected environment/address-space description; environment and address-space references do not independently verify native correspondence |
| `research_session_ref`, `context_revision` | Domain store/management | Analysis context and aggregate expected revision, separate from MCP and provider-native sessions |
| `provider_binding_ref`, `binding_revision` | Domain provider management | Pinned qualified realization/context relation; not a raw native handle, provider URL, credential or MCP session |
| `realization_ref`, `qualification_ref` | Domain provider registry | Selected implementation and its qualification record; an opaque reference alone does not prove current capability/effect qualification |
| `resource_ref`, `resource_revision` | Installation-wide domain coordination | Canonical native-resource relation and current coordination metadata, shared across bindings/projects where legitimately provisioned |
| `coordination_domain_ref` | Domain coordination policy | Conservative set of potentially conflicting resources; not a native-exclusive lock |
| `owner_ref`, owner kind, cleanup description | Actual resource owner, recorded by trusted management | Descriptive ownership and explicit cleanup constraint; no transfer of control or cleanup permission merely from these fields |
| Process/debugger generations and native PID | Actual provider/environment, captured with basis | Observed native facts, not domain revisions or identity proof from PID/display-name equality |
| Verification/correspondence/partition basis references | Qualified producing/verification component | Scoped evidence for a declared relation at its qualified interval; source availability/currentness must not be invented |
| Record, producing operation/attempt and captured resource references | Domain record/provenance owner | Immutable historical association; not a new observation, transport receipt or authorization grant |

Domain IDs are opaque, case-sensitive and never silently recycled within the installation. All revisions use the frozen positive decimal-string vocabulary; overflow cannot wrap or reset an existing identity. Host, model, HTTP/MCP, provider-native, operation, attempt and evidence identities are correlated explicitly rather than substituted. One project can serve multiple permitted flows and sessions, and a session can use qualified bindings; this contract imposes no one-flow/one-project or one-session/one-native-process cardinality.

An artifact descriptor's subject/digest association is immutable under its reference, including an initially unknown digest. Replacing that association requires a new artifact reference and reconciled target/context revisions. Availability can change without relabeling different content as the same artifact. Historical records retain the old association; management/persistence must enforce this transition rule in later stages.

## Record shapes and dependency consistency

The fourteen definitions are `LiveContext`, `HistoricalAccessContext`, `ProjectRecord`, `ArtifactDescriptor`, `TargetRecord`, `ExecutionContextRecord`, `ResearchSessionRecord`, `ProviderBindingRecord`, `CoordinationPolicy`, `ResourceRecord`, `UnverifiedNativeIdentity`, `VerifiedNativeIdentity`, `NativeIdentity` and `RetainedRecordContext`. Every record is closed; optional historical assertions are explicit. The union/library definitions do not create a permissive extension point. Nullable native facts preserve unknowns without deleting known observations.

An agent-facing live context contains only project, target, execution context, research session, provider binding, expected context revision and expected binding revision. Caller-supplied principal, native-verification, provider URL, credential, native-handle or ownership fields are invalid. Resource/project descriptors are trusted-management/store shapes, not extra controls that a model can attach to an observation. Token/current-grant and management-wire contracts remain U1.3.

Resolve all live references through the current authoritative registry. Project, target, execution context, session and binding relationships must agree exactly; missing/cross-scope references are refused without disclosing another scope. Live use requires an active project/session/binding and an enabled target descriptor. These states describe domain admission, never whether a debugger is paused or a process exists. Provider/capability/effect qualification remains an additional gate in the owning later contracts.

`context_revision` belongs to the session's intended target/execution selection. Its target/execution revision snapshots must match the current descriptors. A changed artifact relation, environment, address space or intended target must advance/reconcile affected context or suspend it atomically; a half-updated descriptor cannot silently retarget an old request. Binding realization, qualification, native-context or canonical-resource reassignment requires a new binding revision or explicit invalidation. The first implementation must not migrate a live native session by editing an alias behind an unchanged revision.

Resource leases, reconciliation and currentness are checked independently of client context matching. Mutable coordination state is not frozen by a request's earlier revisions or cached discovery. Resolving matching domain IDs establishes declared context only, not native executable/generation identity or uninterrupted state. U1.4/U1.5 must bind the resolved realization/resource and current decisions to immutable admission/fencing; U2 must prove atomic persistence/concurrent behavior.

## Native identity and validity

`UnverifiedNativeIdentity` can retain known PID, generation, digest or address-space facts while leaving any missing fact null. `VerifiedNativeIdentity` requires positive PID, process generation, debugger generation, artifact digest, address-space reference and verification-basis reference. This deliberately strict initial profile does not permit a global verified label for incomplete identity. A provider that cannot support those facts remains unverified; specialized narrower verification would need an explicit qualified contract.

Those structural constraints do not themselves attest anything. A verified label/basis ID from a caller or provider payload is insufficient: qualified verification must bind the exact facts to the intended captured context and canonical resource. A known artifact/address-space conflict is not excused by permission to observe an unverified target. The reference cases distinguish a syntactically valid self-assertion from a trusted synthetic verification record; actual native attestation belongs to U4.

A verified snapshot is historical unless qualified checks support its current use. A live operation requiring verified identity refuses unverified or stale assessment. A permitted lab observation may proceed with explicitly allowed unverified identity; even a past verified snapshot needs that permission when currentness is unsupported. Permission never changes the facts or verification label into current native truth. Actual before/after checks, observation intervals, external changes and invalidation are provider/status/module contracts in U1.6/U1.7/U4.

If obtaining current verification itself requires provider/native work, that work is an authorized constituent of a fenced attempt, not free prerequisite I/O. This reference procedure receives an existing trusted synthetic assessment and does not perform such verification or grant its effects.

Native identity verification, resource correspondence and coordination partitioning are different relations. None implies either of the others or native exclusivity. A process ID, path, address, transport session or display-name match cannot establish a durable resource identity. Human/external changes can invalidate correspondence without changing a domain revision or emitting a reliable event.

## Shared resources and conservative partitions

Bindings naming the same canonical `resource_ref` share busy/quarantine state across aliases, projects and realizations. A fresh key, connection, binding name or project cannot bypass that state. Resource IDs are installation-wide coordination identities, while data access remains project/record scoped; a coordination denial must not reveal another project's records. Diagnostic lookup traces in the fixture are private test evidence, not client error fields.

Unknown native correspondence uses the installation's `unverified_coordination_domain_ref`. All potentially conflicting members of that fallback domain serialize and retain uncertainty together. A new unverified resource descriptor cannot invent a different domain to escape a busy or quarantined peer. This conservative policy may serialize more work than necessary; it does not make an unsupported independence claim.

A verified resource outside the fallback domain additionally needs current qualified correspondence and partition evidence. The partition basis must bind the installation, canonical resource, coordination domain and disjointness from the fallback set; its scope/generation must remain supported. A basis reference or operator-selected group name is not proof. Stale, missing or mismatched evidence refuses live use until reconciliation. Genuine disjointness can be qualified from appropriate environment/resource evidence; it is never inferred merely from different binding names or native handles.

The reference model checks current group members for reconciliation-required and active-operation state. This is a sequential contract predicate over a supplied snapshot, not a locking service, transaction, lease implementation, distributed snapshot or proof against a concurrent external actor. U2 implements and tests the actual atomic fence/coordination, and U4 qualifies the native correspondence and external-change limitations.

This gate applies to new live work. Current authorized lookup of an existing operation or retained data is not another admission attempt and must not be turned into reobservation or denied solely because its producing resource is now busy/quarantined. U1.4/U1.5 specify duplicate/lookup ordering separately.

`coordination_scope=domain_requests_only` never asserts native-exclusive access. Even a domain-owned description, current native identity or verified partition does not exclude other tools/humans. The first slice rejects requests for native exclusivity. Cleanup metadata does not authorize launch/attach/run/pause/termination, acquire ownership or release uncertainty. Actual resource owners and separately granted/qualified effects govern cleanup; service shutdown or lease expiry cannot implicitly stop an operator-owned debugger.

## Historical context

`HistoricalAccessContext` requires only a project reference and current record access. Its optional `asserted_context` is the complete captured live-context shape and must match that record exactly; it is not compared with current target/session/binding state. Direct live fields outside that assertion are invalid. A fresh grant can permit old data while revoked access remains denied; authority itself is supplied by the later independent current-grant gate.

`RetainedRecordContext` records the original project, operation, attempt, canonical resource, captured context and native-identity metadata. All project associations must agree. Historical eligibility does not consult current target, execution, session, binding, resource or native-attestation registries. An inactive project descriptor may still support authorized historical access; tombstoned identities must retain their original ownership rather than being reused.

Reading a historical record does not require the old native verification basis still to be reachable, and does not reattest its old label. Preserve the original claim, provenance and explicit missing-source/currentness limitations rather than turning retrieval into fresh verification. U1.8 owns representation bytes, digest pinning, source closure and availability; unavailable evidence cannot be replaced by another target observation. This component neither retrieves bytes nor creates a new research intent/provider effect.

## Evidence and implementation boundary

[The registry fixture](fixtures/context-registry.json) and [vectors](fixtures/context-vectors.json) are synthetic trusted-state examples. Access decisions, basis catalogs, partition/currentness witnesses and policy flags are harness inputs representing prior trusted checks, never fields accepted from an MCP caller. They do not implement authentication, native verification, a store, a scheduler or a management API.

[The independent harness](../../../integrations/urca/context/README.md) checks closed shapes, semantic relationships, unchanged input state and historical lookup separation. The Go SDK/schema engine checks a separately labeled, losslessly bundled validation schema; the published cross-file schema and raw artifact commitments remain distinct. Offline resolution permits only the pinned common and context resources, without URL retrieval.

U1.2 completes context/ownership specification only. U1.3 still freezes current authority and management, U1.4/U1.5 intent/fencing/lifecycle, U1.6/U1.7 actual observations, U1.8 evidence and U1.9 complete boundary/overload behavior. No live provider, native resource, signing key, database or server is created or acquired by these examples.
