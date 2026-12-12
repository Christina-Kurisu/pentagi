# URCA major-stage plan audit

Recorded: 2026-12-09. Scope: audit the implementation plan against URCA v0.4, the existing PentAGI integration and the newly added local agentgateway source. This is a source/document review; no gateway build, runtime probe, deployment, provider invocation or application change was performed. Findings are planning gaps and qualification obligations, not claims of reproduced upstream vulnerabilities.

## 1. Inputs and source identity

| Input | Observed identity and scope |
| --- | --- |
| URCA architecture | `URCA_v0.4_Architecture_and_Workflows.md`, SHA-256 `4681f2379617e45887da803a0f2c0c4b28c2dd61d0523a5ee8324fa3c179f8d7`; confirmed stable-server architecture, external REA and reuse-first integration |
| PentAGI | Current HEAD `e8e7444c05c550fabdf44345ece2b612c4662c47`; existing local changes and historical lab evidence remain separate from the commit identity |
| agentgateway | Sibling checkout `../agentgateway`, HEAD `51882729b20d7b99d4197551457bce75c2ba89dc`; `git status --short` was empty during inspection |
| REA | Sibling checkout `../rea`, HEAD `e77c419922491173d9566151d8a949d2f3a12a97`; `git status --short` was empty; local qualification overlays and runtime evidence are separate assets |
| Revised plan | [URCA implementation plan](URCA_IMPLEMENTATION_PLAN.md); major stages U0–U8 with a mandatory smaller-milestone process |
| Next stage breakdown | [U0 milestones](URCA_U0_MILESTONES.md); planned work, not a completion report |

The sibling layout is a local workspace arrangement. Adding the checkout does not add a gateway service, dependency or image to PentAGI automatically. Repository links below assume this layout; deployable artifacts must eventually record their own source and dependency identities.

The [audit manifest](URCA_PLAN_AUDIT_MANIFEST.json) records inspected source/document hashes, repository identities, the planning-only validation scope and outstanding runtime gates.

## 2. Source observations that change the plan

| Observation | Local source evidence | Planning implication |
| --- | --- | --- |
| Gateway is reusable standalone infrastructure | [README](../agentgateway/README.md), [local configuration architecture](../agentgateway/architecture/configuration.md), [Cargo workspace](../agentgateway/Cargo.toml) | Prefer configuration of the gateway; do not build its transport/auth/routing features again inside URCA |
| Local route configuration can reload | [configuration architecture](../agentgateway/architecture/configuration.md) | Route/auth/cache changes require explicit qualification and invalidation behavior |
| Gateway distinguishes stateful modes, namespace modes, failure modes and server overrides | [local backend configuration types](../agentgateway/crates/agentgateway/src/types/local.rs), [router](../agentgateway/crates/agentgateway/src/mcp/router.rs), [handler](../agentgateway/crates/agentgateway/src/mcp/handler.rs) | Select and test a precise single-URCA route profile; do not assume unchanged tool/server/session identity |
| MCP version negotiation and catalog caching have their own semantics | [MCP architecture](../agentgateway/crates/agentgateway/src/mcp/README.md), [list cache](../agentgateway/crates/agentgateway/src/mcp/listcache.rs) | Test actual client/gateway/server compatibility and caller/context cache scope before finalizing contracts |
| Native auth examples demonstrate filtering and backend credential forwarding options | [MCP authorization example](../agentgateway/examples/mcp-authorization/README.md), [example configuration](../agentgateway/examples/mcp-authorization/config.yaml), [authentication implementation](../agentgateway/crates/agentgateway/src/mcp/auth.rs) | Define originating authority, gateway-to-domain trust and downstream credentials independently; example JWTs, permissive CORS and token passthrough are not deployment decisions |
| Configurable route retry can affect MCP transport requests | [MCP tests](../agentgateway/crates/agentgateway/src/mcp/mcp_tests.rs), `retry_policy_retries_mcp_transport_failure` and `mcp_transport_failure_without_retry_is_jsonrpc_error` | The discovery retry test establishes a configurable mechanism, not safe research tool replay; qualify actual dispatch counts for lost responses |
| MCP arguments/results can be available to configured logging expressions | [MCP context and capture](../agentgateway/crates/agentgateway/src/mcp/mod.rs), [handler](../agentgateway/crates/agentgateway/src/mcp/handler.rs), logging-expression tests in [MCP tests](../agentgateway/crates/agentgateway/src/mcp/mcp_tests.rs) | Include gateway telemetry/admin access in native-data handling gates; do not infer that bodies are logged by default or never logged |
| Build and runtime source are not interchangeable with an arbitrary release image | [Rust toolchain](../agentgateway/rust-toolchain.toml), [Dockerfile](../agentgateway/Dockerfile), [Cargo workspace](../agentgateway/Cargo.toml) and lockfile | Source requests Rust 1.100.0 and has patched Git dependencies; record the chosen build/image/configuration, and qualify that exact artifact |

