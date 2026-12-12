# U1.5: lifecycle contract

Status: complete for contract scope on 2026-12-10. [The normative policy](urca/contracts/v0/operation-state-machine.md) and [artifact](urca/contracts/v0/operation.schema.json) are committed by the aggregate 0.1.0 manifest. [Closure validation](URCA_U1_COMPLETION_VALIDATION.json) records schema, independent fixture mapping, exact evidence, transition/mutation and preserved predecessor checks. Runtime behavior remains assigned to U2/U3/U4/U5.

The [contract checker](integrations/urca/contracts/check_conformance.py) validates 29 cross-engine structural cases, two differently shaped supplied providers, the exact 258-byte source and all C01–C24/X01–X12 and 50 obligation assignments. The [state/evidence reference tests](integrations/urca/contracts/reference_test.py) pin independent outcomes and exact original pages; all eight deliberately broken transitions/byte reads fail in disposable copies. This evidence does not qualify a gateway, native adapter, model, storage engine or concurrent process.

The frozen U1.1–U1.4 sources and application modifications remain unchanged. The bounded-array schema extension has its own explicit profile; it does not edit the common JSON profile. See [the U1 closure](URCA_U1_COMPLETION_VALIDATION.json) and [U2 breakdown](URCA_U2_MILESTONES.md) for implementation acceptance and deferred gates.
