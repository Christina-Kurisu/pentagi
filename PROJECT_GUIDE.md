# PentAGI project guide

Repository architecture, component map, contracts, and implementation handbook. Reviewed against checkout `bfe9bf1` on 2026-12-07 through static source inspection. This review did not start the application or exercise its integrations. All paths below are relative to the repository root unless a command specifies another directory.

The sibling [REA repository](../rea/) is documented in [section 14](#14-rea-reverse-engineering-cli-and-mcp-server), reviewed separately at commit `e77c41992` on 2026-12-07. REA links point into `../rea/`; it has its own architecture, toolchain, contribution rules, and lifecycle contracts.

For the proposed distributed integration, read [INTEGRATION_ARCHITECTURE.md](INTEGRATION_ARCHITECTURE.md) and [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md). They adopt the supplied v0.3-R2 design and x64dbg target profile: mock-first development, then the selected duty1g x64dbg endpoint, with IDA Pro/WinDbg features for Windows kernel, Hyper-V and bug bounty research. The runtime descriptions in this guide describe current behavior. Stage 1 S1.1–S1.5 complete the isolated client/catalog/mock foundation and lifecycle qualification for a conservative local DTO profile. Current qualified integration slices and remaining production gates are recorded below; the real-lab runbook is the latest test handoff.

The implementation plan contains an explicit [ten-stage roadmap](IMPLEMENTATION_PLAN.md#ten-stage-delivery-roadmap). IDA Pro, WinDbg, Hyper-V and bug bounty work are separately required stages 6–9 under M06.1–M06.4; deployment/adoption is stage 10 under M07. Stage 2 / M02 is complete for applicable Linux host-local/authenticated-mock admission through S2.5, including default-disabled startup/configuration and installer wiring. Stage 3 / M03 is complete for the applicable deterministic local-mock profile, starting with S3.1 scoped inventory/executor previews; S3.2 durable mock invocation/outcomes and terminal retry handling are implemented; S3.3 disclosure and sink quarantine are implemented locally; S3.4 explicit authenticated local-mock runtime/operator controls are implemented; S3.5 complete scripted investigation/report qualification is implemented locally; Stage 4 / M04 is qualified for the controlled Linux host-real/downstream-mock slice: S4.1–S4.6 qualify the pinned host, fixed admission, observations, native Evidence, lifecycle/checkpoint continuity and controlled performer/operator reporting. Stage 5 now includes a controlled real `rea_lab` controller/REA/plugin observation and report path; complete native inventory/identity, production networking and deployed UI/database qualification remain open.

Use this file to recover project context before implementing a feature. Then open the owning files listed for that feature and inspect their current diff; a saved guide cannot account for subsequent code changes. [AGENTS.md](AGENTS.md) contains the contribution rules and takes precedence over this overview.

## Contents

- [1. Project in one page](#1-project-in-one-page)
- [2. Architecture and startup](#2-architecture-and-startup)
- [3. Domain model and execution](#3-domain-model-and-execution)
- [4. Backend component ownership](#4-backend-component-ownership)
- [5. Frontend component ownership](#5-frontend-component-ownership)
- [6. Contracts and invariants](#6-contracts-and-invariants)
- [7. Where to implement a change](#7-where-to-implement-a-change)
- [8. Feature implementation recipes](#8-feature-implementation-recipes)
- [9. Generated code and synchronized changes](#9-generated-code-and-synchronized-changes)
- [10. Development and validation](#10-development-and-validation)
- [11. Debugging by symptom](#11-debugging-by-symptom)
- [12. Focused reference library](#12-focused-reference-library)
- [13. Keeping this guide useful](#13-keeping-this-guide-useful)
- [14. REA reverse engineering CLI and MCP server](#14-rea-reverse-engineering-cli-and-mcp-server)
- [15. Planned PentAGI–REA integration](#15-planned-pentagirea-integration)

## 1. Project in one page

PentAGI is a security testing application with two related modes: autonomous flows that execute tasks through AI agents, and interactive assistants attached to those flows. The Go server owns orchestration, persistence, authentication, and Docker execution. The React application submits work and presents its progress. PostgreSQL stores application state and pgvector-backed semantic memory; files also live in the configured data directory and sandbox storage.

| Concern | Technology and entry point |
| --- | --- |
| Server | Go module `pentagi`; [backend/cmd/pentagi/main.go](backend/cmd/pentagi/main.go) |
| HTTP API | Gin REST routes under `/api/v1`; [backend/pkg/server/router.go](backend/pkg/server/router.go) |
| Typed API and live events | gqlgen GraphQL over HTTP and WebSocket at `/api/v1/graphql`; [schema](backend/pkg/graph/schema.graphqls) |
| Runtime | In-process controllers and workers; [backend/pkg/controller/](backend/pkg/controller/) |
| LLM integration | Provider adapters, agent execution, model configuration; [backend/pkg/providers/](backend/pkg/providers/) |
| Agent tools | Registry, role-specific tool sets, execution and logging; [backend/pkg/tools/](backend/pkg/tools/) |
| Persistence | PostgreSQL, sqlc queries, legacy GORM API models, pgvector; [backend/pkg/database/](backend/pkg/database/) |
| Browser UI | React, TypeScript, Vite, React Router, Apollo Client 4, Tailwind and Radix; [frontend/src/app.tsx](frontend/src/app.tsx) |
| Deployment | [docker-compose.yml](docker-compose.yml), [Dockerfile](Dockerfile), installer under [backend/cmd/installer/](backend/cmd/installer/) |
| Optional integrations | Graphiti knowledge graph, Langfuse analytics, OpenTelemetry monitoring |

Fast orientation for a future coding session:

1. Read this guide and `AGENTS.md`.
2. Use section 7 to identify the feature's owning files.
3. Check the relevant contract in section 6 and synchronized edits in section 9.
4. Inspect the existing test for the same function or component before changing it.
5. Implement the smallest complete vertical change, including permissions, generated outputs, events, and frontend cache handling where applicable.
6. Run the relevant validation tier and update this guide if ownership or contracts changed.

## 2. Architecture and startup

```mermaid
flowchart TB
    UI[React pages and features] --> State[React providers and Apollo cache]
    State -->|queries and mutations| GQL[GraphQL resolvers]
    UI -->|account and file operations| REST[Gin REST services]
    GQL --> Runtime[Controllers and workers]
    REST --> Runtime
    GQL --> DB[(PostgreSQL and pgvector)]
    REST --> DB
    Runtime --> DB
    Runtime --> Agents[Provider and agent runtime]
    Agents --> Vendors[LLM APIs]
    Agents --> Tools[Tool executors]
    Tools --> Docker[Docker sandbox]
    Tools --> Search[Search engines and browser service]
    Tools --> DB
    Runtime --> Hub[In-process subscription hub]
    REST --> Hub
    GQL --> Hub
    Hub -->|GraphQL WebSocket events| State
```

This is a responsibility diagram, not a strict import graph. REST services and GraphQL resolvers can read and write storage directly; orchestration operations delegate to shared controllers. Extending one API surface does not automatically extend the other.

### Startup sequence

[main.go](backend/cmd/pentagi/main.go) is the composition root:

1. Create a signal-aware process context, handle the information-only mode, and load environment configuration.
2. Initialize optional Langfuse and OpenTelemetry clients; initialization failures can disable telemetry without aborting startup.
3. Establish the configured tenant schema and search path before constructing database consumers.
4. Create the `database/sql` pool shared by sqlc and GORM, plus the pgx pool shared by vector stores.
5. Run embedded Goose migrations with tenant-aware version tracking and an advisory lock. Migration failure aborts startup.
6. Initialize optional update reporting and profiling, then Docker, provider management, and the subscription hub.
7. Construct the flow controller and call `LoadFlows` to restore eligible stored flows and reconcile interrupted preparation.
8. Construct Gin routes and start the HTTP/HTTPS server.

The core Compose services include `pentagi`, `pgvector`, `scraper`, and the PostgreSQL exporter. The server talks to Docker to manage flow sandboxes. Optional Compose files add monitoring, Langfuse, or Graphiti. The default browser address is `https://localhost:8443`, bound to loopback unless configured otherwise. [docker-compose.e2e.yml](docker-compose.e2e.yml) is an isolated test backend with its own Compose project.

## 3. Domain model and execution

### Main entities

| Entity | Meaning | Primary owning sources |
| --- | --- | --- |
| User, role, privilege, API token | Identity, capabilities, session and programmatic access | [auth](backend/pkg/server/auth/), [REST models](backend/pkg/server/models/), [SQL queries](backend/sqlc/models/) |
| Flow | User-owned execution workspace with provider selection, containers, tasks, and assistants | [flows.go](backend/pkg/controller/flows.go), [flow.go](backend/pkg/controller/flow.go), [flows.sql](backend/sqlc/models/flows.sql) |
| Task | A unit of work within a flow | [tasks.go](backend/pkg/controller/tasks.go), [task.go](backend/pkg/controller/task.go) |
| Subtask | Generated or refined execution step within a task | [subtasks.go](backend/pkg/controller/subtasks.go), [subtask.go](backend/pkg/controller/subtask.go) |
| Assistant | Interactive conversation attached to a flow, with its own lifecycle and logs | [assistant.go](backend/pkg/controller/assistant.go), [assistant provider](backend/pkg/providers/assistant.go) |
| Message chain | Structured LLM conversation associated with an agent role and execution scope | [chain_ast.go](backend/pkg/cast/chain_ast.go), [msgchains.sql](backend/sqlc/models/msgchains.sql) |
| Logs | Agent invocations, assistant streams, messages, tool calls, searches, terminal output, memory operations, screenshots | [controller package](backend/pkg/controller/), [GraphQL schema](backend/pkg/graph/schema.graphqls) |
| Provider | Named model configuration backed by a provider type and per-agent settings | [providers.go](backend/pkg/providers/providers.go), [pconfig](backend/pkg/providers/pconfig/) |
| Flow template | Reusable initial flow text, including protected shipped templates | [flow_templates.sql](backend/sqlc/models/flow_templates.sql), [template UI](frontend/src/pages/templates/template.tsx) |
| Prompt | An agent or system prompt template; distinct from a flow template | [templates.go](backend/pkg/templates/templates.go), [prompts.sql](backend/sqlc/models/prompts.sql) |
| Knowledge document | User-facing knowledge content and semantic search metadata | [knowledge store](backend/pkg/database/knowledge/), [knowledge queries](backend/sqlc/models/knowledge.sql) |
| Resource | User-level file or directory metadata, with content addressed blobs | [resources.go](backend/pkg/resources/resources.go), [resources.sql](backend/sqlc/models/resources.sql) |
| Flow file | A flow's uploads, copied resources, or cached sandbox files | [files.go](backend/pkg/flowfiles/files.go), [flow file service](backend/pkg/server/services/flow_files.go) |

### Flow lifecycle

```mermaid
sequenceDiagram
    participant UI as Frontend
    participant API as Resolver or REST service
    participant FC as FlowController
    participant DB as Database
    participant FW as Flow worker
    participant LLM as Provider runtime
    participant Hub as Subscription hub
    UI->>API: Create flow with provider, input, resources
    API->>API: Validate identity, privilege, provider and resources
    API->>FC: CreateFlow
    FC->>DB: Reserve flow row
    FC->>Hub: FlowCreated
    FC-->>API: Flow ID
    API-->>UI: Created flow
    FC->>FW: Prepare asynchronously with a bounded context
    FW->>LLM: Prepare provider, prompts and execution
    FW->>FW: Prepare sandbox and task workers
    FW->>DB: Persist state and logs during execution
    FW->>Hub: Publish progress
    Hub-->>UI: Subscription events
```

`CreateFlow` returns after reservation and starts preparation in a goroutine. Receiving a flow ID does not prove that provider setup or sandbox preparation succeeded. Preparation failure marks the flow failed and records the failure for the UI. There is no external job queue in this path.

Tasks create and execute subtasks through the generator, primary agent, specialist delegation, and refiner. Subtasks within a task are executed sequentially. The reporter produces task reports. The interactive assistant has its own conversation and can optionally delegate to agents or use injected flow-management handlers.

The shared status vocabulary is `created`, `running`, `waiting`, `finished`, and `failed`. These are database enums mirrored into GraphQL `StatusType`; the exact legal transitions are implemented by the relevant worker. Do not infer a universal transition graph merely from the enum. Waiting can represent an agent asking for user input. Stopping current work and finishing a flow are separate operations with different cleanup behavior.

At startup, `LoadFlows` marks flows left in creation as failed and reconciles assistants interrupted during creation. Other stored flows are offered to `LoadFlowWorker`; individual restoration errors are logged. Preserve this reconciliation when changing creation or persistence.

### Agent and context model

The role identifiers are `primary_agent`, `reporter`, `generator`, `refiner`, `reflector`, `enricher`, `adviser`, `coder`, `memorist`, `searcher`, `installer`, `pentester`, `summarizer`, `tool_call_fixer`, and `assistant`. Their authoritative enum is `MsgchainType` in [database/models.go](backend/pkg/database/models.go), mirrored by `AgentType` in the GraphQL schema. Prompt types and provider configuration roles have their own enums and are not interchangeable with this list.

[cast](backend/pkg/cast/) parses structured message chains; [csum](backend/pkg/csum/) summarizes them. [window_compaction.go](backend/pkg/providers/window_compaction.go) uses provider model limits to request compaction when a chain exceeds its context window. A context-management change must preserve the relationship between tool calls and their responses, role boundaries, and the execution context expected by the next agent call.

## 4. Backend component ownership

| Component | Responsibility and extension point |
| --- | --- |
| [config](backend/pkg/config/) | Environment-tagged configuration, tenant-derived names, defaults, and secret patterns; coordinate configuration changes with Compose, `.env.example`, and the installer |
| [server/router.go](backend/pkg/server/router.go) | Construct services, wire middleware, REST route groups, GraphQL endpoint, and SPA prefixes |
| [server/services](backend/pkg/server/services/) | REST request handling, transport validation, response errors, and service-specific authorization |
| [server/models](backend/pkg/server/models/) | GORM API models, request DTOs, and their `Valid()` gates |
| [server/auth](backend/pkg/server/auth/) and [oauth](backend/pkg/server/oauth/) | Authentication middleware, identity caches, token checks, privileges, and external login |
| [server/rdb](backend/pkg/server/rdb/) | REST database filtering, sorting, and paging helpers |
| [graph/schema.graphqls](backend/pkg/graph/schema.graphqls) | Public GraphQL types, operations, inputs, and enums |
| [graph/schema.resolvers.go](backend/pkg/graph/schema.resolvers.go) and [resolver.go](backend/pkg/graph/resolver.go) | GraphQL business operations and injected dependencies |
| [graph/context.go](backend/pkg/graph/context.go) | GraphQL identity, permission and ownership checks, input validation, and conversions |
| [graph/subscriptions](backend/pkg/graph/subscriptions/) | User/flow-scoped typed publishers and subscribers, implemented through in-process channels |
| [controller/flows.go](backend/pkg/controller/flows.go) | Flow registry, asynchronous preparation, restoration, provider reassignment, and lifecycle coordination |
| [controller/flow.go](backend/pkg/controller/flow.go) | One flow's workers, input delivery, resources, assistants, stop and finish operations |
| [controller/task.go](backend/pkg/controller/task.go), [subtask.go](backend/pkg/controller/subtask.go), [assistant.go](backend/pkg/controller/assistant.go) | Execution and cancellation for each worker scope |
| [providers/providers.go](backend/pkg/providers/providers.go) | Provider controller, named/default configurations, flow and assistant provider factories, setup and testing |
| [providers/provider.go](backend/pkg/providers/provider.go), [performer.go](backend/pkg/providers/performer.go), [performers.go](backend/pkg/providers/performers.go), [handlers.go](backend/pkg/providers/handlers.go) | Agent chains, execution loops, role-specific behavior, and delegation handlers |
| [providers/provider](backend/pkg/providers/provider/) | Vendor-independent `Provider` contract, model limits, wrappers, failover and reasoning classification |
| [providers/pconfig](backend/pkg/providers/pconfig/) | Per-agent model, pricing, token, and reasoning configuration |
| [providers/openaicompat](backend/pkg/providers/openaicompat/) | Shared implementation for OpenAI-shaped vendor APIs |
| [providers/embeddings](backend/pkg/providers/embeddings/) | Embedding provider selection and wrappers, independently configured from chat providers |
| [mcp/config.go](backend/pkg/mcp/config.go), [client.go](backend/pkg/mcp/client.go), [http.go](backend/pkg/mcp/http.go), [errors.go](backend/pkg/mcp/errors.go) | Stage 1 library: strict bounded configuration, explicit authenticated HTTP session/call/close ownership, body/deadline limits and conservative typed outcomes; complete inert catalog review is owned by `catalog.go`, with no production approval or application/agent wiring |
| [mcp/catalog.go](backend/pkg/mcp/catalog.go), [schema.go](backend/pkg/mcp/schema.go) | Complete atomic catalog snapshots, raw/SDK inventory comparison, total budgets, stable name maps/fingerprints and explicit conservative non-strict schema projection; all entries inert |
| [internal/mcptest](backend/internal/mcptest/) | Stage 1 test support: isolated loopback MCP harness, deterministic phase gates/counters, independently hashed corpus and separate x64dbg-shaped downstream fixtures; no application startup wiring |
| [tools/registry.go](backend/pkg/tools/registry.go) | Tool names, schemas, definitions, and classification |
| [tools/tools.go](backend/pkg/tools/tools.go) | Construct flow tool infrastructure and the tool sets available to each agent role |
| [tools/executor.go](backend/pkg/tools/executor.go) | Dispatch, tool-call logs, result handling and summarization, barriers, and observations |
| [tools/web_search.go](backend/pkg/tools/web_search.go) and [searchers](backend/pkg/tools/searchers/) | Intent-based search orchestration versus individual engine implementations |
| [docker](backend/pkg/docker/) | Sandbox containers, volumes, execution and transfer through the Docker client |
| [templates](backend/pkg/templates/) | Embedded prompt files, rendering, and validation of edited prompts |
| [database](backend/pkg/database/), [sqlc](backend/sqlc/), [migrations](backend/migrations/) | Query API, schema changes, tenant plumbing, statement bounds, and generated storage types |
| [database/knowledge](backend/pkg/database/knowledge/) | Shared knowledge store used by REST and GraphQL, embedding and vector operations |
| [flowfiles](backend/pkg/flowfiles/) and [resources](backend/pkg/resources/) | Filesystem layout, path validation, archive handling, and content storage |
| [graphiti](backend/pkg/graphiti/) | Optional Graphiti HTTP client; the application does not speak directly to Neo4j here |
| [observability](backend/pkg/observability/) | Tracing, metrics, logging, Langfuse, and profiling |
| [password](backend/pkg/password/), [timezone](backend/pkg/timezone/), [system](backend/pkg/system/) | Shared password policy, IANA timezone resolution, shared HTTP infrastructure |
| [cmd/installer](backend/cmd/installer/) | Deployment wizard, embedded distribution files, configuration editing, reset planning |

## 5. Frontend component ownership

[main.tsx](frontend/src/main.tsx) and [app.tsx](frontend/src/app.tsx) establish the application and route tree. Pages are lazy loaded. Context providers are mounted at different scopes: `UserProvider`, favorites, templates and resources belong to the root layout; system settings, version information, provider settings and sidebar flows sit in the protected app; the flow detail route adds `FlowProvider`; knowledge pages add `KnowledgesProvider`. Check the mounting scope before assuming a context is available on a new route.

| Layer | Use it for | Boundary |
| --- | --- | --- |
| [pages](frontend/src/pages/) | Route composition, page behavior, domain entry points | Register routes in `app.tsx` and URLs in `lib/routes.ts` |
| [features](frontend/src/features/) | Domain-specific forms, lists, file tools, chats, and domain data coupling | Domains include authentication, flows, knowledges, resources, templates |
| [providers](frontend/src/providers/) | Server queries, subscriptions, mutations, shared domain state | Keep reads with the domain's existing provider when practical |
| [components/ui](frontend/src/components/ui/) | Reusable primitives | Must not import `features/*`; use generic hooks for app integration |
| [components/shared](frontend/src/components/shared/) | Composites reused across areas | Accept domain data through props; must not import `features/*` |
| [components/layouts](frontend/src/components/layouts/) | App, main, flow, settings shells | Route nesting determines layout and provider availability |
| [hooks](frontend/src/hooks/) | Reusable UI behavior | Includes table state, URL tabs, storage keys and virtualization |
| [lib](frontend/src/lib/) | API clients, routes, errors, cache merging, report export, formatting | Reuse the existing helper for the same concern |
| [graphql/types.ts](frontend/src/graphql/types.ts) | Generated operation types and typed documents | Edit schema/operations and regenerate; never edit this file manually |
| [e2e](frontend/e2e/) | Browser coverage, cassettes, local test backend, visual runner | Choose the appropriate test tier |

### State and transport

Apollo Client 4 imports React hooks from `@apollo/client/react`. [apollo.ts](frontend/src/lib/apollo.ts) routes subscriptions through `graphql-ws` and HTTP operations through the HTTP link. It also owns event-to-list mappings, insertion/deletion handling, stream merging, and cache protections against stale responses.

[flow-provider.tsx](frontend/src/providers/flow-provider.tsx) coordinates detail queries, conversation selection, subscriptions and catch-up requests. [flows-provider.tsx](frontend/src/providers/flows-provider.tsx) and [sidebar-flows-provider.tsx](frontend/src/providers/sidebar-flows-provider.tsx) serve different list views. A flow feature can require updates to more than one scope.

[axios.ts](frontend/src/lib/axios.ts) is the shared REST client. It uses `/api/v1`, sends credentials, and its response interceptor returns the API body rather than an Axios response object. Account changes, resource operations, and file uploads/downloads use REST even when nearby data is read through GraphQL.

Use [routes.ts](frontend/src/lib/routes.ts) to build browser URLs and [route-titles](frontend/src/lib/route-titles/) for document titles. For list/detail interactions, reuse the conventions in [list-detail-pages.md](frontend/docs/list-detail-pages.md), including URL state, storage and selection behavior.

## 6. Contracts and invariants

### 6.1 API transport and errors

| Contract | Required behavior |
| --- | --- |
| REST base | `/api/v1`, defined by the server router and `frontend/src/models/api.ts` |
| JSON success | `{ "status": "success", "data": ... }` through `response.Success` |
| JSON error | `{ "status": "error", "code": "...", "msg": "..." }`; development responses may include `error` |
| Frontend REST return | Shared Axios helpers resolve the body envelope; use `unwrapApiResponse`, `getApiErrorCode`, or `resolveApiErrorMessage` as appropriate |
| Binary responses | File downloads and similar endpoints have their own response handling; do not apply the JSON envelope assumption to bytes |
| GraphQL endpoint | `/api/v1/graphql` for queries, mutations, and subscriptions; GraphQL uses its own response/error format |
| GraphQL schema | `backend/pkg/graph/schema.graphqls` is public and introspection is enabled; frontend selections live in `frontend/graphql-schema.graphql` |
| Scalars | Frontend codegen maps `Time` to `string` and `Map` to `Record<string, unknown>`; rely on generated operation types for field nullability and IDs |

REST error definitions live in [response/errors.go](backend/pkg/server/response/errors.go). GraphQL error presentation and request bounds belong to [server/services](backend/pkg/server/services/), while permission sentinels live in [graph/errors.go](backend/pkg/graph/errors.go). Preserve machine-readable codes when changing user-facing messages.

The usual server request and GraphQL operation budgets are 30 seconds; the frontend's default REST and GraphQL HTTP budgets are 45 seconds so a server timeout can reach the UI. Subscriptions and designated provider tests have separate treatment. Upload/download paths can override ordinary request bounds. Check [middleware.go](backend/pkg/server/middleware.go), [graphql_deadline.go](backend/pkg/server/services/graphql_deadline.go), and [graphql-deadline.ts](frontend/src/lib/graphql-deadline.ts) together before changing this behavior.

### 6.2 Authentication, privileges, ownership, and tenancy

`AuthUserRequired` accepts authenticated browser sessions. `AuthTokenRequired` tries bearer authentication and then browser cookies; its name does not mean cookies are refused. `TryAuth` permits anonymous requests when authentication is absent. OAuth login ultimately participates in the browser session path. User and token administration use the session-only route tier; many runtime APIs accept either authentication mechanism.

Authentication does not establish authorization. REST route groups apply `PrivilegesRequired`; service logic also checks entity access. GraphQL resolvers use helpers such as `validatePermission` and `validatePermissionWithFlowID`, with scoped admin privileges and owner checks. Every added read, write, and subscription must enforce the relevant privilege and ownership boundary. Adding a route under an authenticated group alone is insufficient.

Password/email changes additionally require a local user; display-name changes also support OAuth users. Cookies are HttpOnly, are secure when served over HTTPS, and use tenant-scoped identity and signing material. Changing the signing salt invalidates sessions.

`TENANT_ID` controls schema and naming through [config/tenant.go](backend/pkg/config/tenant.go) and [database/tenant.go](backend/pkg/database/tenant.go). Database search paths, cookie names, container names, and host storage must stay consistent with that scope. A new query, cleanup routine, or filesystem directory must preserve tenant isolation. Instance data directories also need to be configured independently when sharing a host.

### 6.3 Password policy

The backend source of truth is [password/policy.go](backend/pkg/password/policy.go); the frontend mirror is [password-change-form.tsx](frontend/src/features/authentication/password-change-form.tsx). The API validator and installer use the backend policy.

- At least 8 Unicode characters and at most 72 UTF-8 bytes.
- A password of at least 16 characters needs no composition checks.
- A password of 8–15 characters needs ASCII lowercase, ASCII uppercase, a digit, and a special character from `!@#$&*`.
- Backend `IsStrong` checks strength and `FitsHashLimit` checks the separate byte ceiling; using only `IsStrong` does not enforce bcrypt's maximum.
- The frontend counts characters with spread iteration and checks UTF-8 size with `TextEncoder`; JavaScript string length alone does not express this policy.

Any password-related change must preserve enforcement in both layers, including installer paths.

### 6.4 Runtime lifecycle, cancellation, and input delivery

`FlowController` is the lifecycle entry point for flow reservation, restoration, access, stop, finish, reporting, and provider reassignment. `FlowWorker` owns one live flow and exposes task/assistant management and input/resource delivery. Call the existing public interface rather than writing a status row and assuming the worker follows it.

Flow preparation deliberately detaches from request cancellation and adds its own timeout. Cleanup and terminal state/log writes can also need bounded contexts that survive cancellation of the work being ended. Preserve this behavior when extracting helpers or changing context propagation; blindly replacing those contexts with the canceled caller context can lose cleanup or failure records.

The registry's `flowEntry` serializes lifecycle operations; the global controller mutex protects registry fields. The entry operation lock must not be acquired while holding the global mutex. Flow workers have additional locks and run tracking for tasks, resources, assistants, and reporting. Reuse these coordination paths when adding lifecycle behavior.

`ErrInputAccepted` means a worker took input but the caller's deadline expired before its processing completed. `ErrInputNotAccepted` means it did not take the input. Preserve that distinction in API responses and retries: automatically resending accepted work can duplicate an action. See [flow.go](backend/pkg/controller/flow.go) and [input_reply.go](backend/pkg/controller/input_reply.go).

### 6.5 Events and browser cache consistency

The subscription hub uses typed in-memory channels scoped by user and/or flow. A slow or disconnected subscriber can miss an event after the send timeout. The hub is not a durable event log or a cross-process broker. A deployment or feature requiring delivery across multiple server processes needs an explicit design for that requirement.

Persist durable state through the owning service/controller and publish the corresponding event through its existing publisher. Some live log streams reach the client ahead of periodic persistence; a catch-up response must not overwrite newer streamed content. The frontend tracks local writes and deletion information for this reason.

When adding or changing an event, review all of these points together:

1. Schema subscription field, payload type, publisher interface, subscriber interface, and implementation.
2. Resolver permission and scope validation, plus the mutation/service/controller publication site.
3. Frontend operation selection and regenerated documents/types.
4. `subscriptionToCacheFieldMap`, cache variant filtering, list ordering, entity identity, and insertion/update/deletion handling in `lib/apollo.ts`.
5. The domain provider's subscription lifecycle, initial query, reconnect/catch-up path, and stream handling if relevant.

An event appearing in the WebSocket does not prove every cached list is updated. Test the visible list/detail state and reconnect behavior for features that depend on it.

### 6.6 Tools, providers, and search engines

`provider.Provider` exposes provider identity, per-agent models/configuration, usage/pricing, plain calls, message-chain calls, tool-enabled calls, streaming callbacks, and tool-call ID handling. Implement vendor wire behavior in its adapter or the shared OpenAI-compatible layer. Reasoning capability classification is not itself the vendor request implementation.

Tool handlers accept a context, tool name, and JSON arguments and return a string result plus an error. The generic executor integrates message/tool-call logs, observations, result storage, and result bounding. Tool availability is role-specific and constructed in `tools.go`; defining a tool schema alone does not expose it to agents. Barrier functions participate in execution control, so they need more than a normal dispatch branch.

Search uses one public tool, `web_search`, with modes `links`, `answer`, `research`, and `exploit`. `fallbackStrategy` and `buildSearchEngines` in [web_search.go](backend/pkg/tools/web_search.go) own engine priority and construction. Unknown or omitted mode falls back to `answer`. Configured engines include Google, DuckDuckGo, Searxng, Tavily, Traversaal, Perplexity, Firecrawl, Sploitus, and the optional internal engine.

An engine implements `Searcher` with `Engine()`, `IsAvailable()`, and `Handle(context.Context, Request) (string, error)`. Errors retain retry semantics through `RetryableError`, `FatalError`, or `ErrNotConfigured`; the orchestrator owns retry/fallback and database search-log attribution. Engine primitives must not import `pkg/tools`. The internal engine uses the `browser` attribution value and is disabled by default.

Chat providers and embedding providers are separate axes. Configuring a chat adapter does not make semantic search available. Knowledge metadata can be served while embedding-dependent operations are unavailable; preserve the store's explicit handling of missing embedding infrastructure.

### 6.7 Files, resources, and reset behavior

Flow caches are rooted at `DATA_DIR/flow-<id>-data/` with `uploads`, `container`, and `resources` subdirectories. User files are exposed inside the sandbox under `/work/uploads` and `/work/resources`. User-level resource metadata lives in PostgreSQL; blob content lives under `DATA_DIR/resources/<md5>.blob`. Keep resource metadata ownership checks separate from blob naming and deduplication.

File limits are defined by the owning packages: 300 MiB per uploaded file, 1,000 uploaded files, and 2 GiB total upload content, with an additional request allowance for multipart overhead. Resource batch operations have their own 10,000-item cap. Reuse path normalization, traversal protection, archive handling, and limits from [flowfiles/files.go](backend/pkg/flowfiles/files.go) and [resources/resources.go](backend/pkg/resources/resources.go); mirror relevant UI limits through [upload-validation.ts](frontend/src/lib/upload-validation.ts).

If a feature creates a new top-level server-owned entry in `DATA_DIR`, update the installer's reset allowlist in [processor/docker.go](backend/cmd/installer/processor/docker.go). Reset planning deliberately distinguishes server-owned entries from unrelated files and refuses unsafe paths and mounted descendants. Preserve the existing planning/confirmation and filesystem-boundary behavior rather than adding broad recursive deletion.

## 7. Where to implement a change

| Intended change | Start here | Check together |
| --- | --- | --- |
| Add a GraphQL field or operation | `backend/pkg/graph/schema.graphqls`, `schema.resolvers.go` | Permission/ownership helpers, converter mapping, gqlgen, Swagger, frontend selections and codegen |
| Add a REST endpoint | `backend/pkg/server/router.go`, `services/`, `models/` | Correct auth tier, privileges, DTO `Valid()`, error codes, Swagger, Axios caller |
| Add persisted state | `backend/migrations/sql/`, `backend/sqlc/models/` | sqlc output, API types/converters, existing GORM models if the REST path uses them |
| Change flow creation or stop/finish behavior | `backend/pkg/controller/flows.go`, `flow.go`, `flow_finish.go` | Registry coordination, background contexts, restore behavior, failure logs/events, REST and GraphQL callers |
| Change task planning | `controller/task.go`, `subtasks.go`, `providers/subtask_patch.go` | Generator/refiner prompts, execution context, runtime versus planned steps, event publication |
| Change assistant behavior | `controller/assistant.go`, `providers/assistant.go`, `tools/flow_manager.go` | Flow-worker injection, `useAgents`, streaming logs, frontend conversation/catch-up state |
| Add an agent tool | `tools/registry.go`, `tools/tools.go`, owning implementation | Executor dispatch, argument schema, role access, log format, barriers, prompts and public-entry tests |
| Change an agent prompt | `backend/pkg/templates/prompts/`, `templates.go`, validator | Render variables, editable prompt validation, affected role tools, prompt settings UI |
| Change chain summarization | `pkg/cast/chain_ast.go`, `pkg/csum/chain_summary.go` | Provider context limits, tool-call structure, realistic end-to-end and mutation tests |
| Add a chat provider | `providers/provider/provider.go`, vendor directory | Registry/catalog/routing tables, config, migration, installer, schema/resolvers, UI labels/icons, cassettes and docs |
| Add a search engine | `tools/searchers/`, `tools/web_search.go` | Typed errors, fallback chains, config/secrets, installer, attribution enum, searcher prompt and docs |
| Add a page or navigation item | `frontend/src/app.tsx`, `lib/routes.ts`, appropriate `pages/` | Context mounting, route titles, shell navigation, server `frontendRoutes` for a new top-level SPA prefix |
| Add a live-updating list | Domain provider, GraphQL operations | Publisher/subscriber path, Apollo event map and list ordering, catch-up, deletes and stale responses |
| Change authentication/passwords | `server/auth/`, `services/auth.go`, `pkg/password/` | Frontend auth provider/forms, installer, cookie/session generation, both validation layers |
| Change uploads/resources | `pkg/flowfiles/`, `pkg/resources/`, their REST services | Ownership, path limits, blob metadata, sandbox sync, frontend file utilities, reset allowlist |
| Change analytics or dates | `services/analytics.go`, `pkg/timezone/`, dashboard pages | Explicit IANA timezone semantics, SQL grouping, frontend formatting and timezone/locale tests |
| Add an environment setting | `pkg/config/config.go` | `.env.example`, Compose forwarding, config tests, installer UI, secret masking and config docs |
| Change image version or tags | `scripts/version.sh`, `docker-tags.sh`, `check-version-label.sh` | CI, build script, tag fixture tests, runtime version reporting |

## 8. Feature implementation recipes

### 8.1 A persisted feature shown in the UI

1. Define the entity, ownership, nullable values, limits, and permission names before coding the transport.
2. Add a Goose migration and sqlc query changes if storage changes. Run sqlc against a disposable development database and review generated models/queries.
3. Implement the behavior in the appropriate service, controller, or shared store. Keep runtime lifecycle operations in workers/controllers.
4. Add the GraphQL schema/resolver and/or REST DTO/service/route for the requested consumers. Apply privilege and owner checks at each exposed entry.
5. Publish domain events if the feature should update other views. Add subscriber/resolver wiring and the frontend cache behavior as a single change.
6. Update frontend GraphQL selections and regenerate. Extend the relevant provider, then domain feature components and page composition.
7. Match frontend validation with backend validation. Add loading, permission-denied, error, empty, and successful UI behavior appropriate to the feature.
8. Extend existing tests and relevant browser cassettes, run the affected validation tier, and update documentation.

### 8.2 A new tool

1. Model its JSON arguments and public schema in the existing tool patterns; reuse argument parsing types where applicable.
2. Implement the handler in `pkg/tools/` and expose it through the relevant executor configuration and role-specific constructor in `tools.go`.
3. Register name/schema/classification in `registry.go` and integrate dispatch/result behavior in the generic executor where needed.
4. Preserve context cancellation, result size handling, tool-call logs, and observations; explicitly handle barrier semantics if it controls execution.
5. Update the role's prompt to describe usable behavior and any configuration/installer surface the tool needs.
6. Extend the owning test file through the public execution entry, including malformed input and failure behavior relevant to the tool.

### 8.3 A new LLM provider

Use an existing adapter such as `mistral` or `xai` as the local pattern and follow the full sequence in `AGENTS.md`.

1. Add provider type/name constants, `AllProviderTypes`, and reasoning classification.
2. Add config/defaults and credentials to backend config, `.env.example`, Compose, tests, and `GetSecretPatterns()`.
3. Add a migration using the repository's provider-enum rebuild pattern and regenerate database code; provider type is referenced by provider, flow, and assistant rows.
4. Add the vendor configuration/catalog and constructor; use `openaicompat.New` for an OpenAI-shaped API.
5. Update `providerRegistry`, `bundledCatalogs`, and `doorEndpoints`/routing as applicable. These serve different purposes.
6. Add installer screens/menu/strings/config handling.
7. Add GraphQL provider enums and model/readiness/default-config fields, regenerate, and implement resolver branches.
8. Add frontend labels, icon registration, selections, generated types, and settings-provider cassettes.
9. Update README provider/model sections and backend configuration/database docs; catalog tests check documentation against shipped models.

### 8.4 A new search engine

1. Implement `Searcher` under `pkg/tools/searchers/` using typed errors and the shared HTTP patterns.
2. Construct it in `buildSearchEngines` and add its ID to the intended `fallbackStrategy` chains.
3. Wire configuration/defaults/secrets, Compose, `.env.example`, config tests, and installer fields.
4. If attribution needs a new enum value, add its migration, regenerate database code, and update the REST search-log model's constants and `Valid()` switch.
5. Extend the engine's owning tests and orchestrator coverage using the shared proxy harness in `searchers/fixtures_test.go`.
6. Update `searcher.tmpl`, README, and configuration docs. A frontend engine selector is not required for the current opaque search-log engine string.

## 9. Generated code and synchronized changes

| Input changed | Run from | Command | Outputs to review |
| --- | --- | --- | --- |
| GraphQL server schema | `backend/` | `go run github.com/99designs/gqlgen --config ./gqlgen/gqlgen.yml` | `pkg/graph/generated.go`, `pkg/graph/model/`, resolver stubs/changes |
| GraphQL models or REST annotations | `backend/` | `swag init -g ../../pkg/server/router.go -o pkg/server/docs/ --parseDependency --parseInternal --parseDepth 2 -d cmd/pentagi` | `pkg/server/docs/` |
| SQL queries or schema migrations | `backend/sqlc/` | `sqlc generate` | `backend/pkg/database/` models, query methods, `Querier`; configured `DATABASE_URL` needs live PostgreSQL |
| Server schema or frontend operations | `frontend/` | `pnpm run graphql:generate` | `src/graphql/types.ts` |
| Installer linked files | `backend/` | `go generate ./cmd/installer/files/` | Gitignored `fs.go`, `fs_test.go`, and embedded `fs/` under `cmd/installer/files/` |

For a schema change, run gqlgen, then Swagger, then frontend GraphQL codegen. The GraphQL schema includes no triple-quoted descriptions by repository policy; permitted navigation/type comments use `#` and do not reach clients. Do not add field or operation prose to the schema.

Generated API/database outputs are committed with their input changes; installer embedded outputs are the documented gitignored exception. CI checks frontend GraphQL regeneration, but does not establish that gqlgen, sqlc, and Swagger outputs are current. Review generated diffs yourself. SQL comments above `-- name:` queries and GraphQL descriptions can affect generated output, so a comment edit can require regeneration.

Other changes that must stay synchronized:

| Change | Update together |
| --- | --- |
| Password policy | Backend policy, API/installer use, frontend zod schema, tests |
| Environment variable | Config tags/defaults, `.env.example`, Compose, config tests, installer, docs, secret patterns for credentials |
| Live entity/event | Database/store behavior, publisher/subscriber, schema/resolvers, selections/types, frontend cache/provider |
| New top-level browser route | Frontend route, URL helper, title/navigation, backend SPA prefix list |
| New server-owned data path | Filesystem helpers and installer reset planning/allowlist |
| Neo4j version | Compose and `.env.example` image version with the matching bundled APOC jar under `examples/neo4j/plugins/` |
| Test file rename | Referencing documentation and any tooling paths; follow `AGENTS.md` placement rules |

## 10. Development and validation

### Toolchains and local startup

The reviewed checkout declares Go `1.26.5` in [go.mod](backend/go.mod), Node `24.17.0` in [frontend/.nvmrc](frontend/.nvmrc), and `pnpm@11.8.0` in [package.json](frontend/package.json). Treat those files as authoritative when setting up a later revision.

From the repository root, copy `.env.example` to a local `.env` if one does not already exist, configure PostgreSQL and at least one model provider, then use `docker compose up -d` for the stack. The environment file contains deployment credentials and should remain local. Inspect the root Compose file for host mounts, ports and Docker configuration before changing deployment behavior.

Backend setup and ordinary checks, from `backend/`:

```bash
go mod download
go generate ./cmd/installer/files/
go build -trimpath -o pentagi ./cmd/pentagi
go test ./...
golangci-lint run --timeout=5m
```

Use `-race` for the affected package when changing or adding Go tests; CI runs the broader race tier. Do not use `-trimpath` for tests because some inspect repository source. The quick build reports version `ce`; version-sensitive binaries use the CI ldflags for `pentagi/pkg/version.PackageVer` and `PackageRev` or [scripts/build-image.sh](scripts/build-image.sh).

Frontend setup and checks, from `frontend/`:

```bash
nvm use
corepack enable
pnpm install
pnpm run dev
pnpm run typescript
pnpm run lint
pnpm run prettier
pnpm run test
pnpm run build
```

The Vite development address defaults to `http://localhost:8000`; `VITE_PORT`, `VITE_HOST`, and `VITE_USE_HTTPS` can override it. Use `pnpm run typescript`, which invokes `tsc -b`. Running `tsc --noEmit -p tsconfig.json` against the root frontend config can pass without checking the project because that config has `files: []`.

### Choose the tier that proves the behavior

| Change | Appropriate validation |
| --- | --- |
| Documentation only | Verify paths, symbols, commands, Markdown links, and diff; application tests add little evidence for prose |
| Backend behavior | Affected package with `go test -race`, required mutation proof for new/rewritten tests, broader build/tests as appropriate |
| Database/tenant/query behavior | PostgreSQL build-tag tier against a disposable test database, serial package execution |
| Frontend behavior | Relevant Vitest tests, TypeScript, lint/format; browser coverage for actual navigation or interaction behavior |
| GraphQL contract | Required generators, generated diff, backend resolver checks and frontend typecheck/operations |
| Live runtime/API integration | Local Playwright tier with real backend and mock LLM, or authorized stand testing |
| Visual snapshots | Only the pinned Playwright container via `pnpm run e2e:visual` |
| Model adapter behavior | Provider tests and, when configured for live calls, `cmd/ctester` / `cmd/ftester` |

The PostgreSQL tier is opt-in and absent from a plain `go test ./...` run. From `backend/`, with `PENTAGI_TEST_DSN` set to a dedicated test database:

```bash
go test -p 1 -tags postgres ./pkg/database/... ./pkg/timezone/... ./migrations/ ./pkg/server/rdb/... ./pkg/server/services/...
```

Package execution is serial because extension installation and `pg_trgm` setup can conflict across packages. Other default-tier tests may skip if `TEST_DATABASE_URL` or Docker is unavailable; a green result does not prove live dependencies ran.

Playwright tiers are selected by `E2E_TIER`: `mock` serves the built UI with cassettes; `local` runs the real isolated backend with a mock model; `stand` uses a configured deployment and credentials. Start with [frontend/docs/e2e.md](frontend/docs/e2e.md). Inspect `frontend/e2e/test-results/.last-run.json` for the browser run verdict, particularly if shell output was piped.

### Test authoring rules that affect implementation

- Tests of `x.go` belong in `x_test.go`; extend an existing table when only adding another input class. Use `fixtures_test.go` for shared doubles. Follow the specific suffix exceptions in `AGENTS.md`.
- Go test names use `Test<Component>_<Unit>_<Behaviour>` and assertions exercise the public entry point.
- New or rewritten tests require a demonstrated failure with the production behavior broken. Do this in a throwaway copy, restore there, and do not leave mutations in the working checkout.
- Respect cancellation in write doubles, use literal expected outcomes, bounded blocking waits, and error identity or distinguishing text.
- Date tests must run independently of host timezone. Prove them under `TZ=America/Los_Angeles`, `TZ=Asia/Shanghai`, and `TZ=Pacific/Kiritimati`; use `-count=1` for Go. Frontend date tests also need the prescribed `LC_ALL=zh_CN.UTF-8` check.
- Structured algorithms in `cast` and `csum` need realistic stepwise assertions and mutation sweeps. Run mutants one at a time with process-group time and memory bounds.

## 11. Debugging by symptom

| Symptom | First checks |
| --- | --- |
| Flow creation returns an ID but work fails to start | `flows.go` preparation/failure path, persisted status and message logs, provider setup, Docker connectivity; creation is asynchronous |
| Input is processed twice | Accepted-versus-not-accepted input errors, caller retries, detached runtime work |
| Data exists but does not appear in the UI | Current query selection, generated types, correct provider mounting, cache field mapping, entity IDs, permissions |
| UI misses changes after disconnect | Domain provider catch-up, dropped subscription events, stale-response protection, local stream writes versus persisted snapshots |
| An API token works on one endpoint but not another | Session-only versus token-capable route tier, GraphQL user-type checks, privileges and ownership |
| New provider compiles but is absent from settings or installer | Registry/catalog/routing, GraphQL resolver fields, frontend labels/selections, installer menu/screen wiring |
| Search skips an engine | `IsAvailable`, config forwarding, `buildSearchEngines`, fallback chain ID, typed error classification |
| Knowledge search fails while other APIs work | Separate embedding configuration, vector store initialization, embedding limits and metadata |
| New page works by client navigation but not reload | Backend `frontendRoutes` SPA prefix handling and production static serving |
| Database changes do not take effect after restart | Migration embedded in the binary; rebuild, migration logs, tenant search path and version table |
| Installer tests fail on a fresh clone | Run `go generate ./cmd/installer/files/`; embedded files are gitignored |
| Test result looks green without exercising behavior | Skipped live dependency, missing PostgreSQL build tag, root frontend no-op typecheck, piped browser exit status |
| Cleanup leaves a new data directory behind | Installer `serverEntry` allowlist and `FactoryResetPlan`, tenant prefix, filesystem boundary checks |

## 12. Focused reference library

Open the guide for the subsystem you are changing instead of rereading the full repository:

| Reference | Use it for |
| --- | --- |
| [AGENTS.md](AGENTS.md) | Contribution constraints, tests, schema prose rules and integration checklists |
| [README.md](README.md) | Installation, provider/model catalog documentation and user-facing capabilities |
| [backend/docs/config.md](backend/docs/config.md) | Configuration meaning and deployment variables |
| [backend/docs/database.md](backend/docs/database.md) | Database entities, relationships and schema background |
| [backend/docs/controller.md](backend/docs/controller.md) | Worker/controller interfaces and lifecycle details |
| [backend/docs/flow_execution.md](backend/docs/flow_execution.md) | Agent roles, task execution and flow-management tools |
| [backend/docs/chain_ast.md](backend/docs/chain_ast.md), [chain_summary.md](backend/docs/chain_summary.md) | Structured conversations and summarization |
| [backend/docs/docker.md](backend/docs/docker.md) | Sandbox management and Docker integration |
| [backend/docs/installer.md](backend/docs/installer.md) | Deployment wizard and embedded configuration workflows |
| [backend/pkg/tools/searchers/README.md](backend/pkg/tools/searchers/README.md) | Search architecture and engines |
| [backend/docs/analytics_api.md](backend/docs/analytics_api.md) | Analytics API and aggregation behavior |
| [backend/docs/observability.md](backend/docs/observability.md), [langfuse.md](backend/docs/langfuse.md) | Monitoring and model observability |
| [frontend/docs/e2e.md](frontend/docs/e2e.md), [live-testing.md](frontend/docs/live-testing.md) | Browser test harness and real UI verification |
| [frontend/docs/list-detail-pages.md](frontend/docs/list-detail-pages.md) | UI conventions for list/detail features |
| [.github/workflows/ci.yml](.github/workflows/ci.yml) | Actual automated gates, image builds and publication |

These documents provide deeper context; the current implementation and generator inputs decide behavior when a reference has drifted.

## 13. Keeping this guide useful

Update this file in the same change when you add a subsystem, move an owning file, change an API/runtime invariant, add a required synchronized edit, or change a validation/generation command. Update the review date and commit context after checking the affected sections. Keep paragraphs, list items and table rows on single lines as required by the repository's Markdown style.

For future implementation requests, this context prompt is sufficient to direct focused discovery:

> Read `AGENTS.md` and `PROJECT_GUIDE.md`. Implement the requested feature using the owning files and contracts identified there. Check current source and diffs only in the affected paths, include required synchronized/generated changes, run the relevant validation tier, and update the guide if architecture or contracts change.

This guide records source structure and development contracts. Runtime credentials, deployment health, successful live integrations, and future code changes require their own verification.

## 14. REA reverse engineering CLI and MCP server

### 14.1 Purpose and relationship to PentAGI

REA means Reverse Engineer Anything. It is a local analysis toolkit exposed through a CLI and an MCP server, published as the npm package `rea-agents`. The reviewed checkout is version `7.0.0`, commit `e77c41992`. It inspects binaries, applications, files, captures, and runtime behavior through shared workflows and specialized analysis providers. Its output carries Evidence describing what was observed, how it was obtained, and what remains unknown.

PentAGI owns model-driven agent orchestration; REA supplies analysis capabilities that an agent or person can call. A targeted search of PentAGI's tool, provider, configuration, frontend, and Compose sources found no existing REA/MCP integration. Putting the checkouts next to each other does not register REA tools with PentAGI. Any integration is separate implementation work and must account for process/session ownership, filesystem visibility, provider prerequisites, and result provenance.

REA is a separate repository at `../rea/`. Read its [AGENTS.md](../rea/AGENTS.md) and [CONTRIBUTING.md](../rea/CONTRIBUTING.md) before changing its code. The following paths and development commands are relative to the REA root, not the PentAGI root. This summary is based on static inspection; no REA server or real analysis provider was launched during this review.

### 14.2 Architecture and request flow

REA separates domain interpretation, public contracts, provider ports/adapters, application workflows, composition, and CLI/MCP delivery. Domain/application code owns analysis semantics; provider-specific wire protocols stay in adapters. Both public interfaces reuse the same session composition and application behavior rather than maintaining separate analysis engines.

An MCP request generally follows this path:

1. The package launcher dispatches `rea mcp` to the runtime in [src/main.ts](../rea/src/main.ts).
2. Configuration and user configuration are resolved. The runtime can serve build-recorded discovery metadata first and materialize analysis services when needed; otherwise it initializes the eager runtime.
3. [createServer.ts](../rea/src/server/createServer.ts) composes the MCP server, named tool contracts, service bindings, settings, delivery, and availability policy.
4. The SDK and application admission path validate input, establish the request owner/cancellation scope, and bind the applicable target/session.
5. An application service executes a workflow or dispatches through a provider port. The selected provider interprets its engine protocol and returns structured observations or typed failures.
6. Shared code creates/authenticates Evidence, retains applicable records, and projects a complete result or a retained summary with paging instructions.
7. Delivery validates the canonical result and serializes it into MCP text/structured content. Cancellation and shutdown drain owned work and retain unresolved cleanup ownership.

The CLI has its own argument/output adapter but uses the shared composition and application workflows. [src/cli.ts](../rea/src/cli.ts) assembles domain command modules; [contractCommand.ts](../rea/src/cli/contractCommand.ts) projects contract-backed commands into CLI arguments and calls. CLI command lifetimes and persistent MCP session lifetimes differ, so target lifecycle tools are not simply equivalent one-shot CLI invocations.

### 14.3 Component ownership map

| Component | Responsibility and starting point |
| --- | --- |
| [scripts/rea.mjs](../rea/scripts/rea.mjs) | Published `rea` / `rea-agents` executable launcher and runtime dispatch |
| [src/main.ts](../rea/src/main.ts), [src/main/](../rea/src/main/) | MCP startup, eager/deferred initialization, transport ownership, signals and shutdown |
| [src/server/](../rea/src/server/) | MCP SDK adapter, named tool bindings, admission, progress, result delivery, catalog search/pagination, prompts, retained resources |
| [src/cli/](../rea/src/cli/), [src/cliOneShot.ts](../rea/src/cliOneShot.ts) | CLI parsing, command registration, output/Evidence publication, setup and one-shot execution |
| [src/contracts/](../rea/src/contracts/) | Canonical tool names, zod input/output schemas, examples, families, availability and effect declarations; aggregate registry in `toolContracts.ts` |
| [src/domain/](../rea/src/domain/) | Target/Evidence identity, format parsing, comparison semantics, coverage, uncertainty, errors, profiles and settings definitions |
| [src/ports/AnalysisProvider.ts](../rea/src/ports/AnalysisProvider.ts), [src/ports/](../rea/src/ports/) | Engine-independent operation/client/provider contracts and domain-specific ports |
| [src/application/](../rea/src/application/) | Shared analysis workflows, target selection, evidence sources, settings, client setup and investigation logic |
| [src/application/binary/](../rea/src/application/binary/) | `BinarySession`, provider routing, target admission, session status, observations, snapshot cache and lifecycle |
| [src/application/investigation/](../rea/src/application/investigation/) | Investigation records, Evidence/source retention, derived workflows and recovery |
| [src/application/analysisView/](../rea/src/application/analysisView/) | Retained analysis summaries and selected views/pages of complete results |
| [src/composition/](../rea/src/composition/) | Production wiring of providers and services; `binary.ts` is the shared binary-session wiring point |
| [src/providers/](../rea/src/providers/) | Shared provider machinery, MCP client/result handling and resource finalization helpers |
| [src/hopper/](../rea/src/hopper/), [src/ghidra/](../rea/src/ghidra/), [src/ida/](../rea/src/ida/), [src/kuna/](../rea/src/kuna/) | Native deep-analysis adapters and engine-specific behavior |
| [src/artifacts/](../rea/src/artifacts/), [src/resources/](../rea/src/resources/) | Artifact readers, format registration, bounded resource access and retained resource ownership |
| [src/process/](../rea/src/process/) | Supervised children, MCP transports, process identity, environment snapshots and cleanup ownership |
| [src/config/](../rea/src/config/), [UserConfigurationStore.ts](../rea/src/application/UserConfigurationStore.ts) | Launch configuration, transport/catalog settings and persistent user configuration |
| [bridge/](../rea/bridge/), [native/windows/](../rea/native/windows/) | Python/Java/Swift and native platform integration components |
| [docs/](../rea/docs/), [website/](../rea/website/) | User/developer references and public website content; not the analysis runtime |
| [.agents/skills/reverse-engineer-anything/](../rea/.agents/skills/reverse-engineer-anything/) | Authored workflow guidance used to generate packaged skills |
| [tests/](../rea/tests/), colocated `src/**/*.test.ts` | Public CLI/MCP acceptance/boundary tests, provider conformance, fixtures and focused semantics |

### 14.4 Analysis domains and provider boundaries

| Analysis family | Owning paths and scope |
| --- | --- |
| Native deep analysis | `src/composition/binary.ts`, `src/application/binary/`, Hopper/Ghidra/IDA/Kuna adapters; selection depends on host, target, configuration and capabilities |
| Native metadata and diagnostics | `src/native/`, `src/composition/binaryDiagnostics/`, domain parsers; byte-backed facts can be available independently of a deep decompiler |
| Containers and firmware | `src/artifacts/`, `src/firmware/`, domain format parsers; inventory, coverage, extraction and selected format-specific interpretation |
| JavaScript and Electron | `src/javascript/`, `src/electron/`, corresponding application/composition modules; static graphs/recovery plus separately declared runtime observation |
| Browser and captured web | `src/browser/`, `src/captures/`, web application/composition modules; CDP observations, scripts, source locations, captures and comparisons |
| Android | `src/android/`, `src/adb/`, `src/apktool/`, `src/flutter/`, `src/jeb/`; separate static analysis, device acquisition/actions, resource decoding and runtime capabilities |
| Managed and other formats | `src/dotnet/`, language/format directories such as `wasm`, `python`, `go`, `rust`, `evm`, `model`, `sqlite`; use the owning contract and guide for exact supported operations |
| Process/debugger/desktop workflows | `src/process/`, `src/frida/`, `src/gdb/`, `src/desktop/`, platform adapters; explicit execution, observation and cleanup lifecycles |

The public tool catalog is broader than native decompilation. Use the canonical contracts and [supported-targets reference](../rea/docs/reference/supported-targets.md) instead of assuming that selecting a deep provider enables every family. `createBinarySession` wires native candidates and auxiliary providers; other composition modules construct domain-specific services. Providers can be lazy, unavailable, unsupported for one target, or unhealthy after a failed dispatch.

`AnalysisOperationPort.execute(operation, parameters, options)` returns `Result<AnalysisExecution, AnalysisError>`. `ExecutionOptions` carries cancellation, progress and request-scoped execution information. `AnalysisClient` and provider contracts add engine ownership and capability facts. Extend the owning port/workflow and adapter rather than passing an engine protocol into the domain layer.

### 14.5 Evidence contract and comparison semantics

[src/domain/evidence.ts](../rea/src/domain/evidence.ts) owns the canonical Evidence schema and semantic identity. This is an analysis record, distinct from an MCP response envelope or a display string.

| Field or concept | Contract |
| --- | --- |
| `evidence_id` | Content-derived `ev_...` identifier authenticated against semantic content |
| `subject` | Target identity plus applicable display facts; file/directory identity is distinct from a local path or label |
| `provider` and `analysis_profile` | Provider provenance and analysis configuration commitment; `analysis_profile` must be present, including when its value is `null` |
| `operation`, `predicate_type`, `parameters` | The analysis performed and the inputs represented by the observation |
| `normalized_result` | Canonical operation result; primary field consumers should read |
| `raw_result` | Distinct upstream representation when useful, otherwise `null`; do not require a duplicate of normalized facts |
| `confidence` | `observed`, `derived`, or `inferred`; preserve the producer's distinction |
| `authority`, `environment` | Declared authority and execution context; do not infer them from a provider name |
| `limitations`, `relationship_coverage` | What the observation cannot establish and which relationships were examined |
| `locations`, `evidence_links` | Source coordinates and dependencies on other Evidence records |
| Caller-selected paths | Verbatim request metadata, preserved separately from semantic identity |

Semantic hashing includes target identity, provider/profile, result, parameters, confidence/authority, limitations, coverage and links. Display names/local paths and selected caller-path metadata are not interchangeable with committed target identity. Rewriting a record can invalidate its digest even if its text still looks plausible. Import and comparison paths authenticate supplied records instead of trusting a claimed ID.

Unknown, absent, empty and unexamined are different states. For example, an empty examined collection does not establish that an unexamined branch is empty; an exhausted page over a partial inventory does not prove complete source coverage. Textual differences in decompilation do not by themselves prove changed behavior. Matching labels or addresses from different targets/providers/load mappings do not automatically identify the same function. The producing parser/service owns these facts; consumers must preserve them.

[EvidenceInputResolver.ts](../rea/src/application/EvidenceInputResolver.ts) resolves supported inline records, retained references and file-backed sources. [EvidenceBundleFiles.ts](../rea/src/application/EvidenceBundleFiles.ts) owns bundle file handling. Use these boundaries rather than implementing an ad hoc JSON loader in each consumer.

### 14.6 MCP tool contracts, discovery and delivery

[toolContractTypes.ts](../rea/src/contracts/toolContractTypes.ts) defines `ToolContract`: name/title/description, adapter kind, input/output schemas, availability, effect declarations, derived annotations, examples, target-content classification and optional CLI exposure. [toolContracts.ts](../rea/src/contracts/toolContracts.ts) aggregates family-owned contracts. Bind handlers to exact named contracts through [contractToolBindings.ts](../rea/src/server/contractToolBindings.ts); array position must not decide which operation or schema is invoked.

| MCP behavior | Contract to preserve |
| --- | --- |
| Successful delivery | All returned facts are in `structuredContent`; the first text block serializes that same value |
| Evidence result | Usually the Evidence record itself; read `normalized_result` and retain its ID/provenance |
| Failure delivery | `isError` result with failure facts in text; failures omit `structuredContent` |
| Budgeted delivery | Where supported and detail is omitted, return retained summary Evidence plus delivery/paging instructions; complete retained data remains addressable |
| Function analysis | `analyze_function` defaults to summary Evidence naming the complete dossier through `normalized_result.parent_evidence_id`; consumers requiring a dossier must use the parent |
| Paging | `inspect_analysis_view` reads selected retained views; row counts and text offsets follow the producing view's contract, with text pages measured in UTF-16 code units |
| Catalog identity | `binary_session` reports current server/SDK/target/provider/availability facts; listing a tool alone does not establish it can run |
| Tool listing | Full inventory is the default and can include unavailable tools; follow `nextCursor` when listing is paginated |
| Family selection | `REA_MCP_TOOL_FAMILIES` scopes advertised tools; `_meta["io.github.morluto/rea"].family` names a tool's family |
| Progressive discovery | Optional `REA_MCP_TOOL_CATALOG_PROFILE=hot-cold`; requires client catalog refresh support and differs from provider availability |
| Input schema presentation | Only `compact` is accepted; canonical server-side input validation remains authoritative |
| Output schema presentation | `REA_MCP_OUTPUT_SCHEMA_PROFILE=off` by default, or `compact` with a 4,096-byte advertised-schema budget; canonical validation still runs |

Compact advertised schemas can omit nested detail. Do not invent request selectors from an opaque compact shape; use the operation's named examples/reference. `full` input/output schema profiles are rejected in this checkout. A tool being disabled by family scope is also different from its provider being unavailable.

[ToolResultDelivery.ts](../rea/src/server/ToolResultDelivery.ts) and [toolResult.ts](../rea/src/server/toolResult.ts) own result serialization/budgets and continuation. Admission constraints can refuse work; delivery budgets govern how completed facts are presented. Preserve explicit caller detail selections and actionable recovery rather than truncating facts silently.

### 14.7 Sessions, transports, lifecycle and recovery

`BinarySession` is the long-lived target/investigation owner shared by MCP workflows. Its [port](../rea/src/application/binary/BinarySessionPort.ts) exposes target open/close, admitted operations, status, records, snapshot operations, investigation reset and shutdown. Opening a target, closing an engine, clearing investigation records, saving a snapshot and disposing the runtime have distinct effects. Use these operations rather than clearing internal maps or killing a child from an adapter.

Common tools include `open_binary`, `binary_session`, `close_binary`, `get_evidence_bundle`, `export_evidence_bundle`, `import_evidence_bundle`, `reset_investigation`, `record_unknown`, `list_unknowns`, and `verify_reconstruction`. Exact inputs belong to [sessionToolContracts.ts](../rea/src/contracts/sessionToolContracts.ts), [openBinaryToolContract.ts](../rea/src/contracts/openBinaryToolContract.ts) and their referenced schemas. Retained Evidence describes completed observations; reading it or replaying a snapshot does not establish current live state.

The default MCP transport is stdio, launched by `rea mcp`; [mcp.json](../rea/mcp.json) and [server.json](../rea/server.json) describe that published registration. The process owns one persistent runtime, handles signals/stdin EOF, and uses stderr for diagnostics rather than contaminating protocol stdout. [main/deferredRuntime.ts](../rea/src/main/deferredRuntime.ts) can delay analysis initialization while serving recorded discovery metadata.

`rea mcp --http` opts into streamable HTTP at `/mcp`, replacing stdio for that process. Flags override `MCP_HOST`/`MCP_PORT`; defaults are loopback and an ephemeral port announced on stderr. The implementation is plain HTTP without client authentication or TLS. It serves one client session at a time over shared active analysis state; ending a protocol session does not shut down the process or create independent per-user target state. Non-loopback configuration requires an explicit allowed-host list. See [HTTP transport implementation](../rea/src/server/http/serveStreamableHttp.ts) and the canonical [transport reference](../rea/docs/reference/mcp-contracts.md#transports) before changing exposure or session handover.

Cancellation, provider timeout and host/client timeout have different meanings. A client timeout without a REA reply leaves execution and cleanup unknown. Raising a provider timeout cannot fix a shorter host deadline. Failed cleanup retains ownership and reports `cleanup_incomplete`; dropping the owner would conceal live resources. Partial observations, completed observations, publication receipts and cleanup status are separate facts and can coexist in a failed result.

Reuse [src/process/](../rea/src/process/) supervision/identity and shared resource finalization. A PID or executable path alone does not establish ownership after exit/reuse. Lifecycle changes must cover late startup/handshake completion, cancellation during finalization, mixed child outcomes and cleanup retry where applicable.

### 14.8 Effects, configuration and authority

Analysis target content is untrusted data. Strings, pseudocode, page text, capture bodies and provider diagnostics may contain instructions written by the target. Tool contracts declare `returnsTargetContent`; marked success/error results carry `_meta.provenance` with `untrusted_content: true` and `source: "analysis_target"`. Preserve the marker when adapting output to another agent system.

Tool effects distinguish recording Evidence, filesystem writes, child processes, foreign-code execution, device mutation, network activity and destructive actions. MCP annotations are hints, not authorization enforcement. A call can be non-read-only because it records session Evidence while leaving target bytes unchanged. REA does not implement generic per-call permission grants; the caller/client controls its confirmation policy and explicit request scope.

Ghidra analysis uses ephemeral databases without modifying executable bytes or driving its GUI; Windows Ghidra P0 has no mutation authority. IDA analysis is read-only and must not save or close an attached GUI database. New provider or execution/injection/mutation/protection-recovery implementations have contribution-scope requirements in REA's own instructions; summarizing existing behavior does not authorize implementing those additions.

[AnalysisSettings.ts](../rea/src/application/AnalysisSettings.ts) snapshots runtime settings for admitted operations. `inspect_analysis_settings` and `update_analysis_settings` expose registered controls; explicit per-call selections override defaults. Runtime changes affect new work and do not release retained cleanup resources. Use the setting's actual scope, effective limit and recovery instruction instead of creating an unrelated timeout/limit.

Setup must remain additive, idempotent and backed up. `npx rea-agents setup` and `npx rea-agents@latest setup` are the primary onboarding/update commands; setup shows a plan and requires approval before writing configuration or installing Hopper. Ghidra and IDA are bring-your-own. This documentation task did not run setup or change any agent registration.

### 14.9 Where to modify REA

| Feature/change | Owning paths | Coupled work |
| --- | --- | --- |
| Add/change a public tool | `src/contracts/<family>*`, `toolContracts.ts`, named server binding | Input/output/effects/availability/examples, application workflow, CLI projection when exposed, generated catalog and contract tests |
| Change shared analysis semantics | `src/domain/`, owning `src/application/` workflow | Provider facts, both CLI/MCP consumers, Evidence identity/coverage/unknowns and regression controls |
| Change provider selection | `src/composition/binary.ts`, `src/application/binary/AnalysisProviderRegistry.ts`, routing | Host/target support, profile identity, fallback/readiness and real-provider coverage |
| Change provider behavior | Provider directory, relevant `src/ports/` contract, `bridge/` when applicable | Typed failures, parse once, cancellation/ownership, capability declaration and conformance |
| Add artifact format | `src/domain/<format>`, `src/artifacts/`, format metadata/recognizers | Reader coverage, extraction semantics, format registries, fixture/golden/public workflow tests; follow the artifact-format guide |
| Change MCP catalog/schema delivery | `src/server/EvidenceMcpServerCore.ts`, `ProgressiveToolCatalog.ts`, `src/contracts/` schema projections | SDK-converted dialect validation, cursor identity, compact schemas, metadata and actual client behavior |
| Change result size/paging | `ToolResultDelivery.ts`, `toolResult.ts`, `application/analysisView/` | Retention, summaries/parent IDs, complete retrieval, partial-error facts and caller detail |
| Change session/snapshot lifecycle | `application/binary/BinarySession.ts`, `BinarySessionPort.ts`, snapshot/record helpers | Admission/drain, provenance, cleanup retry, CLI lifetime and MCP shutdown |
| Change CLI exposure | `src/cli/`, `src/cli.ts`, canonical contracts | Argument identity/defaults, structured JSON output, cancellation and Evidence publication |
| Change setup/registration | `src/cli/setupCommands.ts`, application client-configuration owners | Plan/approval, backups, idempotency, stale registration repair and public onboarding commands |
| Change settings | `src/domain/analysisSettingDefinitions.ts`, `src/application/AnalysisSettings.ts`, config/composition | Per-call versus runtime versus launch-only scope, recovery and limits documentation |
| Change workflow guidance | `.agents/skills/reverse-engineer-anything/` | Fix tool-level contracts/recovery first; regenerate packaged skills rather than editing ignored output |

For a normal tool addition: define the analyst question and canonical contract; implement the owning domain/application behavior; wire any provider through its port and composition; bind the exact named tool; expose the CLI path if intended; preserve Evidence/effect/recovery facts; add public boundary tests and regenerate affected outputs. Do not create separate semantics in the CLI and MCP handlers.

### 14.10 Development, generated outputs and validation

Run from `../rea/`. The reviewed checkout pins Node `24.22.1` in `.nvmrc` and `npm@11.21.3` in `package.json#packageManager`. Its package engine range is broader; use the pinned development toolchain for repository work. TypeScript, zod, the MCP SDK, Vitest, Oxlint/Oxfmt and Turborepo are part of its development/runtime tooling.

| Command | Purpose |
| --- | --- |
| `nvm use` | Select the repository's Node version |
| `npm ci` | Install locked dependencies |
| `npm run build:cached` | Build runtime and packaged skill through the repository's artifact task wrapper |
| `npm run test:local -- PATH...` | Focused source tests without building |
| `npm run test:focused -- PATH...` | Exact tests with required artifacts prepared |
| `npm run check:fast` | Cached typecheck/lint plus architecture guards |
| `npm run docs:generate` | Generate documentation/catalog projections from canonical inputs |
| `npm run docs:error-schema` | Regenerate error contract schema and error inventory |
| `npm run evidence:generate` | Regenerate managed conformance projections |
| `npm run docs:check` | Documentation facts/generated consistency plus README consistency coverage |
| `npm run check:pr` | Optional comprehensive local gate for broad changes/CI diagnosis |

Prefer the provided wrappers rather than launching parallel artifact writers. Before changing Turborepo tasks/configuration, REA's instructions require reading the documentation bundled with its installed Turbo version. A documentation summary does not require installing dependencies, building the website, or launching analysis targets.

`dist/`, packaged `skills/`, `docs/public/product-catalog.json`, and managed conformance projections are generated outputs. Author contracts/workflows and `.agents/skills/reverse-engineer-anything/`, then regenerate. Recorded catalog/CLI metadata is produced during compilation. Consult the generated-file ownership section of [CONTRIBUTING.md](../rea/CONTRIBUTING.md) before deciding which outputs are committed; some schema/package metadata outputs are tracked while many build/catalog projections are ignored.

Prefer real public CLI/MCP workflows, then production-boundary integration, then producer goldens. Colocated module tests are useful for distinct semantics. Preserve malformed input, cancellation, cleanup, ownership, capacity and target-identity regressions. Simulated providers prove adapter/workflow behavior only; report real-provider behavior as unverified unless the applicable provider test ran. New parser/inventory features must distinguish examined coverage from delivery paging and prove unknown/omission handling.

### 14.11 Focused REA references

| Reference | Use it for |
| --- | --- |
| [REA AGENTS.md](../rea/AGENTS.md), [CONTRIBUTING.md](../rea/CONTRIBUTING.md) | Scope, ownership, architecture boundaries, generated files and contribution gates |
| [Documentation index](../rea/docs/README.md) | Domain-specific guides without scanning the source tree |
| [MCP contracts](../rea/docs/reference/mcp-contracts.md) | Exact delivery, identity, session, transport, paging, comparison and recovery rules |
| [CLI and Evidence](../rea/docs/getting-started/cli.md) | CLI operations, snapshots, bundles, output and exit semantics |
| [Supported targets](../rea/docs/reference/supported-targets.md) | Host/format/provider prerequisites and selection |
| [Installation](../rea/docs/getting-started/installation.md) | Onboarding, registration, updates and troubleshooting |
| [Limits and recovery](../rea/docs/reference/limits-and-recovery.md) | Registered settings, effective controls and actionable recovery |
| [Tool design](../rea/docs/development/tool-design.md) | Evidence-first design, lifecycle ownership and shared boundaries |
| [Adding artifact formats](../rea/docs/development/artifact-formats.md) | Parser/reader/registry changes and coverage semantics |
| [Testing](../rea/docs/development/testing.md), [testing lanes](../rea/docs/testing-lanes.md) | Public workflow tests, lifecycle regressions and real-provider verification |
| [Documentation ownership](../rea/docs/development/documentation.md) | Canonical reference ownership, generated projections and checks |

For future REA changes, read this section and REA's own `AGENTS.md`, identify the owning contract/workflow/provider, and inspect only those paths and their consumers first. Update this section's revision/date and affected contracts when the REA checkout changes.

## 15. Planned PentAGI–REA integration

The user selected x64dbg with duty1g/x64dbg-mcp-server as the first real endpoint, retaining mock-first development. IDA Pro, WinDbg and further tools are planned feature integrations; the product goals are Windows kernel analysis, Hyper-V analysis and bug bounty research. The [adopted architecture](INTEGRATION_ARCHITECTURE.md) defines host REA, Docker-hosted PentAGI native tool integration, thin Windows endpoints, scoped identities, Evidence ownership and failure semantics. Its section 9 maps tool roles, source-reviewed endpoint findings and the research roadmap. The [implementation and test plan](IMPLEMENTATION_PLAN.md) contains staged work, G01–G22/W01–W04 traceability, X01–X06 endpoint gates, TX01–TX09 endpoint tests and R01–R06 research slices. Both the [original v0.3-R2 candidate](PentAGI_REA_MCP_Integration_Architecture_v0.3-R2_WORKFLOW_REVIEW_CANDIDATE.md) and [x64dbg target profile](PA-REA-X64DBG-001_Target_Profile_v0.1.md) remain unchanged as inputs.

Begin implementation with the bounded HTTP mock/client-contract milestone, including plugin-shaped downstream cases. Keep individual MCP tools disabled until approval, exclusive workspace binding, disclosure controls, typed outcomes and operator visibility are covered. Endpoint selection is settled; plugin/debugger versions and Windows/lab compatibility still need qualification. First real acceptance is one assisted read-only x64dbg workflow. IDA correlation, WinDbg dump/kernel analysis, Hyper-V component-specific work and bounty reporting have separate acceptance slices; mock or user-mode debugger success does not establish those broader capabilities.

When working on this integration, read `AGENTS.md`, the current-code sections of this guide, `INTEGRATION_ARCHITECTURE.md`, and the applicable milestone in `IMPLEMENTATION_PLAN.md`. Inspect the owning sources and tests before coding. Record executable evidence separately from planning/source observations, and update both architecture and plan when a contract or qualification changes.

Stage 1 is split into S1.1 configuration, S1.2 SDK/HTTP client, S1.3 mock server, S1.4 discovery/schema admission, and S1.5 failure/lifecycle qualification. S1.1/S1.2 source and tests are in [backend/pkg/mcp/](backend/pkg/mcp/), with the exact contract in [backend/docs/mcp.md](backend/docs/mcp.md) and an inactive [example configuration](examples/configs/mcp.json). The SDK is pinned to `v1.9.0` with exact initial protocol `2025-11-25`; actual REA/x64dbg negotiation remains untested. No application environment/Compose/installer setting is activated. S1.3's [harness contract](backend/docs/mcp-mock.md) maps `backend/internal/mcptest/`, its independent manifest, controls and downstream corpus. S1.4's [catalog contract](backend/docs/mcp-catalog.md) maps complete discovery, stable names/fingerprints, schema/DTO limits and current/history state. S1.5's [qualification record](backend/docs/mcp-stage1-qualification.md) maps end-to-end synthetic lifecycle cases, cleanup/late-result boundaries, current validation hashes and the shared acceptance audit. S1.1–S1.5 are complete for the isolated Stage 1 / M01 scope. M02 production configuration, approval and workspace admission is next; agent/provider/REA and real endpoint gates remain open.

The [post-completion Stage 1 audit](backend/docs/mcp-stage1-audit.md) documents reproduced gaps and fixes in wire validation, result version boundaries and initialization identity, plus remaining M02–M05 risks. The [audit validation addendum](backend/docs/mcp-stage1-audit-validation.json) retains the qualified audit snapshot; subsequent source is qualified by the [S2.5 deployment validation manifest](backend/docs/mcp-deployment-validation.json).

S2.1 adds [policy.go](backend/pkg/mcp/policy.go), with its public-entry tests in [policy_test.go](backend/pkg/mcp/policy_test.go) and [approval contract](backend/docs/mcp-policy.md). Immutable operator grants bind exact server/raw-tool/whole-contract fingerprints. `Client.CallApprovedTool` checks the current internal catalog under the operation slot and resolves only its mapped model name before dispatch. Nil/disabled/empty/mismatched policies deny locally. The raw `CallTool` remains a low-level transport seam; role/revocation/workspace/server-side isolation and production consumers are still required. Stage 2 remains incomplete.

S2.2 adds [authorization.go](backend/pkg/mcp/authorization.go), [authorization_test.go](backend/pkg/mcp/authorization_test.go) and the [live policy contract](backend/docs/mcp-authorization.md). `PolicyAuthority` owns copied exact tenant/user/role tuples and contract grants; successful `Replace` atomically advances its revision. `CallAuthorizedTool` checks the live owner and actual outbound raw name at the HTTP attempt boundary, denying wrong identities, stale cached callers and revoked grants without network I/O. Use one shared authority per policy domain. Revocation cannot claim remote cancellation of an already attempted call. Production consumers must use this live entry plus the upcoming workspace/disclosure gates; S2.3 now supplies fixed-owner binding; S2.4 now supplies durable local ownership/recovery; S2.5 now supplies startup/admission wiring; The local/mock Stage 3 qualification is described below.

S2.3 adds [binding.go](backend/pkg/mcp/binding.go) and its tests, plus the authenticated synthetic endpoint [access profile](backend/internal/mcptest/access.go). Read the [binding contract](backend/docs/mcp-binding.md) before changing ownership. Use `BoundWorkspace` operations for owner-facing work; the raw client remains private. One shared registry fences instance/endpoint/tenant-flow claims, the live authority still controls exact role/contract grants, and all catalog pages and wire attempts preserve the caller permit. The synthetic server separately authenticates credentials to a fixed flow owner before all routes; client scope acknowledgements do not attest native identity. Close, disconnect and cleanup counters never release ownership. [S2.3 evidence](backend/docs/mcp-binding-validation.json) retains that historical snapshot; S2.4 extends the current source below.

S2.4 adds [journal.go](backend/pkg/mcp/journal.go), Linux writer locking and [recovery.go](backend/pkg/mcp/recovery.go). Read the [durable recovery contract](backend/docs/mcp-recovery.md) for fresh Create versus existing Open, private local storage limits, pre-attempt intent, preserved received results on completion-write failure, blocked restart and explicit verified resume/release. All restored owners remain reserved, with no automatic network/replay/catalog restoration. Exact current work/cleanup/Evidence proof and a newer generation gate recovery; release leaves persistent resource-generation tombstones. The [S2.4 evidence](backend/docs/mcp-recovery-validation.json) owns the current snapshot. This is Linux host-local/mock qualification; S2.5 now qualifies the open-only host-local startup/configuration lifecycle; M04/M05 real native verification remains open.

S2.5 adds [deployment.go](backend/pkg/mcp/deployment.go), [server bootstrap/provisioning](backend/cmd/pentagi/mcp.go), default-disabled backend settings, installer save/reset controls and the opt-in [Compose overlay](docker-compose-mcp.yml). Read the [deployment contract](backend/docs/mcp-deployment.md) for the complete operator JSON, explicit fresh provisioning versus existing-state startup, Linux storage topology, private mount ownership, trusted caller routing and criterion-by-criterion M02 limits. The inactive [example](examples/mcp/deployment.json) has no grants. Startup admits metadata without credentials/network or agent registration; restored owners stay blocked. [S2.5 evidence](backend/docs/mcp-deployment-validation.json) owns the current source snapshot; earlier records remain historical. The local/mock Stage 3 qualification is described below.

The [Stage 2 audit](backend/docs/mcp-stage2-audit.md) and [audit evidence](backend/docs/mcp-stage2-audit-validation.json) qualify the Stage 2 audit snapshot after seven fixes. Before changing Stage 2, read its exact JSON spelling rules, trusted deployment Close/policy replacement, revocation-compatible cleanup, action/destination-bound recovery, protected data/static roots, startup inventory preflight and journal state invariants. CLI durable-storage tests live in [mcp_linux_test.go](backend/cmd/pentagi/mcp_linux_test.go). Stage 3 is qualified for the local/mock profile below; real native verification and shared/deployed storage gates remain open.

Stage 3 is broken into [S3.1–S3.5](IMPLEMENTATION_PLAN.md#stage-3-smaller-milestones). S3.1 adds [approved inventory](backend/pkg/mcp/inventory.go), [native executor preview registration](backend/pkg/tools/mcp.go), and its [contract](backend/docs/mcp-executor-preview.md). Explicit trusted custom/pentester construction admits only exact current scoped grants; metadata copies and collision checks preserve native tools/barriers. Preview Execute blocks before executor sinks or dispatch. Ordinary real-provider controllers and providers do not receive this option; S3.4 mounts a separate explicit local-mock lane. S3.2 adds the controlled mock path below; disclosure, operator controls and complete scripted report qualification remain later Stage 3 milestones.

The [S3.1 manifest](backend/docs/mcp-executor-preview-validation.json) and [race report](backend/docs/mcp-executor-preview-race.jsonl) qualify the current shared authorization/inventory/executor revision. Earlier records remain historical snapshots.

S3.2 adds [invocation.go](backend/pkg/mcp/invocation.go), [mcp_execution.go](backend/pkg/tools/mcp_execution.go) and terminal handling in [performer.go](backend/pkg/providers/performer.go). Read the [invocation contract](backend/docs/mcp-invocations.md) before changing dispatch, persistence or retry behavior: claim intent, create a sanitized native tool-call row, persist its row ID, dispatch, retain outcome and separately acknowledge the final native log write. Duplicate/pending/restored work never auto-resends. The explicit trusted mock flag accepts only approved loopback synthetic fixture tools; S3.3 controls body disclosure, and S3.4 injects this option only into the explicit local-mock lane. The [S3.2 evidence](backend/docs/mcp-invocations-validation.json) and [race report](backend/docs/mcp-invocations-race.jsonl) qualify this revision. S3.3 supplies sink/disclosure policy below; S3.4 supplies authenticated runtime/operator visibility and cross-store reconciliation.

S3.3 adds the [disclosure contract](backend/docs/mcp-disclosure.md), [`pkg/mcp/disclosure`](backend/pkg/mcp/disclosure/) and guarded performer/provider/observability entry points. Mounted operator-only remains the default; local-mock model metadata and optional results require explicit grants and a marked local double. Whole-chain quarantine blocks derived-data publication through native tools, storage, streams, summaries, Graphiti and logs/traces. Operator callbacks and model envelopes receive independent copies, with producer Evidence/partial/error fields retained as untrusted protocol data. The [S3.3 manifest](backend/docs/mcp-disclosure-validation.json) owns the current snapshot. S3.4 supplies the authenticated local-mock runtime and persistent operator routing below; S3.5 completes the local report profile below.

S3.4 adds [controller/mcp.go](backend/pkg/controller/mcp.go), [providers/mcp_runtime.go](backend/pkg/providers/mcp_runtime.go), [owned state/preparation](backend/pkg/mcp/operator.go), [private result storage](backend/pkg/mcp/results.go), [authenticated REST controls](backend/pkg/server/services/mcp.go), [frontend provider](frontend/src/providers/mcp-provider.tsx) and [flow MCP panel](frontend/src/features/flows/mcp/flow-mcp.tsx). Read the [runtime contract](backend/docs/mcp-runtime.md) before changing request-key identity, integer/byte serialization, result crash ordering, halt or metadata reconciliation. The lane uses the native performer/log worker with a local marked script; it does not enable ordinary real-provider automation. The [S3.4 evidence](backend/docs/mcp-runtime-validation.json) supersedes earlier snapshot hashes for these files. S3.5 completes the local investigation/report below; Stage 4 / M04 is qualified for the controlled Linux host-real/downstream-mock slice: S4.1–S4.6 qualify the pinned host, fixed admission, observations, native Evidence, lifecycle/checkpoint continuity and controlled performer/operator reporting. Stage 5 now includes a controlled real `rea_lab` controller/REA/plugin observation and report path; complete native inventory/identity, production networking and deployed UI/database qualification remain open.

S3.5 adds [mcp_investigation.go](backend/pkg/providers/mcp_investigation.go), the authenticated investigation action in [controller/mcp.go](backend/pkg/controller/mcp.go) and [services/mcp.go](backend/pkg/server/services/mcp.go), and the flow MCP investigation control. Read the [workflow contract/acceptance matrix](backend/docs/mcp-workflow.md) before changing schema consumption, result attribution, report status, action-key identity or cancelled observation retention. The report is a private synthetic-only derivative beside the original untrusted envelope; it is not a normal flow export or verified native Evidence. The [workflow manifest](backend/docs/mcp-workflow-validation.json) owns the current qualification snapshot. Stage 3 is complete for the applicable deterministic Linux/local-mock profile; Stage 4 / M04 is qualified for the controlled Linux host-real/downstream-mock slice: S4.1–S4.6 qualify the pinned host, fixed admission, observations, native Evidence, lifecycle/checkpoint continuity and controlled performer/operator reporting. Stage 5 now includes a controlled real `rea_lab` controller/REA/plugin observation and report path; complete native inventory/identity, production networking and deployed UI/database qualification remain open.

The [Stage 3 audit](backend/docs/mcp-stage3-audit.md) records seven subsequent fixes, with the [audit manifest](backend/docs/mcp-stage3-audit-validation.json) owning their source snapshot. Read it before modifying retry identities, frontend result races, inherited disclosure permissions, producer completeness flags, unbound status, artifact capacity or receipt validation. UI session storage contains only delivery UUIDs; a new observation after uncertainty requires acknowledgement or an explicit replacement decision. Real native/deployment qualification remains separate from the audited deterministic mock path.

## Stage 4 REA baseline and extension route

The [Stage 4 milestones](IMPLEMENTATION_PLAN.md#stage-4-smaller-milestones) divide host qualification, integrated admission, the x64dbg connection owner, semantic tools/Evidence, lifecycle continuity and full mock-downstream qualification. S4.1 is complete for its isolated pinned Linux host baseline. [`backend/internal/reaqual/`](backend/internal/reaqual/) owns source pins, child lifecycle, actual HTTP/catalog/built-in observation probes and explicit blocker reports; it is never an agent tool or normal startup path. The [baseline contract](backend/docs/mcp-rea-baseline.md) gives exact commands, pins, fixtures, original Evidence and validation links.

The production client connects to the pinned real REA process but refuses the incompatible catalog. The standalone listener accepts anonymous and foreign-scope initialization, so it cannot satisfy integrated auth/ownership requirements. Keep application activation disabled pending S4.5/S4.6. The separately selected S4.2 admission, S4.3 port and S4.4 semantic factory qualify their bounded local scopes; preserve original Evidence, untrusted provenance and truthful unavailable retention/native state. Real Windows x64dbg work remains Stage 5; IDA, WinDbg, Hyper-V and scoped bug bounty stages retain their existing order.

## Stage 4 fixed-owner REA admission

The [S4.2 contract](backend/docs/mcp-rea-admission.md) and [validation manifest](backend/docs/mcp-rea-admission-validation.json) own the current source snapshot. [`integrations/rea/`](integrations/rea/) stores the reviewed source overlay, wiring patch and profile-verified apply command; the sibling REA checkout is unchanged. Build a fresh pinned archive before using the opt-in Linux loopback HTTP mode. One private operator file fixes the credential and tenant/user/flow/workspace/instance/generation for the listener lifetime. Request headers cannot rebind it, denied initialize cannot evict it, and tools/resources/plain routes share the gate.

[`integrated_linux.go`](backend/internal/reaqual/integrated_linux.go) tests the actual patched runtime, existing PentAGI bound-client owner verification, rejected callers, actual retained Evidence and approved session replacement. The original standalone build remains an explicit control. Source/schema/native/retention states remain distinct: integrated authentication and ownership pass locally; the actual catalog still refuses its incompatible schemas; native readiness and restart retention remain unqualified. Application activation stays disabled. S4.3 port and S4.4 semantic-factory qualification are recorded below; read the source map in the contract before modifying admission, response identity or lifecycle behavior.

## Stage 4 x64dbg observation extension

The [S4.3 contract/source map](backend/docs/mcp-rea-x64dbg.md) and [validation manifest](backend/docs/mcp-rea-x64dbg-validation.json) describe the current extension seam. [`x64dbg-overlay/`](integrations/rea/x64dbg-overlay/) adds domain/port types, a two-read connection owner, the producer text parser, the readiness/bracketing adapter and shared synthetic peer/fixtures. Select it with `apply.py <fresh-archive> --profile x64dbg-observation`; the default still builds only the S4.2 admission source profile. New source inputs have their own embedded commitment in [`x64dbg-profile.json`](backend/internal/reaqual/testdata/x64dbg-profile.json).

Keep expected PID, credentials and endpoint in trusted composition. Do not expose native names or arbitrary commands. Preserve the raw read replies, unknown completeness/native identity, state-change markers and returned inventory when finalization fails. Closing owns only local connections and retryable cleanup, never the debugger process. S4.4 owns the named semantic schemas, native Evidence mapping and approved workspace-client routing below; the S4.3-only profile registers no public tools or ordinary agent activation.


## Stage 4 named debugger tools and native Evidence

Read the [S4.4 semantic contract/source map](backend/docs/mcp-rea-semantic.md) and [validation manifest](backend/docs/mcp-rea-semantic-validation.json) before changing named debugger schemas, native Evidence links, paging units or local routing. [`semantic-overlay/`](integrations/rea/semantic-overlay/) adds the canonical contracts, DebuggerObservationService and explicit createDebuggerObservationServer factory. The [semantic patch](integrations/rea/semantic-v1.patch) extends the existing shared service-binding and registration owners; the ordinary global/standalone catalog receives no new activation. Select the separately committed source with `apply.py <fresh-archive> --profile debugger-semantic` and build the archive.

The service retains original native Evidence and source records in the existing immutable ledger. Preserve local capture labels separately from unknown native generations, external-service authority, raw producer values, untrusted metadata and the distinction between inventory coverage and relationship coverage. Exact Evidence pages use UTF-16 code-unit offsets and require concatenation through a null next offset. [`semantic_linux.go`](backend/internal/reaqual/semantic_linux.go) qualifies each approved actual schema/model name through the production workspace client; its tagged live test runs under the compiled REA mock boundary. This does not enable the ordinary flow executor or prove live LLM-provider use. S4.5 qualifies lifecycle/checkpoint continuity below; S4.6 full runtime/operator/report qualification remains next; real Windows is Stage 5.


## Stage 4 lifecycle and checkpoint extension

Read the [S4.5 lifecycle contract/source map](backend/docs/mcp-rea-lifecycle.md) and [validation manifest](backend/docs/mcp-rea-lifecycle-validation.json) before changing drain, finalization cancellation, saved scope, original references or cleanup retry. [`lifecycle-overlay/`](integrations/rea/lifecycle-overlay/) adds the explicit DebuggerObservationRuntime, native checkpoint owner and owning regressions. The [lifecycle patch](integrations/rea/lifecycle-v1.patch) extends the service, fixed-admission identity and native resource recovery. Select `apply.py <fresh-archive> --profile debugger-lifecycle`, then build that archive; the sibling checkout and ordinary CLI/flow activation remain separate.

Checkpoint/restore are trusted operator operations, excluded from model schemas. Preserve exact fixed ownership, native bundle authentication, complete original source closure and historical unverified identity. Close must drain before checkpointing, keep published receipts after cancellation/cleanup failure, retain failed owners and skip completed peers on retry. Runtime state returns detached receipts. Resource recovery must name an actually advertised exact reader; concatenate all UTF-16 pages before treating the result as a complete record. S4.6 full PentAGI runtime/operator/report qualification is next; Stage 5 owns the real Windows endpoint.

## Stage 4 controlled workflow continuation

S4.6 is the current controlled integration boundary: the explicit `rea_mock` deployment profile exposes only the three individually approved REA debugger observation/Evidence tools to a bounded local scripted performer. The [workflow contract](backend/docs/mcp-rea-workflow.md) describes admission, typed outcomes, exact Evidence retrieval, private reports and remaining deployment/native gates; its [validation manifest](backend/docs/mcp-rea-workflow-validation.json) owns the current source/test receipt. Follow `backend/pkg/controller/mcp.go` → `backend/pkg/providers/mcp_rea.go` → the existing MCP executor/journal → the pinned lifecycle runtime. The compiled workflow harness is `integrations/rea/workflow/pentagiWorkflow.test.ts`; the Go public controller qualification is `backend/pkg/controller/mcp_live_test.go` behind the `rea` build tag.

Stage 4 is qualified for the Linux host-real/downstream-mock slice. The next work is Stage 5 / M05: establish the real Windows, x64dbg/plugin version, benign fixture and native identity capability manifest. Keep ordinary automation disabled and do not convert mock readiness into real native readiness. Preserve earlier frozen REA apply profiles and qualify any later source/SDK change against the current explicit contracts.

## Stage 4 audit continuation

Read the [Stage 4 audit](backend/docs/mcp-stage4-audit.md) and [current validation snapshot](backend/docs/mcp-stage4-audit-validation.json) before extending this integration. Evidence/source shape and exact JSON comparison live in `backend/pkg/providers/mcp_rea.go`; preparation, readiness and direct invocation share the schema/receive guards in `backend/pkg/mcp/qualification.go`. The descriptor-bound restore fix is the additive `integrations/rea/audit-v1.patch`, applied with `--profile debugger-audit` and verified by `AuditProfile()`. Keep older source profiles frozen and use this audited profile for subsequent work. Stage 5's real Windows/plugin/fixture identity manifest remains next.

## Stage 5 continuation: offline x64dbg qualification

Start with the [S5.1 contract](backend/docs/mcp-x64dbg-baseline.md), [operator guide](integrations/x64dbg/README.md) and [Stage 5 milestones](IMPLEMENTATION_PLAN.md#stage-5-smaller-milestones). Code lives in `backend/internal/x64dbgqual/` and `backend/cmd/x64dbgqual/`; reviewed pins live in `backend/internal/x64dbgqual/testdata/baseline.json`; the user-supplied partial inventory lives in `integrations/x64dbg/lab.pending.json`. Fixture sources and reproducible build instructions live in `integrations/x64dbg/fixture/`.

The CLI performs offline agreement checks only. It never connects, loads a PE, reads credential contents or enables tools. Exit 3 means incomplete inputs; exit 2 means invalid/unavailable/mismatched inputs; exit 0 still leaves native identity unverified and activation disabled. The [validation receipt](backend/docs/mcp-x64dbg-baseline-validation.json) distinguishes real selected plugin/fixture bytes from the synthetic debugger used in positive controls. The VM connection will be supplied later; continue with S5.2 after completing measured inventory and protected topology.

### S5.2 direct downstream metadata checkpoint

The user supplied `http://127.0.0.1:9094/` via direct QEMU TCP forwarding, with no encrypted tunnel. The [preflight record](backend/docs/mcp-x64dbg-endpoint-preflight.md) preserves missing/invalid credential denials and the [authenticated receipt](backend/docs/mcp-x64dbg-authenticated-preflight.json): matching announced downstream identity/protocol, complete 80-tool catalog and both selected empty-argument observation schemas. The private token file is read directly; token contents are not retained in reports. These checks dispatched no native tools and do not activate the application. Continue S5.2 with the actual binary inventory, protected two-hop topology and northbound host REA qualification; the S5.1 offline manifest is not populated with fabricated encryption claims.

### Real downstream observation and LOCKED mapping gap

The [native smoke-test record](backend/docs/mcp-x64dbg-native-smoke.md) preserves an initial guarded status-only result and a separate manual non-running-target diagnostic: status/module/status replies showed PID 6084 unchanged, five module rows and the owned fixture filename with expected image size. Native identity and inventory completeness remain unverified; this was a direct probe, not native REA Evidence or the full application path. The pinned plugin labels a paused run-lock state `LOCKED`, but the current REA parser/adapter requires semantic `paused`; fix and qualify this producer-specific mapping before the real integrated observation workflow. No production readiness policy was changed by the diagnostic.

## Current real x64dbg lab implementation and test handoff

Use [REAL_WORKFLOW_TEST.md](integrations/x64dbg/REAL_WORKFLOW_TEST.md) for the one-command full-path smoke test and actual application configuration. The [remediation/validation record](backend/docs/mcp-x64dbg-real-lab.md) owns current `rea_lab` behavior and source pins. The user explicitly allowed direct QEMU TCP for local lab testing. The module investigation now passes through the production controller/performer/executor, compiled host REA and the real plugin, preserving original parent/source Evidence with unknown inventory coverage and unverified native identity. The qualification database is a double; deployed UI/PostgreSQL/Docker remains an operator check.

Apply `debugger-lab` to a fresh pinned REA archive, rather than editing the sibling checkout or replacing an earlier source profile. The additive patch fixes `LOCKED`/paused normalization and the overlay adds a strict private fixed-owner launcher. `prepare_lab.py` verifies the full source commitment and reviewed fingerprints, creates separate credentials and fresh state, and emits application files. `mcpstate` initializes only fresh private journals. The Linux Docker lab override builds modified application source and uses host networking with loopback UI binding; it does not alter default Compose networking when omitted. Northbound and downstream paths are `/mcp` and `/` respectively.

The backend `REALabProfile`, `LabExecution`, profile-checked real runner and UI labels keep real observations separate from mocks. Existing ownership, approvals, schema/budget guards, no retry, native log sanitization, private report retention and halt remain in force. Continue with actual installed-binary/OS measurements, native generation identity, deployed UI/database acceptance and remaining Stage 5 faults. Do not interpret the lab plaintext exception or a successful fixture observation as native attestation, complete inventory or full Stage 5 completion.

## Web MCP request extension

For the web MCP extension, read [MCP web requests](backend/docs/mcp-web.md): frontend request forms/provider, REST envelopes, planning boundary, executor ownership, Docker path and local GUI test instructions. The separate test UI is at `https://127.0.0.1:18443/flows/90001?tab=mcp`; the regular port-8443 installation remains running.

## Full local-AI MCP assistant implementation track

Use [the A1–A8 milestone plan](backend/docs/mcp-local-assistant-plan.md) for the missing local model/tool-result reasoning loop, persistent conversations, readable answers, web integration, string-search extension and normal Docker adoption. The plan records the current source seams and provides three smaller A1 steps; it distinguishes the existing one-tool planner from the intended complete assistant.

The [A1 connection/protocol checkpoint](backend/docs/mcp-local-model-a1.md) maps `providers/localmodel`, the custom-provider HTTP-client seam and `cmd/localmodelqual`, with the real local-model protocol result. The [A1.3 binding guide](backend/docs/mcp-local-model-binding.md) maps `localmodel/binding.go`, `controller/mcp_model.go`, the REST binding revision, web metadata and isolated real-model browser validation. A1 is complete in that historical scope; further assistant work is sequenced by the URCA transition below.

## Stable URCA MCP server transition

The user confirmed the stable-server architecture in [URCA v0.4](URCA_v0.4_Architecture_and_Workflows.md) and selected REA as an external provider. The Extension & Integration Layer adapts existing MCP services, native software and reusable components to domain-owned contracts. Follow [the URCA implementation and migration plan](URCA_IMPLEMENTATION_PLAN.md) for the current impact/ownership map, reuse-first assessment, phase dependencies and acceptance gates. U0.1 source/responsibility inventory is the first milestone; no new server, provider migration or runtime conformance is implied by this planning record.

The added agentgateway source is the sibling checkout `../agentgateway/`. The [plan audit](URCA_PLAN_AUDIT.md) records its inspected commit, gateway-specific planning gaps and qualification gates. U0–U8 are major stages: create smaller milestones before each stage begins. [U0's milestone breakdown](URCA_U0_MILESTONES.md) records U0.1 inventory, U0.2 contract drafting and U0.3.1 [reuse assessment](URCA_REUSE_ASSESSMENT.md) complete in their stated scopes. U0.3.2 [gateway route/wire measurement](URCA_GATEWAY_COMPATIBILITY.md) is complete with explicit limitations; [its validation](URCA_GATEWAY_COMPATIBILITY_VALIDATION.json) records the built executable, fixture-only evidence and owned cleanup. U0.3.3 [authority/context isolation](URCA_GATEWAY_AUTHORITY.md) is complete for two synthetic signed callers and scoped/no-fallback cache profiles, with [validation](URCA_GATEWAY_AUTHORITY_VALIDATION.json). Warm catalog revocation and gateway session-management limits remain explicit. U0.3.4 [execution/delivery continuity](URCA_GATEWAY_CONTINUITY.md) is complete for the counted fixture, with [validation](URCA_GATEWAY_CONTINUITY_VALIDATION.json), scoped replay/outcome/quarantine evidence and explicit restart/native-stop limitations. U0.3.5 [sinks/limits/consolidation](URCA_GATEWAY_SINKS.md) is complete with [validation](URCA_GATEWAY_SINKS_VALIDATION.json), 91 sink/limit cases, body/token/session exposure measurements and consolidated cleanup. U0.4 [implementation/trust decisions](URCA_IMPLEMENTATION_DECISIONS.md) is complete for selection with [validation](URCA_IMPLEMENTATION_DECISIONS_VALIDATION.json); U0.5 [contract reconciliation](URCA_CONTRACT_BASELINE.md), [traceability](URCA_U0_TRACEABILITY.md) and [U1 plan](URCA_U1_MILESTONES.md) are complete, with [U0 completion validation](URCA_U0_COMPLETION_VALIDATION.json). U1.1 [common vocabulary](URCA_U1_1_VOCABULARY.md) is complete with [validation](URCA_U1_1_VALIDATION.json); U1.2 [context/shared-resource ownership](URCA_U1_2_CONTEXT.md) is complete with [validation](URCA_U1_2_VALIDATION.json); U1.3 [authority/grants/private management](URCA_U1_3_AUTHORITY.md) is complete with [validation](URCA_U1_3_VALIDATION.json); U1.4 [submission/immutable intent](URCA_U1_4_SUBMISSION.md) is complete with [validation](URCA_U1_4_VALIDATION.json); U1 is complete for its [frozen contract baseline](URCA_U1_COMPLETION_VALIDATION.json). U2 is complete for the [independent mock core](URCA_U2_COMPLETION.md), with [validation](URCA_U2_COMPLETION_VALIDATION.json) and an [operator runbook](urca/README.md). U3 is complete for the [private gateway/domain route](URCA_U3_COMPLETION.md), with [validation](URCA_U3_COMPLETION_VALIDATION.json) and a [runbook](integrations/urca/gateway/README.md). U4 is complete for the [external REA local-lab integration](URCA_U4_COMPLETION.md), with [validation](URCA_U4_COMPLETION_VALIDATION.json) and a [runbook](integrations/urca/rea/README.md). U5 host/model integration is next; its smaller milestones must be written before implementation. Real native, host/model and adoption gates remain open. The [artifact specification](URCA_PROBE_ARTIFACT_SPEC.json) selects a pinned headless gateway build and direct Go MCP SDK fixture; [assessment validation](URCA_REUSE_ASSESSMENT_VALIDATION.json) verifies source/builder metadata, not a built executable. U0.4 selects an independent top-level `urca/` Go module, the measured SDK, a single-writer SQLite store and an explicit private authority/gateway profile; the independent mock implementation and runtime qualification are complete at U2 scope. The [inventory](URCA_SOURCE_REUSE_INVENTORY.md) maps 26 asset groups and 127 source identities. The [contract draft](URCA_INITIAL_CONTRACT_DRAFT.md) defines the first semantic slice, two fixture shapes, independent outcomes, authority and probe questions. The documentation milestones do not qualify a runtime implementation; U0.3.2 qualifies only its measured synthetic route profile, with SDK schema/caching metadata/capability limitations, and U0.3.3 qualifies only its measured synthetic authority profile, and U0.3.4 only its measured counted continuity fixture, and U0.3.5 only its selected sinks/limits. U0.3 is complete for isolated feasibility with measured limitations; U0 and U1 are complete in their stated scopes; all eight U2 units are complete for the independent mock core.
