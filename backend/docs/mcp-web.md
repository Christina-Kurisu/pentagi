# MCP requests from the web GUI

The complete local-model assistant follows [A1–A8](mcp-local-assistant-plan.md); [A1.3](mcp-local-model-binding.md) connects the preview to the qualified real local model. This document records the existing one-tool request interface and its historical acceptance scope. Full result-bearing conversations and answer generation become qualified only after the new milestones pass.

The flow UI supports a direct approved MCP tool form and an explicit MCP mode in Assistant. The ordinary Assistant defaults to its Docker execution path. Backend endpoint, credentials, approval policy and exclusive workspace ownership are configured by the operator; a browser request selects an approved tool within that binding.

## Use the running local test instance

Open `https://127.0.0.1:18443/flows/90001?tab=mcp`. This is the separate `pentagi-mcp-a13-final` Docker container with its own PostgreSQL container and `mcpweb` tenant. The regular application at port 8443 and its existing flows were left running. The login address and generated password are in the private file `integrations/x64dbg/.local/web-gui/login.json`; do not commit it. The certificate is the local test certificate.

The test flow is named **Qualified local AI MCP preview**. It was seeded as a finished flow in the isolated database to avoid starting an autonomous Docker investigation. MCP requests have their own explicit owned operation path and work on this retained flow. Its pinned local model is `local-model`, advertised as `qwen-reasoning`, at loopback port 8080. The nonroot test instance uses static Docker startup metadata and test embeddings; ordinary Docker sandbox execution is outside this validation.

1. Open the MCP tab and select **Connect MCP workspace** if needed. The expected readiness is `rea_lab_ready`; native identity remains unverified.
2. Select **Direct tool**, choose `observe_debugger_modules`, keep JSON arguments `{}`, and select **Call MCP tool**. The real server response appears inline; the expected fixture module is `pentagi-rea-observe-x64.exe`.
3. In Assistant, change **Execution target** to **MCP server**, enter `Read paused debugger status`, and select **Send MCP request**. The real local model selects the approved status tool and the real VM supplies its response. The MCP tab also offers this chat request form.
4. Inspect retained invocation history in the MCP tab. A failed or ambiguous delivery never triggers an automatic native retry. Retrying unchanged input uses the original request identity; inspect history before explicitly starting a new observation.
5. Use **Halt MCP** when finished with the binding. It closes admission locally; remote cancellation remains unconfirmed. Closing the debugger, changing targets and controlling execution belong to the operator.

The measured target during A1.3 browser acceptance was PID 8648, paused with native plugin state `LOCKED`, normalized by the qualified adapter. This value is a test observation, not a durable identity attestation. Keep the VM, forwarding and separately owned host REA process running while using the test GUI.

## Components and request contracts

| Component | Responsibility |
| --- | --- |
| `frontend/src/features/flows/messages/flow-assistant-messages.tsx` | Docker/MCP execution selector; Docker remains the default |
| `frontend/src/features/flows/mcp/flow-mcp-requests.tsx` | Chat composer, direct tool selector, JSON input, escaped inline responses |
| `frontend/src/providers/mcp-provider.tsx` | Authenticated REST calls, exact argument text, polling, request identities, stale response suppression |
| `backend/pkg/server/services/mcp_web.go` | Owned REST endpoints, strict duplicate-free request envelope, edit/view authorization |
| `backend/pkg/controller/mcp_web.go` | Per-flow exclusion, current instance/generation/revision/catalog/fingerprint checks, one approved execution, private retained response |
| `backend/pkg/providers/mcp_plan.go` | One model planning call using only the current prompt and approved tool definitions |
| `backend/pkg/mcp/web.go` | Strict object arguments preserving literal JSON numbers |

`GET /api/v1/flows/{flowID}/mcp/tools` returns approved raw tool names, descriptions, projected input schemas, contract fingerprints and catalog revision. It does not connect, approve tools, change ownership or expose credential values.

`POST /api/v1/flows/{flowID}/mcp/requests` accepts `request_id`, `instance_id`, `generation`, `policy_revision`, and `mode`. Chat mode requires `message` and the current qualified `model_binding`, and optionally accepts the current `catalog_revision`. Direct mode requires `tool`, `arguments_json`, `contract_sha256` and `catalog_revision`. Generations and revisions are decimal strings in browser requests. Arguments travel as original JSON text to preserve 64-bit addresses. Unknown, case-aliased, duplicate and trailing envelope fields are refused. The prompt limit is 4096 bytes and the argument-object limit is 16384 bytes.

The reply contains the invocation ID, generation, delivery outcome, semantic outcome, duplicate indicator and result availability. A planning clarification has a message and no invocation; the UI labels it **No tool dispatched**. A retained response is fetched through the existing owned result endpoint as opaque text. Native data renders in a text element; it is never interpreted as HTML or reserialized through JavaScript numbers.

