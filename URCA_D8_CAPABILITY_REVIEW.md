# D8 capability review

**Decision on 12 December 2026 — defer expansion.** The selected workflow still fits the existing file profile. No additional provider or unanswered research question has been selected. This records the decision for [A20](URCA_FINAL_ACCEPTANCE_TEST_CASES.md) and leaves the [D7 workstation checks](URCA_D7_WORKSTATION.md) open.

## D8.1 Review the concrete need

For the owned FixtureProbe example, the researcher needs to inspect one configured procedure, recover the operation after an interruption, and explain the observation with its source and limitations. Only an authorized edit and a separate confirmation allow a new inspection. The inspection can change the provider session and create a workspace. Retained reads must keep their original subject and evidence reference. A historical record cannot establish the present state of the guest.

| Candidate need | Existing coverage | Decision |
| --- | --- | --- |
| Inspect the configured procedure once | The [file contract](backend/pkg/urca/contracts/file-profile.json) exposes artifact_inspect with a scoped operation key. | Keep the reviewed Manual action. |
| Resume and verify a saved observation | operation_get and evidence_read provide lookup and paged evidence. The [host](backend/pkg/urca/project.go) verifies the record and digest. | Keep the existing read path. |
| Explain one observation on constrained hardware | The [workstation builder](backend/pkg/urca/workstation.go) and Assisted flow already select and budget retained evidence. | Keep the model in the host. |
| Establish guest responsiveness, paging and recovery under load | These require measurements on the workstation during final qualification. | Track under A18 and A19. A second analysis provider would not supply these measurements. |

## D8.2 Reuse decision

The [reuse review](URCA_V06_R1_REUSE.md) and [deployment code](urca/internal/fileanalysis/deployment.go) support an explicitly registered replacement when a compatible implementation is selected. The production registry currently selects REA. A test double demonstrates interchangeability. No new production provider, public tool, permission, dependency or background service was added.

## D8.3 Evidence and reopening criteria

The D7 saved evidence verifier passed. Fresh race-enabled tests in [registry_test.go](urca/internal/providers/registry_test.go) and [deployment_test.go](urca/internal/fileanalysis/deployment_test.go) passed for incomplete and ambiguous registrations, unsupported providers, retained history, invalid output, schema and version drift, and both REA configuration formats. These checks used disposable fixtures. They do not qualify a new provider or close live acceptance.

Reopen D8 when a concrete benign input needs a fact the existing profile cannot supply, or when a specific compatible provider is selected. Record the missing fact, acceptable uncertainty, required access and effects. Compare the candidate with the current contract, test provider loss and drift, and verify old evidence remains readable after disabling the candidate. Apply [R5](URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md) to any additional provider. D9 can be reviewed independently.
