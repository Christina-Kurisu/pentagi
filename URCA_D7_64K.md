# D7 workstation profile for 64K

**Decision.** Keep Manual as the default pending signed-in guest acceptance. The real Qwen model passed both excerpt sizes, overlap refusal and cancellation with a synthetic paged evidence provider. The running model was already configured with one 65,536-token slot. No guest settings, production credentials or user projects were changed.

## Configuration

The optional [workstation object](integrations/urca/d7/workstation64.json) belongs under the key `workstation` in the [v3 Manual configuration](URCA_D5_MANUAL_RESEARCH.md). The existing [Assisted configuration](URCA_D6_ASSISTED_RESEARCH.md) must pin the same authorized project and reference a qualified local binding with `max_output_tokens` set to 4096 and `timeout_seconds` set to 240. The binding and proof depend on these values. Use a fresh matching qualification for deployment. The test's synthetic credential and temporary proof are unsuitable for production.

| Setting | Value |
| --- | ---: |
| Minimum reported slot size | 65,536 |
| Standard rendered input ceiling | 16,384 |
| Extended rendered input ceiling | 57,344 |
| Output reserve including reasoning | 4,096 |
| Host deadline | 240 s |
| Browser deadline | 250 s |

Select **Use a larger excerpt for this record** to opt into extended input. Template tokens count toward the request. The host removes optional findings first and then narrows the observation on Unicode boundaries, marking partial answers. Conflicts, provenance and limitations remain mandatory. If these cannot fit, the result is a gap. A missing tokenizer, unavailable slot information or insufficient slot capacity prevents model generation. The server must expose the local models, chat, props, slots, apply-template and tokenize routes. Shared clients outside PentAGI can race a slot read. One server slot and a dedicated endpoint remain important.

Omitting the object preserves the legacy limits of 3,328 input tokens, up to 768 output tokens and a 60-second host deadline. To roll back, remove the workstation and assistance file settings before restarting the previous host in Manual mode. Keep the same state directory and domain binding. To resume legacy assistance, use its matching qualified model binding. No database migration is required.

## Evidence

In the [monitored test](integrations/urca/evidence/d7-64k/monitored.txt), a 56,730-token record yielded a 14,993-token standard input in 21.46 seconds and a full extended answer in 70.07 seconds. Both cited the correct evidence. The host recovered the same record after cancellation and the model slot became idle after 2.73 seconds. One synthetic inspection supplied all requests. Peak sampled desktop VRAM was 8,699 MiB. Minimum available host RAM was 19,351,544 KiB. Swap activity included 55,475 pages in and 24,334 pages out. QEMU host swap was 770,412 KiB before and 768,220 KiB after the test. These values cannot establish Windows paging or desktop responsiveness.

The [combined run](integrations/urca/evidence/d7-64k/combined.txt) checks cancellation and overlap in the same process. A read-only check of the Windows guest during the trial found REA 7.1.0 at the expected command path with no session open and no cleanup pending. Its start timestamp differed from the sealed D5 runtime binding. Live inspection requires a newly verified binding revision and a compatible project selection. Preserve the old journal for historical reads. This check did not dispatch an analysis.

The [earlier integrated trial](integrations/urca/evidence/d7-64k/integrated.txt) tested a 33,330-token record. The [loaded model evaluation](URCA_D7_LOADED_SERVER.md) covers the separate 30-minute workload and 128K comparison. The 60-second long-request target remains unmet for near-limit input even though the new deadline allows completion. The host keeps the smaller request as the default.

The race-enabled URCA, localmodel and qualification command tests passed, as did Go vet, 26 frontend tests, frontend type checking and [six mutation checks](integrations/urca/evidence/d7-64k/mutations.txt). The isolated Chrome recovery test retained one citation across restart without inference. The live guest workload, actual Windows responsiveness and signed-in rollback remain part of [final acceptance](URCA_FINAL_ACCEPTANCE_TEST_CASES.md).

Run `python3 -B integrations/urca/d7/verify.py` for offline verification. For a fresh synthetic trial with the idle local qwen-reasoning model on port 8080, run `python3 -B integrations/urca/d7/monitor64.py`. This uses the existing model and temporary test state, checks the slot size and exercises cancellation. The model must accept the temporary test credential. The existing listener accepts unauthenticated local requests and binds all interfaces. Use a private authenticated loopback endpoint before deploying private evidence.
