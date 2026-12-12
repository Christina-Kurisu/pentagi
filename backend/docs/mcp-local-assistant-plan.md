# Local AI assistant with MCP: implementation and acceptance plan

URCA transition: this plan retains assistant requirements and historical evidence from the direct-REA design. Future work follows [the URCA implementation plan](../../URCA_IMPLEMENTATION_PLAN.md): canonical server contracts, reuse/ownership assessment, gateway and provider qualification precede migration of the full PentAGI assistant. A2–A6 requirements are carried into U5; the previous direct route and canonical-state assumptions require reassessment.

Status: A1 is complete in the isolated local-lab scope: [connection/protocol qualification](mcp-local-model-a1.md) and [A1.3 application binding](mcp-local-model-binding.md) passed with the real local model. A2–A8 remain planned. The existing web extension remains a direct tool form plus a one-tool planner. Earlier transport and browser test receipts qualify their stated scopes; they do not establish a complete AI assistant. This plan defines the requested continuation without renumbering the original ten-stage roadmap.

## Intended result

A user sends a message in the normal Docker-hosted web GUI. Their selected local model reasons over the conversation, chooses approved MCP tools, receives the actual tool results, continues for as many bounded steps as needed, and returns a readable answer. Follow-up questions retain the relevant conversation and observation references. The UI shows the actual model, tool activity, limitations and final answer; original tool data remains available in details.

```mermaid
flowchart LR
    U[Web Assistant] --> C[Docker assistant turn coordinator]
    C <--> L[Configured local AI server]
    C --> T[Existing executor and invocation journal]
    T --> R[Host REA MCP server]
    R --> X[Windows guest x64dbg MCP endpoint]
    X --> R
    R --> T
    T --> C
    C --> D[Owned conversation and evidence store]
    C --> U
```

The coordinator repeats model → approved tool → result → model until it has an answer or reaches an explicit stopping condition. Model reasoning happens in the local model server. The UI provides activity summaries and answers; exposing raw internal model reasoning is not a prerequisite for this workflow. Protocol-required reasoning fields must be handled according to the selected endpoint's tested behavior.

## Verified starting point

The operator configuration `/home/awkwardly/pentagi/.env` points the original Docker instance at `http://host.docker.internal:8080/v1`, with requested model name `local-model`. The server advertises and returns `qwen-reasoning`; a diagnostic request using `local-model` was accepted and returned `reasoning_content`. Its eight-token completion stopped at the limit: this establishes reachability and reasoning-field production, not complete answers or multi-step tool compatibility. `LLM_SERVER_PRESERVE_REASONING` is currently false and `LLM_SERVER_CONFIG_PATH` is empty in the original running container.

The separate MCP test GUI on port 18443 uses a deterministic mock at port 18098. That mock selects debugger status for every supported planning request. The current `PlanMCPRequest` sends only a system message, the new user message and approved tool definitions; it accepts at most one function call. The result body is displayed to the operator and never enters a subsequent model call. Chat history, an answer-producing loop and string search are absent from this path.

The existing client, approved catalog, fixed flow/workspace ownership, per-flow exclusion, durable invocation journal, original result storage and direct form are reusable. The REA lab exposes `observe_debugger_status`, `observe_debugger_modules` and `read_debugger_evidence`. The original ordinary Assistant supplies reusable conversation, provider and worker infrastructure. Existing provider/disclosure guards deliberately restrict MCP result access, and the common HTTP API has a 30-second deadline.

## Delivery milestones

