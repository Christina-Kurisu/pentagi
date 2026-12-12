# MCP deployment admission and Stage 2 qualification

S2.5 wires the [authorization](mcp-authorization.md), [fixed-owner binding](mcp-binding.md) and [durable recovery](mcp-recovery.md) boundaries into server startup. [`deployment.go`](../pkg/mcp/deployment.go) owns the serialized operator configuration and its private registry. [`cmd/pentagi/mcp.go`](../cmd/pentagi/mcp.go) supplies bootstrap and explicit fresh state provisioning. This completes M02's applicable local/mock configuration and admission scope; native agent/model exposure remains Stage 3 / M03, and actual REA/x64dbg server enforcement remains M04/M05.

## Startup and installation settings

| Setting | Default | Meaning |
| --- | --- | --- |
| `MCP_ENABLED` | `false` | Enable metadata admission and durable ownership at startup; does not register agent tools or connect |
| `MCP_CONFIG_PATH` | `/opt/pentagi/mcp/deployment.json` | Absolute local regular-file path to the operator deployment document |
| `MCP_STATE_DIR` | `/opt/pentagi/mcp-state` | Absolute private pre-provisioned Linux journal directory; preserve it across restarts |
| `PENTAGI_MCP_CONFIG_DIR` | Empty | Host directory mounted read-only by the optional Compose file; contains configuration and credential references |
| `PENTAGI_MCP_STATE_DIR` | Empty | Separate private host journal directory mounted read-write by the optional Compose file |

The backend environment parser, `.env.example`, base Compose environment and installer Server Settings agree on the first three settings. The installer validates toggle/path syntax, preserves settings through save and restores disabled defaults through reset. Changes require restart; the installer does not provision state, load secrets, contact a debugger or turn on MCP automatically. Host mount settings remain operator-managed environment values.

Disabled bootstrap returns before any configuration, journal, credential or endpoint access. Ordinary flow/executor construction is unchanged. Enabled bootstrap validates the complete configuration before reserving metadata, opens existing state, validates tenant ownership of all retained records and binds configured workspaces. It does not read token contents, initialize, discover, replay work or register tools. Missing, locked, corrupt or incompatible state prevents startup; there is no automatic fresh journal fallback. On a failed admission after a valid reservation, shutdown retains that reservation rather than guessing it is safe to discard.

The main process keeps one deployment owner alive. Normal shutdown drains local MCP clients under a fresh 30-second deadline. Expired waits retain ownership until drain or process death; process death releases the OS writer lock but never the persisted reservations. Every restored binding remains blocked until explicit verified recovery. Fatal application startup/shutdown follows the same process-death restoration rules; no background reconnect owner is created.

## Operator document

[`examples/mcp/deployment.json`](../../examples/mcp/deployment.json) is an inactive example with an intentionally invalid domain and no tool grants. It is separate from the Stage 1 transport-only [`examples/configs/mcp.json`](../../examples/configs/mcp.json), which is not an LLM provider file and is excluded from provider selection.

The deployment document uses version 1 and the explicitly declared `fixed-owner-v1` profile. This is the authenticated synthetic profile qualified by the mock; a real REA endpoint must independently implement and qualify equivalent isolation before use. It is not standard MCP scope negotiation and must never be assumed to exist on duty1g's downstream x64dbg plugin. PentAGI's northbound endpoint remains host REA.

`servers` uses the same complete metadata/budget validation and defaults as the [transport configuration](mcp.md). `workspaces` must have exactly one entry per named server, with no duplicate server, instance, exact endpoint or tenant/flow reservation. At most 16 server/workspace entries are allowed. Each workspace requires the exact configured tenant, positive authenticated user/flow IDs, workspace and instance IDs, a nonzero verified generation, one to 32 distinct role identifiers, `disclosure: "operator_only"` by default (or an explicit `"local_mock"` qualification ceiling), and an explicit `approvals` array with zero to 1,024 grants.

A grant contains `raw_name` and a lowercase 64-hex `contract_sha256`. Its server is the containing workspace's named server; its principals are that workspace's exact configured tenant/user and allowed roles. Empty grants permit owner metadata/discovery operations but no tool call. Discovery hints and configuration enablement do not approve tools. Changed endpoint/tool contracts require exact new reviewed fingerprints. Credentials are absolute file references; inline tokens, arbitrary headers, executable commands, model-selected endpoints and custom data destinations are refused.

