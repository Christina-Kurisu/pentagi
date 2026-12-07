# PA-REA-X64DBG-001 — First Integration Target Profile

Version: 0.1 — planning candidate
Parent: PA-REA-001 v0.3-R2 (unchanged)
Selected endpoint: https://github.com/duty1g/x64dbg-mcp-server

## 1. Scope and authority

The user selects x64dbg and the duty1g plugin as the first concrete integration target. Retain PentAGI in Docker, native MCP tool integration, host REA as primary MCP server, and thin Windows guests. This profile specializes the parent contract's §§5, 6.3, 7, 8 and 10.2; it does not replace its safeguards or authorize repository edits. Proposed first acceptance scope: one owned benign x64 executable, manually prepared by the operator, one Windows guest, one x64dbg instance, one isolated REA workspace and one active PentAGI flow. Initial model-visible operations are read-only observations; operator retains debugger execution control.

## 2. Endpoint evidence

Source: https://github.com/duty1g/x64dbg-mcp-server/blob/main/README.md (default branch inspected 2026-12-07 via GitHub; commit and release not yet pinned).

The README describes an in-process Zig native plugin with Streamable HTTP and SSE, mandatory bearer authentication, automatic server startup with x64dbg, x32/x64 builds, 80 tools and 22 debugger callbacks. It states that HTTP is unencrypted. Its documented project structure places plugin bootstrap in `src/main.zig`, debugger SDK bindings in `src/core/bridge.zig`, configuration in `src/core/config.zig`, server/dispatch in `src/core/mcp_server.zig`, and tool schemas/handlers in `src/mcp/tools.zig`. These are source-reading anchors, not an audited implementation or proof of interoperability. The README's MCP version label and actual negotiation semantics require qualification. No separate guest REA installation or compatibility bridge is planned unless a verified incompatibility requires it. Treat the plugin as a powerful privileged interface; its entire advertised catalog is not the authorized initial catalog.

## 3. Concrete architecture and responsibilities

```mermaid
flowchart TD
  P[PentAGI in Docker: 03.02 and 04.01 native MCP]
  R[Host REA: C02 primary MCP server]
  A[REA C04/C05/C06/C07/C12: capability and workspace context]
  V[REA C10: proposed x64dbg observation provider]
  I[REA C11: downstream MCP connection]
  X[Windows x64dbg with duty1g plugin]
  T[Owned benign debuggee]
  P <-->|IF-15| R
  R --> A --> V --> I
  I <-->|IF-16| X
  X <-->|IF-17 native debugger API| T
```

IF-17 covers the embedded plugin-to-debugger interface; the debugger-to-debuggee relation is native execution, not another MCP connection. IF-18 handles evidence/resource references and IF-19 covers readiness and validity. Retain LC-15 through LC-20 as defined by the parent. C10 provider placement is provisional; verify existing contracts and reuse C08/other existing responsibilities only where semantically appropriate.

| Region | First-slice obligation |
|---|---|
| PentAGI 04.01, 03.02 | Qualify existing/upstream native MCP and approved individual tool exposure; preserve native executor and Docker behavior |
| PentAGI 03.01, 03.04, 03.05 | Associate one flow with one workspace, bounded research objective, provenance and explicit blocked/partial status |
| PentAGI 06.01/02/03, 01 | Config, independent access control, lifecycle and correlated diagnostic records |
| REA C01/C02 | Configure and qualify existing primary MCP interface; restrict access and isolate session |
| REA C04/C10/C11 | Compose an observation provider and qualify downstream protocol, result mapping, errors and credentials |
| REA C05/C06/C07/C12 | Reuse existing research context, session and evidence identities as appropriate; do not force runtime sessions into binary-session contracts |
| Windows plugin | Existing native endpoint; operator launches debugger and prepares approved target; no custom guest agent |

## 4. First workflow acceptance scenario

1. Operator prepares owned benign fixture, known expected observations, guest, debugger and authorized workspace. No third-party or live external target.
2. Qualify plugin locally and qualify protocol/permissions with the model-independent client path in the lab. Verify unauthorized access is rejected and only necessary connectivity exists.
3. Qualify host REA's approved observation capability mapping and native PentAGI MCP discovery/result delivery. Use a mock endpoint first where appropriate.
4. Run the complete PentAGI -> host REA -> x64dbg path against the prepared fixture, comparing bounded debugger status and module metadata observations against operator-verified expected values.
5. Preserve the workspace, observation origin, session/target identity and freshness, result and limitations; present accessible report. Explicitly record operator-owned steps and final disposition.
6. Exercise blocked readiness, denied requests, wrong/stale target, and disconnect/reconnect separately; reject unknown outcomes as success. Ensure existing Docker workflow remains usable.

Initial essential capabilities: readiness/status observation, selected benign target metadata, attributed result, evidence preservation, report and safe failure handling. Operator-owned: VM startup, debugger startup, target loading, execution control and shutdown. Additional analysis operations and state-changing tools remain outside first-slice acceptance; qualify separately. The initial workflow is a bounded assisted diagnostic workflow, not full reverse engineering, kernel or Hyper-V qualification.

## 5. Major implementation gates

| Gate | Required evidence |
|---|---|
| X01 Source baseline | Pin PentAGI, REA, plugin and x64dbg versions; inspect existing MCP integration and REA provider contracts |
| X02 Compatibility | Verify both MCP hops, actual protocol negotiation, authentication, schema/result semantics and approved tool catalog |
| X03 Isolation | Restrict access independently of model instructions, one workspace and authorized target, protected credentials, no untrusted network exposure; account for lack of TLS |
| X04 Readiness and lifecycle | Distinguish endpoint availability from valid debugger session, target state and observation freshness; bounded failure and operator recovery |
| X05 Evidence/output | Compare observations to known ground truth, correlate records, preserve accessible report without needing a live session |
| X06 Regression | Verify existing Docker execution and blocked/denied/stale/disconnected paths |

Inherit all applicable G01–G22 and W01–W04 obligations from the parent. Defer unrelated endpoints, advanced concurrency, automatic VM administration and nonessential functionality explicitly. No broad tool forwarding, unrestricted commands, memory modification or automatic execution control is necessary for this first acceptance slice.

## 6. Open decisions and evidence limits

- Actual plugin release/commit, compatible debugger version, protocol negotiation, endpoint binding, timeout and session semantics remain unverified.
- Actual PentAGI native MCP implementation availability and REA provider extension points remain unverified; reuse existing code where possible.
- Whether REA can represent an observation-only debugger context independently of a binary provider must be checked before changing C06/C12.
- Operator-approved output destination and the exact benign fixture remain to be selected during planning.
- No source edits, installation, compilation or runtime tests performed. The target selection is confirmed; the first workflow and component mapping are proposed planning decisions.
