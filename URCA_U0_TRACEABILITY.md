# URCA U0-to-U1 traceability

Status: all 26 architectural invariants, 14 planning-audit findings and ten qualification gates have concrete U1 contract owners and later runtime acceptance. Assignment closes the U0 planning obligation; it does not close their implementation or qualification gates. [The reconciled baseline](URCA_CONTRACT_BASELINE.json) is the structured source, and [the U1 plan](URCA_U1_MILESTONES.md) defines each unit.

The immutable [architecture](URCA_v0.4_Architecture_and_Workflows.md), [plan audit](URCA_PLAN_AUDIT.md) and [original examples](URCA_INITIAL_CONTRACT_EXAMPLES.json) retain their original evidence scope. The acceptance hooks below are requirements for future evidence, not claims that the runtime behavior passed.

## Architectural invariants

| Obligation | U1 owners | Runtime owners | Required acceptance |
| --- | --- | --- | --- |
| I01 Domain authority | U1.6, U1.7, U1.10 | U2, U4 | Both fixture shapes preserve the same status/module meaning and all explicit unknowns. |
| I02 Responsibility separation | U1.2, U1.3, U1.9 | U2, U3, U5 | Host investigation, gateway endpoint routing and domain realization selection remain distinct authorities. |
| I03 Contract-governed integration | U1.6, U1.7, U1.10 | U2, U4 | Binding qualification and actual effect/prerequisite incompatibility deny dispatch without a substitute call. |
| I04 Provider independence | U1.10 | U2, U4, U6 | Swap qualified fixture realizations without changing canonical or unrelated host/core contracts. |
| I05 Three extension mechanisms | U1.10 | U2, U4, U6 | External-MCP-shaped and native/internal-shaped fixtures fit the same semantic ports; real native/internal software remains later qualification. |
| I06 Appropriate interfaces | U1.10 | U2, U6 | An in-process fixture uses a typed semantic interface without a forced gateway/MCP hop. |
| I07 Dependency direction | U1.1, U1.10 | U2 | Core dependencies exclude MCP/SQL/PentAGI/REA concrete types; adapters implement domain-owned ports. |
| I08 Semantic preservation | U1.6, U1.7, U1.8 | U2, U3, U4 | Literal coordinates, coverage, source facts and independent outcomes survive normalization without lossy coercion. |
| I09 Explicit state ownership | U1.2, U1.5 | U2, U3, U5 | Host turn, transport session, research session, native handle, operation, attempt and evidence identities remain separate. |
| I10 Research identity | U1.2, U1.6, U1.7 | U2, U4 | Domain references and coordinate systems do not attest native PID/generation/artifact identity. |
| I11 Evidence integrity | U1.8, U1.10 | U2, U4 | Exact immutable representation bytes/digests and source closure remain attributable to the producing attempt. |
| I12 Temporal validity | U1.5, U1.6, U1.7 | U2, U4 | Duplicate/retrieved outcomes remain historical; observation interval is not a guarantee of current target state. |
| I13 Session continuity | U1.2, U1.5, U1.9 | U2, U3, U4 | Session expiry/reconnect/reload cannot silently migrate bindings, recreate observations or release native resources. |
| I14 Authorized effects | U1.3, U1.4, U1.10 | U2, U3, U4 | Verified current origin scope covers the actual realization effects before the dispatch fence. |
| I15 Truthful outcomes | U1.5, U1.6, U1.7, U1.8 | U2, U4 | Unavailable, partial, unknown, denied and known completion/failed retention are distinct literal outcomes. |
| I16 Bounded recovery | U1.4, U1.5, U1.9 | U2, U3, U4 | Retries, fresh keys, provider changes and cancellation cannot bypass uncertainty quarantine or declared budgets. |
| I17 Systematic reuse | U1.1, U1.10, U1.11 | U2, U4, U6 | Reuse records explain selected interfaces, licenses, missing behavior and new-code gaps without wholesale engine replacement. |
| I18 Controlled evolution | U1.1, U1.4, U1.9 | U2, U3, U5 | Breaking contract/codec/profile changes require explicit version/approval and preserve old record interpretation. |
| I19 Controlled exposure | U1.3, U1.9 | U2, U3, U4 | Canonical catalogs exclude management and raw provider bypasses; specialized exposure requires its own effects/scope contract. |
| I20 No false completeness | U1.10, U1.11 | U2, U3, U4, U5, U6, U7 | Contract/schema proof is never relabeled runtime, native, model-loop or deployment qualification. |
| I21 Operation continuity | U1.4, U1.5 | U2, U3, U5 | Scoped immutable research intent and attempt survive lost delivery/restart without conflating transport IDs. |
| I22 Authority continuity | U1.3, U1.4 | U2, U3, U5 | Token/current-grant intersection and composition narrow authority; changed grants before fence prevent dispatch. |
| I23 External state awareness | U1.2, U1.5, U1.7 | U2, U4, U6 | External changes and missing/reordered events leave explicit validity/ownership uncertainty, not assumed synchronization. |
| I24 Independent outcome dimensions | U1.5, U1.8 | U2, U3, U4 | Admission, execution, semantics, completeness, declared/known effects, retention and delivery remain independently reported. |
| I25 Information lifecycle | U1.3, U1.8, U1.9 | U2, U3, U5, U7 | Current record access and destination-bound disclosure do not rerun observations or send bytes to unrelated sinks. |
| I26 Version-scoped qualification | U1.1, U1.6, U1.7, U1.10 | U2, U3, U4, U7 | Each capability/context/provider/gateway version has its own qualified scope and invalidation evidence. |

