# U0.3.5 sink and boundary probe

This independent harness reuses the frozen U0.3.2 gateway executable and U0.3.4 continuity fixture executable. It changes neither earlier module nor the application. Python drives raw MCP HTTP requests; the standard-library Go executable receives private OTLP HTTP/protobuf logs and traces. The collector records bytes before any projection, accepts one MiB per request and at most 64 requests/eight MiB total, and exposes only owned loopback port 18736. It is a diagnostic sink, not a production telemetry service.

Three profiles use one target, strict original JWT passthrough, current fixture context, private zero-TTL catalog hints, no fallback cache, zero gateway retries and a 60-second gateway session setting. `minimal` retains the U0.3.4 sink-disabled profile and measures the fixture's request, argument, budget and operation-count bounds. `metadata` enables info-level stdout, SQLite request logging, private admin/stats/readiness listeners and local OTLP logs/traces, adding only the selected tool name. `capture` adds explicit CEL expressions for tool arguments, results and authorization to stdout, logs and traces. It is a synthetic exposure positive control, not an approved deployment profile. An enabled metadata sink can contain raw transport-session identifiers.

The provider's synthetic evidence text derives from the marker-bearing client key. Its exact byte sequence and SHA-256 are checked independently after `evidence.read`. An argument-only marker distinguishes request-body capture. The two callers and an expired token exercise rejected disclosures. Limits are measured through both direct fixture HTTP and gateway HTTP; request padding distinguishes original client bytes from reserialized upstream bytes. Filling 64 operations tests rejection of a new intent and continued duplicate/read access without new provider work.

Each run owns three nonroot, read-only, capability-dropped containers in one `network=none` namespace, with no host ports or Docker socket mounts. Each container has one CPU, 512 MiB, 128 PIDs, a 240-second watchdog and a five-MiB rotated stdout log. Gateway export batches are bounded to 32 records/256 KiB and the queue to 128 records/one MiB; these are selected settings, not qualified worst-case bounds. HTTP reads have a five-second/one-MiB capture limit. The body tests do not qualify arbitrary streaming, compressed bodies or headers.

The runner counts owned bearer/session/provider/signing/AES material found in selected captures before redaction. It exports scrubbed JSON, projected printable protobuf strings, raw OTLP length/digest and hit counts. These projections are not complete OTLP decodes or byte-preserving protobuf captures. Raw protobuf and SQLite files, private key/token/provider files and owned containers are removed. Public JWKS, synthetic evidence, projected captures, independent fixture/provider ledgers and exact configurations remain. Hashes on raw private telemetry identify the receipt; exported files have their own artifact hashes in the milestone manifest.

## Reproduce

From the repository root, with the identified Docker runtime image, gateway and continuity fixture already available:

```bash
export URCA_GO="$PWD/integrations/x64dbg/.local/toolchains/go/bin/go"
export GOTOOLCHAIN=local
export GOCACHE="$PWD/integrations/urca/.local/go-cache"
CGO_ENABLED=0 "$URCA_GO" -C integrations/urca/sinks build -o ../.local/u035/sink-collector .
"$URCA_GO" -C integrations/urca/sinks test -race -count=1 ./...
"$URCA_GO" -C integrations/urca/sinks vet ./...
python3 integrations/urca/sinks/run.py --profile minimal --output integrations/urca/.local/u035/reproduction-minimal
python3 integrations/urca/sinks/run.py --profile metadata --output integrations/urca/.local/u035/reproduction-metadata
python3 integrations/urca/sinks/run.py --profile capture --output integrations/urca/.local/u035/reproduction-capture
python3 integrations/urca/sinks/validate.py integrations/urca/.local/u035/reproduction-minimal
python3 integrations/urca/sinks/validate.py integrations/urca/.local/u035/reproduction-metadata
python3 integrations/urca/sinks/validate.py integrations/urca/.local/u035/reproduction-capture
python3 integrations/urca/sinks/check_mutations.py --output integrations/urca/.local/u035/reproduction-mutations
python3 integrations/urca/sinks/check_evidence.py integrations/urca/evidence/u035
```

Output directories must be new. The collector has no third-party module dependencies. `main_test.go` checks capture byte/path fidelity, the one-MiB request, 64-request/eight-MiB capacities, write failure and method/path admission through its public HTTP handler. Six production-source mutations are tested only in disposable, network-disabled, memory/time-bounded copies. The evidence checker separately demonstrates that eight altered measurements are rejected. No test uses the local timezone or changes production source in place.

No model endpoint, conversation, native target, debugger, memory store or external telemetry collector is configured or exercised. The empty MCP SQLite search is a measured limitation of this pinned route and binary, not proof that the database cannot hold sensitive data on other paths. Large retained representations, candidate evidence-page maxima, SDK event overflow, model context fit, restart recovery and hard deadline/resource guarantees remain unqualified. U0.4 owns the implementation/trust choices; U1/U3 own enforceable contract and deployment limits.
