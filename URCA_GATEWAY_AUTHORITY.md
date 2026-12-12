# URCA U0.3.3: authority and context isolation

Status: complete for the isolated feasibility unit, with measured limitations, on 2026-12-10. [The validation manifest](URCA_GATEWAY_AUTHORITY_VALIDATION.json) identifies the artifacts, two configuration profiles, sixty scenarios per profile, counters, credential-free evidence and cleanup. U0.3 remains in progress; U0.3.4 execution/delivery continuity is next. The [U0.3.2 wire report](URCA_GATEWAY_COMPATIBILITY.md) retains its original scope and limitations.

## Selected trust profile and ownership

The experiment reuses the U0.3.2 executable at gateway source `51882729b20d7b99d4197551457bce75c2ba89dc`, binary SHA-256 `b11210c085a4e7a64b7231081d32152ee320c0f1286d3b54fa36c777c2ec9e32`, in its pinned Rust builder/runtime image. No gateway rebuild or sibling source change was needed. [The separate authority module](integrations/urca/authority/README.md) uses the Go MCP SDK v1.9.0 and JWT library v5.3.1 with the existing Go 1.26.5 toolchain. U0.3.2's source and exported evidence remain unchanged.

Each run generates a private RSA key, public JWKS and short-lived synthetic tokens. The issuer is `https://urca.invalid/issuer`, the intended audience is `urn:urca:fixture`, and the two originating principals are `alice` and `bob`. Their independently provisioned contexts are `project-a`/`research-a` and `project-b`/`research-b`. Context, grant and binding revisions are strings. Alice's grant/context transitions are applied explicitly through the trusted fixture controller; reconnecting a transport never provisions a research context or resets policy.

The gateway's strict JWT policy validates signatures and configured claims, preserves the validated token, and forwards it to the sole intended fixture target through `backendAuth.passthrough`. The fixture independently verifies signed authority, current project/context/grant state, body context, permitted effects and retained-record ownership. The exact original token fingerprint at every accepted observation matches the client token identity. No subject/project header or model body is trusted to create authority. This demonstrates one jointly trusted synthetic issuer/audience profile; it does not select production JWTs, token exchange, delegation, gateway attestation or provider credentials.

The fixture explicitly sets the SDK `TokenInfo.UserID` to issuer, principal, project, context revision and grant revision. This makes fixture transport reuse sensitive to those values. The gateway's encrypted session handle alone is not that authority binding. Direct fixture access also requires valid signed/current domain authority and rejects wrong scope; the experiment does not deploy a gateway-only network path or mirror every additional gateway communication rule into the domain.

## Measured cases

| Boundary | Result in both profiles |
| --- | --- |
| Valid callers | Alice and Bob receive distinct scoped observations, evidence and operation references; valid operation reads are positive controls |
| Invalid credentials | Wrong audience, wrong issuer, expired token, future not-before, missing expiry, forged signature and absent token return gateway `401` before a fixture request |
| Forged identity | Caller-supplied authority fields are refused; forged headers without a token are refused; Bob with headers asserting Alice still produces only a Bob/project-b observation |
| Domain authority | A validly signed Alice token claiming Bob's project passes gateway signature validation but is refused by the fixture's current-authority check |
| Scoped admission | Cross-project/research-session calls, stale binding/context, cross-evidence and cross-operation references are refused without admitted fixture work or observations |
| Narrow effects | A read-only token cannot observe; it can retrieve the original retained bytes without another observation |
| Revocation | After Alice's grant revision changes, separate observation, evidence and operation HTTP requests each reach fixture authentication and return `401`; no client-side closed-connection result substitutes for those probes |
| Current grants and records | A fresh grant can retrieve earlier evidence under the same authorized context, without re-observation; changed context denies the earlier context's records |
| Transport reuse | Bob's use of Alice's handle for a tool call or GET is rejected with `403`; changing grant revision and reusing the old handle is also rejected by the fixture-side SDK binding |
| Live reload | Once applied, a route authorization change denies Bob before fixture access, while Alice remains allowed; restoring the route permits Bob; Alice's old domain grant stays invalid after reload |
| Counters | Each profile records ten authorized synthetic observations, three retained-evidence reads and two operation reads; denied work adds no dispatch or observation |

The fixture's successful observations include the two caller controls, one authorized direct observation, the forged-header identity control, fresh-grant/context observations, reload allow/restore controls and two explicitly requested idle/reconnect observations. The fixture audit independently records the contiguous count and verified token/principal/context at each boundary. These counts describe the synthetic observation boundary, not real debugger subcalls or native effects.

## Catalog and cache comparison