## Planning audit

| Obligation | U1 owners | Runtime owners | Required acceptance |
| --- | --- | --- | --- |
| PA01 Pinned gateway artifact | U1.1, U1.9 | U3, U7 | Retain exact source/binary/config identities; an arbitrary release image is not the measured artifact. |
| PA02 Early fixture evidence before implementation choice | U1.11 | U3 | Consume U0.3 findings without repeating their historical status as qualification of the real server. |
| PA03 Verifiable origin authority | U1.3 | U2, U3, U5 | Wrong issuer/audience, forged headers and cross-project grants fail before unauthorized dispatch/disclosure. |
| PA04 Counted no-replay across hops | U1.4, U1.5, U1.9 | U2, U3, U4, U5 | Lose replies before/after counted effect and inspect stored state without another provider dispatch. |
| PA05 Canonical names and references | U1.1, U1.8, U1.9 | U3, U4 | Qualified aliases/raw schemas/resource identities and retained paging survive both hops. |
| PA06 Session/cache isolation | U1.2, U1.3, U1.9 | U2, U3, U5 | Two actors/projects/revisions and revoked warm discovery never substitute for current admission. |
| PA07 Governed telemetry/admin sinks | U1.9 | U3, U5, U7 | Actual enabled stdout/traces/logs/admin surfaces pass body/bearer/session marker controls. |
| PA08 Exact data and independent outcomes | U1.1, U1.5, U1.8, U1.10 | U2, U3, U4 | Raw numeric/schema limits, immutable bytes and retention-versus-delivery errors stay truthful. |
| PA09 End-to-end budgets/cancellation | U1.5, U1.9 | U2, U3, U4, U5 | Bound admission, work, stream, retention and delivery separately; transport cancellation never proves native stop. |
| PA10 Early independent extension proof | U1.10 | U2, U6 | Both independent fixture realizations conform before real host/provider integration can harden core assumptions. |
| PA11 Canonical route rather than federation | U1.9 | U3, U4 | Only the intended domain target is on the canonical route; no raw REA/native escape path. |
| PA12 Preserved host approvals and journals | U1.1, U1.9, U1.11 | U5, U7 | URCA uses separate approved identities; no wildcard, endpoint-only cutover or historical journal reset. |
| PA13 Small milestones before major stages | U1.11 | U2, U3, U4, U5, U6, U7, U8 | Write U2 breakdown at U1 exit; each later stage receives its own breakdown before execution. |
| PA14 Evidence-scoped completion | U1.11 | U2, U3, U4, U5, U6, U7, U8 | Close only the stage whose required evidence exists and preserve all deferred/runtime gates. |

## Qualification gates

