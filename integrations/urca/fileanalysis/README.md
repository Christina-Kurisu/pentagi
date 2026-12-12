# R2 canonical file-analysis profile

`urcafile` hosts the additional `urca-file-analysis-v1` domain profile. It exposes exactly `artifact_inspect`, `operation_get` and `evidence_read` over authenticated loopback MCP, using the existing Go MCP SDK and private SQLite store. It selects one existing VM-local REA/IDA provider through a typed `FileProvider.Inspect` port. It does not use the runtime observation port or invent a PID. Existing debugger profiles, contracts and executables remain unchanged.

## Configuration and build

Use the existing Go 1.26.5 toolchain and frozen module cache, or a compatible local installation. From `urca/`, run `go build -trimpath -o /private/r2/urcafile ./cmd/urcafile`. No new dependencies, REA guest install or universal worker are required. The user prepares REA and headless IDA inside the Windows VM.

`python3 integrations/urca/fileanalysis/prepare.py --output /private/new-r2` prepares a new private directory from R1's selected fixture binding and generates a private 64-character bearer token. The directory must not already exist. This pins R1's observed REA instance and IDA registration; the preparation command does not contact or attest the VM. Review a replacement provider instance explicitly before preparing a new binding. Token values are never command-line arguments, operation parameters, model inputs or public acceptance artifacts.

The private `provider.json` has exactly `owner_ref`, `context`, `endpoint`, `path`, `sha256`, `server_started_at`, `server_path`, `registration_digest`, `allow_analysis_process` and `allow_analysis_workspace`. The static context has `project_ref`, `artifact_ref`, `environment_ref`, `provider_binding_ref` and `binding_revision`. All are fixed host configuration; callers supply no transport URL, native path, shell command or provider ID. The two effect permissions must be true. The provider path and hash must identify the operator-selected file on Windows. The endpoint is a literal `http://127.0.0.1:<port>/mcp` VM forward, distinct from the control-host domain listener.

Start the domain with:

```sh
/private/r2/urcafile --state /private/new-r2/state --config /private/new-r2/provider.json --token-file /private/new-r2/token --listen 127.0.0.1:18750
```

Configuration and token files must belong to the service UID, be regular files with no group/other access and have no final symlink. SQLite requires a private 0700 state directory and 0600 state files; its writer lock prevents another process from using that state concurrently. The configuration is sealed into that state. A changed artifact/provider/owner/context is rejected at startup rather than silently rebinding previous operations. Use a separate new state for an explicitly reviewed new binding and preserve the old state for history.

The control-host credential grants one fixed operator access to this selected profile. It has no embedded expiry; stop/restart the service with a new token to rotate or revoke it. This is not PentAGI user/flow authorization, which belongs to R3. The existing VM REA endpoint still uses the R1 local-lab connection without a supplied downstream bearer credential or encryption. R2 does not qualify wider remote deployment.

## Canonical contract

The executable advertises the exact [input schemas and effects](../../../urca/internal/fileanalysis/profile.json). The capability identity is `urca.artifact.inspect`, alias `artifact_inspect`, contract `1.0.0`; its `schema_sha256` is the SHA-256 of the domain's JSON serialization of the advertised input schema. Read this identity from `tools/list` metadata rather than substituting the debugger catalog. The profile and intent codec are explicitly separate from the old observation profile.

```json
{
  "profile_id": "urca-file-analysis-v1",
  "intent_codec": "urca-file-intent-v1",
  "client_operation_key": "an-operator-persisted-key",
  "capability": {"capability_id": "urca.artifact.inspect", "alias": "artifact_inspect", "contract_version": "1.0.0", "schema_sha256": "<advertised digest>"},
  "context": {"project_ref": "r2-owned-fixture", "artifact_ref": "r2-observe-x64", "environment_ref": "r2-windows-vm", "provider_binding_ref": "r2-rea-ida", "binding_revision": "1"},
  "arguments": {"procedure": "FixtureProbe"},
  "bounds": {"operation_timeout_ms": 180000, "max_inline_bytes": 8192},
  "delivery": {"wait_ms": 20000}
}
```

The owner, context, capability, procedure and normalized bounds are committed using the existing deterministic typed intent encoder with the prefix `URCA-FILE-INTENT\0v1\0`. The key indexes that immutable intent within owner/project scope; changing its intent returns `intent_conflict`. Delivery wait is excluded, so a shorter wait or another delivery attempt does not authorize execution. Omitted bounds normalize to 180,000 ms and 8,192 inline bytes. The host must persist its operation key before sending the request.

