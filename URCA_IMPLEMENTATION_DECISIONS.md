# URCA U0.4: implementation and trust decisions

Status: complete for implementation selection on 2026-12-10. This document selects the first bounded server implementation from [the provisional contracts](URCA_INITIAL_CONTRACT_DRAFT.md), [reuse assessment](URCA_REUSE_ASSESSMENT.md) and [measured gateway record](URCA_GATEWAY_COMPATIBILITY.md). [The decision validation](URCA_IMPLEMENTATION_DECISIONS_VALIDATION.json) identifies source/evidence inputs, choices, alternatives, ownership and remaining gates. No server, database, issuer, network or deployment is created by this milestone. U0 remains in progress; U0.5 contract reconciliation and the U1 milestone breakdown is next.

These are selected engineering choices for the initial implementation. They do not turn this repository layout, Go, SQLite, a local issuer or a particular container arrangement into requirements of the architecture. Runtime qualification remains with the owning later stages.

## D01 — independent module and dependency direction

Select a new top-level `urca/` directory in this repository as an independently buildable Go module, `module urca`, with its own `go.mod`, tests, migrations and packaging. Create it in U2 after U1 freezes the contracts. Do not place production code in the frozen `integrations/urca/` probe modules or the PentAGI `backend/` module. The initial local module path does not promise a public Go package API; a future repository split must preserve the wire and persisted identities explicitly.

| Planned location | Responsibility and dependencies |
| --- | --- |
| `urca/contracts/v0/` | Versioned JSON schemas, literal conformance examples and semantic manifests; consumed without importing PentAGI |
| `urca/cmd/urcad/` | Domain process composition and startup; selects concrete adapters |
| `urca/cmd/urcactl/` | Trusted operator provisioning, grant management and token issuance client |
| `urca/internal/domain/` | Context, capabilities, evidence, outcomes and invariants; standard library only |
| `urca/internal/application/` | Admission, operation lifecycle, provider coordination and retained reads; depends on domain and ports |
| `urca/internal/ports/` | Domain-owned store, provider, clock, identity/policy and resource coordination interfaces |
| `urca/internal/adapters/mcp/` | SDK protocol adaptation and bounded lossless wire validation |
| `urca/internal/adapters/sqlite/` | SQL transactions, migrations and record/representation persistence |
| `urca/internal/adapters/providers/` | Independently shaped fixtures first, external REA later; implement domain-owned provider contracts |
| `urca/internal/platform/` | Configuration, verified-token adapter, management socket and process lifecycle |

The domain and application do not import MCP SDK types, SQL rows, `pentagi/*` packages or `../rea` source. Composition constructs implementations and supplies ports. Adapters map external shapes into domain types; the domain never switches on REA payload fields. This avoids importing the existing host's flow/workspace, approval, database and journal ownership. A separate repository is a viable later packaging choice; embedding the server in PentAGI or REA is rejected for the first implementation because it would obscure independent ownership and acceptance.

## D02 — Go and the measured SDK, with an exact-data boundary

Select Go 1.26.5 and `github.com/modelcontextprotocol/go-sdk v1.9.0` for the first server and external MCP transport adapter. Select `github.com/golang-jwt/jwt/v5 v5.3.1` for the authority adapter. Retain exact module checksums when U2 creates the module. These are the locally pinned and exercised versions, not claims about the newest or universally safe versions. Packaging must record the actual dependency/native bill of materials and applicable notices.

The SDK supplies MCP sessions, framing and registration. Explicitly negotiate `2025-11-25`; SDK defaults must not advance it. Preserve raw schemas and raw bounded provider JSON where numeric integrity matters. Use typed decimal strings for canonical large counts/identifiers and tagged hexadecimal locations; reject floating-point coercion, duplicate control fields, trailing values, malformed Unicode and unknown control properties at the domain boundary. Closed validation remains necessary even if an SDK input schema accepts a request. Exact encoding and vectors are U1 deliverables.

