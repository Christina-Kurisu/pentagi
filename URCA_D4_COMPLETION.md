# D4 Capabilities and provider registration

**Completed on 12 December 2026 with fixtures.** The public inventory remains three file tools and five observation tools. All registration remains explicit. No additional real provider, credential, network destination, public operation or background discovery was introduced.

[Derived catalog](integrations/urca/evidence/d4/catalog.json) · [Race and host comparisons](integrations/urca/evidence/d4/run.txt) · [Mutation results](integrations/urca/evidence/d4/mutations.txt) · [Manifest](URCA_D4_COMPLETION_VALIDATION.json) · [Stage plan](URCA_V06_R1_IMPLEMENTATION_PLAN.md)

## D4.1 Reviewed operation inventory

The [verifier](integrations/urca/d4/verify.py) derives the inventory from the file definition and U2 catalog. It compares both host copies, all active compiled observation inputs and the original observation schema hashes. File input hashes use compact sorted JSON. Observation compiled hashes cover file bytes. The host tests separately verify the wire metadata and schemas.

### File profile urca-file-analysis-v1

The [file profile](urca/internal/capabilities/functionanalysis/profile.json) version 1.0.0 uses the shared capability metadata urca.artifact.inspect on all three tools. Each tool uses its own named input schema. The [file handler](urca/internal/fileanalysis/mcp.go) authenticates the configured bearer owner. All three require the bound project, artifact, environment, provider binding and revision. The file gateway exposes only the configured MCP route. Requests are capped at 16 KiB and tool result bodies at 48 KiB.

| Public alias | Input and result | Owner, prerequisites and effects | Limits and proof |
| --- | --- | --- | --- |
| artifact_inspect | File intent v1 with key, capability, context, procedure, bounds and delivery. Returns an operation with optional [selected facts](urca/internal/capabilities/functionanalysis/result.json). | Core Submit invokes the selected function provider. May read the artifact, change provider session state, start analysis and write its workspace. Target execution and debugger control are excluded. Requires execution admission. | 180 s maximum operation, 15 s cleanup, 20 s delivery wait, 16 KiB maximum inline, 64 operations. [Provider and substitution tests](urca/internal/fileanalysis/deployment_test.go). |
| operation_get | Context and one operation or client key selector. Returns a projected operation. | Core Get checks scope. Retained reads work in history mode and require no provider. | Original inline limit applies, default 8 KiB. [Continuity tests](urca/internal/fileanalysis/service_test.go). |
| evidence_read | Context, reference, expected SHA-256, offset and limit. Returns a base64 page with offsets and digest. | Core Read checks metadata, ownership and stored bytes. Read-only access to a retained capture. | 16 KiB pages, 2 MiB per envelope and 32 MiB blob store. [Restart and paging proof](urca/internal/fileanalysis/deployment_test.go). |

The [default registry](urca/internal/fileanalysis/deployment.go) maps the selected file operation to rea-ida-v1. Its [service checks](urca/internal/providers/rea/adapter.go) require REA 7.1.0, the reviewed instance and the selected private tool schemas. The adapter retains SDK serialization in urca-rea-file-source-v1. The [R1 service qualification](URCA_R1_COMPLETION.md) is historical. The local rea-agents checkout reported 7.0.0 during review and was never substituted.

### Observation profile urca-u2-first-representation-v1

The [U2 catalog](urca/contracts/v0/catalog-u2.json) version 0.1.0 supplies the distinct identities below. All calls require current authority. [Discovery](urca/internal/application/catalog.go) filters rights and live availability. The [MCP server](urca/internal/adapters/mcp/server.go) applies a 16 KiB request and 64 KiB response boundary. Both observation submissions require live project, target, execution context, session, binding, revisions and qualified resource. Their effect set comes from the selected qualification and must be allowed by both claim and grant. It can include target observation, provider transport, provider state changes and research record writes. Both share 5 s operation and wait maxima, 16 KiB inline maximum, 64 retained intents, 1 MiB per capture and 64 MiB total blob capacity.

