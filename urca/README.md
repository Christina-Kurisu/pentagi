# URCA independent mock core

This Go module implements the U2 private single-host research-domain core independently of PentAGI. It exposes `runtime_status_observe`, `runtime_modules_observe`, `evidence_read`, `operation_get` and `operation_cancel` over authenticated MCP `2025-11-25`, backed by private single-writer SQLite and two differently shaped supplied fixtures. The [stage report](../URCA_U2_COMPLETION.md) and [validation](../URCA_U2_COMPLETION_VALIDATION.json) identify the measured source, binaries and checks. Real agentgateway routing, REA/native integration, host/model delivery and adoption retain their U3/U4/U5/U7 gates.

## Build and verify

Use Go 1.26.5 and a working C compiler with CGO enabled. Dependencies and checksums are pinned in `go.mod`/`go.sum`; their source licenses are copied under `licenses/`. The measured SQLite amalgamation is 3.46.1 through go-sqlite3 1.14.24. This source/native build qualification does not qualify arbitrary compiler, SQLite, filesystem or deployment changes.

```sh
cd urca
go mod download
CGO_ENABLED=1 go build -trimpath -o bin/urcad ./cmd/urcad
CGO_ENABLED=1 go build -trimpath -o bin/urcactl ./cmd/urcactl
go test -race -count=1 -timeout=90s ./...
go vet ./...
```

Tests use disposable private state, synthetic RSA keys, loopback/Unix sockets and owned child processes. The process-kill tests exercise pending and fenced interruption; they never use an existing provider, VM, model, deployment credential or application database. The Codex sandbox required local-socket permission for these tests. From repository root, `python3 integrations/urca/runtime/verify.py` checks saved source/evidence identities without starting services or replaying observations.

## Operator use

Start a new explicitly owned state directory on the supported local persistent-volume profile:

```sh
bin/urcad --state ./private-state --installation installation-a --listen 127.0.0.1:18740
```

The daemon creates/validates a 0700 state directory, 0600 files, an exclusive writer lock, WAL/FULL/foreign-key settings and integrity/schema checks. It refuses non-loopback public addresses and unexpected state/socket ownership. Its management socket is `private-state/management.sock`, mode 0600, and accepts only the dedicated service/operator UID verified with `SO_PEERCRED`. Same-UID processes share this trust boundary. Verified stale sockets can be replaced after writer-lock acquisition; arbitrary existing paths are refused. No TCP management, browser enrollment, raw provider tools, model sink or signing-key configuration is exposed by the daemon.

Provision the exact records from the versioned management contract through `urcactl manage --socket ./private-state/management.sock`, supplying one JSON request on standard input. Provision projects/artifacts, targets, execution/session records, coordination/resources, fixed qualified bindings, public keys, principals and narrowed grants in dependency order. The initial compiled registrations are `fixture-a` / `qualification-a` and `fixture-b` / `qualification-b`; both require explicit unverified-native permission and all declared actual effects. Unknown native correspondence uses the installation's conservative shared coordination domain.

`urcactl key-generate --key /private/operator/issuer.pem` creates a new 0600 operator RSA key with exclusive creation. Keep it outside the daemon's state/container. `urcactl token-issue --key /private/operator/issuer.pem --kid <provisioned-kid>` signs a closed claims object supplied on standard input; construct it from the current provisioned principal/grant and narrow its scope. The domain independently enforces installation issuer/audience, RS256 public-key allowlist, integer times, a maximum 300-second lifetime with zero leeway, and current key/JTI/principal/grant state on every applicable request and dispatch fence. Signing a wider or stale claims object grants no additional authority. There is no unattended issuer/broker or token exchange service.

The catalog carries canonical identity, raw schema digest, explicit input-definition/profile and a separately committed SDK projection. Discovery does not automatically approve a schema or admit work. Catalogs are private with zero TTL; current scope is rechecked for discovery/invocation, and SDK sessions are bound to verified origin/grant/scope. Clients must approve the actual `catalog-u2.json` profile, preserve original tokens and disable automatic research retries. The first-page evidence-selector addition has an explicit [revision/profile record](contracts/v0/U2_PROFILE.md); all frozen U1 artifacts remain unchanged.

## Continuity and bounds

The immutable key namespace is the exact issuer/subject/project/key tuple, encoded unambiguously for the store. Intent bytes use the frozen `urca-intent-v1` codec; existing keys are compared before fresh live readiness and quota checks. Defaults, requested bounds, context and capability/schema identity are committed; credentials, wait preferences and transport handles are excluded. One serialized transaction admits an intent; a separate current check commits its dispatch fence before provider work. Fenced execution and effects start as unknown. Identical concurrent submissions and lost replies return the same operation without another fixture effect.

Pending restart/cancellation is not-started. Fenced restart/unknown completion is quarantined across fresh keys, resource aliases and providers. Known execution, semantic validity, retention and receipt remain independent. A malformed known provider result cannot become not-started execution; failed terminal persistence reports continuity failure and preserves the fence/quarantine. Management status exposes reconciliation required, cleanup ownership remains explicit/unverified, and review acceptance never clears quarantine or claims native idle/stop. Actual native release dispositions remain unqualified.

The initial store has 64 durable research reservations, no automatic key pruning, one MiB per representation and 64 MiB logical retained BLOB bytes. At research capacity, authorized historical lookup/cancellation/read remain available. Metadata and BLOBs commit together; failure cannot invent an evidence reference. Evidence reads serve immutable local bytes only, support bounded base64 byte pages and digest/representation pinning, and perform no target/provider work. The supplied 258-byte source is preserved exactly, including its wide raw integer and Unicode. Logical quotas do not promise a database-file, WAL or process-memory bound.

Control JSON is limited to 16384 original bytes with duplicate-key, numeric-lexeme, Unicode and structural budgets. Original headers are bounded at 8192 bytes; ambiguous duplicate control headers are refused. Complete replies are bounded at 65536 bytes, including duplicated MCP content. The operation/provider budget is at most five seconds, queued time consumes it, and monotonic in-process deadlines complement the persisted fail-closed clock watermark. Client, gateway and native cancellation are separate facts. Public request handling and worker queues are bounded; unsupported streaming/callback/native control is not inferred from the SDK.

The first result sink is the authenticated authorized operator request. Private audit retains bounded actor/action/revision references and admitted authority provenance; operational body/session/token logging and admin/stat listeners are disabled. Stopping this core does not authorize terminating operator-owned native processes. Backups, deployment mounts, gateway ingress/cache/telemetry, real native cleanup and model/conversation-bound disclosure require their owning later acceptance.