U0.3.2 reproduced large-integer rounding in SDK-decoded schema maps on the direct path. Do not treat those maps as authoritative numeric constraints. Register schema bytes as `json.RawMessage`, keep a raw schema commitment and qualify host catalog decoding independently. Adapt the bounded raw-body/`UseNumber` patterns from [the existing host schema boundary](backend/pkg/mcp/schema.go) where suitable, without importing the host or rebuilding the entire MCP stack. Any required SDK workaround belongs in the narrow transport adapter with direct/proxied conformance tests.

Strict downstream parsing cannot recover duplicate keys, malformed values or numeric information that an upstream hop has already discarded. U3 must test original-client JSON admission before gateway reserialization as well as domain validation. Unsupported ambiguous input must be refused at the owning ingress boundary rather than described as rejected by a validator that never saw it.

TypeScript would simplify reuse of REA leaf helpers but lacks the measured server/client route proof and would require deliberate lossless numeric handling. Rust would share a language with the gateway but provides no domain reuse advantage merely from that fact. Neither is selected. A SDK fork, a second MCP implementation and cross-language FFI for small helpers are unnecessary for the first slice.

## D03 — reuse allocation

| Existing asset | Selected treatment |
| --- | --- |
| Pinned agentgateway process | Reuse through configuration; no domain code or unexplained gateway fork |
| Go SDK and JWT library | Reuse their public APIs behind adapters; retain actual mixed/applicable license notices |
| PentAGI MCP client/schema/lifecycle tests | Reuse scenarios and suitably small boundary patterns after isolating dependencies; keep the host package and historical approval/journal semantics in PentAGI |
| REA service and its qualified overlays | External provider in U4; retain its native state, credentials, evidence namespaces and ownership |
| REA result/budget/effect/digest helpers | Semantic references and test-vector candidates; do not copy TypeScript into the Go core or adopt its digest as canonical identity |
| REA EvidenceLedger/ProcessOwnership | Keep inside REA; their broad coupling and in-memory/native ownership do not satisfy a durable domain store |
| U0.3 fixtures, exact bytes and fault cases | Preserve as frozen evidence; reuse their cases as independently expected conformance inputs, not as a production server template |

New code is justified for domain-owned records, current authority/resource admission, durable intent/attempt state and provider translation. It is not justified for replacing existing gateway routing, SDK transport, a working REA service or the ordinary PentAGI Assistant.

## D04 — SQLite and domain-owned references

Select a private SQLite database on a local persistent volume for the first single-writer server. Use `database/sql` with the existing repository pin `github.com/mattn/go-sqlite3 v1.14.24` as the initial driver selection. That version is present in [backend dependency declarations](backend/go.mod) and checksums; the inspected backend uses SQLite in tests. It has not been built or qualified as this server's durable store. Driver source/license/native SQLite review and a pinned CGO build are mandatory U2/U7 gates; the U0.3 CGO-disabled fixture binary is not its production build recipe.

The domain owns installation, project, target, execution context, research session, binding, current grants, resource coordination, operation, attempt, evidence and representation records. Use opaque random domain IDs and explicit revision strings; never derive authority from a PentAGI row ID, provider handle, PID, digest or MCP session. Keep host/provider IDs only as scoped correlation or provenance. A schema version is independent of the MCP protocol and capability contract versions.

Historical operation/evidence reads require current project/record access and the stored record's scope, not a live debugger or the current native binding revision. A fresh grant can permit an old record while a revoked caller is denied; retrieval cannot silently replace the record with a new observation.

Use one process holding an exclusive state-directory lock, one serialized writer connection, foreign keys, WAL and `synchronous=FULL`; verify effective settings and disk-error behavior rather than assuming a successful SQL call proves durability. Fail startup if the lock, schema, integrity or required persistence is unavailable. State and files are private to the service UID. Network filesystems, multiple writers/replicas and unqualified backup methods are unsupported. Backup/restore must include a consistent database snapshot; copying only a live main file is not the selected procedure.

