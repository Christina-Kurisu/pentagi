# Final workstation acceptance test cases

Prepared on 12 December 2026. The user will perform manual acceptance after implementation stages finish. Automated fixture, regression, mutation and integration checks continue during development. No user testing is required between stages. Pending live evidence stays pending until it is actually collected.

## Scope and readiness

The baseline release includes D1 through D7. D8 requires an identified capability gap and can be recorded as deferred. D9 requires a demonstrated benefit and can be recorded as deferred with Delegated disabled. Deferral is an explicit stage decision. It is not implementation or qualification.

Before the final session, the implementer prepares a signed-in project, the selected benign FixtureProbe artifact, the matching provider binding, retained evidence, a model-independent manual configuration, the optional assistance configuration and a rollback copy. Check the actual REA instance after a VM restart. A listening port does not qualify provider identity or artifact integrity. Refreshing a binding must follow the existing verification path and preserve previous journals.

Use one QEMU guest with 4–6 GiB RAM on the 32 GiB host and 12 GiB GPU. Record the actual Q4_K_M model identity and settings. For the [64K profile](URCA_D7_64K.md), verify one 65,536-token slot, 16,384 standard or 57,344 extended input tokens, 4,096 reserved output tokens and a 240-second host deadline. Confirm that the panel labels any partial excerpt. The legacy profile uses 4,096 total tokens and 768 output tokens. Record actual tokenizer counts and resource measurements. Do not infer qualification from model file size.

## Cases

The [automated acceptance session](integrations/urca/evidence/final/acceptance.md) covered the available services, model and isolated fixtures. Live signed-in acceptance remains open. The [A20 implementation decision](URCA_D8_CAPABILITY_REVIEW.md) is to defer expansion. The [A21 review](URCA_D9_DELEGATION_REVIEW.md) deferred delegation. Revisit these decisions during final acceptance if a concrete gap or repeated manual cost emerges. Earlier fixture receipts remain separate. Every case records date, build identity, configuration revision, expected and observed results, model generation count, accepted operation count and supporting receipt. Secrets stay outside screenshots and receipts.

| Case | Stage | Procedure | Expected result |
| --- | --- | --- | --- |
| A01 | D1–D4 | Check domain and gateway, discover the selected catalog and inspect registration | Correct scoped contract and explicit provider mapping. Unauthenticated access refused. |
| A02 | D5 | Open the configured project with inference unavailable and View history | Project and provenance visible. Zero generations and zero fresh operations. |
| A03 | D5 | Review FixtureProbe, verify subject, provider, revision, effects and limits, then confirm once | Exactly one accepted inspection and one durable key. Zero generations. |
| A04 | D5 | Double-click confirmation, refresh and recover a dropped reply | Original key is reused for lookup. No additional accepted inspection. |
| A05 | D5 | View the completed result and follow its citation | Subject, source, digest, historical status, coverage and limitations match retained evidence. |
| A06 | D5 | Restart the owned services and reopen the same citation | Same evidence remains readable without a model. Restart does not submit work. |
| A07 | D5 | Change selection or binding revision after review using a disposable configuration | Stale review refused. Existing records retain their original scope. |
| A08 | D5–D6 | Use a view-only user and a different user or flow | Read and edit permissions enforced. Forbidden work causes zero generations and submissions. |
| A09 | D5 | Use history mode and simulate provider loss in an isolated test deployment | History remains readable where retained. New work is refused with an availability reason. |
| A10 | D6 | Select Assisted and Explain one completed observation | At most one generation, no fresh inspection, and a citation to the supplied evidence. |
| A11 | D6 | Ask for a missing fact and a current fact | Historical limits or an evidence gap are shown. No automatic inspection. |
| A12 | D6 | Inject a fabricated citation, tool call and truncated model answer through a deterministic double | Answer refused. No implicit retry or execution. |
| A13 | D6 | Receive a proposal, inspect the selected action and separately confirm Run | Proposal alone submits nothing. Separate confirmation admits at most one operation. |
| A14 | D6 | Cancel an explanation, then simulate inference outage | Request stops within measured limits. Manual View and the retained result remain available. |
| A15 | D6 | Open ordinary PentAGI Assistant independently | Existing conversation behavior remains functional. No research work starts from mode selection. |
| A16 | D7 | Submit oversized evidence and input near the context boundary | Rendered token count includes templates and output reserve. Input is narrowed or refused before generation. |
| A17 | D7 | Attempt two explanations and overlapping analysis from separate conversations | Workstation admission serializes expensive work. Busy state is visible. History and cancellation remain usable. |
| A18 | D7 | Perform representative explanation and benign analysis with the guest running | Record RAM, VRAM, swap, peak usage and latency. No out-of-memory failure or sustained paging stalls. Guest remains usable. |
| A19 | D7 | Restart, check credential or model drift, then use the documented compatible rollback | Drift disables affected work. Authorized historical evidence remains accessible. |
| A20 | D8 | Review any identified gap against existing contracts and reuse candidates | Qualify the scoped addition, or explicitly defer D8 when there is no concrete gap. |
| A21 | D9 | Check the [completed review](URCA_D9_DELEGATION_REVIEW.md) against repeated manual use and confirm Delegated is disabled | Record defer or trial decision. Delegated remains disabled without a separate production decision. |

## Release evidence

The implementer completes automated tests and the D7 qualification report before handing over this checklist. Each manual case receives pass, fail, blocked or deferred status with a reason. Do not mark a stage complete solely because this checklist exists. D5 live acceptance and actual-model qualification remain open until supporting evidence is saved.

## Reset recovery checkpoint

The workspace and Node 24.22.3 were rechecked after the desktop reset. The repository Go toolchain remains available under integrations/x64dbg/.local/toolchains/go/bin. Research Domain and agentgateway were restored as transient user services named urca-domain and urca-gateway. Their loopback ports are 18750 and 18752. The VM forward is listening on 8765. Direct readiness reports provider unchecked. Provider instance requalification, model availability and the signed-in application are not established by this checkpoint.

The D6 saved-evidence verifier passed. Pre-existing workspace changes were preserved. No VM analysis or model generation was requested during reset recovery.