| Milestone | Features and modifications | Required acceptance | Status |
| --- | --- | --- | --- |
| A1. Actual local model connection | Configure the MCP assistant with the real local provider, verify Docker reachability, model identity, tool-call protocol and reasoning-field handling; expose actual readiness | A real model completes a harmless function-call/result/final-answer exchange; unavailable or incompatible models produce a clear error; the mock is never a silent fallback | Complete in isolated local-lab scope: A1.1/A1.2 protocol and A1.3 real-model web binding qualified |
| A2. Owned conversations and background turns | Add durable conversation/turn contracts, assistant-role authorization, stable request identities, background execution, history and reconnect/cancel handling | Conversations are isolated by user, flow and workspace instance; duplicate submissions return the same turn; a turn can outlive the HTTP request deadline without being replayed | Planned |
| A3. Tool results available to the selected local model | Add an explicit provider-bound local result-delivery capability, structured tool-result messages, source references and context budgets | The selected local provider receives real result text; unapproved providers, redirects/fallbacks and generic export/memory sinks cannot receive it; partial results and numeric literals remain truthful | Planned |
| A4. Full reasoning and tool loop | Use the existing performer/executor seams for repeated model calls, approved tool dispatch and final answers, with bounded operation and durable dispositions | A scripted model requests status, receives it, requests modules, receives them and produces an answer; unsupported, malformed, failed, cancelled and ambiguous cases cannot produce false success or replay work | Planned |
| A5. Assistant web experience | Render persistent conversation messages, a readable final answer, model identity, tool activity, stop/reconnect controls and expandable original results | A user completes a conversation and follow-up through the web UI; refresh preserves completed answers; navigation and access changes clear unrelated data; direct tool form and Docker Assistant still work | Planned |
| A6. Real local AI + real MCP qualification | Exercise the Docker backend, actual local model, host REA and paused Windows fixture together; retain source-linked outcomes and failure evidence | A real model consumes actual observations and returns an evidence-supported answer; follow-up context works; missing, disconnected or changed targets remain truthful | Planned |
| A7. Module string-search capability | Qualify a narrow debugger search observation and expose it through REA and individual approvals; test ASCII/UTF-16 and bounded coverage | Known fixtures distinguish a found match, complete-scope absence and inconclusive coverage; the user's hello-search request receives an answer based on actual searches | Planned capability extension; follows the core assistant acceptance |
| A8. Audit and normal Docker adoption | Audit permissions, recovery, result handling and model routing; build the standard image, prepare deployment/rollback and adopt the feature in the normal installation | Fresh installation and upgrade checks pass; ordinary Docker workflows regress cleanly; the normal GUI uses the real model and MCP without the test mock | Planned |

A1–A6 establish the requested assistant loop with the currently approved observation tools. A7 supplies the additional search operation shown in the user's screenshot. A8 completes adoption in the normal Docker installation. Passing this track retains the original Stage 5 limits on native identity and protected production transport, and does not qualify IDA, WinDbg, kernel or Hyper-V workflows.

## A1: smaller implementation steps

### A1.1 Provider configuration and preflight

Implement a provider connection descriptor using PentAGI's existing custom/OpenAI-compatible provider. Bind the selected provider name, configured endpoint, requested model, returned model identity and reasoning options to the assistant configuration. Treat the existing `.env` as an input source; keep private configuration and credential references outside browser payloads and public files. Keep embeddings as a separate provider axis.

The original container reaches the model through `host.docker.internal`; the MCP lab container uses Linux host networking. Verify a host-reachable address from that container instead of copying a hostname whose Docker mapping may differ. The configured alias `local-model` was accepted by the server; retain the distinction between requested and returned model names without declaring the alias invalid.

Deliver provider readiness with clear disabled, unreachable, incompatible and ready states. A mock connection remains explicitly a test configuration. A1.1 must not silently activate model access to native MCP result bodies; that access is owned by A3.

Acceptance: a running Docker instance reaches the intended server, reports the actual model identity without credentials, and handles invalid credentials, an unavailable endpoint and a wrong model configuration. No debugger dispatch is required for this step.

### A1.2 Real model protocol qualification

Use a harmless deterministic local fixture function, independent of x64dbg, to test a real model's tool selection, function name, JSON arguments, tool-call ID, tool-result association and final answer. Check the provider's supported schemas and context limits. Verify how `reasoning_content` is returned and how the endpoint expects it to be preserved across tool rounds; do not infer that setting one environment flag universally enables reasoning.

Acceptance: the model completes a full function-call → fixture result → final answer exchange. Malformed tool calls and unsupported functions fail clearly. A response containing only truncated reasoning is incomplete, even when the HTTP status is 200.

### A1.3 Integration-ready local provider binding

Expose the qualified provider through the MCP assistant's server-owned configuration and readiness metadata. Record the endpoint/model/configuration identity that later result delivery will authorize. Keep the original Docker Assistant settings available. Document the exact tested model and request options, plus the command/configuration needed to reproduce this binding.

Acceptance: tests identify the real provider rather than the fixed mock, pin readiness to the qualified configuration, and refuse a stale or changed provider binding. A1 completes local model connection and protocol readiness; A4 supplies the repeated MCP loop and A5 supplies its final UI.

## A2: durable conversations, authorization and asynchronous turns