The source contains upstream tests for session isolation, authorization, prefix handling, list caching, retries and logging. They are useful reuse/qualification inputs. They were inspected selectively and were not executed as part of this audit.

## 3. Findings and plan corrections

Priority indicates the impact if the gap survives implementation: P0 affects authority, effects or research truth; P1 affects architectural stability, isolation or delivery; P2 affects execution clarity. "Corrected" below means addressed in planning, with runtime proof still pending where applicable.

| ID | Priority | Gap in the earlier plan | Correction and future acceptance |
| --- | --- | --- | --- |
| PA01 | P1 | Gateway was abstractly selected; its actual checkout/build/configuration was absent from the baseline | Record the sibling checkout and pin artifact/config identities. U0.3 assesses the available source; U3 qualifies the chosen deployment. A clean Git commit is not a runtime qualification. |
| PA02 | P1 | Concrete gateway compatibility first appeared in U3, after server contracts and implementation choices | Add an isolated client → gateway → fixture probe to U0.3, before U0.4 technology decisions and U1 final contracts. This does not replace U3's actual domain-server acceptance. |
| PA03 | P0 | Trust propagation was named without a concrete test obligation for forwarded identity | U0.2 specifies issuer/audience/principal/project/effect authority, trusted-hop validation and treatment of caller-controlled headers. U2/U3 reject forged context, cross-project operations and unsafe alternate access paths. |
| PA04 | P0 | No-replay relied mainly on host/domain behavior without an explicit gateway retry gate | Specify replay/failover behavior for every hop. Tests lose a reply after a counted fixture execution and verify no second dispatch. A transport retry hint must not become permission to replay an uncertain effect. |
| PA05 | P1 | Stable canonical names and evidence references were assumed through gateway mediation | U0.3/U3 compare protocol/server identity, tool names, schemas, resource URIs and paging on both sides. Start from a dedicated single-URCA route; explicitly qualify later naming/federation changes. |
| PA06 | P0 | Shared transport session/cache behavior was not carried into cross-project isolation gates | U0.2/U3 distinguish transport sessions from research/native bindings and test two principals, projects, sessions, policy revisions, expiry, reconnect and reload. Scoped cached discovery never substitutes for execution authority. |
| PA07 | P1 | Gateway body capture/logging was outside the existing host disclosure discussion | Qualify selected logs, traces, custom expressions and admin surfaces with fixture secrets/native markers. Preserve permitted correlation metadata without forwarding private bodies into unrelated sinks. No default-leak claim is made. |
| PA08 | P0 | Exact data and truthful outcomes were not explicitly tested through the complete proxy route | Validate literal 64-bit values, original evidence, schema constraints, partial coverage and failure mapping through both hops. Preserve domain operation status when gateway delivery fails; protocol errors alone cannot establish no execution. |
| PA09 | P1 | Timeout, payload, progress/cancellation and persistence budgets were listed but not composed end to end | Record boundary-specific budgets/deadline order and test expiry before dispatch, after execution and during evidence retention/delivery. Cancellation remains distinct from verified native stop. |
| PA10 | P1 | Architectural extension proof arrived only at U6, after one provider and host integration could harden the core | U1 designs two independent fixture realizations and U2 proves substitution without changing the core contract. U6 expands native/internal and shared-resource qualification rather than supplying the first proof. |
| PA11 | P1 | Gateway aggregation could accidentally be treated as the canonical domain interface | Make the initial canonical endpoint route only to URCA. A raw REA/native endpoint is not silently federated into it. Any explicit specialized route retains domain/environment authority and effect obligations. |
| PA12 | P1 | Current PentAGI profile/version/URL fingerprints could be relaxed to make the new route connect | Preserve the prior qualified profile and journal. Define distinct URCA compatibility, gateway approval and context mappings; no wildcard approval or state reset as migration. |
| PA13 | P1 | Major stages were broad, while only U0 had a small-milestone outline | Require a stage-specific milestone breakdown before every U-stage starts, with dependencies, source/contracts, reuse, deliverable, validation, failure behavior and exit evidence. U0's breakdown is now supplied. |
| PA14 | P2 | Source inspection, probes, stage readiness and completion could be conflated | Keep audited/planned/implemented/tested/qualified statuses separate. U0–U8 remain incomplete. Each runtime gate needs explicit evidence and each succeeding stage needs its own breakdown. |

