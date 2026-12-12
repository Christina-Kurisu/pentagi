# D9 delegation review

**Decision on 2026-12-12 — defer delegation.** Keep Manual as the default and Assisted available on request. Delegated stays disabled. The review closes D9.1–D9.3 under the [plan](URCA_V06_R1_IMPLEMENTATION_PLAN.md#d9-optional-delegation-review). Repeated live use has yet to establish a need for a trial. The comparison below uses an isolated test harness only.

## D9.1 — Does the operator save a step?

The candidate combines submitting the reviewed FixtureProbe procedure with retrieving its observation. The [Manual panel](frontend/src/features/flows/urca/manual-research.tsx) already calls lookup after confirmation. Combining those calls saves zero operator actions on the successful path. A production coordinator would also have to recheck access and selection and handle interruptions between steps. The comparison found no reduction in submitted work, status reads or evidence pages.

| Same synthetic observation | Submissions | Status reads | Evidence page requests | Model calls |
| --- | ---: | ---: | ---: | ---: |
| Manual | 1 | 2 | 1 | 0 |
| Assisted with requested explanation | 1 | 3 | 2 | 1 simulated |
| Fixed two-step sequence | 1 | 2 | 1 | 0 |

All three returned the same historical fact and evidence reference. Assisted also returned a cited explanation. These counters measure host calls. Operator actions follow from the UI code. D9 measured neither human completion time nor GPU performance. On the single-VM workstation, reserve inference for a requested explanation. See [D7](URCA_D7_WORKSTATION.md) for separate model measurements.

## D9.2 — Limits tested

The harness requires simulated opt-in and one valid review. It pins the owner, project, artifact, environment, provider binding and revision, local provider label and FixtureProbe procedure. It checks permission and scope before each logical step. Only a synthetic submission and a lookup of that run are permitted, with zero generations, no retries and a two-minute deadline for the sequence. The successful lookup used two status reads and one evidence page. Only temporary host records and fixture counters change.

Expiry or cancellation stops subsequent work. Neither reverses an accepted submission. The host retains the operation key for recovery. A missing reply stops the sequence with an unconfirmed entry. Missing evidence leaves an incomplete result. Both require operator review before any further action. This harness does not provide a production permission service or control the guest.

## D9.3 — Results and acceptance case A21

All 15 [fixture cases](integrations/urca/evidence/d9/results.txt) passed with the Go race detector. The three comparisons above and twelve additional cases covered these boundaries.

- Missing opt-in, expired review, prior cancellation, foreign owner and changed subject produced no submission.
- A second confirmation failed with a conflict. Only one submission reached the fixture.
- Cancellation, expiry, revoked access and changed scope after submission stopped before any status or evidence read. The original key remained available.
- A lost reply retained the key with no automatic lookup or repeat. An unavailable evidence page stopped after one attempt and preserved the key.

Two temporary changes to the host separately removed the expiry check and discarded the recovery ID after a lost reply. Each failed its corresponding test. The unmodified host package passed under the race detector and all nine URCA frontend tests passed.

For final A21 acceptance, confirm that Delegated is disabled and review whether repeated use reveals a specific avoidable action. Reopen the decision only with a concrete recurring task, measured baseline and proposed savings. Production enablement requires a separate decision. Signed-in guest acceptance and the live workload checks remain open in [the acceptance checklist](URCA_FINAL_ACCEPTANCE_TEST_CASES.md).

## Reproduce

From the repository root, run the following with cached Go dependencies and local loopback access. The [runner](integrations/urca/d9/review.py) uses a disposable Go overlay on the existing Assisted test setup and clears the live D7 switches. The verifier checks recorded results and input hashes offline.

```sh
python3 -B integrations/urca/d9/review.py > /tmp/urca-d9-results.txt && diff -u integrations/urca/evidence/d9/results.txt /tmp/urca-d9-results.txt
python3 -B integrations/urca/d9/verify.py
```
