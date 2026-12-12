# Workstation acceptance, 2026-12-12

Base commit `4309718c046948db83b1ffcd570f92f93393b2a0` with working tree changes. See [input hashes](inputs.sha256) and [expected outcomes](../../../../URCA_FINAL_ACCEPTANCE_TEST_CASES.md). This is a test session summary. Fixture passes apply only to the named test environment. Live acceptance remains blocked.

## Live observations

One QEMU guest with 6 GiB assigned. The domain and gateway were active on loopback. Anonymous readiness returned HTTP 401. Authenticated readiness reported available history and admission with provider unchecked. MCP initialized as urca-research-domain-file 1.0.0 and listed artifact_inspect, evidence_read and operation_get. The D5 store contained one configuration record and no evidence blobs. REA 7.1.0 reported no open session and a matching command path. Revision 2 pins 2026-12-12T21:32:53.483Z, while the running instance reported 2026-12-12T22:12:49.759Z. Zero live inspections were submitted. No binding or journal was replaced. Requalify the selected benign artifact and instance in a separate reviewed installation before confirmation.

No signed-in application or database listener was available. Docker had no socket. Podman could not establish its user namespace. The live project, permission matrix, guest inspection, desktop interaction, service restart and compatible deployment rollback remain unverified.

The [monitored trial](../../d7/monitor64.py) used the existing Qwen4-35B-A3B-Uncensored-Q4_K_M.gguf server with one 65,536-token slot. Standard input was limited to 16,384, extended to 57,344, with 4,096 output reserved and a 240-second deadline. The host used one synthetic inspection. In addition to the separate protocol probe, one explanation was cancelled and two completed. Concurrent generation was rejected. Cancellation to idle took 2.725 s. Standard input narrowed to 14,993 tokens, cited correctly and took 23.684 s. Extended input used 56,730 tokens, cited correctly and took 73.381 s, exceeding the 60-second target.

During 107.54 s with 54 samples, peak desktop GPU usage was 8,858 MiB and minimum available RAM was 17,123,028 KiB. Swap counters increased by 11,573 pages in and 59,074 out. Full I/O pressure increased by 4,169,585 microseconds. Guest host swap rose from 730,620 to 734,216 KiB. Background regression tests overlapped this measurement. These figures cannot establish guest usability during analysis.

## Case disposition

| Case | Result | Evidence and outstanding scope |
| --- | --- | --- |
| A01 | Partial | Live discovery and denial above. Registration and catalog tests passed. Provider instance differs. |
| A02–A06 | Fixture pass | D5 Chrome recovery produced one synthetic provider call, zero model calls and the same citation before and after restart. Live owner and journal checks blocked. |
| A07 | Fixture pass | A disposable Assisted test overlay changed the revision after review. Confirmation was denied. Restart rejected the stale review and retained the original citation. |
| A08 | Fixture pass | Owner, flow and edit checks passed in service and host tests. Real signed-in roles unavailable. |
| A09 | Fixture pass | Chrome history-only mode and domain availability tests passed. |
| A10 | Partial | Both real-model explanations cited synthetic evidence. Signed-in guest observation unavailable. |
| A11–A12 | Fixture pass | Assisted test used ten simulated calls, one original inspection and zero follow-up submissions. Unsupported responses and missing facts covered. |
| A13 | Fixture pass | Separate overlay used one simulated proposal and two synthetic inspections including the original. Only a new explicit confirmation admitted the second. Duplicate refused. |
| A14 | Partial | Real cancellation timing above. Simulated outage preserved history. |
| A15 | Fixture pass | Ordinary Assistant component tests and mode switching passed. Signed-in conversation unavailable. |
| A16 | Pass for model and fixture | Recorded counts above. Budget and output reserve mutations detected. |
| A17 | Partial | Live concurrent generation refused. Busy and history checks passed in isolation. Simultaneous guest work unverified. |
| A18 | Blocked for guest workload | Model measurements above used synthetic records with the guest running. |
| A19 | Partial | Credential and proof tests passed. Disposable configuration rollback to Manual preserved the same reference. Live release rollback unverified. |
| A20–A21 | Deferred | Existing D8 and D9 decisions stand. D9 replay matched all 15 cases and both mutation results. |

Chrome receipt was `fe-fd8561ed5fd3c887cd884ddd24d265cf50870c962bf5b875cc2171cb37c1b7ff`. The domain suite, host, controller, services, local model and qualification command passed race tests. Vet passed. All 26 selected frontend tests passed. The D4 runner completed with Go VCS stamping disabled for disposable builds. D5, D6 and D7 detected four, six and six mutations respectively. Historical checks against current files encountered expected source drift. D5 through D1, D6 and R4 verification passed in disposable trees using the recorded predecessor versions. D7 and D9 verifiers passed directly.
