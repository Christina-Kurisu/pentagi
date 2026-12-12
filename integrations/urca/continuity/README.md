# U0.3.4 execution and delivery fixture

This independent Go module reuses the pinned U0.3.2 gateway executable/runtime and U0.3.3's signed-origin/current-context pattern. It does not import PentAGI application code or change the earlier fixtures. JWT machinery is adapted from the authority fixture; the synthetic tokens additionally grant `manage_operations`, while the read-only token does not. The Go MCP SDK remains v1.9.0, JWT library v5.3.1 and Go toolchain 1.26.5.

The public MCP fixture offers provisional `operation.observe`, `operation.get`, `operation.cancel` and `evidence.read` tools. A separate `fixture.unprotected` diagnostic is a deliberately non-idempotent negative control, not a proposed canonical capability. All tools retain signed/current authority, context and effect admission. A counted private HTTP provider on loopback port 18730 supplies the synthetic effect boundary; the SDK fixture is on 18731 and gateway on 18732. The private provider credential is separate from the originating JWT and is not exported.

`operation.observe` binds the verified principal/project/client key to a SHA-256 commitment over the selected capability/version, context, payload and requested budget. Delivery waiting is not part of research intent. The accepted record is appended and synced before worker dispatch. Repeated identical intent returns the existing operation/attempt; conflicting payload or budget is refused. Operations, provider requests and effects have separate records. Inspection and retained evidence reads never call the provider. The ledger is a bounded, single-process experiment: there is no recovery loader, multi-process transaction protocol or production crash/restart guarantee.

The trusted fixture controls can hold work before dispatch or after an effect, fail intent/evidence writes, return a typed provider refusal, drop a provider reply after its effect, or suppress a fully prepared SDK reply with a closed connection/HTTP 503. These controls are outside model arguments and exposed only inside the owned private namespace. Provider-reply uncertainty quarantines the affected binding; a new client key or transport does not release it. The provider intentionally models work that can continue after an HTTP context ends. No debugger, VM, model endpoint or existing flow is used.

## Reproduce

From the repository root, with Docker and the existing identified gateway executable:

```bash
export URCA_GO="$PWD/integrations/x64dbg/.local/toolchains/go/bin/go"
export GOTOOLCHAIN=local
export GOMODCACHE="$PWD/integrations/urca/.local/go-mod"
export GOCACHE="$PWD/integrations/urca/.local/go-cache"
cd integrations/urca/continuity
"$URCA_GO" mod download
CGO_ENABLED=0 "$URCA_GO" build -o ../.local/u034/continuity-probe .
"$URCA_GO" test -race -count=1 ./...
"$URCA_GO" vet ./...
cd ../../..
python3 integrations/urca/continuity/run.py --output integrations/urca/.local/u034/reproduction-baseline
python3 integrations/urca/continuity/validate.py integrations/urca/.local/u034/reproduction-baseline
python3 integrations/urca/continuity/run.py --profile retry --output integrations/urca/.local/u034/reproduction-retry
python3 integrations/urca/continuity/validate.py integrations/urca/.local/u034/reproduction-retry
python3 integrations/urca/continuity/check_mutations.py --output integrations/urca/.local/u034/reproduction-mutations
```

Outputs must be new directories. The baseline has 69 measured cases; the retry comparison has nine. Both select one stateful target with conditional prefixing, no fallback list cache, private zero-TTL fixture hints, strict JWT validation and original-token passthrough. The baseline has zero configured HTTP retries; the comparison requests one retry for HTTP 503. The measured per-tool 503 paths did not automatically retry in either profile. A manual replay of the unprotected diagnostic does repeat its effect, including when the JSON-RPC ID and transport handle are unchanged.

The probe's gateway request/backend/response-idle settings are one second; the client transport bound is 15 seconds, with selected 200 ms and three-second wait contexts. Operation budgets are 50–5000 ms. The private provider HTTP client is bounded to five seconds and the held provider handler to six seconds. These are selected settings and observed cases, not qualified hard timing bounds. Phase elapsed times include connection setup/teardown. Request bodies are bounded to 16 KiB, client events to 64 KiB and the fixture to 64 operations; comprehensive limit qualification remains U0.3.5.

The runner uses `network=none` for the fixture and shares only that private namespace with the gateway. No host ports are published. Both containers are nonroot, read-only, capability-dropped, no-new-privileges, one CPU, 512 MiB, 128 PIDs and bounded to 240 seconds. It deletes only owned container IDs and temporary private-key/token/provider-key/session files. Public JWKS, projected results, token/session fingerprints, JSONL journals and synthetic evidence bytes remain. Logs/reports are scrubbed for owned credentials before private material is removed.

`fixture_test.go` drives the real SDK HTTP entry and counted HTTP provider. Its write-failure setup includes directory targets so a privileged test user cannot accidentally turn a failure case into a successful write. The mutation proof runs disposable source copies with `-race`, network disabled, two CPUs, 2 GiB and a 120-second deadline per container. It targets intent commit, deduplication/conflict, scoped lookup, dispatch authority, pending deadlines, uncertainty quarantine/outcome, retention axes and cancellation after start. No working source is mutated.

The retained bytes are the provider-supplied `record_text` encoded as UTF-8 after JSON decoding, not original HTTP response bytes. SHA-256 identifies that exact representation. Private observation counters are harness evidence, not facts disclosed by a domain operation whose provider reply is unknown. Transport cancellation, operation cancellation requested and verified native stop remain different facts. There is no configured alternate provider/target, native-stop mechanism, arbitrary failover qualification, restart recovery or production persistence selection in this module.