## 4. Required qualification register

| Gate | Earliest evidence | Revalidation points |
| --- | --- | --- |
| Q01 Build, protocol and configuration identity | U0.3 fixture probe and reuse inventory | U3 actual gateway/domain route; U7 packaged deployment; relevant upgrades |
| Q02 Verified originating authority and scoped domain admission | U0.2 design; U2 direct-domain denial tests | U3 gateway path; U5 agent delegation; U7 credential/config changes |
| Q03 Canonical tool/schema/server/resource identity | U0.3 observations and U1 contract | U3 route; U4 adapter; catalog/provider/config changes |
| Q04 No ambiguous replay across retries/failover | U0.3 counted fixture failures; U1 policy | U2 operation continuity; U3 route; U4 real provider; U5 reconnect/turn lifecycle |
| Q05 Transport/research/native session separation | U0.2 model and U0.3 fixture | U2 persistence; U3 expiry/reload; U4 native ownership; U5 refresh |
| Q06 Catalog/cache/access isolation | U0.3 two-caller fixture | U2 domain catalogs; U3 policies; U5 changed project/role; configuration changes |
| Q07 Exact data, evidence provenance and independent outcomes | U1 contract examples; U2 tests | U3 serialization/errors; U4 normalization; U5 model context limits |
| Q08 Telemetry, credentials, budgets and cancellation | U0.2 requirements/U0.3 configuration | U2–U5 own boundaries; U7 final deployment and operational changes |
| Q09 Reuse and provider independence | U0.3 assets and U1 two-realization design | U2 substitution; U4 external REA; U6 native/internal extension |
| Q10 Migration and ordinary Docker regression | U0.1 preserved baseline | U5 host adaptation; U7 upgrade, rollback and journal retention |

## 5. Audit outcome

The major-stage direction is retained. The plan now explicitly reuses the added gateway, probes its compatibility before final design choices, includes its behaviors in authority/data/operation gates, and tests provider independence earlier. The Extension & Integration Layer remains the place for external architectural differences; gateway behavior does not become the authority for research semantics.

No major stage was completed by this audit. No production source, sibling checkout, configuration, credential, journal or running service was modified. The next executable milestone is U0.1 under the new U0 breakdown; U0.3's build/probe and U1–U8 implementation remain pending. This audit does not require another confirmation of the architecture or external REA decision.
