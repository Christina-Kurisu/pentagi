# Exclusive MCP workspace binding

S2.3 adds [`binding.go`](../pkg/mcp/binding.go), the owner-facing `BoundWorkspace` API and an opt-in authenticated synthetic endpoint profile in [`mcptest/access.go`](../internal/mcptest/access.go). It composes the [live authorization gate](mcp-authorization.md) with checks on both client and mock server. It qualifies a single-context in-memory binding lane, not real REA deployment, durable recovery or native target attestation.

## Reservation and trusted identity

A trusted operator/configuration owner creates one shared `WorkspaceRegistry` pointer. The zero/nil registry denies. `Bind(config, identity, owner, authority)` validates metadata without reading a token or contacting the endpoint. The configured policy authority must be initialized; enablement and the current policy revision are rechecked when operations are requested. A disabled policy cannot make an owned operation read credentials or reach the endpoint.

`WorkspaceOwner` is the exact `(TenantID, UserID, FlowID)` supplied by authenticated server/flow state. User and flow IDs must be positive, and tenant names follow the application's short lowercase namespace grammar, including empty tenant for single-instance mode. `WorkspaceIdentity` contains operator-verified expected workspace ID, instance ID and a nonzero instance generation. IDs are bounded to 128 ASCII identifier characters. They do not attest a debugger, artifact, PID, target state or current native session; an MCP session ID is never used as workspace identity.

The registry reserves the entire single-context instance, its exact configured endpoint URL, and the tenant/flow key. Each fence is checked independently: another flow cannot use an endpoint alias to claim the same instance, an instance alias cannot claim the same endpoint, and the same flow cannot silently move to a different instance/endpoint. URLs are compared as configured; DNS/transport aliases and true instance identity require deployment qualification. At most 16 active reservations are retained.

An identical live claim with the same owner, identity, complete configuration and authority pointer returns the existing handle. Changes to owner, generation, workspace, endpoint/configuration, credential reference or authority cannot replace it. Conflicts and capacity limits return sanitized `not_dispatched` errors with `ErrWorkspaceInUse`; invalid input returns `ErrInvalidWorkspace` or the existing client configuration error. Failed validation cannot consume a reservation. Concurrent competing flows have one winner.

`WorkspaceRegistry`, `BoundWorkspace` and the shared authority contain mutexes and must not be copied. Keep the same registry and authority for all consumers in the policy/endpoint domain. Multiple independent registries are not cross-process ownership enforcement; the authenticated endpoint must also deny unauthorized principals. Production routing and direct-listener bypass controls remain qualification gates.

## Owner-facing operations

A `BoundWorkspace` keeps its client private and fixes its endpoint, credentials, authority and workspace identity. A `WorkspaceCaller` carries the trusted `AuthorizationContext`, flow ID and expected instance generation. Model arguments cannot supply or override these fields.

- `Connect` checks ownership and current policy before credential access and initialization.
- `RefreshCatalog` checks the owner on admission and every HTTP page; the owned permit is preserved when the catalog creates a per-page request scope. Publication remains complete and atomic.
- `CallTool` resolves an admitted model name and uses the configured live authority. Owner/generation, policy revision, exact tenant/user/agent-role/contract grants and actual outbound raw name must all agree before the local dispatch attempt.
- `Catalog` returns copied current/history inventory only to the bound owner under current enabled policy/revision. The owner can read noncurrent history after Close; a second flow gets no snapshot.
- `Close` requires the same owner and generation, seals admission and delegates one owned bounded session teardown. It remains available after tool-policy revocation so a rightful owner can request cleanup. It does not grant another flow access or terminate a debugger/debuggee.

Ownership is checked before waiting/starting work, after acquiring the operation slot and at the HTTP attempt boundary. A bound transport requires its own private permit and refuses mismatched authority or captured authorization context. Raw `CallTool`, snapshot-only `CallApprovedTool` and unsupported RPC methods cannot bypass live authorization on a bound client, even if an internal caller accidentally uses the lower-level client with an owned context. The public bound handle exposes no raw client, reset or resource-forwarding API.

Binding admission holds its mutex, then the live authority mutex, for local checks/attempt recording. S2.4 durable intent persistence also holds the binding mutex before the final live authority check; local filesystem writes are bounded in size but not by network deadlines. Network work runs outside those mutexes. Catalog publication uses the existing client slot. Close seals the binding before cancelling the client and waits outside the binding mutex, so owned DELETE cannot deadlock behind its caller. Already attempted work remains subject to honest known/unknown outcomes; revocation or closing a socket does not establish remote cancellation.

## Opt-in synthetic endpoint profile

The test endpoint supports an explicit `fixed-owner-v1` HTTP profile. This is a declared mock integration extension, not standard MCP or a claim that real REA/x64dbg accepts these headers. The bound transport requires successful responses to acknowledge the profile and exact scope; it refuses an endpoint that silently ignores scope headers. This acknowledgement is a tested transport contract, not native identity attestation.

