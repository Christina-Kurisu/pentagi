# R3 selected PentAGI file-analysis Assistant

R3 adds an explicit file-analysis option to the existing URCA Assistant host. The normal Assistant and the version-1 debugger profile remain available. The named file profile uses the existing authenticated user/flow REST routes, qualified local-model connector, private conversation journal and canonical R2 MCP client boundary. It does not expose the REA catalog, file paths, transport URLs or credentials to the model.

## Configuration

Set `URCA_ASSISTANT_CONFIG` to a private absolute version-2 JSON file owned by the application UID. Model-result permission must be explicitly enabled. The owner must be the exact tenant/user/flow authorized in PentAGI, and that flow must still select provider type/name `custom` and the qualified requested model. The host rechecks active user, flow ownership, view/edit privileges, model selection and pinned private inputs before execution and model delivery. The version-1 JWT/debugger configuration is unchanged; it cannot be mixed with the file-profile credential.

```json
{
  "version": 2,
  "role": "assistant",
  "owner": {"tenant": "your-tenant", "user": 1, "flow": 123},
  "state_directory": "/private/file-assistant-history",
  "model_binding_file": "/private/qualified-model.json",
  "allow_model_results": true,
  "gateway": "http://127.0.0.1:18752/mcp",
  "expected_returned_model": "the-qualified-advertised-model",
  "file_analysis": {
    "profile_id": "urca-file-analysis-v1",
    "credential_file": "/private/file-domain-token",
    "domain_owner_ref": "your-fixed-domain-owner",
    "context": {"project_ref": "project-a", "artifact_ref": "artifact-a", "environment_ref": "windows-vm", "provider_binding_ref": "rea-ida", "binding_revision": "1"},
    "artifact_label": "your-selected-file.exe",
    "provider_label": "Windows REA / headless IDA",
    "procedure": "FixtureProbe"
  }
}
```

The state directory must exist privately before loading the host. Host/model configuration, domain token and state must be outside application data/static roots. Model binding continues to require its own private credentials, matching owner, exact connection qualification, preserved reasoning and matching returned model. A changed pinned file disables continuation; retained history remains accessible under the original authenticated owner. Secrets stay in private reference files, never browser storage or model arguments.

The selected R2 domain is configured independently using [its runbook](../fileanalysis/README.md). The host's five-field context and fixed domain owner must exactly match the domain binding. The domain uses a private fixed-operator credential; it does not independently authenticate a PentAGI browser session. PentAGI enforces the exact user/flow ownership before using that credential. This is a single-owner deployment profile, not delegated multi-user domain authority.

## Gateway and contracts

Use the existing agentgateway executable with one loopback HTTP route for `/mcp` to the R2 domain. The R3 lab derives the gateway configuration from the existing measured template, disables its JWT transformation for this fixed-credential profile, keeps `backendAuth: passthrough`, zero retries, bounded request timeouts and disabled access/database telemetry, and selects one raw HTTP backend. This preserves the original MCP schema metadata end to end. The old multiplexing/JWT debugger route remains its own profile; its catalog transformation is not used to reinterpret the R2 contract.

The host requires exactly the three R2 canonical tools, matching input schemas and `urca-file-analysis-v1` metadata/capability identity. It verifies the domain's initialized server identity. The model sees only `artifact_inspect` with `{}` parameters. The host supplies the fixed procedure, context, bounds, capability identity and durable key. Model-selected paths, commands, providers and endpoints are refused. Transport retry and automatic multi-round-trip replay are disabled.

## Conversation behavior

In the existing flow's Assistant tab, explicitly select **URCA research** and create a research conversation. The UI shows the selected artifact and provider. Ask about the configured function, for example: “Analyze FixtureProbe in the selected file, explain what it returns, and cite the operation and evidence.” The answer must cite the exact retained operation/evidence references. Result rows distinguish execution, semantic result, retention and cleanup; source coverage/version limitations remain in the delivered facts.

