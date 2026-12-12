# U1.1 vocabulary qualification harness

The contract-only package is [urca/contracts/v0](../../../urca/contracts/v0/compatibility.md). `wire.py` is a bounded reference decoder for this profile, not a replacement MCP implementation. `wire_test.py` drives its public byte entry and schema definitions with independent literal vectors and integer-arithmetic oracles. `check.py` verifies raw artifact commitments and the restricted schema profile, then compares Python JSON Schema decisions against the selected SDK's Go schema engine after an SDK tool-schema serialization roundtrip. That diagnostic schema carrier is not a registered MCP tool or server.

The Python engine is jsonschema 4.26.0. The independent Go diagnostic module uses Go 1.26.5, Go MCP SDK v1.9.0 and its existing jsonschema-go v0.4.3 dependency. It shares no module with the future server or PentAGI application. Its Go executable is built with the race detector; no live listener, provider, model, Docker resource or private credential is used. Preserve the actual SDK/dependency notices and pinned module checksums.

From the repository root, using the existing pinned toolchain/cache and Python environment:

```bash
export URCA_GO="$PWD/integrations/x64dbg/.local/toolchains/go/bin/go"
export GOTOOLCHAIN=local GOPROXY=off
export GOMODCACHE="$PWD/integrations/urca/.local/go-mod"
export GOCACHE="$PWD/integrations/urca/.local/go-cache"
"$URCA_GO" -C integrations/urca/vocabulary build -race -o ../.local/u11/vocabulary-sdk-check .
"$URCA_GO" -C integrations/urca/vocabulary vet ./...
python3 -m unittest discover -s integrations/urca/vocabulary -p 'wire_test.py' -v
python3 integrations/urca/vocabulary/check.py --output integrations/urca/.local/u11/checks.json
python3 integrations/urca/vocabulary/check_mutations.py --output integrations/urca/.local/u11/reproduction-mutations
python3 integrations/urca/vocabulary/verify.py
```

Mutation output directories must be new. Tests reject broken raw-input guards and schema range/identity/closed-object behavior in disposable copies. Each child has its own process group, 512 MiB address-space limit, 20 CPU seconds and 30-second wall deadline; timeouts kill the owned process group. No working schema or source is mutated. These tests use no dates or local timezone.

`--check-package-only` checks only commitments/profile shape, with an explicitly narrower result. It cannot close U1.1 or replace the full two-engine run. Raw schemas are committed as exact file bytes; SDK-projected schema bytes have a separately recorded digest. Actual capability schemas, token/context/intent semantics, original-client ingress enforcement and full server/gateway runtime qualification remain later work.
