# A1 local model connection and protocol checkpoint

Status: A1.1 and A1.2 are implemented and qualified for the isolated Linux/Docker test described here. The later [A1.3 binding checkpoint](mcp-local-model-binding.md) connects this provider to the isolated web preview. This document and its manifest retain the A1.1/A1.2 measurements; the full result-bearing assistant loop remains A2–A6 in [the delivery plan](mcp-local-assistant-plan.md).

## What changed

`backend/pkg/providers/localmodel/connection.go` adds a local connection owner using the existing custom OpenAI-compatible provider. The selected endpoint, requested model, advertised models, reasoning-preservation setting and configuration digest are available as copied metadata. Connection success is distinct from tool-protocol qualification. A requested alias may be absent from the advertised model list and still qualify through a successful real exchange.

The current profile admits literal IPv4/IPv6 loopback `/v1` endpoints only. Its transport permits the selected endpoint's model listing and chat-completion paths, disables proxy routing, refuses redirects and bounds each response to 1 MiB. Metadata opening honors the caller's cancellation. Closing the connection prevents new requests; active requests retain their caller-owned cancellation. These limits are local-profile constraints, not a claim that arbitrary remote providers or Docker DNS aliases have been qualified.

`backend/pkg/providers/custom/custom.go` adds `NewWithHTTPClient` so the local connection can retain caller-owned transport controls. The existing `New` constructor still builds its normal configured client and delegates to the same provider construction. Existing custom-provider tests pass with the new seam.

`backend/pkg/providers/localmodel/probe.go` implements a two-round conformance check. The model must request the offered harmless `probe_read_value` function with the exact fixture key. The application supplies an unpredictable value associated with that model tool-call ID. The model must then return that exact value as a complete final answer. The value is absent from the initial prompt, and a truncated response, invented answer, extra tool call, invalid arguments or unapproved function cannot qualify.

Reasoning fields are preserved when supplied by the endpoint and enabled for the connection. Tests verify their association across the tool round. The live report separately records whether any reasoning field was actually observed; absence does not become a fabricated reasoning transcript. A failed recheck removes an earlier successful protocol status. Concurrent probes report busy, while metadata remains readable during an active call.

`backend/cmd/localmodelqual/main_linux.go` provides the Linux CLI. Credentials come from an absolute private regular file opened without following a symlink or blocking on a FIFO. Reports expose statuses and metadata rather than credential contents, raw model bodies or private credential paths. The CLI performs no MCP or debugger dispatch and grants no permission to disclose native observations.

## Actual local model result

The source was compiled and executed as UID/GID 1000 in a temporary Docker container with host networking, a read-only root filesystem, no Linux capabilities, no-new-privileges and read-only binary/private-input mounts. The normal PentAGI container and its local model configuration were used as the credential/model input source; their settings were not changed.

| Observation | Measured result |
| --- | --- |
| Endpoint from the host-network test container | `http://127.0.0.1:8080/v1` |
| Requested model alias | `local-model` |
| Advertised model | `qwen-reasoning` |
| Complete provider rounds / HTTP model requests | 2 / 2 |
| Harmless fixture function calls | 1 |
| Final answer matches actual tool result | Yes |
| Reasoning fields present in this live exchange | No; preservation was enabled and separately tested using the protocol fixture |
| MCP or debugger dispatch | None |
| Result | Local function/result/final-answer protocol qualified |

This replaces the earlier eight-token connectivity check as evidence for this selected model's tool protocol. It does not establish native result disclosure, a persistent chat, the web conversation loop, debugger search, or complete Stage 5 qualification.

## Usage

Build from `backend/` with `go build -o ../integrations/x64dbg/.local/bin/localmodelqual ./cmd/localmodelqual`. The CLI targets the model only. It does not require a Windows guest or a prepared debugger.

```bash
./integrations/x64dbg/.local/bin/localmodelqual \
  -endpoint http://127.0.0.1:8080/v1 \
  -model local-model \
  -token-file /absolute/private/model.token \
  -probe -preserve-reasoning=true \
  -timeout 90s -max-tokens 2048
```

Without `-probe`, a successful report says `connected` with `tool_protocol=not_tested`; no inference occurs. With `-probe`, exit 0 and `status=qualified` require the complete fixture exchange. Exit 2 indicates invalid input or an unavailable private credential; exit 3 indicates a failed connection or incomplete/incompatible protocol. Response statuses distinguish authentication refusal from an unusable endpoint. Probe errors report a fixed failure code and retain diagnostic counts.

The call timeout is configurable between 1 and 120 seconds, and output tokens between 128 and 8192 per model call. The default probe deadline is 90 seconds and output budget 2048. `model_calls` counts logical provider rounds; `model_http_requests` separately counts HTTP generation attempts, including any provider-internal retries. A qualification report is metadata and compatibility evidence, not an authorization token or a substitute for A3's provider-bound result-delivery capability.

## Validation and remaining work

The race-enabled owning suites cover endpoint/configuration restrictions, alias handling, copied metadata, redirects, credentials, bounded catalog responses, a complete SDK tool exchange, argument/schema refusal, output truncation, reasoning preservation, model tool-call IDs, cancellation, concurrent probes, closure and failed requalification. Disposable-copy fault checks verify caller transport retention, the literal response budget, function approval, actual result verification, reasoning preservation, tool-call association and private credential permissions. Restored controls pass.

Run `go test -race ./pkg/providers/localmodel ./pkg/providers/custom ./cmd/localmodelqual` from `backend/`. The [validation manifest](mcp-local-model-a1-validation.json) and [fault-check results](mcp-local-model-a1-mutations.json) own the exact source, binary and live scope. The private input, credential, raw CLI report and fault logs are under `integrations/x64dbg/.local/local-model-a1/` and remain excluded from Git and the main Docker build context.

The subsequent [A1.3 checkpoint](mcp-local-model-binding.md) implements server-owned provider selection, binding revision and web readiness metadata with a real local-model browser test. A2 adds durable conversations and background turns, A3 permits scoped delivery of actual MCP result bodies to the selected local model, and A4–A6 complete and qualify the usable web assistant loop. No existing disclosure guard was weakened by this checkpoint.
