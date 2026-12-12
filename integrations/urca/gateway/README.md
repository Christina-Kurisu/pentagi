# Qualified private U3 route

The supported local route is an authenticated client → `urcaroute` original-wire ingress (`127.0.0.1:18740`) → the unchanged pinned agentgateway (`127.0.0.1:18742`) → the actual domain MCP adapter (`127.0.0.1:18741`). Ingress and domain share the existing application and private single-writer SQLite store. Private Unix management remains separate. The composition imports no PentAGI or REA code and does not execute tools in the ingress adapter. [Stage completion](../../../URCA_U3_COMPLETION.md) and [validation](../../../URCA_U3_COMPLETION_VALIDATION.json) identify the accepted source, binaries, configuration and measurements.

## Build and acceptance

Build from `urca/` with the existing pinned Go 1.26.5 dependencies, CGO and C compiler:

```sh
CGO_ENABLED=1 go build -trimpath -o bin/urcaroute ./cmd/urcaroute
CGO_ENABLED=1 go build -trimpath -o bin/urcactl ./cmd/urcactl
```

The gateway is the previously source-built executable from revision `51882729b20d7b99d4197551457bce75c2ba89dc`, binary SHA-256 `b11210c085a4e7a64b7231081d32152ee320c0f1286d3b54fa36c777c2ec9e32`, Rust 1.100.0, release Linux amd64, aws-lc-rs without FIPS qualification. Use [the existing pinned build recipe](../build_gateway.py) when the executable is absent. A different binary, configuration or schema profile needs affected qualification again. Neither an arbitrary release image nor the clean sibling checkout alone identifies the measured executable.

The [namespace runner](run.py) uses the actual binary, current domain core, new SQLite state and synthetic RSA material. It requires Linux user/network namespaces, `ip`, `ss`, Python, OpenSSL and the ignored local build locations established by U0/U2. It explicitly brings up only loopback, verifies the namespace interface inventory, starts only owned process groups and removes them and private state in `finally`. The run intentionally waits for the real one-minute ingress-session lifetime. Docker is not required and was unavailable during this qualification. This is a measured namespace profile; resource limits, container images, read-only mounts and adoption remain U7 work.

```sh
python3 integrations/urca/gateway/run.py --output /tmp/new-u3-evidence
python3 integrations/urca/gateway/check_evidence.py --evidence /tmp/new-u3-evidence
python3 integrations/urca/gateway/check_mutations.py --output /tmp/new-u3-mutations
python3 integrations/urca/gateway/verify.py
```

For tests from `urca/`, set `URCA_U3_GATEWAY_BINARY` to the absolute measured gateway path, then run `CGO_ENABLED=1 go test -race -count=1 -timeout=90s ./...`. Without that variable, the seven actual-gateway continuity subcases explicitly skip; the saved U3 acceptance includes them. Ordinary unit tests use their own disposable loopback servers. No existing model, credential, VM or lab state participates.

## Operator-owned deployment

Run the three loopback listeners in one private network namespace under the dedicated service/operator UID. Co-resident processes and that UID are trusted and can reach the internal gateway/domain ports; those ports are not a separate authority boundary. The namespace has no external interface or published host port. A production host connector or remote listener is not configured by U3. The qualified client is inside the same private namespace. Keep ordinary PentAGI compose and debugger/provider labs separate.

Inside the namespace, enable loopback and start `urcaroute --state /private/urca-state --installation installation-a`. It creates/validates the private state and `management.sock`. Provision current context, public keys, principals and narrowed grants using the [U2 management/issuance runbook](../../../urca/README.md). The signing key belongs outside the service state and is not a gateway/domain configuration input. Export only the matching public JWK set to a private operator-controlled file.

Copy [gateway.json](gateway.json) to an owned private configuration, replace `@JWKS@` with that public file's absolute path, and start the pinned executable with `-f /private/gateway.json`. Supply a new random 32-byte hexadecimal `SESSION_KEY` through the process environment; do not print it or store it in exported evidence. The template is explicitly installation-a scoped. An operator selecting another installation must change both issuer and audience to the provisioned domain's exact values and requalify that deployment. Keep the template's one canonical target, stateful mode, conditional names, fail-closed mode, zero retries, absent fallback cache, 10-second gateway timeout and disabled access logs/database/OTLP/admin/stats/readiness listeners.