Retain bounded representation bytes as immutable BLOBs in the same database transaction as their evidence metadata and provenance, avoiding a file/database commit gap in the first slice. A representation digest identifies its exact declared bytes; it is not an evidence ID or native attestation. Provider wire capture, decoded text and normalized JSON remain separately labeled representations. External provider references keep source identity, ownership, availability and missing-source facts; they cannot be reported as locally retained or materialized from a model-supplied URL. A known observation whose retention fails keeps truthful execution/effect outcomes without a fictional evidence reference or reobservation.

SQLite keeps this bounded service independent of PentAGI's PostgreSQL and of REA's in-memory ledger. PostgreSQL with a separate database/role is the alternative when multi-process scale or deployment requirements justify it; adding that port implementation requires concurrency/recovery qualification. JSONL plus loose files is rejected as the authoritative production store because the fixture supplied no transactional restart recovery. U2 must prove actual persistence and failure behavior before the SQLite choice is called qualified.

## D05 — intent, dispatch fencing and recovery

The store enforces uniqueness of `(origin issuer, origin subject, project_ref, client_operation_key)`. Persist immutable admitted intent, resolved context, selected realization, grant/policy revisions, applicable bounds and an attempt identity before provider work. The intent codec has its own version and SHA-256 commitment; it covers capability contract, semantic arguments/context and requested bounds, excludes delivery-wait preferences and secrets, and is frozen with independent vectors in U1. Changing the codec must not make old keys submit fresh work.

Serialize current grant/context/effect/resource checks with the transition to a durable dispatch fence. Commit the fence before external I/O. It means that dispatch may have happened, not that a provider effect is known. Revocation is effective at the domain admission transaction; revocation after that point cannot atomically recall a remote request. Record that limitation and recheck current access before delivering results.

On restart, known terminal outcomes and immutable evidence remain queryable without provider work. Accepted attempts with no dispatch fence become interrupted/not-started; they are not automatically resumed. Fenced nonterminal attempts become unknown and quarantine the associated canonical resource/binding until trusted reconciliation. No retry, fresh key, reconnect, new binding alias or alternate provider can evade that durable quarantine. Maintain resource coordination using provisioned shared-resource identity, not merely a per-flow or per-binding map. Unknown correspondence to a shared native resource cannot support an exclusivity claim.

An identical key returns the stored operation under current read authority; a changed intent conflicts. A lost client reply does not change known execution. The domain owns durable operation/outcome truth, while the host owns its delivery observations. Cancellation before the fence can prove no dispatch; afterward it records a request and any actual completion evidence. Native stop is separately verified, never inferred from HTTP cancellation or server shutdown. Reconciliation is an operator action with provenance, not a generic “clear error” that silently reruns work. U1 specifies it and U2/U4 qualify its safe supported forms.

## D06 — originating authority and private credentials

Select an operator-controlled local RS256 issuer for the first bounded profile. Assign one installation-specific issuer `urn:urca:authority:<installation_ref>` and audience `urn:urca:research-domain:<installation_ref>`. Trust explicitly provisioned public keys identified by `kid`; do not follow token-supplied key URLs. Tokens have one intended audience, explicit issuer/subject, issue/not-before/expiry times, an identifier, grant/context references and narrowed project/target/session/resource/effect scope. Maximum lifetime is five minutes with zero expiry leeway in the initial profile; clock failure or invalid authority fails closed.

`urcactl token issue` is a trusted operator command using a separately protected signing key and the provisioned grant. The signing key is not mounted into gateway, domain, browser or model containers. The domain stores current grants and trusted public keys, intersects those grants with token scope on every catalog/read/submission and again before queued dispatch, and denies stale/revoked authority. The gateway validates the same issuer/audience/signature and preserves the original token; it does not replace the principal with one shared backend service identity. Subject/project headers and request bodies never establish identity.

