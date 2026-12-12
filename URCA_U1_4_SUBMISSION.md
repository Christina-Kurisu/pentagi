# URCA U1.4: submission and immutable intent codec

Status: complete for submission/intent contracts on 2026-12-10. [The submission schema](urca/contracts/v0/submission.schema.json), [intent codec](urca/contracts/v0/intent-codec.md), [literal vectors](urca/contracts/v0/fixtures/intent-vectors.json) and [component manifest](urca/contracts/v0/submission-manifest.json) freeze revision 1 against unchanged common/context/authority imports. [The validation record](URCA_U1_4_VALIDATION.json) identifies exact artifacts, inputs and checks. U1 remains in progress; U1.5 lifecycle, lookup, cancellation and reconciliation is next. No runtime store, provider dispatch, authentication or full `0.1.0` release is qualified here.

## Contract decisions

Seventeen schema definitions close the status/modules submission envelopes, canonical capability identities, current live context, explicit requested bounds, delivery preferences, verified origin, key namespace, normalized intent and commitment. Omitted defaults equal their explicit values: 128 module rows, 5,000 ms operation budget and 16,384 inline fact bytes. Wait preference defaults to zero and stays outside intent. Pure evidence/operation reads and cancellation are excluded from effect-bearing submissions. Synthetic capability hashes reserve future U1.6/U1.7 identities; they do not claim those schemas already exist.

The normalized document commits codec, verified issuer/subject, canonical capability/version/schema identity, exact confirmed context, normalized arguments and requested bounds. Raw credentials, grant/token revisions, key names, wait preferences, transport/session/tool-call IDs, gateway prefixes and host correlations are excluded. Closed schemas reject extra endpoint, credential and identity controls. Selected resource/realization and admission authority remain separately persisted provenance, governed by U1.2/U1.3.

`urca-intent-v1` uses a domain-separated tagged byte grammar with UTF-8 byte lengths, recursive UTF-8 key sorting, explicit scalar tags and integer framing. It applies no Unicode normalization or JSON reserialization. The exact bytes and SHA-256 are retained together; comparison checks both, including under a deliberately colliding fake hash. Handwritten literal bytes and independent OpenSSL digests prevent the encoder from supplying its own expected output.

The namespace is exactly `(verified issuer, verified subject, project_ref, client_operation_key)`, independent of codec, capability or grant revision. Existing lookup and current record access precede new live readiness, capability availability and fresh intent capacity. A match returns the original historical operation without another attempt or refreshed budget. Changed semantic fields conflict. Unsupported old codecs/contracts, pruned intent bytes, corruption and inconsistent stored rows fail safely while preserving ownership. A version change cannot reopen the tuple; reserved tombstones remain bounded capacity entries. Actual serialized insertion and durable reservations are runtime obligations, not implemented by the reference.

## Validation evidence

| Check | Observed result |
| --- | --- |
| Structural corpus | 89 positive/negative cases across the seventeen definitions |
| Two schema engines | All 89 verdicts agree between Python's original offline schemas and the pinned Go SDK/schema executable over a separately identified bundle |
| Grammar corpus | 25 literal type/framing/Unicode/range cases, including four expected refusals |
| Full commitments | 14 literal normalized document, exact byte and SHA-256 cases |
| Independent digest checks | OpenSSL agrees with all 35 accepted grammar/full-byte digest expectations |
| Continuity reference | 60 exact decision/accounting scenarios, including known versus fresh intent at all 64 reservations, old codecs/contracts, conflicts and current access |
| Additional public-entry tests | Strict original JSON and exact-byte comparison under a fake colliding hash |
| Mutation proof | All 41 deliberate source/schema changes fail public tests in disposable copies |
| Integrity controls | All nine altered packages fail for byte/import/reference integrity reasons |

The [harness](integrations/urca/submission/README.md), [checks](integrations/urca/evidence/u14/checks.json), [mutation proof](integrations/urca/evidence/u14/mutations.json) and [integrity controls](integrations/urca/evidence/u14/package-controls.json) retain the results. Every reference evaluation preserves its supplied scene. Logical slot deltas and zero provider calls describe this non-dispatching model; they are not server measurements. Trusted verified-origin/access/admission and retained rows remain synthetic facts, while actual authority adapters were explicitly deferred by U1.3.

Schema tests reuse the unchanged U1.1 race-instrumented executable; they do not create a new Go module or test another codec implementation. The schema bundle/projection hashes are separately named from published raw schema and intent digests. Mutation/control cases run one at a time in disposable owned process groups with 512 MiB address space, 20 CPU seconds and a 30-second wall bound. Tests use no host date, timezone, locale, model, provider, native state or credentials.

## Preservation and handoff

Frozen U0/U1.1/U1.2/U1.3 artifacts and 43 protected application/deployment files remain unchanged. New contracts stay under `urca/contracts/v0/`; diagnostic source stays under `integrations/urca/submission/`. No `urca/go.mod`, service, database, socket, issuer key/token, provider/model call or native resource was created. Active navigation marks U1.1–U1.4 complete and seven units planned; U1 itself remains in progress.

U1.5 supplies lifecycle, exact lookup/cancellation/error envelopes, dispatch fencing, independent outcomes and safe reconciliation. U2 must prove SQLite uniqueness, atomic immutable records, durable reservations, concurrency, quota/storage errors and crash/restart ordering. U4 qualifies provider/native consequences and quarantine. U1.6/U1.7 bind final capability schema identities, and U1.9 completes full reply/budget/sink accounting. U1.11 owns full release closure and smaller U2 milestones.

Run `python3 integrations/urca/submission/verify.py` to verify saved hashes, imports, proof coverage and protected inputs. The harness README gives full reproduction commands.