The response is an operation record with `operation_ref`, `client_operation_key`, `intent_sha256`, `context`, `capability`, `phase`, independent `outcomes`, `declared_effects`, `cleanup`, `quarantined`, `result`, `evidence_ref` and `error`. The internal request is omitted. Lookup accepts the same context plus a selector containing exactly one of `operation_ref` or `client_operation_key`. A returned result contains the selected function, pseudocode/instructions, artifact hash, source evidence ID, provider instance, analysis profile, facet availability and limitations. Unknown coverage and unknown engine/database versions remain unknown. It is not a complete binary analysis or a proof that missing caller/reference arrays establish absence.

| Field | Values and meaning |
| --- | --- |
| `phase` | `pending`, durable pre-dispatch `fenced`, or `terminal` |
| `outcomes.execution` | `not_started`, `completed`, `unknown`; acknowledged open/hash failure may be completed without a successful function result |
| `outcomes.semantic` | `unavailable` while pending; `succeeded` for a known selected function result, otherwise `failed` |
| `outcomes.completeness` | `unknown` or `selected_function_only`; a large inline result can be omitted while its evidence remains readable |
| `outcomes.retention` | `pending`, `saved`, `failed`, `not_applicable`; a failed source write preserves known execution through a separate metadata commit if the store still accepts it |
| `outcomes.delivery` | `not_confirmed`; writing an HTTP response is not an acknowledgment from the caller |
| `cleanup` | `not_applicable`, provider-confirmed `confirmed`, or `unverified` |
| `quarantined` | Blocks fresh keys after uncertain execution, unresolved cleanup or retention failure; duplicate keys and retained reads remain available |

The provider sequence has at most one open and function-analysis call. Its selected five schemas are pinned in [rea-tools.json](../../../urca/internal/fileanalysis/rea-tools.json); unrelated advertised tools are ignored. Server version/instance, IDA registration, headless mode, selected path/hash and retained evidence parent are checked. The application serializes the complete sequence and records its fence before entering the provider. Network reconnection and automatic multi-round-trip tool replay are disabled.

Only a matching owned headless target on the same provider instance is closed. Cleanup has a separate 15-second budget after caller cancellation. A changed target/instance is retained for inspection and left untouched. Provider lifecycle acknowledgments do not independently attest every guest process or temporary file. The coordination boundary covers this single domain/state and assumes exclusive operator use of the selected REA instance; it is not a distributed lock against external clients or GUI actions. No target execution, debugger control or attached IDA GUI save/close is requested.

An execution fence interrupted by process death becomes terminal `unknown` and quarantined on restart. Pending work becomes `not_started`; it is not replayed. If the database cannot retain even a fallback outcome, the original fence stays in place and continuity failure is exposed. There is no automatic reset/reconciliation command in this first profile; preserve the state and inspect the provider before explicitly choosing a replacement binding. Restarting or refreshing does not reset quarantine.

## Evidence and bounds

Canonical evidence is a labeled `urca-rea-file-source-v1` container with the operation/context, normalized facts and exact retained SDK serialization of the provider capture as base64, SHA-256 and byte count. The capture contains original function-analysis and retained-view SDK results, source REA evidence IDs and labeled lifecycle projections. These are not native HTTP wire bytes. Provider evidence IDs, canonical evidence references and representation hashes remain distinct.

`evidence_read` takes the same context, `evidence_ref`, exact `expected_sha256`, byte `offset` and `limit` of 1–16,384 bytes. The evidence reference is `fe-<representation SHA-256>`. It returns base64 bytes, the total byte count, digest, current offset and nullable next offset. Verify the complete assembled digest. Page reads and operation lookups never call REA. Canonical evidence is bounded at 2 MiB, each provider response at 1 MiB, inline facts at 16 KiB, retained operations at 64 and total source blobs at 32 MiB. No automatic eviction or arbitrary file export is added.

## Qualification and R3 handoff

Run `node integrations/urca/fileanalysis/qualify.mjs --endpoint http://127.0.0.1:18750/mcp --config /private/new-r2/provider.json --token-file /private/new-r2/token --output /private/new-capture` for the explicitly selected benign fixture. `--retained` starts with lookup after restart, then confirms duplicate identity, evidence paging, conflict and scope/digest refusals. `lab.py --root /private/prepared-r2` starts only the owned domain, performs one analysis, restarts that domain, checks retained history and stops it cleanly. It requires a fresh state and the built executable at `<root>/urcafile`; a failed run preserves its state instead of replaying it.

Run domain checks from `urca/`: `go test -race -count=1 ./...` and `go vet ./internal/fileanalysis ./cmd/urcafile`. `mutations.py` proves assertions using bounded disposable source copies and synthetic MCP servers; it never mutates production files or faults the real VM. [Completion](../../../URCA_R2_COMPLETION.md) and the saved verification receipt describe actual acceptance. R3 should add an explicit host profile selection, authenticated user/flow binding, persisted keys and result permissions using these three tools; it must not send the full REA catalog, private token, source database or internal diagnostics to the model.