Token subject is the verified domain principal registered by the operator, not an unverified PentAGI `user_id` assertion. A host later maps an authenticated user/conversation to pre-authorized domain references. The first U2 client uses operator-issued short-lived tokens; unattended PentAGI issuance/delegation needs the U5 issuer/broker integration and its own attenuation tests. It is not implemented by giving PentAGI unrestricted issuer keys. Multi-hop delegation, public OIDC enrollment, token exchange and arbitrary distributed revocation are unsupported until separately specified and qualified.

Downstream provider credentials belong only to the matching adapter's provisioned endpoint and resource scope. Do not forward the originating token as a provider secret or accept provider URLs, filesystem paths, key paths or native handles in agent arguments. An external REA adapter uses a separate credential and the canonical authorization decision; successful provider authentication never widens originating authority. Key rotation/revocation must change the live allowlist/current grant and be tested with sessions and queued work in U2/U3; short token lifetime is not a substitute for those checks.

## D07 — management and catalog exposure

Select a Linux-only private Unix-domain management socket under the service's 0700 runtime directory, with socket mode 0600. Only the dedicated operator/service UID is trusted to use it. `urcactl` uses bounded local HTTP over that socket for provisioning, grant changes, status and reconciliation; the server serializes writes through its application/store ports. No browser, model or agent tool receives the socket, signing key or management API. Local processes with that UID are inside this trust boundary; this is not privilege separation among same-UID processes.

Management can register projects, targets, sessions, qualified provider bindings, shared-resource identities and grants. It cannot attest a target merely by naming it. Use explicit revisions and audit who changed them. Raw provider/native endpoints stay outside the canonical gateway catalog. The catalog contains only the qualified canonical capabilities applicable to current authority; discovery is still not execution approval. Fixed bindings and a static compiled adapter registry replace a plugin loader for the first slice.

Expose scoped operation lookup and cancellation through separate canonical `operation_get` and `operation_cancel` MCP aliases, in addition to the three draft aliases `runtime_status_observe`, `runtime_modules_observe` and `evidence_read`. Their semantic IDs and effects are reconciled in U0.5/U1. Operation control is not native execution control. Grant provisioning, provider registration and quarantine reconciliation remain management-only.

## D08 — single-host placement and direct access

Select a single-host, explicitly private container deployment as the first qualified target. The domain owns a network namespace; gateway shares it. Bind the domain MCP listener to namespace loopback only. The gateway's canonical listener is the only service-facing MCP port on a private application network reachable by authorized host clients. Publish no domain/admin/provider port to the host or LAN. Provider egress is allowlisted by provisioned endpoint; the shared-namespace gateway is part of the trusted service boundary, not a separate untrusted tenant.

Use private plaintext HTTP only inside that declared single-host boundary for the initial lab profile. The measured loopback fixtures do not qualify this actual application network. Remote, multi-host or public access is unsupported until TLS/mTLS, network reachability, certificate and client policies are selected and tested in U3/U7. Do not describe a private address or a bearer token alone as transport confidentiality.

A standalone `direct-test` profile binds loopback in an owned test namespace and applies the same signature/current-scope/domain admission as the deployed route. It never disables auth or borrows active lab credentials. External clients cannot reach the deployed domain listener directly; trusted namespace/operator processes that can do so still need valid current authority and receive the same domain checks. A claimed gateway header is not an alternate authentication mode. Neither profile authorizes resetting an existing host flow or provider lab.

## D09 — exact gateway profile and the body-bound gate

Select the U0.3 gateway binary at source `51882729b20d7b99d4197551457bce75c2ba89dc`, SHA-256 `b11210c085a4e7a64b7231081d32152ee320c0f1286d3b54fa36c777c2ec9e32`, for the first U3 qualification. A packaged replacement needs its own identity and revalidation. Use one canonical target, stateful mode, conditional prefixing, fail-closed initialization, no fallback `listCache`, domain private zero-TTL hints, strict original-token passthrough and zero automatic retries. The domain's SDK session user identity includes verified origin/scope/grant context; session possession never supplies authority.