Prefer extending `controller/assistant.go`, existing conversation storage, subscriptions and worker lifecycle over introducing a second unrelated assistant system. Add execution-target and MCP binding metadata wherever the existing records cannot express them. Keep MCP-sensitive conversation data classified so switching to a Docker conversation or another provider cannot accidentally forward prior native results.

A conversation belongs to a tenant, user and flow and records its execution target, selected provider and exact workspace/instance/generation. Each user submission has a stable turn ID and idempotency key. Persist user input, model/tool steps, original result references and terminal state. Compare an expected conversation revision to reject simultaneous conflicting turns. Revalidate workspace and policy before each dispatch; new targets or bindings require an explicit new applicable context.

The agent role for the full MCP assistant must be authorized explicitly. Existing operator buttons currently obtain the configured qualification route; a real assistant must not borrow a pentester role merely because that route already works. Extend the configured role grants and role-aware route selection through the existing authorization owner, with explicit per-tool approvals and revision changes.

Use short authenticated start/read/cancel requests plus the existing subscription infrastructure for long-running work. Starting a turn returns its identity promptly; the model/tool loop runs in an owned background worker. The existing 30-second HTTP deadline stays a transport concern. Browser reconnection reads the same turn rather than initiating it again. Stop cancels the active turn; workspace halt retains its existing broader admission-sealing meaning.

Acceptance: exact owner/role checks, conflicting turns, duplicate IDs with changed input, stale instances, disconnect/reconnect and cancellation races are covered through public controller/API entry points. A backend restart preserves known outcomes and marks interrupted/uncertain work for review without blindly resuming dispatch.

## A3: scoped local result delivery and bounded context

The user's requested local assistant authorizes returning relevant MCP observations to the selected local model. Implement that route explicitly in the existing disclosure and provider boundaries. Do not enable arbitrary providers by removing `Restricted` checks, globally enabling `ShareResults`, impersonating a mock provider or detaching restricted context for a result-bearing chain.

Authorize the actual local provider configuration and destination used by each request. Bind the capability to the owner, conversation, workspace instance, provider configuration and lifetime. Reject an unapproved destination, redirected destination or cloud fallback when the chain contains native data. Credentials remain references/private configuration and are excluded from prompts and browser responses.

Pass a tool result using the matching model tool-call ID and the original result's source references. Preserve raw numeric tokens, including 64-bit addresses. Keep native replies distinguishable from tool failures, unknown delivery, partial data and historical observations. Treat text originating in the target as untrusted data. It cannot change tool approvals, roles, budgets or system instructions.

Define model input/output budgets using configured or measured context limits. Bound model-visible tool text and page Evidence deliberately through the approved reader. Keep the full original in private storage. Mark omitted, unavailable and incomplete data explicitly; a shortened body cannot establish complete search or inventory coverage. Private conversation continuation is an explicitly authorized sink; generic memory, summaries, telemetry, exports and unrelated agent chains retain their existing restrictions.

Acceptance: a capturing local provider receives the intended result and provenance; public logs, unrelated providers and memory/export doubles receive no native body. Literal numeric values, paging, insufficient context, omission markers and prompt-injection fixtures are covered. No configured fallback can bypass the destination check.

## A4: bounded model/tool/result loop

Build on the provider performer and MCP executor. Replace the one-tool chat planner as the full-assistant execution path while keeping direct operator calls available. Construct the model context from the authorized conversation, system instructions and current approved tool inventory. Allow a model round to produce an answer, request clarification, or select approved tools. Execute tool requests sequentially initially, append their typed results, and call the model again.

Persist the model decision before tool dispatch and bind each planned step to immutable input. Derive the durable native invocation ID from the turn and step, independently of a model-supplied ID; retain the supplied ID for model protocol correlation. A repeated model tool-call ID with different arguments must not become a fresh unreviewed native dispatch. A returned batch must be validated before the first dispatch and must retain a result/error association for every handled call.

Use configured finite bounds for model rounds, total native tool calls, elapsed turn time, model context, model-visible result bytes and final output. Select literal defaults during implementation and pin their boundary behavior in tests. An endless tool-selection sequence finishes with a truthful limit outcome. An unsupported request produces a clarification or capability explanation; it does not silently substitute debugger status or use Docker commands to bypass the MCP tool surface.

Preserve known tool replies if a later model call fails. Resume reasoning from a retained known result only under the same authorized context; never redispatch that tool merely to reconstruct the conversation. An ambiguous native call stops admission through the established unknown-work path. Model HTTP retries, schema repair and fallback cannot cause native invocation replay.