A conversation permits at most one analysis call, including when a model emits multiple calls in one response. Once a step is reserved, subsequent model rounds and follow-ups receive no analysis tools. They can explain retained facts and cite the original evidence. This first usable profile requires a new conversation for an explicitly intended new analysis. It does not silently reinterpret a failed or uncertain call as permission for another attempt.

Turn and step keys are committed in the private host journal before dispatch, and known canonical results are committed before model continuation. Refresh reads retained state. An uncertain send reuses its original turn key and identical message. **Recover known operations** performs canonical lookup with the retained operation key; it does not reanalyze or ask the model to repeat the tool call. The model never receives private token values, original IDA databases or full provider diagnostics. Authorized browser responses omit private model messages/reasoning.

File turns have a bounded 450-second host budget to accommodate the 180-second canonical analysis bound and two qualified model rounds of up to 120 seconds each, plus delivery/retention overhead. Each canonical submission waits at most two seconds inline before lookup; the browser API remains asynchronous. The existing debugger turn budget remains three minutes. Cancellation ends the host turn and preserves known operations; it does not prove provider work or the target process stopped. Domain quarantine and cleanup semantics remain those of R2.

## Build and real lab

Build the current backend and frontend; a previously built application does not include this profile. From `backend/`, use `go build -trimpath -o /private/r3/pentagi ./cmd/pentagi` and `go build -trimpath -o /private/r3/localmodelqual ./cmd/localmodelqual`; build `urcafile` from `urca/`. From `frontend/`, run `pnpm run typescript` and `pnpm exec vite build --outDir /private/r3/fe`.

The local model must be qualified using the existing harmless `localmodelqual -probe` workflow with the exact endpoint, model, private credential reference, reasoning setting, timeout and token budget used in its model binding. Save its successful report as private `model-probe.json`. The R3 live qualification used the currently loaded `Qwen_Qwen3.5-4B-Q8_0.gguf` with reasoning preserved, 120-second model timeout and 4,096 output-token bound; it did not reuse the earlier different-model qualification.

`lab.py --root /private/prepared-r3 --readiness /private/rea-readiness.json` starts only an owned gateway, file domain and current PentAGI executable. The root must contain `pentagi`, `urcafile`, `fe/` and private `model-probe.json`. Readiness is an actual saved `binary_session` complete response wrapper `{ "server": ..., "status": ... }` obtained without opening a file. It must show headless IDA available and no target/cleanup pending. The helper pins the current server instance and the existing R2 artifact/registration binding; a changed registration still refuses during analysis.

This repository-specific lab uses the existing local PostgreSQL container, creates only the isolated `r3lab` tenant, provisions two finished fixture flows and a generated private test login, and binds all services to host loopback on selected free ports. It does not replace the ordinary deployment. It writes sensitive environment/login/SQL/state only inside the private root; do not publish that directory. The helper's startup readiness is listener readiness; the authenticated browser verifies actual model/profile readiness.

Run `TMPDIR=/tmp node frontend/e2e/tools/urca-r3-live.mjs --root /private/prepared-r3 --output /private/new-browser-capture`. It uses the real authenticated browser, model, gateway, domain and VM IDA, checks the known benign fixture fact and actual citations, refreshes during a turn, asks a retained follow-up and verifies scope/revision/body refusals. Its output contains selected fixture research data; review before publishing. Stop only the helper's owned services after qualification, preserve journals and leave the VM/debugger running. The helper records its own supervisor PID and cleanup receipt.

Run affected Go race suites and focused frontend tests/lint/type/build checks. `mutations.py` and `frontend_mutations.py` fault only bounded disposable source copies and synthetic services. [R3 milestones](../../../URCA_R3_MILESTONES.md) and completion record the accepted source revisions and actual scope. The VM transport remains the existing unencrypted host-loopback local lab; wider remote transport/deployment repeatability is R4.