Catalog hints and session TTL are transport settings. Warm caches cannot preserve revoked catalog disclosure; the selected no-fallback/private-zero-TTL path still needs actual-server tests. Expiry, reconnect and DELETE must not delete research records, release native resources or reconstruct results by reexecution. Configuration reload is not assumed to atomically revoke existing work or caches. Unsupported upstream callbacks/sampling/roots and event invalidation stay disabled until qualified.

Use a 15-second outer client bound, 10-second gateway request/backend/response-idle settings and a maximum five-second initial operation/provider budget. These are selected candidate settings from the measured profiles, not composed hard deadlines. The domain retains inspectable outcomes after transport loss and bounds detached work by the original operation budget. Automatic fallback/retry is disabled at every adapter/host hop unless an owning operation contract explicitly allows it; an MCP reconnect may restore transport but must not replay a research submission.

Enforce the 16 KiB original request bound before gateway MCP reserialization and repeat domain semantic/body checks. The existing gateway has fail-closed request buffering and frontend buffer-limit facilities in [its buffering implementation](../agentgateway/crates/agentgateway/src/http/buffer.rs) and [schema](../agentgateway/schema/config.json). U3 must qualify their placement on this MCP path with padded, chunked, duplicate-key and malformed requests, including where original JSON rejection occurs; source availability does not prove enforcement. If the required admission tests fail, this deployment profile is blocked until an existing ingress facility or narrowly justified upstream fix is qualified. Do not build an additional bespoke gateway or silently raise/remove the bound to close the gate.

## D10 — contract identity and compatibility

Select `urca-research-domain` as server identity and `0.1.0` as the first contract release target after U1, retaining `0.1-draft` only as historical input. Freeze per-capability semantic ID, contract version, alias and raw schema commitment. MCP protocol, server implementation version, intent codec, schema/storage version, gateway profile and provider/adapter qualification are separate identities.

Within a qualified version, replacement must preserve operation meaning, effects, exact facts, outcome axes and supported context. Breaking pre-1.0 contracts receive a new minor contract version and explicit profile/approval; no alias keeps the same qualified identity while silently changing semantics. An optional field is not presumed compatible with a closed schema or existing host approval. Retain old record/codec interpretation or provide a deliberate migration; do not rerun observations to upgrade evidence. U1 defines the compatibility rules and vectors, and U0.5 maps the provisional examples to them.

The initial catalog excludes provider-specific debugging commands, arbitrary execution, target start/stop, dynamic code loading and automatic provider/native session migration. Qualified specialized capabilities can be added under explicit semantic/effect/version contracts later. Keeping unsupported behavior explicit is preferable to returning a convenient substitute for the requested capability.

## D11 — budgets, retention and information sinks

Select bounded initial acceptance targets: 16 KiB control JSON and inline facts, 8 KiB default/16 KiB maximum decoded evidence pages, 64 KiB complete MCP event/reply, one MiB per retained representation, 64 MiB total retained representation bytes and 64 admitted intent records per initial state store. This small state-store capacity is deliberate for the first server slice and persists across restart. No automatic pruning of idempotency records or key tombstones is allowed to reopen old intent keys; capacity exhaustion refuses new submissions while preserving authorized lookup/cancellation/read access. U1/U2 must specify response duplication/base64 overhead, metadata and logical quota accounting; these targets are not all measured limits.

Use a bounded scheduler with one active dispatch per canonical resource and no unbounded background queues. Current access, context/effects, queue/operation expiry and quarantine are checked before dispatch. SQL/WAL growth, filesystem free-space admission, overload and shutdown are separate runtime/storage gates; a 64 MiB logical BLOB quota is not a hard database-file or process-memory bound. No model token/context-size guarantee follows from a byte limit.