| Public alias and capability | Input and result | Handler, exposure and effect | Proof |
| --- | --- | --- | --- |
| runtime_status_observe · urca.runtime.status | StatusSubmission → OperationRecord with optional runtime-status Result | App.Submit selects the qualified status realization. Requires observe_runtime_status and live effect rights. | [Replacement and admission](urca/internal/application/operations_ext_test.go) |
| runtime_modules_observe · urca.runtime.modules | ModulesSubmission → OperationRecord with optional runtime-modules Result and coverage | App.Submit requires observe_runtime_modules. Default 128 items, maximum 256. Partial coverage stays explicit. | [Independent shapes and coverage](urca/internal/adapters/providers/fixture_test.go) |
| operation_get · urca.operation.get | GetRequest → OperationRecord | App.Get checks read_operation_state and record scope. Historical read, no new attempt. Original presentation limit applies. | [Operation tests](urca/internal/application/operations_ext_test.go) |
| operation_cancel · urca.operation.cancel | CancelRequest → OperationRecord | App.Get with cancellation requires request_operation_cancellation. Records intent after the fence. No confirmed native stop or fresh dispatch. | [Cancellation tests](urca/internal/application/operations_ext_test.go) |
| evidence_read · urca.evidence.read | evidence-read-v2 Request → Page | App.Read checks read_retained_evidence right and effect, project, record and representation. No live observation. Default 8 KiB, maximum 16 KiB per page. | [Historical read tests](urca/internal/application/evidence_ext_test.go) |

Observation sources retain the registered realization and original producer. The [local component profile](urca/internal/adapters/component/profile.json) pins a source tree. The [observation adapter profile](urca/internal/adapters/rea/profile.json) pins REA 7.0.0. The [fixture realizations](urca/internal/adapters/providers/fixture.go) report 1.0.0. None of these identities qualifies the separate file service.

## D4.2 Discovery and admission

1. The configured route selects a domain endpoint. It supplies no provider authority.
2. Only the configured integration inspects its private inventory. The file adapter compares required identities, versions, instance and schemas. Extra unselected tools remain private. The alternate fixture now also rejects version and schema drift before a tool call.
3. The typed factory or observation registration binds a reviewed mapping. Missing or unknown registrations fail. There is no automatic fallback to another provider.
4. The domain owns canonical definitions. The file catalog stays visible in history mode and refuses new work. Observation discovery is filtered. Exact host catalog checks can reject a reduced catalog.
5. Admission rechecks the operation independently. Observation dispatch now compares the selected realization, resource, coordination domain and declared effects with the admitted record before writing the dispatch marker.

## D4.3 Common and specialized behavior

Compatible realizations implement the same typed contract. A specialized operation keeps its own context, effect and evidence requirements. Internal lookup, cancellation and evidence paging use their existing handlers. No synthetic provider registration is needed. Shared aliases remain scoped to their profile. Native methods and credentials stay within integration configuration and adapters.

The [file definition](urca/internal/capabilities/functionanalysis/provider.go) rejects a completed success without facts, incomplete facts and a conflicting artifact reference. The [registration adapter](urca/internal/adapters/registration/registration.go) refuses absent producer identity before relabeling a result. The [observation completion path](urca/internal/application/operations.go) checks returned context, realization and conflicting known address-space or artifact identities. Invalid facts cannot become successful observations. Known execution and uncertainty remain separate. Unknown identity values do not establish equivalence.

## D4.4 Substitution and verification

The alternate file fixture uses a different native schema and returns the same canonical contract. Its valid case preserves one invocation across duplicate submission and restart. Invalid output is quarantined. Schema and version drift each produce zero native tool calls. The two observation fixtures yield equivalent selected facts with distinct provenance. The unrelated context, source and address-space cases each invoke the selected fixture once and the alternate zero times. Changed effects stop both before dispatch. Existing composition and registry tests cover incompatible native scope, missing factories, missing provenance and unsupported selections.

All 20 tested domain packages passed under the race detector, as did focused catalog tests in the host package. Domain vet passed. Eight production mutations and two alternate-fixture mutations were detected. The harness also ran the three D1 mutation checks. The fresh run used local fixtures and the packaged loopback gateway. No live VM, provider, model or workstation qualification was performed.

## Reproduction and rollback

Run from the repository root with the same local toolchain, module caches and packaged R4 dependencies used by D1–D3.

```sh
python3 -B integrations/urca/d4/verify.py
bash integrations/urca/d4/run.sh
bash integrations/urca/d4/run.sh --mutations
```

The saved verifier checks current D4 identities and runs the D3 verifier in a temporary tree with [seven archived sources](integrations/urca/evidence/d4/predecessor-sources). The [entry inventory](integrations/urca/evidence/d4/entry.json) records the uncommitted baseline. Prior manifests remain unchanged. Running the earlier verifier directly against changed sources will report drift.

The rollback point is the D3 working baseline. Stop only the owned writer, preserve the journal and restore the seven prior files in an isolated copy. No schema migration is needed. Verify existing digests and keep quarantined work isolated. Avoid enabling a mapping rejected by the D4 checks. Further real-provider qualification belongs to D8.
