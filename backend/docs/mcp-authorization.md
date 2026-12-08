# MCP live authorization and revocation

S2.2 adds [`authorization.go`](../pkg/mcp/authorization.go), an in-memory scoped policy owner and `Client.CallAuthorizedTool`. It extends the S2.1 [contract gate](mcp-policy.md). This is a tested local library boundary, with no application startup, agent, API, persistence or real endpoint activation. [S2.3 fixed-owner binding](mcp-binding.md) now wraps this live gate for the local/authenticated-mock lane; S2.4 adds [durable local ownership/recovery](mcp-recovery.md); production wiring remains S2.5.

## Trusted inputs and policy ownership

`Principal` is the exact tuple `(TenantID, UserID, AgentRole)`. It must come from authenticated server and executor state, not a tool argument or a model-selected field. User IDs must be positive; tenant names use the existing short lowercase identifier grammar, with empty tenant selecting the application's single-instance namespace. Agent role tokens are case-sensitive lowercase identifiers up to 64 characters. The owning integration must supply the current actual executor role from PentAGI's authoritative `MsgchainType`; this library keeps no duplicate role enum or authentication system.

An `AuthorizationPolicy` explicitly enables dispatch and contains `ScopedToolApproval` entries. Each entry combines an S2.1 server/raw-tool/whole-contract grant with exact permitted principal tuples. Separate user and role lists are not combined into a cross product. For example, permitting `(lab, 7, pentester)` and `(lab, 8, coder)` does not permit `(lab, 7, coder)` or `(lab, 8, pentester)`. There are no wildcard principals or implicit grants from discovery, read-only hints or supplied arguments.

`NewPolicyAuthority(config)` validates and copies configuration without I/O, starting at revision 1. Nil and zero-value authorities deny calls. A disabled or empty configured authority also authorizes no operation. At most 16,384 tool grants, 64 principal tuples per grant and 65,536 total tuples are admitted. Empty/duplicate/invalid scopes and duplicate/invalid contracts reject the entire configuration, including when disabled. Caller mutation of input slices after return cannot change the authority.

The trusted owner must keep one shared `PolicyAuthority` pointer alive for its policy domain and cached consumers. The authority contains a mutex and must not be copied. Update it through `Replace`; do not construct a fresh authority per invocation or replace the owner pointer while old cached consumers remain live. Revisions are in-memory and local to this owner, not durable generations or cross-process credentials. Process restart and durable ownership require S2.4 revalidation.

## Atomic replacement and cached definitions

`Revision()` reads the current revision under the authority mutex. A tool definition's `AuthorizationContext` carries a trusted principal and the exact policy revision reviewed by its builder. Zero and stale revisions are denied. A caller must explicitly rebuild or adopt the new reviewed revision; fetching a number does not authenticate the principal or approve a changed contract.

`Replace(expectedRevision, config)` builds and validates a complete copy before publication. Under the same authority mutex used for dispatch admission, it compares the current revision, publishes the replacement and increments the revision. Even replacing identical configuration creates a new revision and invalidates old callers. Invalid input or a stale concurrent writer returns zero and a sanitized error, leaving the accepted state intact. Two writers using one revision cannot both publish. Nil/zero authorities cannot be activated through Replace, and revision exhaustion refuses rather than wrapping.

Disabling a policy, removing a grant or removing a principal is revocation. Already cached callers retaining the shared authority cannot continue using the old immutable snapshot. A stale caller receives `stale_policy_revision`; a newly reviewed caller still has to satisfy the replacement's enablement, exact contract and principal grant.

## Dispatch boundary and outcomes

`Client.CallAuthorizedTool(ctx, authority, caller, modelName, arguments)` uses the client's owned operation slot and its current internal catalog to resolve the model-facing mapping. It captures the canonical raw tool and fingerprint in the operation scope. Immediately before the HTTP transport attempt, the wrapper verifies a tools/call request with an ID and the same outbound raw name, then consults the live authority.

Under the authority mutex, the gate checks a live owner, exact revision, well-formed trusted principal, enablement, server/raw-tool/fingerprint grant and exact principal tuple. It also refuses a repeated attempt within that operation scope. Only after all checks pass does it record the local dispatch attempt. The mutex is released before network I/O, so a blocked remote call cannot prevent a policy update.

Replacement and the local attempt record have a defined order. A call admitted first is already attempted and may write or complete after replacement returns. Revocation does not claim to cancel that call or native debugger work. A call not yet admitted at replacement must recheck the new revision and grants; denial makes zero endpoint requests. The tests cover both already attempted work completing honestly and queued old/new callers being refused after revocation. Publication/disclosure policy for an already returned result is a separate M03 boundary.