Connect only to the ingress `/mcp`. Clients explicitly select MCP `2025-11-25`, advertise no roots/sampling/elicitation/callback capability, use a 15-second request budget and disable automatic research retries. The generic Go acceptance client allows 20 seconds overall for its sequence and ten seconds per HTTP request, with no automatic retry. SDK 1.9.0's default roots advertisement is refused; set a non-nil empty `ClientCapabilities` value. A transport error carries no instruction to repeat an observation under a fresh key.

## Enforced boundaries

Ingress checks the original complete control JSON before gateway reserialization: 16384 decoded HTTP entity bytes, safe integer lexemes, unique decoded object keys, exact Unicode, one object and structural budgets. Chunked transfer cannot evade the entity-byte limit. Compression and unsupported protocol/capability/method/provider/control paths are refused. The original listener bounds headers at 8192 bytes and rejects duplicate authorization/content-length fields. Full upstream response/SSE framing is buffered under 65536 bytes, decoded only as one bounded JSON-RPC envelope and returned as bounded JSON. Streaming/resumption and arbitrary events remain unsupported. Bounded request concurrency and a 256-entry local session registry refuse excess work; logical bounds do not promise a whole-process memory or database-file limit.

Every request authenticates against current domain authority. The in-memory registry binds a digest of each gateway session to issuer, subject, principal/grant revision and exact narrowed scope for at most one minute. Token renewal with unchanged authority may reuse that binding; changed authority, expiry or process restart requires explicit initialization. Current authority is checked again before delivery. This does not atomically recall a provider effect when a grant changes after its durable dispatch fence.

The adapter accepts only the five approved aliases and exact embedded SDK input projections from `catalog-u2.json`. It rejects unexpected/missing/duplicate names, schema drift and paging. It restores the separately approved raw schema/profile metadata, private zero-TTL hints and only the current visible subset; gateway-discovered metadata is never approval. Initialization advertises only the supported tools capability. This is an explicit route projection because the pinned gateway transforms metadata and capabilities. It preserves the frozen U1/U2 contracts and adds no canonical operation vocabulary.

The domain repeats authority, schema, intent, context, effects, quota and coordination checks. A completed observation and retained bytes survive lost receipts and explicit reconnect/reload/restart. Before-fence cancellation proves no effect; after-fence cancellation records a request and eventual facts. Uncertain completion remains unknown/quarantined across fresh keys. Neither HTTP timeout, gateway termination, cancellation nor session expiry proves native idle, stop, release or migration. An operator reconciliation review cannot silently release quarantine.

## Sinks, changes and recovery

The selected runtime disables access/body logs, request-log storage, OTLP and admin/stat listeners. Qualification scans actual operational logs for argument, evidence, credential and session markers before export; it checks listener/file inventories and uses injected body/bearer leaks as negative controls. Authorized research records/evidence are retained in SQLite and authorized client replies are an intended sink. This is scoped absence evidence for the selected profile, not permission to enable metadata telemetry: U0 demonstrated raw session disclosure even in its metadata profile.

Configuration and public-key files are trusted operator inputs. The actual file watcher is measured by changing the route match, observing refusal, restoring the selected configuration and recovering the same immutable operation. Any change to targets, cache, logging/export expressions, keys, schema identity or session key must be reviewed as a new deployment input. Invalid/unavailable upstream responses refuse with constant codes; arbitrary gateway response bodies are not copied into public errors.

Stop only owned gateway and route processes. Preserve the whole private state and every admitted key/fence/quarantine; restarting is not a cleanup disposition. Actual native ownership/release proof belongs to U4, host/model destinations and delegated issuance to U5, and backups/adoption to U7. Do not delete or copy only a live main SQLite file as a recovery shortcut.
