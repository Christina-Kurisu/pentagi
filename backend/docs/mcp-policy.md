# MCP contract approval gate

S2.1 implements an isolated operator-supplied approval policy in [`policy.go`](../pkg/mcp/policy.go) and the `Client.CallApprovedTool` dispatch entry. It extends the [client foundation](mcp.md) and [inert catalog contract](mcp-catalog.md). It does not enable MCP in application startup or complete Stage 2 authorization/workspace binding.

## Policy input and ownership

`NewApprovalPolicy(enabled, approvals)` validates and copies an immutable policy without filesystem or network access. Nil policies, zero-value policies, disabled policies and empty allowlists authorize no calls. Invalid inputs return a nil policy and the sanitized `ErrInvalidApprovalPolicy`, including when the requested policy is disabled.

Each `ToolApproval` contains the exact configured `Server` alias, case-sensitive `RawName` and lowercase 64-character `ContractSHA256`. Aliases and names must satisfy the existing server/tool grammar. Wildcards are unsupported. Duplicate server/tool pairs reject the whole policy, even when their digests agree. The policy holds at most 16,384 grants, matching the configured maximum of 16 servers times 1,024 tools. Caller changes to the input slice do not change the policy.

Approval comes from a trusted operator/configuration owner. An admitted discovery snapshot is input to review, not permission to manufacture approval automatically. The whole-tool fingerprint already includes endpoint URL, server name/version, protocol, selected schema profile and canonical advertised definition. A description, schema, effect hint or endpoint/server identity change cannot inherit the old matching digest. Those advertised identities remain untrusted claims rather than native endpoint attestation.

The S2.1 component alone has no live policy authority or identity/workspace scope. [S2.2](mcp-authorization.md) now provides the in-memory owner, exact principal scopes and revision/revocation checks; [S2.3](mcp-binding.md) now provides fixed-owner local/authenticated-mock binding; S2.4 still provides durable recovery and safe release. A copied immutable policy is not a revocation mechanism.

## Dispatch contract

`Client.CallApprovedTool(ctx, policy, modelName, arguments)` accepts a model-facing name from this client's internally retained current catalog. It does not accept a caller-supplied snapshot, alternate URL, credentials, raw-tool selector or workspace selector. Raw names, unknown mapped names and discovered but unapproved tools are refused. Read-only hints do not authorize a tool.

The shared call path validates the basic local arguments and acquires the client's operation slot/deadline before authorization. Under that slot, the gate checks an enabled policy, a current catalog, the explicit server/raw-name grant and exact contract digest, then resolves the stored mapped name to its canonical raw tool name. Catalog refresh and dispatch use the same slot, so a queued call cannot validate one catalog and dispatch against a concurrently published replacement. The catalog mutex protects the lookup and is released before HTTP work.

Policy denials return a nil result and a `RequestError` with `not_dispatched`, with `errors.Is(err, ErrNotApproved)` true. Kinds distinguish a required/disabled policy, noncurrent catalog, unapproved tool and unapproved contract. No discovery, call, retry, reconnect or other endpoint request is performed by a denial. A local policy denial leaves an otherwise healthy connection usable. Arguments are required to be a bounded JSON object; full input-schema validation is not implemented by this gate.

After approval, the normal client preserves metadata, structured integers and tool-error content. A remote tool error remains `reply_received`; a lost reply remains `unknown`, retires the connection and prevents dependent dispatch without replay. Authorization does not establish semantic success, native readiness or confirmed remote cancellation.

`Client.CallTool` remains the explicit low-level transport seam used by Stage 1 qualification. It performs no approval check. Production integration consumers must route through S2.2 `CallAuthorizedTool` and the subsequent workspace/disclosure gates; exposing raw or snapshot-only APIs to an agent would bypass live revocation. This library milestone provides no production security boundary until those consumers and server-side controls are implemented and tested.

## Verification and remaining milestones

Tests live in [`policy_test.go`](../pkg/mcp/policy_test.go). They exercise the constructor and public approved-call entry through real isolated HTTP/SSE mock endpoints. Denial assertions check both unchanged received-request counts and zero started operations, so a mock's own rejection cannot hide an unauthorized outbound call. Positive controls verify the literal synthetic fixture digest/size through the mapped tool name, copied policy input, honest tool-error/unknown outcomes and no dependent replay. Failed or changed catalog refreshes cannot reuse the retained approval. Cancellation while refresh owns the operation slot is rejected before dispatch.

Run from `backend/` with the repository's pinned Go toolchain and permission to bind isolated loopback ports:

```bash
go test -race -count=1 -timeout=90s ./pkg/mcp ./internal/mcptest
go vet ./pkg/mcp ./internal/mcptest
```

The [S2.1 validation manifest](mcp-policy-validation.json) and [raw race report](mcp-policy-race.jsonl) record final commands, source/dependency/corpus hashes, bounded mutation proofs and unexecuted tiers. Earlier Stage 1 reports remain historical snapshots. This milestone changes no environment/Compose/installer setting, API, database schema, generated output, frontend or REA source. S2.2 qualifies the typed in-memory role and live policy/revocation owner; S2.3 qualifies fixed-owner local/authenticated-mock binding; S2.4 adds stale/restart/cleanup ownership; S2.5 completes the applicable production configuration wiring and integrated Stage 2 qualification. Stage 2 is not complete when this first contract gate passes.

S2.1 validation on 2026-12-07 passed five policy tests with 24 subtests. The complete affected suites passed 51 MCP tests/239 subtests and 17 harness tests/37 subtests: 68 top-level tests and 276 subtests under the race detector. Vet, affected-package build and gofmt passed. Eighteen targeted mutations caused assertion failures in isolated copies; baseline/restored controls passed, process bounds were respected and workspace source hashes stayed unchanged. This is targeted behavior evidence, not an exhaustive mutation score.

The [S2.2 live policy contract](mcp-authorization.md), [validation manifest](mcp-authorization-validation.json) and [race report](mcp-authorization-race.jsonl) own the subsequent authorization/HTTP implementation hashes and Stage 1/S2.1 regression checks. This S2.1 record remains a historical milestone snapshot.

[S2.3 binding](mcp-binding.md) now composes live policy and owner isolation; its [validation manifest](mcp-binding-validation.json) owns that subsequent source revision.