The server-owned qualified binding must match the flow's provider/model selection and plans one tool call. Only the new user message and approved tool metadata enter that model call. Native response bodies are delivered to the operator and are excluded from this planner's context, conversation persistence, model follow-up, memory and telemetry. This is a request/response interface with model-assisted selection; autonomous multi-step reasoning over native results requires additional disclosure and provider qualification. The existing API request middleware imposes its 30-second deadline, even though the local handler and browser have longer outer caps.

Request IDs derive stable owner-scoped invocation IDs independently of arguments. The invocation journal rejects reuse with a different tool or arguments. An uncertain browser intent is kept in per-flow session storage for an explicit unchanged retry; result bodies stay in memory and the private server artifact store. Flow or workspace changes invalidate pending displayed results. The backend retains its role, approval, schema, generation, delivery and disclosure gates for both UI entry points.

## Docker deployment and reviewed endpoint

The path is **browser → Docker PentAGI backend → host REA at `http://127.0.0.1:19094/mcp` → x64dbg at `http://127.0.0.1:9094/` through QEMU forwarding**. Tokens stay in private files. The reviewed contract fingerprints include the REA URL, so the supplied approval file is for port 19094. A different URL needs a separately reviewed catalog; preparation may connect successfully while readiness remains `approval_required`.

For the normal installation, build the repository image and use [the lab compose override](../../docker-compose-x64dbg-lab.yml) with a private configuration matching the real user and flow, as described in [the operator runbook](../../integrations/x64dbg/REAL_WORKFLOW_TEST.md). Keep the tenant, private absolute mount paths, durable journal and process permissions consistent. The loopback lab override uses Linux host networking so the backend can reach host REA. Direct QEMU forwarding is authorized only for the explicit local lab profile.

The acceptance image was built by copying the current statically compiled Go binary and production frontend bundle onto the installed PentAGI runtime image. The current A1.3 test runs as UID/GID 1000 with a read-only root, no capabilities, no-new-privileges and no host Docker socket. A static metadata fixture meets the startup Docker-info dependency; Docker execution is unavailable in this test. The earlier mock-planner receipt used a different historical container configuration. A full multi-stage production image build, non-root deployment permission setup and installation rollback remain separate deployment gates. The default production compose installation was not replaced.

## Reproduce checks

Run `go test -race ./pkg/controller ./pkg/mcp ./pkg/providers ./pkg/server/services -run 'Test(MCP|Web_)'` from `backend/`. Run the MCP request, MCP panel and Assistant test files with Vitest from `frontend/`, followed by the frontend typecheck, lint and production build. Fault checks run against disposable tree copies; the actual working sources stay intact.

Swagger generation uses CLI `swag` 1.8.12 with the repository runtime dependency unchanged. From `backend/`, run `swag init -g ../../pkg/server/router.go -o pkg/server/docs/ --parseDependency --parseInternal --parseDepth 2 -d cmd/pentagi,pkg/server/services`. The tracked `.swaggo` maps opaque `json.RawMessage` values to object schemas and avoids recursive type parsing. No GraphQL schema was changed.

The deterministic test planner is `python3 integrations/x64dbg/web_planner_mock.py`, listening on loopback port 18098. It selects only the pinned status function and returns a clarification when it is absent. It does not implement general chat or touch the debugger. For the current A1.3 instance, port 18098 supplies test embeddings only; real chat selection goes to port 8080. The separately prepared current host launcher is `integrations/x64dbg/.local/a13/lab-final/run-host-rea.sh`; keep its checkpoint and private journal when closing it.

With this isolated test stack and the paused fixture prepared, run the real browser smoke from the repository root, selecting a new private output directory:

```bash
node frontend/e2e/tools/mcp-web-live.mjs \
  --base-url https://127.0.0.1:18443 \
  --credentials "$PWD/integrations/x64dbg/.local/web-gui/login.json" \
  --output "$PWD/integrations/x64dbg/.local/web-gui/browser-repeat" \
  --flow 90001 --expected-pid 8648 --qualified-model \
  --chrome /opt/google/chrome/chrome
```

The script uses the real login page, direct tool form and Assistant execution selector. It saves private original response bytes, screenshots and a receipt. It requires the expected fixture module, approved result tool names, selected PID and no browser script errors. It performs two deliberate observation requests and never starts, pauses, loads or stops the debuggee. The generated response artifacts and login details are private local files and are excluded from Git.

The [validation manifest](mcp-web-validation.json) records the exact tested scope. That historical manifest records a mock planner; the [A1.3 manifest](mcp-local-model-binding-validation.json) records real local-model selection and stale-binding denial. Native executable/process identity attestation, protected production transport, automatic restart recovery and complete Stage 5 qualification remain open.