The complete document is capped at 1 MiB. Struct field names must match their serialized spelling exactly; case aliases cannot override reviewed fields. Null/duplicate/unknown fields, unsupported versions/profiles, malformed values, missing scopes and inconsistent ownership fail before reservation with sanitized errors. The application startup error deliberately omits document contents and private paths. Configuration files, owner IDs and credential references are private operator metadata even when they contain no credential value.

S3.3 also admits an explicit `local_mock` ceiling for its isolated local provider harness. `operator_only` remains the default configuration. See the [disclosure contract](mcp-disclosure.md) for narrowing constructor permissions, context quarantine and denied sinks. S3.4 supplies private operator result retention and authenticated local-mock controls; real REA Evidence access remains later work. No REST/GraphQL configuration API or remote agent definition is added. A future model consumer must supply authenticated executor role/user/flow/generation/revision state through the deployment API and implement M03's outcome/disclosure controls before making output model-visible.

## Explicit state provisioning and Compose

Use a freshly built server/image containing these changes. Provision the journal once as the intended runtime filesystem identity, with a private existing parent directory:

```bash
pentagi --mcp-init-state /absolute/private/mcp-state
```

This mode runs before application configuration, database, Docker, telemetry or HTTP startup. It refuses an existing destination and prints no private path or credential value. It is a provisioning command, never recovery. Never delete a journal or rerun initialization elsewhere to bypass failed Open, old ownership or unknown native work. For containers, provision and mount the same directory with ownership usable by the image's `pentagi` user; do not make private state world-readable to solve UID mismatches.

Application startup passes `DATA_DIR` and `STATIC_DIR` as protected roots and rejects state/configuration/credential overlap, including symlink aliases. Recovery resume repeats the check for replacement credentials. Direct `OpenDeployment` library callers can supply protected roots through its final variadic argument. Keep private host bind mounts and hard links separate as well; those aliases are not established by path spelling alone. The base Compose file adds no MCP mount. [`docker-compose-mcp.yml`](../../docker-compose-mcp.yml) is opt-in: it requires explicit existing host directories, mounts the operator directory read-only, and sets `create_host_path: false` on both binds so a missing file/directory is not silently replaced by an empty directory. It is embedded in the installer file bundle but does not enable itself.

After copying/reviewing the inactive example, provisioning private state and setting the host mount variables and `MCP_ENABLED=true`, an operator can include the overlay:

```bash
docker compose -f docker-compose.yml -f docker-compose-mcp.yml up -d
```

This command is a future deployment procedure; validation here parses both Compose configurations without starting services. No production environment or Windows endpoint was changed. The image explicitly retains the pinned upstream SDK license at `/opt/pentagi/licenses/backend/modelcontextprotocol-go-sdk-v1.9.0.LICENSE`, independently of the best-effort generated dependency report.

## Trusted runtime routing and maintenance

`Deployment.Connect`, `RefreshCatalog` and `CallTool` first select a configured server and check its exact allowed role, owner/generation and current authority. `Close`, `RecoveryStatus` and recovery release instead retain exact owner/generation/allowed-role checks without requiring enabled tool policy or a current tool-policy revision, so revocation cannot strand cleanup. Callers cannot receive a raw client or a bound workspace handle from this API. Bound operations repeat their own owner/current-policy and HTTP-attempt checks; lookup is not a grant or a readiness observation. Native tool invocation still requires a current complete catalog, its mapped model name and a matching contract grant. A server selector is a trusted routing input, never a new generic model-facing gateway.

`Deployment.Recover` is a trusted maintenance library entry. It delegates to the same sealed local-drain/current-record/owner/work/cleanup/Evidence/fresh-generation rules as [S2.4 recovery](mcp-recovery.md). Its replacement configuration and verifier must come from trusted operator/adapter state. The verifier sees the action and replacement metadata, and the returned proof must bind both exactly. The synthetic verifier is test-only; no real native verifier or operator HTTP maintenance API is qualified. Provision the actual endpoint's new generation and preserve matching operator configuration before subsequent restarts. Changing a configuration path, endpoint, identity or credential reference does not override an existing reservation.

The selected production storage topology is one Linux process and one private host-local journal per ownership domain. It is deliberately open-only at application startup. Multi-host/shared storage, journal migration/rotation, privileged rollback protection and real native attestation are not supplied by this topology; deployment needing them must implement and qualify a different durable owner before use. No database migration or sqlc regeneration is required for this host-local profile.

## Applicable acceptance scope

