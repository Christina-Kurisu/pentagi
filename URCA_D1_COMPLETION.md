# D1 standalone Research Domain MCP Server

**Complete on 12 December 2026 for the benign file fixture.** A generic MCP client reached the existing Go server through the local gateway, submitted one operation and retrieved its evidence after an offline restart. The test ran without PentAGI, inference, a live provider or a VM. [Implementation plan](URCA_V06_R1_IMPLEMENTATION_PLAN.md) · [Run transcript](integrations/urca/evidence/d1/run.txt) · [Validation manifest](URCA_D1_COMPLETION_VALIDATION.json)

## D1.1 Baseline and compatibility

The [entry inventory](integrations/urca/evidence/d1/baseline.json) records revision `4309718c046948db83b1ffcd570f92f93393b2a0`, working changes, 212 domain and host input entries, contract hashes, Go 1.26.5 on Linux amd64, the R4 gateway digest and the successful organization check. The checkout included uncommitted work. The [four archived inputs](integrations/urca/evidence/d1/predecessor-sources) preserve the exact prior versions of both production files and both test files changed in D1. The original organization manifest is unchanged.

| Profile | Public aliases | Host compatibility checks |
| --- | --- | --- |
| File `urca-file-analysis-v1` | `artifact_inspect`, `operation_get`, `evidence_read` | [File host](backend/pkg/urca/file.go) expects exactly three schemas, one shared capability identity for `urca.artifact.inspect` version `1.0.0`, and matching profile metadata. It checks owner, key, capability and context on retrieval. |
| Observation `urca-u2-first-representation-v1` | `runtime_status_observe`, `runtime_modules_observe`, `operation_get`, `operation_cancel`, `evidence_read` | [Host client](backend/pkg/urca/client.go) checks the five [catalog](urca/contracts/v0/catalog-u2.json) entries at version `0.1.0`, schema projections, hashes and capability metadata. This profile remains separate and was reviewed at source level. |

The host requires MCP `2025-11-25` and checks the file server identity `urca-research-domain-file` version `1.0.0`. D1 checks these values independently with Go MCP SDK v1.9.0. No public tool, journal format, provider registration or host code changed.

## D1.2 Independent operation

The [deployment test](urca/internal/fileanalysis/deployment_test.go) starts a race-enabled `urcafile` with disposable SQLite state, a generated credential, a counted loopback fixture and the packaged agentgateway with a [single route](integrations/urca/standalone/gateway.json). The client and gateway disable automatic retries. The client checks discovery, submits the fixture, verifies cleanup, looks up the same operation and reassembles the evidence in pages of at most 1,024 bytes.

The final run retained exactly one journal operation, `fo-eccb3e7980f1fd9e4a8a12e4594a9a5d`. The native fixture recorded eight requests including four session checks, one open, one analysis, one view inspection and one close. The separate [typed provider test](urca/internal/fileanalysis/service_test.go) counted one invocation after 12 concurrent duplicates, a delivery change and a restart. These counters measure different boundaries in separate tests.

## D1.3 Continuity and refusal

Identical submissions returned the same operation. Changed intent returned `intent_conflict`, stale binding returned `stale_context` and a wrong credential produced HTTP 401 on both the gateway MCP route and direct readiness endpoint. The service separately rejected a different owner with `not_authorized`.

After stopping the server and fixture, the test reopened the same journal with `--history-only`. A fresh request returned `history_only`. Lookup returned the original operation and both reads verified 22 pages against SHA-256 `1c2cf8d10a400de7974abe3546239108b537360b1c32169eca8b4ba19d08ddc6`. Independent runs generate new references and digests. Each run requires both passes to agree.

## D1.4 Readiness and shutdown

The [file handler](urca/internal/fileanalysis/mcp.go) exposes authenticated `GET /ready` directly on the local listener. The gateway still routes only `/mcp`. [Core readiness](urca/internal/core/service.go) checks the journal binding and admission state without opening a provider session. HTTP 200 reports `history=available`, `provider=unchecked` and one admission value from `available`, `history_only`, `resource_busy`, `resource_quarantined` or `capacity_exhausted`. Check admission before offering new work. Provider reachability remains unknown. A failed local check or closing service returns HTTP 503.

| Shutdown checkpoint | Typed invocations | Same key after restart | New work |
| --- | --- | --- | --- |
| Pending before dispatch marker | 0 | Terminal with execution `not_started` | Available |
| Durable marker written and invocation blocked | 1 | Terminal with execution `unknown` | Quarantined |

Both checkpoints reported busy during work. The existing shutdown and recovery logic passed without changes. The harness stops only the children and listeners it starts and removes its own temporary state.

## Reproduction and rollback

Run these commands from the repository root. The first verifies saved identities and results offline, routing historical checks through the preserved sources. Running the original organization verifier directly against the modified checkout will detect source drift. The second runs fresh checks using the local Go toolchain and module cache plus the packaged R4 binaries under `integrations/urca/.local/r4-provider-release-v2`. It needs loopback sockets and writes its transcript to standard output.

```sh
python3 -B integrations/urca/standalone/verify.py
bash integrations/urca/standalone/run.sh
```

All 20 domain packages with tests passed under the race detector, including the file package with released-binary compatibility enabled. Go vet passed. The [mutation checks](integrations/urca/standalone/mutations.py) caught incorrect quarantine reporting, inverted dispatch recovery and incorrect history admission in disposable source copies. No new workstation, model, host UI or live-provider qualification is claimed.

For rollback, stop the owned writer, preserve the journal and use the pre-D1 build or rebuild from the entry inventory and four archived inputs in a separate checkout. Remove reliance on the readiness endpoint. Verify retained operation identity, quarantine and evidence digest before resuming. Leave unresolved work untouched. No data migration is required.
