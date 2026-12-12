# D6 Assisted research

**Fixture acceptance passed on 12 December 2026.** Assisted mode is opt-in. D5.5 live signed-in acceptance and D7 workstation qualification remain open. The tests use a synthetic local MCP server and a deterministic model double. They do not establish real model performance or answer accuracy.

[Plan](URCA_V06_R1_IMPLEMENTATION_PLAN.md) · [Host](backend/pkg/urca/assisted.go) · [REST](backend/pkg/server/services/urca.go) · [Panel](frontend/src/features/flows/urca/manual-research.tsx) · [Validation](URCA_D6_FIXTURE_VALIDATION.json)

## D6.1 Select a mode

The project opens in Manual. Ordinary PentAGI chat stays independent. Delegated is disabled. To opt in, add the optional string field `assistance_file` to the private [v3 manual configuration](URCA_D5_MANUAL_RESEARCH.md) selected by `URCA_MANUAL_CONFIG`. Its value is the absolute path to a private v2 file assistant configuration. Keep `URCA_ASSISTANT_CONFIG` unset. Restart the host after configuration changes.

Use version 2, role `assistant`, explicit `allow_model_results: true`, a qualified `model_binding_file` and `expected_returned_model`. Match the manual owner, state directory, gateway and entire file selection including the domain credential path. The binding must identify the same tenant, user and flow with the custom provider. Keep private files outside served directories. Missing settings, denied disclosure or changed pins disable assistance. The host rechecks edit rights, scope and pinned files. Configured means local settings are present. Only an explicit Ask or Explain opens the qualified model connection and checks availability.

## D6.2 Ask and Explain

Open a completed record, select Assisted, and choose Explain or type a question and choose Ask. The panel sends references to `POST /flows/:flowID/urca/manual/assist`. The host resolves a manual run or a conversation citation using the existing evidence checks. It verifies the complete historical reference before sending a single observation with its subject, source digest, coverage, timestamp and limitations. The question budget is 1,024 UTF-8 bytes. The serialized input budget is 8 KiB plus fixed instructions. Missing or oversized observations return a gap. The raw source and full journal stay outside the prompt.

The explicit currency check and common English freshness terms return uncertainty without generation. Free-form freshness detection is heuristic. Treat every answer as historical. The host validates the returned citation against the supplied evidence and rejects tool calls, truncation, unexpected fields and recognized inline references. Matching a reference cannot prove the interpretation is correct. Answers appear as plain text and are transient.

## D6.3 Review a suggestion

The only model suggestion field is a Boolean. The host checks manual admission again before returning a proposal. The panel uses the configured procedure, subject and provider. A separate Review run creates a short-lived review and Confirm one run consumes it. A suggestion carries no executable arguments or authority. A later explanation requires another explicit choice.

## D6.4 Stop and recover

Each request has a 60-second ceiling and at most one generation. Overlapping assistance in the same host instance returns a conflict. Cancel aborts the browser request and propagates cancellation through the host context. Manual history remains available after an outage. No provider event, reload or suggestion schedules generation. D7 covers workstation-wide resource coordination, real token accounting and actual cancellation performance.

| Check | Observed result |
| --- | --- |
| [Host and MCP fixture](integrations/urca/evidence/d6/assisted.txt) | One confirmed inspection, ten explicit generation cases, zero additional inspections. Current-state questions and denied requests made zero additional model calls. The same record remained readable after outage. |
| [REST](integrations/urca/evidence/d6/route.txt) | View-only access, extra arguments, duplicate keys and disabled assistance refused. |
| [UI](integrations/urca/evidence/d6/ui.txt) | 25 tests passed across research and ordinary Assistant components, including cancellation and proposal review. |
| [Regression](integrations/urca/evidence/d6/host.txt) | D5 Chrome recovery preserved one citation across restart, one provider call and no model runtime. Host, controller and service race suites and vet passed. |
| [Mutation checks](integrations/urca/evidence/d6/mutations.txt) | Six intentional faults detected in disposable copies. |

Run `python3 -B integrations/urca/d6/verify.py` to check the recorded hashes, D5 predecessor snapshots and test receipts. For fresh checks use `bash integrations/urca/d5/run.sh` with the repository toolchains, then run `python3 -B ../integrations/urca/d6/mutations.py` from backend with the Go environment from that script. From frontend run `node_modules/.bin/vitest run src/features/flows/urca src/features/flows/messages/flow-assistant-{messages,provider-default}.test.tsx` and `node_modules/.bin/tsc -b`.

To disable assistance remove the optional field and restart the host. No journal migration or change to the domain, gateway, model, or VM is required.