The configured bearer token authenticates one fixed owner. Up to 16 additional synthetic credentials may identify known other principals; they are denied this workspace with 403. Unknown credentials receive 401. Caller-supplied IDs or knowledge of the MCP session ID cannot change the credential's principal. Policy inputs are copied so later caller mutation cannot authorize another credential.

The client injects trusted canonical `X-Pentagi-Tenant`, `X-Pentagi-User`, `X-Pentagi-Flow`, `X-Pentagi-Workspace`, `X-Pentagi-Instance` and `X-Pentagi-Generation` headers. After credential-to-owner authentication, the mock checks all six against fixed server configuration before initialize, notifications, discovery/paging, calls, session DELETE and any plain/unknown route sharing the listener. Successful authorized responses add `X-Pentagi-Workspace-Profile: fixed-owner-v1` and the fixed scope headers. Changing request headers or arguments cannot mint authority. Compromise of the owner's credential is outside this credential-isolation proof.

In this profile, each accepted initialize receives a distinct protocol session ID. A denied second initialize or DELETE cannot replace/close the owner's session, and stale session IDs fail after an owner-controlled protocol session replacement. DELETE compares and clears under one mutex so stale cleanup cannot clear a replacement between validation and mutation. This tests protocol-session fencing only; S2.4 adds durable local generation recovery; native verification remains M04/M05. The mock still only dispatches synthetic fixture metadata; its plain/Evidence routes have no real Evidence store. Denial on those routes proves admission ordering, not implemented C07 retention or reference retrieval.

Unverified/mismatched response acknowledgements fail after a local HTTP attempt with an unknown outcome, retire the client and retain the reservation. A failed initialize may have created remote state even if no usable session was returned. Do not treat a later local Close result as proof that such remote state or native resources were cleaned.

## Retention and remaining gates

No timer, disconnect, failed call, successful DELETE, cleanup counter or Close releases a reservation. Idle catalog history and unresolved cleanup remain owned. A closed handle cannot be rebound, including by the same owner or by claiming a new generation. S2.4 adds [durable restoration and verified recovery/release](mcp-recovery.md) for the Linux host-local profile. It preserves this retention rule and permits only explicit verified newer-generation resume or release; there is no implicit handover or eviction.

S2.5 now supplies default-disabled startup/configuration/installer wiring. Native flow identity/privileges and operator API/disclosure remain M03; effective real server enforcement remains M04/M05. Native executor invocation records, disclosure, operator controls and full Evidence handling remain M03/M04. The synthetic profile cannot establish real transport/private-channel security, native readiness, process/artifact identity or crash safety. No application startup, migration, generated API, frontend, REA source, Windows process or native target is changed by this milestone.

## Verification

Public binding workflows live in [`binding_test.go`](../pkg/mcp/binding_test.go); final HTTP guards are exercised through the public RoundTripper in [`http_test.go`](../pkg/mcp/http_test.go). Endpoint access tests in [`access_test.go`](../internal/mcptest/access_test.go) send real loopback requests with wrong credentials, forged owner scope and known/stale session IDs. Shared harness builders remain in each package's `fixtures_test.go`.

The tests assert no outbound requests for local denials; direct unauthorized endpoint requests must be denied before session mutation, catalog output or started operations. Positive JSON/SSE paginated workflows preserve independently known fixture/provenance values. Separate cases cover concurrent reservations, independent instance/endpoint/flow fences, protected local history, revocation-compatible cleanup, pending native cleanup, unknown outcomes and refusal of unverified scope acknowledgements.

```bash
go test -race -count=1 -timeout=90s ./pkg/mcp ./internal/mcptest
go vet ./pkg/mcp ./internal/mcptest
go build ./pkg/mcp ./internal/mcptest
```

The [S2.3 validation manifest](mcp-binding-validation.json) and [raw race report](mcp-binding-race.jsonl) retain exact source/dependency/corpus hashes, final results, bounded sequential mutation evidence and unexecuted tiers. Earlier milestone reports remain historical snapshots. This manifest is the historical S2.3 snapshot. The [S2.4 recovery manifest](mcp-recovery-validation.json) qualifies the current journal/binding/recovery revision and earlier regressions. S2.5 now completes applicable local/mock startup/admission qualification; native agent and real endpoint gates remain M03–M05.

S2.3 validation on 2026-12-07 passed 13 new public-entry tests with 71 subtests. The complete affected race suites passed 69 MCP tests/322 subtests and 20 harness tests/63 subtests: 89 top-level tests and 385 subtests. Vet, affected-package build and gofmt passed. Forty-seven targeted mutations produced failing tests in sequential throwaway copies; baseline/restored controls passed, no process-family time/RSS bound was exceeded and source hashes remained unchanged. The tests also exposed and pin preservation of the binding permit across catalog pages. This is targeted behavior evidence, not an exhaustive mutation score.

S2.5 [deployment admission](mcp-deployment.md) now wires default-disabled startup, mounted operator configuration, explicit fresh-state provisioning and installer controls without connecting or exposing agent tools. The [deployment manifest](mcp-deployment-validation.json) qualifies the current source; this milestone record retains its historical scope. M02 is complete for applicable local/mock admission; Stage 3 / M03 and real endpoint/native verification remain pending.