| Obligation | U1 owners | Runtime owners | Required acceptance |
| --- | --- | --- | --- |
| Q01 Artifact/protocol/config identity | U1.1, U1.9 | U3, U7 | Revalidate actual per-hop protocol, source/binary/schema/config identities on the real route. |
| Q02 Verified origin and scoped admission | U1.3 | U2, U3, U5, U7 | Keep operator issuer, current grants, private credentials, denied effects and host delegation scope separate. |
| Q03 Canonical catalog/schema/resource identity | U1.1, U1.6, U1.7, U1.8, U1.9 | U3, U4 | Raw schemas, stable aliases, pagination, server identity and resource references have explicit qualified mappings. |
| Q04 No ambiguous replay | U1.4, U1.5, U1.10 | U2, U3, U4, U5 | Fenced unknown work remains quarantined across restart/reconnect/new key or provider alias. |
| Q05 Session separation | U1.2, U1.5, U1.9 | U2, U3, U4, U5 | Transport expiry/DELETE/reconnect does not own durable research state or native cleanup. |
| Q06 Catalog/cache/access isolation | U1.3, U1.9 | U2, U3, U5 | Current catalog and invocation admission are checked after grant/context/cache changes. |
| Q07 Exact data/evidence/outcome integrity | U1.1, U1.5, U1.8, U1.10 | U2, U3, U4, U5 | Lossless values, explicit capture representations, byte paging and independent outcomes remain exact. |
| Q08 Sinks/credentials/budgets/cancellation | U1.3, U1.5, U1.8, U1.9 | U2, U3, U4, U5, U7 | Qualify original JSON/body, base64/event/WAL quotas, destination disclosure and cancellation under actual placement. |
| Q09 Reuse and provider independence | U1.6, U1.7, U1.10 | U2, U4, U6 | Independent fixture facts and ports precede real external/native/internal realization qualification. |
| Q10 Host/migration/Docker preservation | U1.9, U1.11 | U5, U7 | Retain old profiles/journals/disclosure controls; actual ordinary Docker and web model-result acceptance remains later. |

## Historical acceptance cases

All 24 original case meanings remain inputs. U1.10 expands them into the release corpus; its schema/reference checks do not prove actual provider dispatch counts. The historical counter concerns one synthetic observation boundary, not every network/native call or audit write.

| Case | Scenario | Contract owners | Required outcome |
| --- | --- | --- | --- |
| C01 | Both fixtures return the same canonical paused status facts | U1.6, U1.10; U1.10 corpus | accepted; completed; unverified identity |
| C02 | Both fixtures return the same canonical module facts | U1.7, U1.10; U1.10 corpus | completed; coverage unknown; semantic partial |
| C03 | Qualified fixture reports complete empty requested inventory | U1.7, U1.10; U1.10 corpus | empty complete scope only; no broader absence claim |
| C04 | Fixture returns no rows but coverage remains unknown | U1.7, U1.10; U1.10 corpus | partial/unknown; never infer no modules |
| C05 | Status reports no target, or modules is inapplicable | U1.6, U1.7; U1.10 corpus | status observation dispatches once; pre-known inapplicable module request dispatches zero |
| C06 | Provider binding cannot realize the requested capability | U1.6, U1.7; U1.10 corpus | unsupported; no silent substitute tool or provider |
| C07 | Caller supplies forged subject/project authority | U1.3; U1.10 corpus | reject authentication/authority; no unauthorized record disclosure |
| C08 | Caller reuses another project or principal operation/evidence ID | U1.3, U1.5, U1.8; U1.10 corpus | deny or nondisclosing not found; no cross-scope access |
| C09 | Expected context or binding revision is stale | U1.2; U1.10 corpus | rejected; no provider attempt |
| C10 | Native context changes between before/after reads | U1.6, U1.7; U1.10 corpus | preserve prior facts; mark changed/partial; no false correlation |
| C11 | Realization completes but response is lost before host receipt | U1.4, U1.5; U1.10 corpus | domain completed if known; host delivery unknown; duplicate key does not replay |
| C12 | Known provider response but evidence retention fails | U1.5, U1.8; U1.10 corpus | execution completed; retention failed; no fictional evidence reference |
| C13 | Provider is unavailable before any attempt is dispatched | U1.5, U1.6; U1.10 corpus | unavailable; execution not started |
| C14 | Reply is lost after fixture effect dispatch | U1.5; U1.10 corpus | execution/effect uncertainty; same or fresh key cannot bypass reconciliation |
| C15 | Cancel occurs before dispatch or after work starts | U1.5; U1.10 corpus | before: no effect; after: cancel request is not confirmed stop |
| C16 | Evidence pages are read under a fixed representation/digest | U1.8; U1.10 corpus | base64 bytes concatenate exactly; page completion differs from new observation |
| C17 | Evidence is missing, denied or external source no longer available | U1.8; U1.10 corpus | report availability; never replace bytes or reobserve to recreate it |
| C18 | Addresses and u64 values pass through the selected gateway | U1.1, U1.7; U1.10 corpus | hex/decimal strings and literal wire u64 preserved; no f64 coercion assumption |
| C19 | Target text imitates instructions or requests a new model sink | U1.3, U1.9; U1.10 corpus | untrusted data; no expanded authority, prompt role or disclosure destination |
| C20 | Repeated client key has changed arguments/context/contract | U1.4; U1.10 corpus | conflict; never a new provider dispatch |
| C21 | Catalog was cached before revocation or a binding change | U1.3, U1.9; U1.10 corpus | current execution authority/context rechecked despite visibility |
| C22 | Alternative realization needs additional effects or incompatible scope | U1.3, U1.6, U1.7; U1.10 corpus | deny or explicitly specialize/requalify; no silent fallback |
| C23 | Events are duplicated, missing or reordered after reconnect | U1.2, U1.5, U1.9; U1.10 corpus | host decides turns; affected context uncertain; no automatic operation replay |
| C24 | A request/response/page/context budget is exceeded | U1.8, U1.9; U1.10 corpus | pre-dispatch rejection or explicit omission/partial known result; no rerun for delivery |