Acceptance: an exact scripted trace contains human request → model status call → actual status result → model module call → actual module result → final answer. Additional cases cover an answer without a tool, clarification, unapproved tools, invalid arguments, repeated/batched calls, tool errors, partial data, malformed model output, cancellation, budget exhaustion, failure after a known reply and restart/unknown delivery. Break dispatch/result/continuation behavior in disposable copies and prove the owning tests fail.

## A5: normal Assistant conversation UX

Use the existing Assistant layout, message renderer and provider infrastructure. MCP mode must display persistent user and assistant messages and a readable final response. Show the actual configured/returned model identity and whether the conversation is using Docker or MCP. Update the current one-tool explanatory text when result delivery is enabled; it must accurately state that the selected local model receives observations for this conversation.

Add runtime phase/activity events such as model working, tool started, tool completed and answer completed. Provide expandable tool arguments, original response text, delivery/semantic status and Evidence references without requiring users to interpret the entire raw envelope. Keep the direct MCP tool form for manual calls and diagnosis. Never fabricate reasoning text or label an unfinished model stream as a completed answer.

Keep answers, turn state and tool history recoverable after refresh. Preserve existing escaping, exact original result text and stale response suppression. Changing conversation, flow, instance, provider or access invalidates incompatible displayed/continuation state. Stop acts on the existing turn identity, and the UI distinguishes stopped, failed, interrupted, unknown and completed work.

Acceptance: browser tests send a natural-language request, observe actual activity, read the final answer, ask a contextual follow-up, refresh, reconnect and stop an in-flight turn. They also verify access loss, cross-flow isolation, unavailable models, partial results, literal addresses and escaped target text. Existing Docker Assistant and direct form tests continue to pass.

## A6: real local end-to-end acceptance

Run the current source image with actual PostgreSQL, the qualified local model, host REA and the real Windows fixture. Keep the separate deployment while iterating; a mock provider is useful for deterministic tests but cannot satisfy this acceptance gate. The operator retains debugger execution control and prepares the target as required by the lab profile.

Use a request such as `Read the paused debugger status and module inventory, then summarize the process, notable modules and limitations.` The real model must select applicable tools, receive their actual results and return an evidence-supported answer. A deterministic test pins the exact multi-tool trace; the real model may use an equivalent approved path when it satisfies the request. Ask a follow-up about a previously observed fact and verify conversation continuity and freshness labeling.

Capture the source/image/configuration identities, actual model identity, tool invocation references, final answer and fault outcomes in a private evidence record with a credential-free validation manifest. Test unavailable model/server, disconnected plugin, no target, changed target, stale owner/instance/revision, denied tool, model failure after tool completion and user stop. Confirm final statements preserve the distinction between delivery success, observed behavior and unverified native identity.

Acceptance: a human-readable answer is produced by the real local model from real MCP results through Docker, and is accessible through the ordinary Assistant UI. The source-to-answer path and retained Evidence are independently inspectable. Claims of full assistant support begin at this gate, with its stated local-lab limits.

## A7: string search as an additional debugger capability

The current adapter cannot perform the user's `search the hello string in all modules` request. Qualify the actual installed plugin's available search/read primitives before selecting an implementation. Add a narrow observation API that accepts a bounded module/range scope, string/encoding and limits and returns match locations plus coverage and error information. Keep debugger run/step/write/attach and generic command execution outside this feature.

Start with the owned benign fixture and ASCII plus UTF-16LE cases. An observed match supports `found`. Absence supports a negative answer only when every requested eligible scope was searched completely; unreadable ranges, truncation, unknown inventory completeness or changed targets produce an inconclusive outcome with specific limits. The model must not invent a true/false result from module names or debugger status. Large-module and all-module searches remain bounded and report the actual searched scope.

Implement the observation in the versioned REA profile, normalizer and Evidence mapping. Update source commitments, catalog qualification, exact schemas and individual approvals deliberately; the existing three-tool catalogs must retain their recorded compatibility. Do not approve a new tool automatically merely because discovery returns it.

Acceptance: fixtures cover present/absent strings, both encodings, multiple modules, wrong/stale target, unreadable pages, partial inventory and cancellation. A real local assistant answers the user's search prompt with Evidence-backed matches, a justified complete-scope negative, or an explicit inconclusive/unsupported response.

## A8: audit, rollout and handoff

