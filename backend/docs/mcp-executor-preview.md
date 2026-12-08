# Approved MCP inventory and executor preview

S3.1 implements the registration foundation of Stage 3 through [`inventory.go`](../pkg/mcp/inventory.go), [`tools/mcp.go`](../pkg/tools/mcp.go), the custom/pentester factories in [`tools.go`](../pkg/tools/tools.go), and [`executor.go`](../pkg/tools/executor.go). It prepares individually approved tool definitions for trusted local review. It does not activate production agents or execute a remote tool. Stage 3 is incomplete; its remaining milestones are in the [implementation plan](../../IMPLEMENTATION_PLAN.md#stage-3-smaller-milestones).

## Approved inventory

`Deployment.ApprovedTools(server, caller)` reads existing in-memory catalog/policy state without connecting, discovering, reading credentials or invoking a tool. It requires the deployment's configured role and exact owner/generation, current enabled policy revision, a usable bound workspace and a current catalog. Closed, restored/blocked, stale or revoked contexts cannot produce a fresh inventory.

Each returned tool must match the current server/raw-name/contract fingerprint and exact principal grant under the shared authority lock. Empty approval produces an empty inventory. A principal with metadata access but no exact tool grant receives no tool descriptors. The authority uses the same contract/principal checker as HTTP dispatch; inventory inspection never marks a dispatch attempt.

The returned inventory contains a catalog revision, policy revision, instance generation and copied descriptors: raw/model names, description, provider schema and contract digest. It omits endpoint/credential references, raw producer `_meta`, full result data and Evidence bytes. Tool descriptions and schema annotations remain untrusted metadata. The snapshot records admission at capture time; it does not grant continuous readiness, invocation or model disclosure. Any later executor must repeat live checks before dispatch.

## Explicit executor registration

`CustomExecutorConfig.MCPPreview` and `PentesterExecutorConfig.MCPPreview` are optional trusted Go constructor inputs. Nil preserves ordinary native executors. No application controller supplies them in this milestone, and `MCP_ENABLED` still enables only Stage 2 startup admission. There is no serialized model-facing server selector or generic MCP gateway.

A nonnil `MCPPreviewConfig` selects one configured deployment/server and a caller pinned to the executor's actual tenant/user/flow. This first preview lane accepts the `pentester` role only; the caller generation and policy revision must also pass deployment admission. Other role factories have no MCP preview option. The custom constructor is a controlled qualification/review seam, not an alternate role bypass.

Registration appends one function definition per approved mapped tool. Provider schemas are retained as raw non-strict JSON parameters from the qualified portable projection. Raw MCP names never become aliases. Names are checked against native registry definitions/types, flow-native/external definitions/handlers and the executor's existing definitions/handlers before publication. A collision returns no executor and overwrites no existing registration.

MCP functions are nonbarriers. Existing native tools and barrier names stay intact. Per-executor `GetToolType` reports `MCPToolType` only for registered descriptors; the process-global native registry is unchanged and a name prefix grants no classification. Consumers can use the optional `MCPPreviewExecutor` interface for classification and copied `MCPTools()` metadata without widening `ContextToolsExecutor`.

`Tools()` returns copied function definitions; MCP raw parameter bytes are copied too. Reviewers cannot rename a returned native definition into an MCP entry or mutate a remote schema in the executor. Custom construction copies its input definitions and handler map before adding built-ins, so repeated construction and failed MCP admission cannot pollute the caller's configuration.

## Execution remains gated

A recognized preview name reaches the existing `ContextToolsExecutor.Execute` entry and immediately returns this fixed result:

```json
{"status":"blocked","outcome":"not_dispatched","reason":"mcp_execution_not_enabled"}
```

The guard precedes argument parsing, executor observations, message/tool-call writes, summarization, memory storage and handler invocation. It neither echoes arguments/thinking nor sends an MCP request. It returns no Go error because the current performer treats ordinary executor errors as candidates for automatic argument repair and retry. The JSON result explicitly states blocked, not successful native analysis.

This executor-level guard is not end-to-end provider disclosure qualification. Provider tracing, prompt/tool metadata exposure, chain persistence and other sinks require S3.3 before controller/model activation. Cached previews remain historical review artifacts after revocation; constructing a new preview with an old revision is denied, and executing an old preview still returns the fixed blocked result. S3.2 adds an explicit trusted `MockExecution` opt-in for controlled mock dispatch with durable invocation identity/outcomes and performer retry exclusion; the default preview guard remains in place. See the [invocation contract](mcp-invocations.md).

## Qualification and next work

Linux tests in [`inventory_linux_test.go`](../pkg/mcp/inventory_linux_test.go) and [`mcp_linux_test.go`](../pkg/tools/mcp_linux_test.go) use the real Stage 2 deployment and authenticated synthetic mock for initialization, catalog discovery and explicit contract review. Public factory/`Tools()`/`GetToolSchema()`/`Execute` cases check scoped registration, copied definitions/schemas, collision/default denial, native tools/barriers, per-executor classification and zero remote/executor-sink activity for preview execution. No mock `tools/call` operation is started by the preview.

The [S3.1 validation manifest](mcp-executor-preview-validation.json) and [raw race report](mcp-executor-preview-race.jsonl) record source/fixture hashes, commands, selected mutation checks and skipped/unexecuted tiers. Shared write doubles live in `tools/fixtures_test.go`; deployment document helpers live in `mcp/fixtures_test.go` so tests do not depend on helpers hidden in another test file.

S3.2 implements the [durable invocation path](mcp-invocations.md), typed outcomes and no automatic retry/argument repair for remote ambiguity. S3.3 establishes explicit disclosure destinations and sink controls. S3.4 adds authenticated flow/controller injection, minimum operator visibility and halt controls. S3.5 qualifies a complete scripted mock-agent workflow, preserving Docker-native behavior. Real REA/x64dbg and Windows analysis remain Stage 4/5 work.


S3.1 validation on 2026-12-07 passed four new public-entry tests/11 subtests. The complete affected race suites passed 178 tools tests/898 subtests, 89 MCP tests/385 subtests and 20 mock tests/63 subtests: 287 top-level tests and 1,346 subtests. One live Docker-dependent preparation test skipped because no daemon was available. Thirteen selected sequential mutations triggered failing tests, with passing baseline/restored controls, unchanged source/fixture hashes and 60-second / 1 GiB process-family bounds. Affected vet, server/installer builds, formatting and link checks passed. This qualifies metadata/registration and blocked preview behavior only; real invocation, provider disclosure and complete agent workflows remain later Stage 3 milestones.

## S3.4 runtime integration

The [owned runtime contract](mcp-runtime.md) supplies explicit authenticated local-mock execution, private immutable result publication/reads, exact flow ownership, truthful operator state and halt, and sealed cross-store metadata reconciliation. Earlier milestone validation records remain historical snapshots. Ordinary real-provider automation receives no MCP tools; full investigation/report qualification remains S3.5. No configuration/replacement/recovery HTTP API or real endpoint is introduced.