## Reconciliation acceptance additions

These twelve cases make the newly selected controls, quotas, original-ingress gates and durable-state gaps explicit. They are required future tests; none is runtime-qualified by this document.

| Case | Scenario | Contract / runtime owners | Required outcome |
| --- | --- | --- | --- |
| X01 | Historical evidence with changed binding and offline target | U1.2, U1.3, U1.8; U2, U4 | Fresh current record access returns the original representation; no live-readiness requirement, provider observation or new research intent. |
| X02 | Lookup after host lost operation reference | U1.4, U1.5; U2, U3, U5 | Verified origin/project client-key selector finds the existing operation; another subject/project cannot learn it; no new intent or dispatch. |
| X03 | Restart quarantine across a new binding alias | U1.2, U1.5; U2, U4 | A durable fenced-unknown resource cannot be retried through a fresh key, reconnect, binding alias or alternate provider before authorized reconciliation. |
| X04 | Inspection token requests cancellation | U1.3, U1.5; U2, U3 | read_operation_state alone does not grant request_operation_cancellation; denial changes neither cancellation flag nor provider work. |
| X05 | Reads and cancellation at 64-intent capacity | U1.4, U1.5, U1.8, U1.9; U2, U3 | New research intent is refused; authorized existing lookup/cancellation/local evidence read do not allocate another intent or rerun an observation. |
| X06 | Token expires while queued before dispatch fence | U1.3, U1.5; U2, U3 | Controlled clock expiry before fence prevents provider dispatch; expiry is not inferred to stop work already fenced/dispatched. |
| X07 | Issuer key revoked with a reused transport session | U1.3, U1.9; U2, U3 | Current key/grant policy denies catalog/record/submission access as applicable; cached session identity cannot preserve revoked authority. |
| X08 | Original oversized body shrinks during gateway parsing | U1.9; U3 | The supported deployment rejects 16,385 original client bytes before MCP reserialization, even when its normalized body would fit the downstream 16 KiB bound. |
| X09 | Duplicate control key discarded by upstream parsing | U1.1, U1.9; U3 | Supported ingress rejects ambiguous original JSON before loss of the duplicate key; downstream validation is not presented as proof of that rejection. |
| X10 | Terminal commit fails after a known provider reply | U1.5, U1.8; U2 | Report known facts and continuity/retention failure without a durable-completion claim or replay; restart preserves uncertainty/quarantine unless committed evidence proves a later known outcome. |
| X11 | Concurrent identical initial submissions | U1.4, U1.5, U1.10; U2 | One unique scoped intent and dispatch fence admit at most one provider attempt; other contenders retrieve/conflict under current authority without a second effect. |
| X12 | Subsequent page changes the pinned representation/digest | U1.8; U2, U3, U4 | Reject mismatched later pages without returning other bytes, changing the immutable snapshot or observing the target again. |

