# Forwarded x64dbg endpoint preflight

On December 9, 2026, the operator supplied `http://127.0.0.1:9094/`, reported VM port forwarding and a listening server, and stated that the latest x64dbg MCP server release is installed. The [measured receipt](mcp-x64dbg-endpoint-preflight.json) records direct downstream checks from this Linux host, with bounded requests and no native tool dispatch.

| Probe | Observed result | Meaning |
| --- | --- | --- |
| `OPTIONS /` | HTTP 204 | The forwarded HTTP listener responds |
| MCP `initialize`, no bearer credential | HTTP 401 | Anonymous initialization is refused |
| MCP `initialize`, deliberately invalid bearer credential | HTTP 401 | The tested invalid credential is refused |

The current [GitHub latest release](https://github.com/duty1g/x64dbg-mcp-server/releases/tag/v1.9) is v1.9, published November 22, 2026, matching the S5.1 candidate and its advertised archive digest. This metadata and the operator's statement do not prove the running server's version or installed plugin bytes. Initialization did not succeed, so no protocol, server identity or catalog has been measured.

Continue after the operator supplies an absolute private credential-file path on this Linux host; read the token directly and never print it or write it into this report. Perform authenticated initialization and metadata discovery before native observations. The supplied endpoint is recorded here rather than inserted into the offline lab manifest with invented protection references or credentials. Actual forwarding protection, both-hop ownership, installed binary measurements, native identity and the remaining [Stage 5 milestones](../../IMPLEMENTATION_PLAN.md#stage-5-smaller-milestones) remain pending. No debugger load, attach, execution, pause, mutation or cleanup operation was performed.

## Authenticated continuation

The operator supplied a private credential-file reference on the Linux host. The file was read directly without printing its contents; it was regular, owned by the current process user and inaccessible to group/other users. The operator clarified that forwarding is direct QEMU TCP, with no encrypted tunnel configured. This is recorded as the actual topology; it is not represented as `encrypted_tunnel` in the offline manifest.

The [authenticated receipt](mcp-x64dbg-authenticated-preflight.json) records HTTP 200 for initialization, HTTP 202 for the initialized notification, and HTTP 200 for one complete catalog page. The announced identity is `x64dbg-MCP Server` / `1.9` / `2024-11-05`, matching the selected downstream candidate. The catalog advertises 80 tools; `GetDebugState` and `ListModules` both declare object input schemas with zero properties and no required arguments. Responses were bounded and duplicate-member JSON was rejected by the probe parser.

This verifies direct downstream authenticated metadata interoperability. Announced identity does not establish the installed binary digest, debugger build or current native target identity. No native tools, debugger execution controls or target mutations were dispatched. Stage S5.2 remains partial: the configured encrypted-channel gate is not satisfied, the northbound PentAGI-to-host REA hop was not exercised, and both-hop ownership/binary inventory qualification remains pending. Ordinary application activation stays disabled. The earlier unauthenticated results are preserved above as the denial checks preceding this continuation.