Default gateway access logging, request-log database, OTLP logs/traces and admin/stats/readiness listeners are off for the first data-bearing profile. Domain operational errors use sanitized codes and bounded non-body metadata; private domain audit records retain necessary authority/operation provenance under their own access/quota policy. Secrets, raw sessions, tool arguments/results and native bodies are not operational log fields. Enable metrics/correlation only through an explicit field allowlist whose actual outputs pass U3 marker/session/credential tests. U0.3.5 showed that even metadata-only telemetry included raw sessions; it also showed that the MCP SQLite log was empty, not that database content was redacted.

Retained evidence, operator display, local-model delivery, memory, traces and unrelated conversations are distinct sinks. The first standalone client is an authorized operator sink. Model-visible delivery remains disabled until U5 binds the approved user/conversation/model destination and bounds the exact projection. Target-derived text never changes tool authority, provider selection or sink policy. Existing PentAGI disclosure restrictions remain in force.

## D12 — bounded first slice, qualification and migration

Implement status observation, module observation, retained evidence read, scoped operation lookup and requested cancellation over two independently shaped mock realizations in U2. Bindings are provisioned and pinned; fixtures prove the extension seam before the external REA adapter. The domain validates each realization's actual effects and prerequisites. A local lock does not prove exclusive native ownership; external operator changes and unverifiable identity remain explicit.

Provider adapters own translation and provider transport; the actual provider/resource owner owns native sessions, processes and cleanup authority. Stopping URCA or losing a lease never grants permission to terminate an operator-owned debugger. Persist cleanup obligations/outcomes and expose uncertainty to authorized management. Failed cleanup or unresolved native work must not release quarantine merely to make another operation available. U4 qualifies actual REA identity, provenance, side effects, resource mapping, cancellation and allowed cleanup.

Keep the earlier PentAGI REA profile, approval fingerprints, model settings, invocation/result journals and ordinary Docker Assistant intact. U5 introduces a separate URCA profile and explicit host turn/tool/operation/attempt/evidence correlation. No wildcard approval, automatic journal migration or URL-only cutover is selected. The backend/frontend remain consumers of the wire contract, not owners of the domain store. Historical REA evidence digests keep their producer namespace.

## Remaining gates and milestone exit

| Gate | Required owning work before support is claimed |
| --- | --- |
| SDK/raw schema precision, strict JSON and exact evidence | U1 literal schemas/codec/conformance; U2 SDK adapter; U3 both-hop preservation |
| Current authority, scope, key rotation and queued dispatch | U1 token/management contracts; U2 direct admission; U3 gateway/session/cache tests; U5 host delegation |
| SQLite driver/native build, transaction failures and crash recovery | U2 pinned driver review/build, migrations, process-kill/restart/concurrent duplicate tests; U7 backup/restore and packaging |
| Shared-resource fencing, uncertainty, cancellation and cleanup | U1 state machine; U2 mock substitution/recovery; U4 actual provider ownership and reconciliation |
| Original-body gate and remaining budget/stream/retention bounds | U1 supported limits; U2 domain enforcement; U3 gateway buffering/ingress/overload tests |
| Telemetry, admin reachability and private network trust | U3 actual deployment and marker tests; U7 operational/config/key changes |
| Model destinations, existing approvals and historical journals | U5 host integration; U7 adoption/rollback with ordinary Docker regression |

These are explicit implementation/qualification obligations. No unresolved user preference blocks the selected first slice, and none of the gates is labeled implemented or passed by this decision record. U0.5 must reconcile the provisional contracts, map I01–I26/PA01–PA14/Q01–Q10 and publish the U1 milestone breakdown. U0 cannot close before that work. Later stages must receive their own smaller milestones before implementation begins.

Run `python3 integrations/urca/decisions/validate.py` to verify this record's decision inventory, source/evidence hashes, gateway-gap ownership, document links and protected application snapshot. [The gateway evidence verifier](integrations/urca/sinks/verify.py) separately checks the prior runtime artifacts. These are document/source checks; application tests and new runtime probes are not applicable to this milestone's changes.