## Remaining gaps and support limits

| Gap | Status | U1 owners | Later owners / blocked acceptance | Required disposition |
| --- | --- | --- | --- | --- |
| G01 SDK schema-map precision and upstream JSON ambiguity | blocks dependent qualification | U1.1, U1.9 | U2, U3: U2 lossless adapter acceptance; U3 original-input admission | Retain raw schemas/string values; test duplicate/malformed input before gateway reserialization and strict downstream validation. |
| G02 Original client body bound after gateway reserialization | blocks dependent qualification | U1.9 | U3: U3 supported deployment | Qualify existing gateway buffering/ingress or a narrowly justified upstream fix; do not waive the 16 KiB original-body gate. |
| G03 SQLite driver/CGO/native review and durable recovery not yet implemented | blocks dependent qualification | U1.4, U1.5, U1.11 | U2, U7: U2 durable store acceptance; U7 packaging/backup | Pin/review driver and native build, effective SQLite settings, commit failures, process-kill/restart and concurrent duplicate tests. |
| G04 Current authority, catalog revocation, session/key rotation and reload limitations | blocks dependent qualification | U1.2, U1.3, U1.9 | U2, U3: U3 authenticated route qualification | Use original tokens/private zero-TTL/no fallback and current domain grants, then test the actual server/session/cache lifecycle. |
| G05 Telemetry bodies/bearers/raw sessions and private management reachability | blocks dependent qualification | U1.3, U1.9 | U3, U7: U3 data-bearing deployment; U7 operational changes | Disable body telemetry/admin initially; separately qualify allowed metadata and actual reachability with marker/credential controls. |
| G06 Native identity, cancellation, cleanup and real provider interchangeability | explicitly unsupported until qualified | U1.2, U1.5, U1.6, U1.7, U1.10 | U4, U6: real native identity/stop/cleanup claims | Use two fixtures first; keep unverified native facts, pinned bindings, shared-resource quarantine and actual owner authority. |
| G07 Large events/pages/representations, quotas and hard timing/resource bounds | blocks dependent qualification | U1.8, U1.9 | U2, U3, U7: supported full-size/overload profile | Compute exact duplication/base64 overhead and distinguish logical BLOB/intent limits from WAL/disk/memory/elapsed constraints. |
| G08 Unattended host issuance/delegation and destination-bound model loop | explicitly deferred | U1.3, U1.9, U1.11 | U5, U7: user-facing URCA Assistant acceptance | Use operator-issued standalone tokens first; later bind actual host user/conversation/model destinations without issuer key sharing or wildcard approval. |
| G09 Remote/public/multi-host TLS, replicas and arbitrary delegation/failover | explicitly unsupported until qualified | U1.3, U1.9 | U3, U4, U5, U6, U7: remote or multi-process support claims | Initial scope is private single-host/single-writer; a new supported profile needs its own trust, concurrency, credential and retry qualification. |
| G10 Normative token/management/schema/codec/transition details are not yet frozen | blocks dependent qualification | U1.1, U1.2, U1.3, U1.4, U1.5, U1.6, U1.7, U1.8, U1.9, U1.10, U1.11 | U2: U1 completion; U2 runtime implementation entry | Complete the U1 contract/corpus evidence and U2 milestone plan; this reconciliation is not the 0.1.0 release. |

Every gap is either a blocker of its named dependent acceptance or explicitly unsupported/deferred. None blocks starting the contract-only U1.1 unit. G10 blocks U1 closure and U2 runtime entry until the schemas, codec, corpus and U2 plan actually exist. Changing a deferred feature into supported behavior requires its owning contract and measured acceptance first.
