# Isolated URCA gateway probe

This is the U0.3.2 feasibility harness. It imports the Go MCP SDK directly and has its own module and caches. It does not import PentAGI's host, start REA, connect to a debugger/model/database, or implement the production domain server. The literal inputs and expected mappings come from [the contract examples](../../URCA_INITIAL_CONTRACT_EXAMPLES.json).

`gateway.json` selects one stateful Streamable HTTP target with conditional namespacing, no fallback list-cache policy, zero configured HTTP retries, ten-second route/header/body-idle timeouts, and disabled admin, metrics, readiness, database request logging and configured tracing export. These settings are identities of this experiment; authority, caching, failure recovery, session expiry and telemetry guarantees require their owning later probe units.

A fresh 32-byte session-encryption key is supplied only through the gateway container environment. Its value is excluded from configuration, transcripts and exported manifests, and the container is removed after the run. This is session encryption for a synthetic experiment, with caller authentication left to U0.3.3.

The runner creates a nonroot fixture container with `network=none`, then shares only its private network namespace with the gateway. All requests use that namespace's loopback interfaces on ports 18731 and 18732. No ports are published to the host. The containers have read-only roots, dropped capabilities, no-new-privileges, explicit CPU/memory/PID limits and 180-second lifetimes. Only the fixture has a writable output mount. No host Docker socket, host credentials or production mounts enter either container. The runner removes only the container IDs it created, including on failure. Retained build caches, binaries and transcripts stay in ignored `.local/` storage.

## Reproduce

Run from the repository root with Docker access and the existing Go 1.26.5 toolchain. If using another path to that exact Go version, substitute it explicitly. Dependencies need network access on first acquisition; the runtime probe has none.

```bash
export URCA_GO="$PWD/integrations/x64dbg/.local/toolchains/go/bin/go"
export GOTOOLCHAIN=local
export GOMODCACHE="$PWD/integrations/urca/.local/go-mod"
export GOCACHE="$PWD/integrations/urca/.local/go-cache"
docker pull docker.io/library/rust@sha256:1e626a07e55b67d7fe19de7a590519e0cf4b75cf3788b058fa75cf4d599d9b5a
python3 integrations/urca/build_gateway.py
cd integrations/urca
"$URCA_GO" mod download
CGO_ENABLED=0 "$URCA_GO" build -o .local/u032/urca-probe .
"$URCA_GO" test -race -count=1 ./...
"$URCA_GO" vet ./...
cd ../..
python3 integrations/urca/run_probe.py --output integrations/urca/.local/u032/reproduction
python3 integrations/urca/validate_probe.py integrations/urca/.local/u032/reproduction
python3 integrations/urca/check_mutations.py
```

`build_gateway.py` exports the exact selected commit if its U0.3.1 archive is absent, verifies the archive and selected inputs, and builds with Rust 1.100.0, `--locked`, the upstream release/default-feature profile, one job and a 12 GiB memory bound. The 4 GiB/two-job U0.3.1 recipe encountered a measured OOM failure; the larger bound is an explicit experiment adjustment. The build has a 30-minute deadline, requires 12 GiB free disk, and removes its owned container on completion or failure. Native tools and certificates come from the immutable builder. Missing dependencies or a failed compiler invocation are not wire compatibility evidence.

`run_probe.py --direct-only` runs just the fixture baseline. Every output directory must be new so evidence is not overwritten. `validate_probe.py` checks decoded results against literal expected facts and independently parses the captured HTTP JSON/SSE envelopes. It checks both numeric schemas and arguments/results, resource names/links/content, bounded catalog pagination, A/B normalization, exact evidence base64/digests/byte offsets, tool/protocol errors, request/result IDs and observation counters. Its source is separate from the fixture adapters.

`check_mutations.py` copies only the harness and examples into private throwaway trees. Each baseline/mutant runs with `-race` inside a network-disabled container bounded to 2 GiB, two CPUs and 120 seconds. It requires the baseline to pass and the public HTTP test to fail for changed paused state, decimal address, inventory coverage, uint64 result, evidence bytes and paging observation count. It never mutates the working source. Move an existing ignored `mutations/` output aside before repeating the sweep.

The fixture retains synthetic example bytes, not claimed original provider wire captures. Its counters count fixture handler dispatch and the defined synthetic observation boundary, not real debugger actions. The body/capture bounds are harness guards; failure and boundary enforcement by the gateway remain later measurements. Captured request bodies and responses contain synthetic data only, and session/auth headers are excluded from the transcript.
