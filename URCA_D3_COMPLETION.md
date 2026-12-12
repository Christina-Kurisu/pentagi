# D3 Persistent research project

**Scope** · One authorized tenant, user and flow with the configured file profile. [Host API](backend/pkg/urca/project.go) · [Restoration test](backend/pkg/urca/project_test.go) · [Run transcript](integrations/urca/evidence/d3/run.txt) · [Fault checks](integrations/urca/evidence/d3/mutations.txt) · [Validation manifest](URCA_D3_COMPLETION_VALIDATION.json)

## D3.1 Project identity

The host opens the existing private conversation store with Store.OpenProject. The trusted backend supplies the configuration path, protected roots, caller identity and current read and edit permission checks. A nil edit check gives read-only access. Each operation rechecks the caller and the configuration and credential snapshots. The configured database must match the opened store. The project opens without a model call. The existing host configuration must still validate, including its model-binding file path.

| Identity | Mapping |
| --- | --- |
| Project | A scope digest over the host owner including flow, domain owner, file profile and complete context. The context contains the project, artifact, environment, provider binding and binding revision. |
| Subject | Each operation retains its own key, capability, intent digest and original facts. Artifact SHA-256 identifies the version when supplied. Changing the model does not change this identity. |
| Target and session | File history gives no independent runtime target, process, attempt or active native session identity. Leave each absent. Reopening does not establish native liveness. |
| Observation | A retained file operation and its result identify the observation. Existing facts retain any supplied timestamps, limitations, coverage and provider identity. Conversation and note dates cannot establish capture time. |
| Evidence | Pin the operation reference, evidence reference and source conversation in the project scope. The evidence reference identifies the envelope digest. The source digest independently identifies the captured bytes. |

## D3.2 Lookup and paging

Project.View lists linked conversations and pages their saved file references in insertion order. Existing conversations link through owner, profile and exact context. A different context for the same project appears in Incompatible. Project.FromConversation checks the destination and independently resolves the original reference. A new model binding or closed chat does not require rewriting any operation.

Project.Resolve uses only the existing operation_get and evidence_read calls. It checks the selected key, identity, capability, scope and immutable terminal record. The client verifies each 16 KiB page against the reference, offset, size, total and continuation, with a 2 MiB envelope maximum. Before returning facts it checks the assembled SHA-256, captured source length and SHA-256, context, provider binding and operation identity. Missing or inconsistent evidence cannot fall back to cached facts or another capture. Validity is historical.

Discovery covers operations already referenced by the host. Unlinked standalone operations and a separate observation-profile browser remain outside this initial file workflow. No public MCP tool, RDS schema, HTTP endpoint or UI was added. D5 can consume the host API.

## D3.3 Human interpretations

The versioned project_entries_v1 table lives in the host's turns.db. Write appends a revision with authenticated author, server time, conversation and up to eight distinct supporting or contradicting evidence links. Each link must resolve on write. Stale revisions conflict. Entries returns chronological history including prior revisions. Follow a link through Resolve to check current evidence access.

Notes, hypotheses and proposals are separate from observations. Only an explicit Accept of the current proposal revision creates a finding. The host must expose that method as a researcher action. A correlation is an authored interpretation with at least two verified evidence links, a basis, limitations and validity. It grants no authority and establishes no automatic equivalence between artifacts.

## D3.4 Restoration and rollback

The [fixture seed](integrations/urca/d3/seed.go) creates two distinct synthetic artifact versions using two counted calls in a disposable module. The seed exits before the host test. The test copies the closed journal, starts the actual urcafile executable in history-only mode on loopback, closes and reopens the host store and restarts the server. The second authorized conversation uses a different model label. The old record resolves byte-for-byte while the newer version remains distinct. The test uses the MCP client directly on loopback. Gateway compatibility remains covered by D1.

The test rejects a foreign owner and flow, revoked access, exchanged evidence references, a changed binding, a changed subject, unreviewed findings, stale edits and unsupported correlations. It verifies six interpretation revisions. After one evidence blob is removed on the disposable copy, the original reference fails explicitly and the other still resolves.

Migration creates the additional table on first open. The test compares the original conversation bytes, verifies the untouched source database, and removes the new table only from a second disposable rollback copy before reading the original record. For operational rollback, stop the owned host writer, preserve the entire database including authored revisions and use the D2 host with the original conversation schema. Keep the additional table for future recovery. No RDS migration is required.

## Reproduce

From the repository root with the existing pinned Go toolchain and module caches, run the saved verifier, the loopback integration suite and the isolated mutation checks.

```sh
python3 -B integrations/urca/d3/verify.py
bash integrations/urca/d3/run.sh
bash integrations/urca/d3/run.sh --mutations
```

The dedicated harness sets URCA_D3_FIXTURE. Ordinary package runs skip this cross-module fixture without it. Six temporary Go source overlays test revocation, explicit acceptance, provenance, binding scope, correlation requirements and missing evidence. The test uses no live provider, model, QEMU guest or real project.

The final run passed the race-enabled URCA host, controller and server services suites, plus Go vet for the host URCA package. All six deliberate mutations failed at the expected assertions. The verifier also checks the unchanged D2 manifest and its predecessor chain.