[The scoped-cache profile](integrations/urca/evidence/u033/scoped-cache/config-initial.json) has a 20-second fallback TTL partitioned by verified issuer, subject, project, context revision and grant revision. The fixture marks replies private with zero TTL. Each actor's first list reaches the fixture; the repeat is a cache hit. Alice/Bob scope markers remain separate. Fresh grant and context revisions both produce a new upstream list with the new signed marker.

That partitioning does not make the gateway aware of domain revocation. Alice's warm catalog still returns the old grant marker after the fixture has revoked it, without another fixture authentication check. Tool execution and retained-record access remain denied by the independent domain gate. A private catalog whose disclosure must follow current domain revocation cannot use this cache behavior without an additional current-authority mechanism.

[The no-fallback profile](integrations/urca/evidence/u033/no-fallback-cache/config-initial.json) omits `listCache`, while retaining the fixture's private zero-TTL replies. Both first and repeated lists reach the fixture. The revoked catalog request is rejected; Bob's attempt to list through Alice's handle is rejected by the fixture's SDK user binding. In the cached profile, that same stolen handle returns only Bob's own correctly partitioned cached catalog without consulting the fixture. This is a measured difference in session admission, even though no Alice catalog or evidence is disclosed.

For U0.3.4 fixture work, use the no-fallback/private-zero-TTL authority baseline where current catalog admission matters. This is not a production decision or a global cache-off guarantee: upstream public positive-TTL hints, arbitrary claim/key encodings, notification invalidation and distributed revocation remain unqualified. Effect narrowing is checked on invocation; this fixture does not promise that discovery hides every tool forbidden by a narrower effect token.

Configuration reload is observed by bounded polling, not treated as an atomic policy transition. In the no-fallback run, three catalog requests still reached the fixture under the prior route policy before the final `403`; the subsequent denied tool call reached no fixture request. The domain grant-revision change is a separate synchronous fixture-control action. These tests do not establish distributed or in-request revocation race semantics.

## Session management and idle observations

The owner's GET stream succeeds with `200`; the cross-caller GET receives `403`. Cross-caller DELETE receives `202`, and the owner's subsequent ping still succeeds. This experiment therefore does not establish a uniformly principal-bound gateway session-management gate. It does not infer whether DELETE closed, retained or resumed particular internal resources from its HTTP acknowledgment, and it supplies no native-stop guarantee.

With a five-second configured gateway session TTL, the original handle still accepts an authorized, explicitly requested observation after eight seconds idle. After another 48 seconds idle, with a 45-second fixture SDK session timeout, the old handle returns `404` and adds no observation. A fresh connection can read Bob's original retained bytes without re-observation and can perform one new authorized observation. These are selected idle samples, not a measured hard expiry deadline, proof of the exact internal reaper/resumption path, or authority revocation. Research context/policy and in-memory retained records remain distinct from transport availability.

## Validation, cleanup and remaining guarantees

[The independent checker](integrations/urca/authority/validate.py) validates literal actors, scoped catalog markers, error classes, positive controls, original evidence bytes, request/counter deltas, origin-token fingerprints, reload outcomes and fixture state. Both profiles return `passed_with_measured_limitations`. The public HTTP test passes with `-race` under `America/Los_Angeles`, `Asia/Shanghai` and `Pacific/Kiritimati`; `go vet` passes. Seven mutations in disposable, network-disabled, memory/time-bounded containers are detected: audience, current grant, research-session matching, record ownership, effect grant, body authority fields and SDK session user binding. The tests never mutate the working source.

All runtime traffic stays in owned, nonroot, resource-bounded containers sharing a private loopback-only network namespace, with no host ports or production resources. Initial/changed/restored configurations, public JWKS, reduced fixture audits, results and test logs are retained under [the U0.3.3 evidence directory](integrations/urca/evidence/u033/). Bearer values, signing private keys, raw session handles and AES session keys are excluded from the exported evidence. The runner removes its owned containers and temporary private material; the final Docker inventory contains no owned U0.3.3 containers. The pinned gateway binary/runtime image and ordinary ignored build caches remain reusable.

The fixture's `/state` and `/control` are trusted experiment controls, not a production management API. The records are in-memory synthetic evidence, with no native/provider identity attestation or restart durability claim. Signing-key rotation, delegation-chain attenuation, gateway-only deployment, arbitrary multi-tenant names, public cache hints, callbacks/notifications and in-request authorization races need later qualification where relevant. U0.3.4 still owns pre-dispatch/reply-loss/retry/deadline/cancellation continuity. U0.3.5 still owns sink-marker/limit checks and consolidated cleanup/evidence review. U0.4 still owns implementation and trust decisions; U0 and U0.3 remain incomplete.
