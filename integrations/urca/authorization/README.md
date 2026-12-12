# U1.3 authority and private-management contract checker

This directory contains deterministic contract diagnostics, outside the future domain runtime. [The authority policy](../../../urca/contracts/v0/authority-and-management.md), two schemas and independent vectors freeze a component against the unchanged common/context components. No issuer, key, JWT, socket, database, server, model or provider is created. U0.3's existing authority probe is preserved in the separate `../authority/` directory.

`reference.evaluate(kind, scene)` is the public diagnostic entry. It checks literal scenarios using synthetic trusted cryptographic/current-store/peer/qualification facts supplied by the fixture harness. Those facts are not caller fields or measured cryptography. It validates original header/claim/management JSON with the frozen strict decoder and closed schemas; it leaves every scene unchanged. Its verdict codes are diagnostics, not the future canonical error wire. `transition_valid` and public-key-validation facts stand in for later application/store/native validators rather than implementing them here.

`contracts.py` resolves exactly four package schemas in an offline registry. `check.py` verifies component/import bytes and the complete common/context payload inventories, validates the original cross-file schemas in Python, then creates a separately identified SDK bundle with approved references rewritten into disjoint namespaces. The existing U1.1 race-instrumented executable checks that bundle with Go MCP SDK 1.9.0 and jsonschema-go 0.4.3. Bundle/projection digests do not replace the published schema digests. No SDK session, signature, provider dispatch, management socket or live revocation race is tested.

Run from the repository root with the existing Python jsonschema 4.26.0/referencing 0.37.0 environment and the already pinned U1.1 diagnostic binary:

```sh
python3 -m unittest discover -s integrations/urca/authorization -p '*_test.py' -v
python3 integrations/urca/authorization/check.py --output /tmp/u13-checks.json --sdk-bundle /tmp/u13-sdk-bundle.json
python3 integrations/urca/authorization/check_mutations.py --output integrations/urca/.local/u13/reproduction-mutations
python3 integrations/urca/authorization/check_mutations.py --packages --output integrations/urca/.local/u13/reproduction-package-controls
python3 integrations/urca/authorization/verify.py
```

Mutation/control output directories must be fresh. Each case runs sequentially within its own disposable tree/process group, limited to 512 MiB address space, 20 CPU seconds and 30 wall seconds. Timeout kills the owned process group. No production file is mutated. The baseline must pass; a source/schema mutant must fail a public unittest assertion, and a package control must fail for its distinguishing integrity/reference reason. Copies are removed on exit. The source sweep includes current signature/key/JTI/principal/grant checks, narrowing, actual effects, historical scope, sink, peer, wire bounds, revision comparison, key validation, scene preservation and review-only reconciliation. Schema mutants weaken closed authority/management controls and required cancellation rights.

The saved [checks](../evidence/u13/checks.json), [mutation proof](../evidence/u13/mutations.json), [package controls](../evidence/u13/package-controls.json) and [milestone record](../../../URCA_U1_3_VALIDATION.json) identify the measured contract scope. Reproducing them does not qualify actual RS256 verification, original-wire HTTP parsing, Unix ownership/peer credentials, disk durability, native effects, concurrent revocation or host delegation. Those acceptance gates remain with U2/U3/U4/U5 as described in the policy and active U1 plan.
