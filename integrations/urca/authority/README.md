# U0.3.3 authority and context fixture

This independent Go module extends the isolated URCA experiment without changing the U0.3.2 source/artifacts. It reuses the pinned gateway executable, Rust runtime image, Go 1.26.5 and MCP SDK v1.9.0. JWT creation/verification uses `github.com/golang-jwt/jwt/v5 v5.3.1`; the fixture generates its own ephemeral RSA key and synthetic bearer tokens. This selects an experiment carrier, not a production identity or domain-server implementation.

The gateway verifies JWT signature, issuer, audience, expiry/not-before and required registered claims in strict mode. It preserves the verified token and uses backend passthrough to the one fixture target. The fixture independently verifies the signature/issuer/audience/expiry/not-before and resolves current principal/project/context/grant state. Tool admission checks project, research session, binding/context revision, effect grant and record ownership before the counted observation boundary. Caller headers and body assertions cannot supply verified authority. The SDK transport's `TokenInfo.UserID` includes issuer, principal, project and both revisions; this is an explicit fixture-side session-binding setting.

The four-tool catalog includes a principal-specific tool and synthetic scope markers. The default profile uses a 20-second private fallback cache partitioned by verified issuer/subject/project/context/grant claims. `--no-cache` omits only that fallback policy; the fixture still sends private, zero-TTL hints. The measurements show why revocation-sensitive catalogs cannot rely on the default profile's warm entries. Omitting fallback caching is not a general switch that disables server-advertised public positive-TTL caching.

The runner gives the fixture `network=none` and shares only its private loopback namespace with the gateway. No ports are published. Both processes run nonroot with read-only roots, dropped capabilities, no-new-privileges, one CPU, 512 MiB, 128 PIDs and 240-second outer deadlines. Only fixture output is writable; gateway configuration/JWKS mounts are read-only. A fresh AES session key enters the gateway environment only. The fixture's `/state` and `/control` endpoints are trusted experiment controls in this closed namespace, not a production management API.

## Run

From the repository root, using the already qualified gateway binary:

```bash
export URCA_GO="$PWD/integrations/x64dbg/.local/toolchains/go/bin/go"
export GOTOOLCHAIN=local
export GOMODCACHE="$PWD/integrations/urca/.local/go-mod"
export GOCACHE="$PWD/integrations/urca/.local/go-cache"
cd integrations/urca/authority
"$URCA_GO" mod download
CGO_ENABLED=0 "$URCA_GO" build -o ../.local/u033/authority-probe .
"$URCA_GO" test -race -count=1 ./...
"$URCA_GO" vet ./...
cd ../../..
python3 integrations/urca/authority/run.py --output integrations/urca/.local/u033/reproduction-scoped
python3 integrations/urca/authority/validate.py integrations/urca/.local/u033/reproduction-scoped
python3 integrations/urca/authority/run.py --no-cache --output integrations/urca/.local/u033/reproduction-no-fallback
python3 integrations/urca/authority/validate.py integrations/urca/.local/u033/reproduction-no-fallback
python3 integrations/urca/authority/check_mutations.py --output integrations/urca/.local/u033/reproduction-mutations
```

Use fresh output directories. The initial setup needs the pinned Go dependencies; runtime containers have no external network. Each profile executes sixty scenarios, including an eight-second idle interval and an additional 48-second idle interval. The gateway TTL is five seconds and the fixture SDK session timeout is 45 seconds. These measurements describe the observed session behavior; they are not a hard access-expiry or native-stop contract.

The client uses the SDK for normal calls and bounded raw HTTP requests for forged credentials, deliberately reused transport handles, GET/DELETE and independent revocation requests. The validator compares literal actors, scope markers, error classes, retained bytes and counter deltas, then correlates original-token SHA-256 identities with the fixture's verified observation audit. Bearer values, private signing keys, raw session handles and AES session keys are excluded from exported evidence. The runner removes owned containers and deletes the temporary private-key/token/session files even on failure. Logs are projected through owned-credential redaction; public JWKS, synthetic results and token fingerprints remain.

`check_mutations.py` copies only this module into disposable trees and runs the public HTTP test with `-race` under a two-CPU/2 GiB/120-second bound in network-disabled containers. It requires failures for removed audience validation, removed current-grant enforcement, research-session mismatch, record ownership, observation-effect grant, unknown authority fields and SDK user binding. Each mutant has its own process/container and cleanup. The grant mutant removes both independently enforced grant comparisons so the revoked behavior is actually broken.

The fixed fixture contexts and in-memory retained records survive transport reconnection/idle expiry during a run. They are not durable domain persistence, native debugger generations or provider attestations. This fixture does not implement operation idempotency/replay recovery, delegation chains, gateway-only deployment, signing-key rotation, arbitrary multi-tenant cache-key encoding, public positive-TTL cache behavior or server-initiated message forwarding. Those guarantees need their own owning work.