Audit the complete local assistant after A6 and repeat relevant checks after A7 changes the tool surface. Revisit authorization roles, provider/destination binding, result classification, conversation continuation, tool-call IDs, no replay, async lifecycle, context budgets, UI isolation and compatibility. Address reproduced gaps in their owning source files and retain behavioral proof.

Build the standard repository Docker image and regenerate artifacts appropriate to changed inputs. Prepare the normal installation's local provider configuration and user/flow/workspace binding, durable data migration and rollback procedure. Drain affected active work before a required application restart; retain private journals and original observations rather than deleting state to force readiness. Test non-root file permissions and host/guest connectivity for the adopted deployment. Use the normal web GUI with the real local model for final acceptance and remove any dependence on the test mock.

Acceptance: fresh setup, upgrade, interruption/restart handling and rollback are exercised at the documented scope. Existing Docker tools and Assistant behavior remain functional. The architecture, implementation plan, operator guide and validation manifest state precisely which local workflow is qualified and which original research/deployment stages remain open.

## Owning source seams

| Area | Existing owners to extend |
| --- | --- |
| Local model construction and protocol | `backend/pkg/providers/custom/custom.go`, `backend/pkg/providers/pconfig/`, `backend/pkg/providers/provider/` |
| Assistant worker and conversation integration | `backend/pkg/controller/assistant.go`, `backend/pkg/controller/flows.go`, existing assistant database queries and subscriptions |
| MCP web coordination and contracts | `backend/pkg/controller/mcp_web.go`, `backend/pkg/controller/mcp.go`, `backend/pkg/server/services/mcp_web.go` |
| Repeated model/tool execution | `backend/pkg/providers/performer.go`, `backend/pkg/tools/executor.go`, `backend/pkg/tools/mcp.go`, `backend/pkg/tools/mcp_execution.go` |
| Result access and destination control | `backend/pkg/mcp/disclosure/`, `backend/pkg/providers/provider/wrapper.go`, private MCP result and invocation stores |
| Assistant and direct tool UI | `frontend/src/features/flows/messages/flow-assistant-messages.tsx`, `frontend/src/features/flows/mcp/`, `frontend/src/providers/mcp-provider.tsx`, existing flow/message providers |
| Search adapter and qualification | Versioned overlays under `integrations/rea/`, `backend/pkg/mcp/qualification.go`, source commitments and reviewed approvals under `integrations/x64dbg/` |
| Deployment and operator records | `docker-compose-x64dbg-lab.yml`, `backend/docs/mcp-web.md`, `integrations/x64dbg/REAL_WORKFLOW_TEST.md` |

When a GraphQL input changes, regenerate gqlgen, Swagger and frontend GraphQL artifacts. When SQL/migrations change, use the existing SQL generation and live isolated PostgreSQL test tier. Place tests with their owning source, use the established fixture helpers, run applicable Go race tests and prove new behavioral tests fail when their path is broken in a disposable copy. Frontend validation uses focused Vitest/browser checks, the actual project typecheck, lint and production build. Codegen/build success, mock transcripts, live model behavior and real debugger observations are recorded as distinct evidence.

## Completion rules

A connection check is complete when the intended provider is reachable and identified. Model protocol qualification requires a complete tool/result/answer exchange. The assistant loop is complete when real observations inform a real model's final answer and contextual follow-up through the web GUI. String search is complete only after its own capability and coverage tests. The normal installation is adopted only after its Docker deployment and regression gates pass.

These milestones preserve the requested Windows/kernel/Hyper-V research direction while adding the missing assistant execution path. They do not infer new native identity evidence, protected production networking, broad debugger authority or later tool integrations from a successful local chat.

## A1 implementation checkpoint

The [A1 local connection/protocol record](mcp-local-model-a1.md) implements the bounded local connector, retained custom-provider transport, non-secret metadata and a fixture function/result/final-answer qualifier. The real `local-model` alias against the advertised `qwen-reasoning` endpoint passed two model requests and exact final-answer verification from a non-root Docker container. No MCP dispatch occurred and no reasoning field was observed in that particular live exchange; reasoning preservation has its own deterministic protocol test. [A1.3 application binding](mcp-local-model-binding.md) now pins the qualified model to the owner/flow and shows its metadata in the web preview. A real browser test used the local model to select a status observation, returned the real x64dbg response, and refused a stale model revision without dispatch. A2 durable conversations and asynchronous turns are next.