A local denial returns nil result, a sanitized `RequestError`, `not_dispatched` and `errors.Is(err, ErrNotApproved)`. It does not retire a healthy client, replay a call or establish readiness. A tool error remains `reply_received` with untrusted failure content; a lost reply remains `unknown` and retires the client. The bounded wire observer and original operation deadlines continue to apply.

The S2.1 `CallApprovedTool` and raw `CallTool` remain lower-level component seams. Production consumers must use S2.3 `BoundWorkspace` operations, which wrap this shared live authority through `CallAuthorizedTool`, and add production identity routing and disclosure gates. A direct caller of a lower-level seam or another process reaching the remote endpoint is outside this in-process gate; production routing and server-side isolation must enforce those boundaries before agent exposure.

## Validation and remaining scope

Public-entry tests in [`authorization_test.go`](../pkg/mcp/authorization_test.go) cover bounded scopes, exact tenant/user/role pairs, copied configuration, honest JSON/SSE results and errors, invalid/concurrent replacement, cached revocation/regrant and active/queued call behavior. The public RoundTripper cases in [`http_test.go`](../pkg/mcp/http_test.go) verify the final live check, actual wire name, request shape and one-attempt bound. Shared endpoint/authority setup lives in [`fixtures_test.go`](../pkg/mcp/fixtures_test.go). Denied cases check unchanged received-request counts and zero started operations; forged authorization fields in arguments cannot override the trusted principal.

Run from `backend/` with the pinned Go toolchain and permission to bind isolated loopback ports:

```bash
go test -race -count=1 -timeout=90s ./pkg/mcp ./internal/mcptest
go vet ./pkg/mcp ./internal/mcptest
go build ./pkg/mcp ./internal/mcptest
```

The [S2.2 validation manifest](mcp-authorization-validation.json) and [raw race report](mcp-authorization-race.jsonl) retain final hashes, commands, targeted mutation proofs and unexecuted tiers. S2.1 and earlier evidence remains historical. No environment/Compose/installer flag, serialized configuration loader, REST/GraphQL/generated output, database schema, frontend or REA source changes here. The typed configuration owner is implemented; production configuration/authentication routing and wiring remain S2.5. S2.3 adds the fixed-owner in-memory/authenticated-mock binding lane, S2.4 adds durable Linux host-local stale/restart/cleanup ownership, and M03 supplies the actual executor, invocation journal, data disclosure and operator visibility. Stage 2 and full T06/T07/T08 acceptance remain open.

S2.2 validation on 2026-12-07 passed eight new public-entry tests with 38 subtests. The complete affected race suites passed 59 MCP tests/277 subtests and 17 harness tests/37 subtests: 76 top-level tests and 314 subtests. Vet, affected-package build and gofmt passed. Twenty-nine targeted sequential mutations produced failing tests in throwaway copies; baseline/restored controls passed, no process-family time/RSS bound was exceeded and workspace source hashes remained unchanged. This is targeted behavior evidence, not an exhaustive mutation score.

The [S2.3 binding contract](mcp-binding.md), [validation manifest](mcp-binding-validation.json) and [race report](mcp-binding-race.jsonl) record the subsequent client/HTTP/catalog/authority integration and endpoint profile, including S2.2 regressions. This S2.2 record retains its historical snapshot.

The [S2.4 recovery contract](mcp-recovery.md) and [validation manifest](mcp-recovery-validation.json) extend this authority with durable local ownership and blocked restoration. Policy grants/revisions remain in-memory; recovery does not restore or manufacture them. Production storage/configuration routing remains S2.5.

S2.5 [deployment admission](mcp-deployment.md) now wires default-disabled startup, mounted operator configuration, explicit fresh-state provisioning and installer controls without connecting or exposing agent tools. The [deployment manifest](mcp-deployment-validation.json) qualifies the current source; this milestone record retains its historical scope. M02 is complete for applicable local/mock admission; Stage 3 / M03 and real endpoint/native verification remain pending.

The [Stage 2 audit](mcp-stage2-audit.md) adds trusted `Deployment.ReplacePolicy` within the mounted server/owner/role ceiling, preserving the shared authority and revision invalidation. Owner cleanup/status/release remains available after tool-policy revocation without restoring tool access. Native operator endpoint authorization remains M03 work.

S3.1 adds the [approved inventory/executor preview](mcp-executor-preview.md) using the same exact grant/principal checker as HTTP dispatch. Its [manifest](mcp-executor-preview-validation.json) records the subsequent shared authorization source revision and regressions; preview preparation grants no invocation or disclosure permission.
