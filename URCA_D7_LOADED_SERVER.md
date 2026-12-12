# D7 loaded model evaluation

The 64K profile is the measured candidate for interactive use. Large contexts need a separate latency budget. PentAGI still enforces 3,328 rendered input tokens, 768 output tokens and a 60-second request deadline. A server context setting alone cannot enlarge the application budget.

## Method

One 6 GiB QEMU guest was running alongside Qwen4-35B-A3B-Uncensored Q4_K_M, served by llama.cpp b13024-2ed8d0971 with one slot and reasoning on. The test used synthetic prompts. The short and medium requests used a fresh reference per request at approximately 74 and 1,829 prompt tokens. The longer tests placed one reference a third of the way into repetitive filler. This demonstrates simple retrieval, without establishing accuracy on complex documents. GPU memory is the sampled total for the desktop. Host swap counters include all applications.

| Measurement | Initial 32,000 | 65,536 |
| --- | ---: | ---: |
| Completed timed extraction requests in comparison | 17 | 59 |
| Exact reference matches | 17 | 59 |
| Median short completion | 2.97 s | 1.94 s |
| Median medium completion | 5.60 s | 3.81 s |
| Maximum medium time to first visible content | 6.73 s | 4.09 s |
| Peak sampled GPU use | 11,447 MiB | 8,872 MiB |
| Cancellation to idle | 305 ms | 152 ms |

The [32K run](integrations/urca/evidence/d7-loaded/samples.jsonl) was interrupted when the model was switched. Only the first 570 seconds were used for comparison to exclude the transition. That profile used automatic fit. The [64K stability run](integrations/urca/evidence/d7-loaded/64k-soak.jsonl) completed 1,800 seconds with one synthetic request every 30 seconds, including one cancellation. It used Flash Attention, Q8_0 K and V, CPU MoE with 4,096 MiB expert cache and zero CPU share, GPU layers 99, fit off, mmap with lazy loading, CPU per-layer token embeddings, batch 1,024, microbatch 512, six generation threads and twelve batch threads. Multiple settings changed together, so the measurements cannot isolate the effect of context size.

The 64K stability run recorded at least 18,850,468 KiB available RAM, 87,609 pages swapped in, 101,394 swapped out and 34.35 seconds of accumulated system-wide full I/O pressure. REA responded to six handshakes in 4–10 ms. There was no guest agent to measure in-guest paging or desktop responsiveness. CPU and memory pressure during an actual provider analysis remain open.

## Separate checks

The [integrated host test](integrations/urca/evidence/d7-loaded/integrated.txt) used the 32K configuration with a temporary alias and endpoint override. It returned three cited answers and rejected an overlapping request. The [limit tests](integrations/urca/evidence/d7-loaded/limits.txt) used an isolated pending operation, oversized question and simulated model outage. The [browser test](integrations/urca/evidence/d7-loaded/browser.txt) restarted disposable components and recovered the same citation. This does not establish signed-in live recovery, guest behavior during provider activity or production rollback.

The [64K measurements](integrations/urca/evidence/d7-loaded/64k.jsonl) captured three uncached 1,784-token prompts with 96 generated tokens. Median decode speed was 43.88 tokens/s and median prefill was 797.34 tokens/s. Extraction was correct at 8,096 tokens in 16.07 seconds and at 64,928 tokens in 86.02 seconds. The initial harness failed after these measurements when starting a cancellation check. The full stability test restarted independently after fixing the missing cancellation event.

The server listened on all interfaces and accepted unauthenticated local requests. External reachability was not tested. For local-only deployment bind to 127.0.0.1 and configure a private API key before using private evidence.

## Comparison with the 131,072-token profile

The [128K run](integrations/urca/evidence/d7-loaded/128k.jsonl) used the same model, one slot, Q8_0 KV caches and Flash Attention. The expert cache fell from 4,096 to 3,072 MiB and the prompt RAM cache from 1,024 to 512 MiB. This comparison therefore applies to the two supplied configurations. The 128K profile did not receive a separate 30-minute stability test.

| Metric | 64K | 128K |
| --- | ---: | ---: |
| Median prompt speed over three matched tests | 797.34 tokens/s | 778.78 tokens/s |
| Median generation speed over three matched tests | 43.88 tokens/s | 38.39 tokens/s |
| 8,096-token prompt, correct reference | 16.07 s | 16.00 s |
| Near-capacity prompt, correct reference | 64,928 tokens in 86.02 s | 130,466 tokens in 180.90 s |
| Maximum sampled desktop GPU usage during the benchmark | 8,850 MiB | 8,851 MiB |

Prefer the tested 64K configuration for interactive work. Its median generation rate was about 14% higher. Use 128K for tasks requiring more than 64K input and a separate long-running path with a suitable response budget. The near-capacity tests used different input sizes and do not measure relative speed at equal load. Both exceed the 60-second host deadline. No deployment defaults were changed.

The initial 32K test file contains the transition to the next model. Use only samples before 570 seconds. Run `python3 integrations/urca/d7/loaded_summary.py samples` or `python3 integrations/urca/d7/loaded_summary.py 64k-soak` to summarize the two stability traces. The 64K and 128K raw files record the shared performance tests. The workload tests use synthetic strings and cannot establish accuracy on arbitrary long documents.