| Shared criterion | Qualified M02 contribution | Remaining owner |
| --- | --- | --- |
| T01 | Default-off startup; strict mounted metadata; no secret read/network during admission; missing/empty/wrong credentials remain truthful at explicit Connect | Real deployment credential/channel validation M04/M05 |
| T03–T05 | Complete bounded catalog, explicit names and conservative schema admission composed under a configured owner | Actual provider projection and model consumption M03 |
| T06 | Serialized exact contract/role/user/flow scope and repeated live admission; rejected calls do not dispatch | Native executor cached definitions, retry classification and disclosure M03 |
| T07–T08 | Authenticated synthetic fixed-owner endpoint, scope/session fencing and persisted ownership through disconnect/restart | Actual REA/direct-listener enforcement and native identity M04/M05 |
| T09 | Local unavailable/stale/unknown states stay blocked and do not fabricate readiness | Native target/artifact changes and restored VM qualification M04–M06 |
| T16 | Durable intent before attempts, crash-retained unknown state, blocked restoration and explicit generation recovery | Detailed native tool-call records and real endpoint recovery M03/M04 |
| T17 | Cleanup and retained Evidence disposition are mandatory trusted recovery prerequisites | Actual Evidence store/reference retrieval/export/import qualification M03/M04 |

Shared criteria spanning other stages are not marked fully passed by M02. The [validation manifest](mcp-deployment-validation.json), [integration race report](mcp-deployment-race.jsonl) and [tool/auth/Docker regression report](mcp-deployment-regression.jsonl) record exact commands, hashes, passing and skipped cases, mutation evidence and unexecuted tiers. Live Docker tests skip when no daemon is reachable; passing package status is not a live sandbox qualification. Full backend/frontend, deployment-image execution and real REA/Windows tests remain outside this milestone.

S2.5 validation on 2026-12-07 passed seven new public-entry tests/29 subtests. The eight affected integration/configuration/installer packages passed 179 top-level tests/663 subtests under the race detector. Tool/auth/Docker regressions passed 220 top-level tests/990 subtests; 29 live Docker-dependent events skipped with no daemon available. Twenty-three selected faults triggered test failures in temporary copies, with passing controls, unchanged workspace source hashes and sequential 60-second / 1 GiB process-family bounds. Affected vet, server/installer builds, actual executable state provisioning, installer embedding generation, base/overlay Compose parsing, inactive example admission and formatting/link checks passed. No real endpoint, provider, live sandbox or deployed-image qualification is inferred.

`Deployment.ReplacePolicy(server, expectedRevision, policy)` is trusted operator maintenance within the configured server/owner/role ceiling. It uses the same shared authority and invalidates cached revisions; it cannot add a foreign principal or configured role. `Deployment.Close` seals one owned workspace without shutting down the deployment or releasing native resources. Startup preflights all proposed claims and capacity before persisting new reservations; disk errors still retain uncertain ownership. The [Stage 2 audit](mcp-stage2-audit.md) and [audit manifest](mcp-stage2-audit-validation.json) qualify this subsequent source snapshot.

Installer MCP paths use POSIX container spelling consistently across installer hosts; host drive paths are rejected. Successful durable provisioning tests are constrained to Linux, matching the supported journal profile. Windows installer execution is still a separate validation tier.

## S3.4 runtime integration

The [owned runtime contract](mcp-runtime.md) supplies explicit authenticated local-mock execution, private immutable result publication/reads, exact flow ownership, truthful operator state and halt, and sealed cross-store metadata reconciliation. Earlier milestone validation records remain historical snapshots. Ordinary real-provider automation receives no MCP tools; full investigation/report qualification remains S3.5. No configuration/replacement/recovery HTTP API or real endpoint is introduced.

## S3.5 investigation/report qualification

The [workflow contract](mcp-workflow.md) and [validation manifest](mcp-workflow-validation.json) qualify the complete deterministic investigation/report lane and map applicable T06–T21 contributions and remaining tiers. A separate authenticated investigation action preserves the original untrusted envelope beside its private report, with a distinct action-key identity. Cancellation after observation retains bytes without claiming a completed report and seals further admission. Unknown replies cannot fabricate reports. Earlier milestone records remain historical snapshots; real provider, native Evidence, live Docker/PostgreSQL and deployed-stack qualification remain explicit separate gates.

S4.6 also accepts the explicit workspace disclosure profile `rea_mock` for the [controlled REA workflow](mcp-rea-workflow.md). It requires the selected pinned REA identity, exactly three named debugger observation/Evidence tools, individually approved current fingerprints and at least 10485760 configured result bytes. This trusted lab selection has distinct `rea_mock_ready` status and never attests a native endpoint or enables ordinary automation.
