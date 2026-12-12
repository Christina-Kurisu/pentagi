# URCA U1.2: research context and shared-resource ownership

Status: complete for context/ownership contracts on 2026-12-10. [The context schema](urca/contracts/v0/context.schema.json), [ownership policy](urca/contracts/v0/context-and-ownership.md) and [component manifest](urca/contracts/v0/context-manifest.json) freeze revision 1 against the unchanged common vocabulary. [The validation record](URCA_U1_2_VALIDATION.json) identifies the exact artifacts and checks. U1 remains in progress; U1.3 authority, grants and private management is next. No server, database, actual resource lease, native verification or full `0.1.0` release is qualified here.

## Contract decisions

Fourteen closed definitions separate live references/revisions, historical selectors, project/artifact/target/execution/session descriptors, provider bindings, coordination policy/resources, native identity and retained-record context. The library root rejects requests; caller claims about credentials, provider URLs, native handles, verification and ownership cannot be added to a live context. Every reference and revision has an explicit owner and operation-specific applicability.

Live eligibility resolves current project/session/binding state and exact cross-record relationships. Expected context and binding revisions must match. Session target/execution revision snapshots must match their descriptors, preventing unreconciled changes from silently retargeting a request. Registration is not native target presence, a qualified realization, or proof of native identity. Artifact subject/digest associations are immutable under their references; management/persistence must enforce those transition rules later.

Native identity shape, qualified verification, currentness, resource correspondence and partition disjointness remain separate. A structurally complete verified tuple cannot self-attest; live use requires the appropriately scoped trusted basis and supported currentness. Explicit permission for an unverified lab observation does not excuse known artifact/address-space conflicts. A stale verified snapshot needs the same explicit permission when current verification is not required; otherwise it is refused.

Binding aliases share canonical resource state across projects/realizations. Unknown correspondence uses the installation's conservative fallback coordination domain. A new resource ID cannot escape a busy or quarantined peer merely by choosing another group. A genuinely separate group requires current, scoped correspondence and partition evidence; the positive example demonstrates the contract predicate, not an independently verified native partition. No local coordination record establishes exclusivity against humans or other tools, transfers ownership, or authorizes native cleanup.

Historical selectors require current project/record access and may assert the exact original captured context. They do not require active native/session/binding state or a reachable old verification basis. Missing and foreign records use the same nondisclosing reference refusal, including a foreign malformed record. Stored metadata can be read without reattesting its old native claim; source availability/currentness and exact bytes remain U1.8 obligations.

## Validation evidence

| Check | Observed result |
| --- | --- |
| Structural corpus | 41 independent positive/negative cases across the fourteen definitions |
| Two schema engines | All 41 verdicts agree between Python's offline cross-file registry and the pinned Go SDK/schema engine over a separately identified reference bundle |
| Semantic reference corpus | 71 scenarios cover current/stale revisions, scope, descriptor changes, native identity/currentness, aliases, quarantine/busy state, partitions and historical access |
| Historical independence | Successful historical cases consult exactly the current project and retained record, with live registries empty and old native basis absent where applicable |
| State preservation | Every semantic evaluation leaves its supplied registry/access/policy data unchanged |
| Mutation proof | All 26 deliberately broken source/schema behaviors fail the public tests in disposable copies |
| Package controls | All six altered packages fail: context whitespace, common import drift, common-profile weakening, remote reference, reference cycle and duplicate schema identity |

[The fixture registry](urca/contracts/v0/fixtures/context-registry.json) and [vectors](urca/contracts/v0/fixtures/context-vectors.json) contain synthetic preverified access/basis snapshots and literal expected verdicts. [The independent harness](integrations/urca/context/README.md), [checks](integrations/urca/evidence/u12/checks.json), [mutation proof](integrations/urca/evidence/u12/mutations.json) and [package controls](integrations/urca/evidence/u12/package-controls.json) preserve the results. Assertions exercise the reference's public entry, distinguish shape from attestation, check exact historical lookups and prevent state/ownership mutation.

Python validates the original context/common URIs from an explicit offline registry. The unchanged U1.1 race-instrumented SDK executable validates a separately labeled bundle that rewrites only approved references and namespaces common definitions. Its digest is not the published cross-file schema digest. Common manifest/profile/schema payload commitments remain checked as a complete imported component. No unknown reference is retrieved over the network.

Each mutant/package control runs sequentially in an owned process group, with 512 MiB address space, 20 CPU seconds and a 30-second wall bound. Timeout handling kills that group; temporary copies are removed. Tests use no local timezone/dates, native target, model, provider service or credentials. They are contract/reference proofs, not concurrency, locking, authentication or provider-dispatch measurements.

## Preservation and handoff

The common revision 1 files and all frozen U0/U1.1 artifacts remain unchanged. Contract files stay under `urca/contracts/v0/`; diagnostic Python code stays under `integrations/urca/context/`. There is no `urca/go.mod`, server process, database, key or acquired native resource. Existing application/deployment modifications are preserved. The active [U1 plan](URCA_U1_MILESTONES.md) marks only U1.1 and U1.2 complete; nine units remain planned.

U1.3 must replace the reference model's trusted access assumptions with explicit authority/grant and private-management contracts. U1.4/U1.5 define immutable admission, dispatch fencing, duplicate/lookup ordering and recovery. U2 proves actual atomic storage/coordination and U4 qualifies native basis/currentness, resource partitions and cleanup limitations. U1.8 supplies evidence bytes/provenance/availability. Closing this unit does not close any of those runtime or contract gates.

Run `python3 integrations/urca/context/verify.py` to check saved identities, proof coverage, common-import preservation and the protected application snapshot. The harness README provides full reproduction commands.
