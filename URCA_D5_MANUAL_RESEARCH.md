# D5 Manual research

**Fixture acceptance passed on 12 December 2026. Live release qualification is pending.** The host had no running QEMU process during the prerequisite check. No live deployment was selected. No guest, model, provider or existing installation was started, stopped or reconfigured.

[Plan](URCA_V06_R1_IMPLEMENTATION_PLAN.md) · [Backend](backend/pkg/urca/manual.go) · [REST service](backend/pkg/server/services/urca.go) · [Panel](frontend/src/features/flows/urca/manual-research.tsx) · [Validation manifest](URCA_D5_FIXTURE_VALIDATION.json)

## D5.1 Configuration and readiness

The built backend accepts URCA_MANUAL_CONFIG pointing to a private JSON file. Leave URCA_ASSISTANT_CONFIG unset. If both are set, neither URCA path starts. Ordinary PentAGI Assistant behavior is independent. The [controller](backend/pkg/controller/urca_assistant.go) selects manual mode before model binding. No model endpoint, model credentials, inference or disclosure permission is required. Model and disclosure fields are rejected. This setting does not provision a user or flow.

Example for the disposable fixture only. Replace the paths, loopback ports and selected identity with the operator-reviewed values for a deployment. The existing state directory must be private to the service user, mode 0700. The configuration and token must be private regular files, mode 0600, outside the application data and static roots. The MCP gateway must route to the same file domain as the direct authenticated readiness URL. Each endpoint is limited to IPv4 loopback.

```json
{
  "version": 3,
  "role": "manual",
  "owner": {"tenant": "fixture", "user": 7, "flow": 41},
  "state_directory": "/private/fixture/host",
  "gateway": "http://127.0.0.1:18751/mcp",
  "readiness": "http://127.0.0.1:18750/ready",
  "file_analysis": {
    "profile_id": "urca-file-analysis-v1",
    "credential_file": "/private/fixture/token",
    "domain_owner_ref": "selected-operator",
    "context": {"project_ref": "project-a", "artifact_ref": "fixture-a", "environment_ref": "vm-a", "provider_binding_ref": "binding-a", "binding_revision": "1"},
    "artifact_label": "fixture",
    "provider_label": "local fixture",
    "procedure": "FixtureProbe"
  }
}
```

The signed-in owner must still be active and hold view rights over the configured tenant and flow. Review and confirmation require edit rights. The host rechecks its config and credential snapshots. Project metadata comes from the host. History and local admission come from the RDS readiness endpoint. Review additionally checks the exact MCP catalog. Provider reachability remains unchecked until a request. Explanation is disabled. View remains available if execution is busy, quarantined or history-only. A provider failure is shown on the operation. A failed readiness request indicates that the host cannot verify history availability.

## D5.2 View

Open the selected flow's Assistant tab and choose **Manual research**. No conversation is created. Refresh reads host references and admission. Use **Look up run** for a pending or uncertain operation and **View** for a retained citation. Existing conversation citations are paged ten at a time. Manual summaries show the latest 64 rows. The D3 resolver checks scope and identity, reads authorized pages and verifies both envelope and source digests. The panel shows historical validity, operation and evidence references, coverage, limitations, source and time when supplied. Unknown capture time remains unknown. No captured facts are sent to inference.

## D5.3 One confirmation

**Review run** displays the configured artifact, procedure, provider, binding, limits and effects. The single-use review expires in two minutes. A newer review supersedes it. The host accepts only the review identifier at confirmation. It creates the operation key and saves the immutable selection in the host SQLite journal before the single submission. An edit to configuration or credentials invalidates the loaded binding. The backend stores manual rows under the D3 project scope independently of conversation steps. The existing Assistant conversation limit remains unchanged.

## D5.4 Interruption and recovery

The UI locks an in-flight action. The host consumes the review under a mutex and enforces a unique unresolved row per project scope. The domain retains its independent resource reservation, operation key and quarantine checks. Lost replies stay unconfirmed. Refresh and lookup never submit work. Lookup uses the original key, checks any prior reference and intent digest and pins terminal records. A confirmed admission refusal is recorded separately. If the host fails between journal commit and submission and no RDS record is found, the unresolved row deliberately blocks new work pending operator reconciliation. There is no automatic replay or automatic clearance. The file profile has no cancellation operation. Closing a tab does not establish native termination.

## D5.5 Evidence and remaining release check

The [Chrome test](frontend/e2e/tools/urca-d5.mjs) and [Go harness](backend/pkg/server/services/urca_test.go) exercise the actual manual panel and REST handlers with a fixture identity, test flow database, simple browser transport and ordinary-panel stand-in. The browser connects through the test host to a loopback file RDS with a counted synthetic provider. The fixture uses a direct MCP endpoint. The second phase reopens the host store and runs the real urcafile executable with history only. Each run checks superseded review, unexpected arguments, denied edit, duplicate confirmation, dropped browser response, reload, lookup, history refusal and the same retained citation after restart. The model runtime and binding remain absent. Only one provider invocation was recorded per isolated run.

- [Host run](integrations/urca/evidence/d5/run.txt) and [repeat browser run](integrations/urca/evidence/d5/browser.txt) passed. The race-enabled host, controller and service suites and Go vet passed.
- [Frontend checks](integrations/urca/evidence/d5/frontend.txt) passed type checking, focused lint and formatting, five URCA tests and production build. Vite reported plugin and bundle-size warnings. [Seventeen ordinary Assistant tests](integrations/urca/evidence/d5/ordinary.txt) passed separately.
- [Four isolated mutations](integrations/urca/evidence/d5/mutations.txt) were detected. The [entry inventory](integrations/urca/evidence/d5/entry.json) and archived originals preserve the D4 baseline.

**Release gate still open.** Repeat on the running, operator-selected benign FixtureProbe deployment with real sign-in, its configured gateway and the existing guest. Confirm an unchanged ordinary Assistant path, one accepted run, zero model calls, no additional provider calls on recovery and the same verified digest after restart. Record live evidence separately. Earlier R4 results cannot qualify the D5 path. The prior package and installer have not been upgraded.

## Reproduction and rollback

Run from the repository root with the pinned Go caches, frontend dependencies and Chrome available.

```sh
python3 -B integrations/urca/d5/verify.py
bash integrations/urca/d5/run.sh
bash integrations/urca/d5/run.sh --frontend
bash integrations/urca/d5/run.sh --mutations
(cd frontend && node_modules/.bin/vitest run src/features/flows/messages/flow-assistant-{messages,provider-default}.test.tsx)
```

The verifier checks fixture results and reconstructs the prior D4 source view in a temporary directory. To roll back, stop only the owned host writer, preserve its database including manual_runs_v1, unset URCA_MANUAL_CONFIG and restore the D4 build and its original settings. The previous host cannot display manual rows. Keep evidence and outstanding keys intact. The RDS format has not changed.
