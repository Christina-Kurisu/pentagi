# URCA U1.3: authority, grants and private management

Status: complete for authority/management contracts on 2026-12-10. [The authority schema](urca/contracts/v0/authority.schema.json), [management schema](urca/contracts/v0/management.schema.json), [policy](urca/contracts/v0/authority-and-management.md) and [component manifest](urca/contracts/v0/authority-manifest.json) freeze revision 1 against unchanged common/context imports. [The validation record](URCA_U1_3_VALIDATION.json) identifies artifacts, inputs and checks. U1 remains in progress; U1.4 submission and immutable intent codec is next. No runtime authentication, socket, durable authority transaction, native effect or full `0.1.0` release is qualified here.

## Contract decisions

Fifteen authority definitions separate the closed RS256 header/claims, safe integer times, explicit control/effect rights, narrowed live/historical scope, principal/current grant, public JWK/key record, revoked token and bound operator sink. Tokens have one installation-specific issuer and audience, at most five minutes of validity and zero leeway. Verification selects a locally provisioned active key; token-supplied key URLs, embedded/private keys, algorithms, delegation and exchange extensions are refused. A valid signature is insufficient without current key/JTI/principal/grant scope and revisions. Native control and provider authentication cannot widen originating authority.

Each canonical alias has its own right. Runtime observations additionally need their actual qualified realization effects and exact live context/resource. Historical evidence/operation reads and cancellation use current project/record rights without live readiness. Subject-owned records and optional record pins narrow project access. Discovery and warm sessions do not establish later authority; delivery requires a fresh retained-read check and the bound operator destination. Model, memory, telemetry, external URL and unrelated-conversation sinks remain unsupported.

Twenty-four management definitions specify one bounded private Unix HTTP command route, closed provisioning/revocation/status/review commands and bounded typed replies. Trust requires the configured dedicated UID, verified socket/directory ownership and `SO_PEERCRED`; bearer claims and claimed administrator fields do not replace it. Revision comparisons, create-only behavior and complete state validation precede serialized durable changes. Management status returns one typed record or installation summary, enabling operator inspection without an arbitrary query/list interface. Signing remains outside the domain. Reconciliation review cannot clear quarantine or assert native idle/stop.

The policy makes key rotation, immutable key material, principal/grant revision advancement, JTI retention, session/cache invalidation and queued-dispatch checks explicit. Revocation ordered before a durable dispatch fence prevents dispatch; revocation afterward cannot atomically recall external work or establish native stop. Subsequent delivery/pages require current read/sink authority, while private accountable outcomes remain retained. Actual transactions, races and restart behavior are assigned to U2/U3; native consequences to U4 and host delegation/model delivery to U5.

## Validation evidence

| Check | Observed result |
| --- | --- |
| Structural corpus | 128 positive/negative cases across the authority and management components |
| Two schema engines | All 128 verdicts agree between Python's original offline cross-file schemas and the pinned Go SDK/schema engine over a separately identified bundle |
| Semantic reference corpus | 146 scenarios cover signature/issuer/audience/time facts, current key/JTI/principal/grant checks, narrowing, each tool right, actual effects, historical records, destinations, queued/delivery currentness, management peer/wire/CAS and review-only behavior |
| State preservation | Every evaluation leaves the supplied scene unchanged |
| Mutation proof | All 46 deliberate source/schema changes fail the public tests in disposable copies |
| Package controls | All eight altered packages fail for byte/import/inventory/reference integrity reasons |

The [synthetic registry](urca/contracts/v0/fixtures/authority-registry.json), [literal vectors](urca/contracts/v0/fixtures/authority-vectors.json), [harness](integrations/urca/authorization/README.md), [checks](integrations/urca/evidence/u13/checks.json), [mutation proof](integrations/urca/evidence/u13/mutations.json) and [package controls](integrations/urca/evidence/u13/package-controls.json) preserve the evidence. Signature validity, key modulus validation, peer credentials, store transition validity and realization qualification are explicitly trusted synthetic facts in this reference; no real token, key, socket, HTTP parser, store or provider is exercised. Mutation results show that the decision checks are load-bearing, not that their future trusted adapters are correct.

The cross-engine check uses the unchanged U1.1 race-instrumented executable; it creates no Go module or SDK transport/session. Original schema hashes, derived reference-bundle hash and SDK projection hash stay distinct. All resolution is offline. Mutants and controls use bounded owned process groups and disposable copies, with no mutations to production files. Tests contain synthetic integer time values and do not depend on host dates, timezone or locale.

## Preservation and handoff

Frozen U0/U1.1/U1.2 artifacts, prior probe source and the 43 protected application/deployment files remain unchanged. New contract files are under `urca/contracts/v0/`, with diagnostic Python source under `integrations/urca/authorization/`. There is no `urca/go.mod`, new signing key/JWT/socket, database, service deployment, native resource or credential acquisition. Active navigation marks U1.1–U1.3 complete and eight units planned; U1 itself remains in progress.

U1.4 freezes immutable submission intent and exact commitment bytes. U1.5 supplies lifecycle, control/error envelopes and safe reconciliation dispositions. U1.6–U1.9 complete capability/provider, evidence and gateway/budget/sink contracts. U1.11 closes the release and writes the smaller U2 implementation milestones. Actual auth/peer verification, original ingress bounds, current-grant concurrency, persistence/restart, session/cache revocation, native ownership and model disclosure remain their owning runtime gates.

Run `python3 integrations/urca/authorization/verify.py` to check saved identities, scope, proof counts, imported components and the protected snapshot. The harness README gives full reproduction commands.
