# U1.4 submission and immutable-intent contract checker

This diagnostic defines the [submission schema](../../../urca/contracts/v0/submission.schema.json) and [exact codec](../../../urca/contracts/v0/intent-codec.md) outside the future server runtime. It imports unchanged common/context/authority artifacts. No Go module, issuer, token, database, socket, native resource, provider or model is created or used. Previous U0/U1 probes stay frozen in their own directories.

`codec.commitment(raw_request, origin)` is the public encoding entry: strict original JSON, closed submission/origin validation, explicit normalization, canonical tagged bytes, then SHA-256. Literal normalized documents and full byte strings are frozen in the fixture; expected bytes are handwritten and expected digests were authored with OpenSSL, independently of this encoder. Primitive vectors cover framing, types, safe integers, UTF-8 byte counts, key order and Unicode preservation. The full vectors cover status/modules, omitted/explicit defaults, changed arguments/bounds/revisions/schema/principal, excluded keys/waits and member-order invariance. Unknown codec/contract support is never inferred.

`reference.evaluate(scene)` models tuple lookup before fresh admission/capacity checks. Trusted origin/access/admission/store facts are synthetic harness inputs, not caller-controlled assertions or measured domain behavior. It returns a decision and intended logical slot delta without mutating the supplied scene, allocating state or calling a provider. The `provider_calls=0` field describes this diagnostic, not a measured server. Existing intent comparison checks exact bytes as well as digest; a fake colliding hash tests that guard independently. Its codes are diagnostic verdicts, not U1.5's future public error envelopes.

`check.py` verifies the new component and the full imported component inventories. Python resolves the original four schemas through an offline allowlist. The unchanged U1.1 race-instrumented Go SDK/schema executable validates a separately identified bundle with only approved reference rewrites. This cross-engine check validates schemas, not a second codec implementation, SDK transport, store or provider. OpenSSL independently rechecks all 35 accepted literal byte/digest pairs. Raw schema, bundle, projection and intent digests stay distinct.

Run from the repository root using the existing Python jsonschema 4.26.0/referencing 0.37.0 environment, OpenSSL and pinned U1.1 diagnostic executable:

```sh
python3 -m unittest discover -s integrations/urca/submission -p '*_test.py' -v
python3 integrations/urca/submission/check.py --output /tmp/u14-checks.json --sdk-bundle /tmp/u14-sdk-bundle.json
python3 integrations/urca/submission/check_mutations.py --output integrations/urca/.local/u14/reproduction-mutations
python3 integrations/urca/submission/check_mutations.py --packages --output integrations/urca/.local/u14/reproduction-package-controls
python3 integrations/urca/submission/verify.py
```

Use fresh mutation/control output directories. Each proof case copies only diagnostic source, frozen vocabulary support and contracts into an owned temporary tree; it runs sequentially in its own process group under 512 MiB address space, 20 CPU seconds and 30 wall seconds. Timeout kills that owned group, and the copy is removed on exit. The baseline must pass; every source/schema mutant must fail a public unittest assertion, and package controls must fail for their distinguishing integrity/reference reason. No production file is mutated. Cases cover framing, UTF-8 lengths, defaults, origin, exclusions, strict JSON, namespace components, exact-byte comparison, current reads, old/unknown codecs/contracts, ordering, quotas, closed controls and scene preservation.

The saved [checks](../evidence/u14/checks.json), [mutation proof](../evidence/u14/mutations.json), [integrity controls](../evidence/u14/package-controls.json) and [milestone record](../../../URCA_U1_4_VALIDATION.json) identify the evidence and source hashes. The 64-row examples are reference decisions, not a SQLite capacity or concurrency test. Actual unique insertion, fences, recovery, expiry, quarantine and durable tombstones remain U1.5/U2/U4 obligations; full capability schemas and end-to-end bounds remain U1.6/U1.7/U1.9.
