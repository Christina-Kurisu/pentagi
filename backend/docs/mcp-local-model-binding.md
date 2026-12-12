# A1.3 qualified local model binding

A1.3 connects the existing web MCP request preview to a qualified real local model. A1 covers connection and tool-protocol readiness. Persistent conversation, native results returned to the model and final-answer generation remain A2–A6 in [the assistant plan](mcp-local-assistant-plan.md).

## Architecture and contracts

The path is browser → authenticated PentAGI REST controller → pinned local provider for one tool selection → approved MCP executor → host REA → prepared x64dbg. The native result returns to the operator's private result view. It does not enter this model context. The direct tool form still uses the same owned executor and does not require a model.

`MCP_LOCAL_MODEL_CONFIG_PATH` selects a private server-owned JSON binding. Startup checks the qualification report against the endpoint, requested model, advertised model catalog, reasoning-preservation setting, credential reference and request options. Tenant/user/flow/provider ownership and immutable file snapshots produce a binding revision. The flow's selected custom provider and requested model must match. There is no fallback to the prior deterministic planner or another provider.

`GET /api/v1/flows/{flowID}/mcp` adds `model`: status, preview mode, provider, endpoint, requested and advertised models, reasoning preservation, protocol status, binding revision and `result_reasoning=false`. Disabled or foreign scopes do not reveal another flow's model metadata. `ready` describes a matching qualified configuration; it is not a continuous model health check. Each chat request still encounters real endpoint errors when the model is unavailable.

`POST /api/v1/flows/{flowID}/mcp/requests` requires `model_binding` in chat mode. An absent or different revision is refused before planning or native dispatch. The selected provider is checked again at planning entry. Changing a binding, token, qualification file or flow provider selection disables chat until an applicable configuration is deliberately loaded. Direct tool requests reject a model-binding field. Existing instance, policy, catalog, authorization, schema and journal checks remain active.

The frontend displays this metadata and includes the current revision in each chat submission and retained uncertain intent. A stale intent cannot become a new request under a different model binding. Results are cleared when the flow/workspace/model identity changes. The UI identifies this as a one-tool preview; it does not label a raw native response as an AI-generated answer.

The planner includes each approved tool's full raw operation name in its description. Hash-suffixed model function names can share a shortened prefix, so the full name makes different debugger operations identifiable without changing the approved remote contract. Truncated model decisions are rejected before dispatch.

## Configuration

Place the binding, credential and report outside `DATA_DIR` and `STATIC_DIR`. Use absolute clean paths, private regular files with no group/other permissions, and readable mounts for the application UID. Symlinks, FIFOs, duplicate/unknown JSON fields and reports that did not verify the complete fixture exchange are refused. The served roots must exist when the binding is loaded.

```json
{
  "version": 1,
  "owner": {"tenant_id": "lab", "user_id": 7, "flow_id": 41, "provider": "custom"},
  "endpoint": "http://127.0.0.1:8080/v1",
  "model": "local-model",
  "credential_file": "/run/pentagi-local/model.token",
  "qualification_file": "/run/pentagi-local/qualified.json",
  "preserve_reasoning": true,
  "timeout_seconds": 90,
  "max_output_tokens": 2048
}
```

Run [the A1 qualifier](mcp-local-model-a1.md) with the same endpoint, model, credential-file reference, reasoning option, timeout and output budget visible at these paths inside the intended runtime. Save its successful complete JSON report as a private regular file. Moving the credential reference or changing request options requires a matching qualification report. Keep credentials out of the JSON body, browser and prompts. Set `MCP_LOCAL_MODEL_CONFIG_PATH=/run/pentagi-local/model.json`, mount those private inputs read-only, and configure the matching MCP workspace independently. The compose file passes through this optional setting; it does not invent mounts, approvals or owner bindings.

The connector currently requires literal loopback `/v1`. The qualified Linux test uses host networking and `http://127.0.0.1:8080/v1`; the ordinary Docker bridge alias is not qualified by this profile. Normal Docker Assistant provider configuration remains separate.

## Validation scope

The live browser acceptance passed with no browser script errors: direct module inventory included the owned fixture; the real local model selected `observe_debugger_status` for `Read paused debugger status`; the private response contained PID 8648; and a new request with a stale model binding received 403 without increasing the invocation count. Open [the isolated test flow](https://127.0.0.1:18443/flows/90001?tab=assistant&side=mcp), select MCP server, and use the existing private test login.

The isolated test uses the real local model (`local-model`, advertised `qwen-reasoning`), real PostgreSQL, host REA on port 19094 and the real x64dbg plugin on port 9094. The guest is prepared by the operator and remains paused with PID 8648. Native executable/process identity and complete module coverage remain unverified; direct unencrypted QEMU forwarding is the explicitly approved local-lab exception.

The application runs as UID/GID 1000 with a read-only root, no Linux capabilities, no-new-privileges and no host Docker socket. `docker_metadata_fixture.py` serves static startup metadata on port 19098 because application startup requires Docker information. It has no host socket, forwarding, command execution or mutating API. Embeddings use the existing test fixture on port 18098. These fixtures do not supply chat tool decisions. This run does not qualify ordinary Docker sandbox execution, production packaging or the normal installation rollout.

A graceful test-container restart retained the four known earlier observations and reported `halted`, local close complete and no unknown work. The earlier journal and containers were retained. Final testing uses a separately prepared lab configuration and host REA checkpoint; it does not reset that journal, resume it automatically or claim verified native cleanup.

Owning race suites cover matching proof/options/catalog, private files and served-root isolation, scope and revision, changed snapshots, current flow selection, actual application provider construction, no native result in model requests, strict REST binding decoding and incomplete model decisions. Frontend tests cover metadata, chat/direct availability, binding inclusion, uncertain intents and existing result isolation. Fourteen deliberate faults are detected in disposable copies, with each test process family capped at 1 GiB and a finite deadline; unchanged source controls pass. The runner and [fault results](mcp-local-model-binding-mutations.json) are reproducible repository artifacts.

Run the scoped Go checks from `backend/`:

```bash
go test -race -count=1 ./pkg/providers/localmodel ./pkg/providers/custom ./cmd/localmodelqual
go test -race -count=1 ./pkg/controller ./pkg/config ./pkg/server/services ./pkg/providers -run 'TestMCPModel_|TestMCPWeb_|TestConfig_|TestMCPPlan_'
```

Run the existing MCP request, panel and Assistant test files, frontend typecheck, focused ESLint and production build. Regenerate installer embedded files after the linked env/compose inputs change. REST Swagger is regenerated; no GraphQL schema or SQL contract changed.

The real browser smoke supports `--qualified-model`, requires current binding readiness, waits for the actual planned response, verifies module/status observations and submits a stale binding that must receive 403 without another invocation. Example from the repository root, using a new private output directory:

```bash
node frontend/e2e/tools/mcp-web-live.mjs \
  --base-url https://127.0.0.1:18443 \
  --credentials "$PWD/integrations/x64dbg/.local/web-gui/login.json" \
  --output "$PWD/integrations/x64dbg/.local/a13/browser-repeat" \
  --flow 90001 --expected-pid 8648 --qualified-model \
  --chrome /opt/google/chrome/chrome
```

Private screenshots, original native response bytes, login, credentials, manifests and detailed test logs stay under `integrations/x64dbg/.local/`. The [validation manifest](mcp-local-model-binding-validation.json) records source/image identities and the measured live outcome. The next milestone is A2: durable owner-scoped conversations and asynchronous turn lifecycle.
