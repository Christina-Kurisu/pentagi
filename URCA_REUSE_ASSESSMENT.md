# URCA U0.3.1: reuse and gateway artifact assessment

Status: complete for assessment and artifact selection on 2026-12-10. The selected gateway has not been built or started. U0.3 remains in progress; U0.3.2 owns executable acquisition/build and the first isolated route measurements. This document consumes the [source inventory](URCA_SOURCE_REUSE_INVENTORY.md) and [provisional contracts](URCA_INITIAL_CONTRACT_DRAFT.md); it does not select the production domain server's language or qualify an API.

The [artifact specification](URCA_PROBE_ARTIFACT_SPEC.json) pins the source, builder and proposed build profile. The [validation record](URCA_REUSE_ASSESSMENT_VALIDATION.json) records checked identities, dependency measurements and the limits of the evidence. Historical inventory, contract validation and plan-audit snapshots retain their original scope.

Subsequent execution: U0.3.2 [built and measured the isolated fixture route](URCA_GATEWAY_COMPATIBILITY.md), with [validation](URCA_GATEWAY_COMPATIBILITY_VALIDATION.json), a larger bounded build memory requirement and explicit schema/metadata/capability limitations. The statements below retain the U0.3.1 assessment scope.

## Architectural allocation

PentAGI owns conversation, local-model reasoning, agent orchestration and host-side tool/result delivery. agentgateway owns communication routing, aggregation, authentication, access filtering and communication observability. The separate Research Domain Server owns canonical capabilities, research context, operation identity, provider selection/binding and evidence semantics. Its Extension & Integration Layer maps qualified existing implementations into those contracts. REA remains an external MCP provider; its native identities and state do not become canonical URCA authority.

The required path remains PentAGI/local AI → agentgateway → Research Domain Server → provider adapter → existing service or software. The probe substitutes a minimal fixture for the domain server to measure communication behavior. It does not implement research semantics in agentgateway or expose all downstream tools as the canonical catalog.

## Client, service and test reuse

| Candidate | Fit and dependency cost | Disposition for the first probe | Missing qualification or customization |
| --- | --- | --- | --- |
| Go MCP SDK v1.9.0 | Already pinned in PentAGI and available in its private module cache; streamable HTTP client/server and tool registration are supplied; minimum Go 1.25.0 | Use directly for an isolated client and minimal counted fixture, with the existing private Go 1.26.5 toolchain | Explicit protocol selection, literal wire comparisons, bounded fixtures, dispatch counters and lifecycle cleanup still need implementation |
| Existing PentAGI MCP client/executor | Reuses host authorization, workspace admission, result projection and invocation records | Keep in PentAGI; use as an integration reference rather than importing the host into the fixture | Existing REA profile pins protocol, server identity and approved tools; a generic fixture must not weaken those checks; the host model/result loop remains separate work |
| Node MCP client/server 2.4.0 | REA lockfile pins the packages; a compiled lab fork has a cache, while the clean sibling REA checkout has no node_modules | Optional later independent SDK comparison | Importing the lab runtime would couple the probe to REA overlays; package/cache presence proves neither interoperability nor a qualified server framework |
| agentgateway at the pinned source revision | Existing routing, MCP multiplexing, transport/policy/session/cache facilities and tests | Reuse as a complete gateway process, configured for one fixture route | Pin a build and measure both hops; do not implement another gateway or treat source tests as proof of the selected configuration |
| REA at the pinned source revision | Existing analysis service, evidence conventions and provider lifecycle behavior | External MCP provider; assess individual source assets separately | Qualification of canonical mappings, ownership, cancellation, coverage, identity and evidence conversion remains provider work |

The cached Go SDK's latest protocol constant is `2026-07-28`, while PentAGI's existing profile explicitly uses `2025-11-25`. The first probe must explicitly restrict client and fixture to `2025-11-25` and record the negotiated result on both hops. SDK package version and protocol version are separate identities. A newer protocol may be a separately named test profile; it must not silently replace the baseline.

The chosen SDK supplies protocol machinery, not canonical authority or evidence contracts. The probe needs only deterministic status/module observations, paginated resources/evidence vectors and a counted effect for delivery tests. Reuse the [literal U0.2 examples](URCA_INITIAL_CONTRACT_EXAMPLES.json) for expected values, including exact addresses and independent delivery/execution outcomes. Avoid constructing a production research database or importing an entire provider just to test the route.

## REA component extraction cost

The following counts come from TypeScript 6.0.3 syntax-tree traversal of literal imports, re-exports, dynamic imports and import types, following local source references. Counts include type dependencies. They measure a static import footprint, not minimum extraction size, runtime reachability, successful compilation, full dependency resolution or license qualification. Control inputs confirmed that import-looking strings/comments were ignored and computed dynamic imports were flagged. These eight closures had no parse diagnostics, unresolved literal imports or computed import sites under that scan.

| Candidate source in ../rea | Local files reached | External imports excluding node built-ins | Fit and decision |
| --- | ---: | --- | --- |
| src/contracts/toolEffects.ts | 1 | None | Small effect vocabulary candidate; map to canonical declared/observed effects explicitly rather than assuming semantic equivalence |
| src/domain/result.ts | 1 | None | Small typed success/error helper; reusable if TypeScript is selected, without forcing a runtime or FFI just for this type |
| src/domain/budget.ts | 2 | None | Bounded accounting candidate; uses JavaScript safe-integer arithmetic and an invariant helper, so it does not establish arbitrary uint64 accounting |
| src/domain/jsonSerialization.ts | 4 | zod | JSON-value/immutability boundary candidate; JavaScript numeric semantics do not guarantee preservation of arbitrary raw wire numbers |
| src/domain/canonicalDigest.ts | 2 | None | Preserves REA evidence identities and escaped UTF-16 behavior; retain in provider mapping unless URCA deliberately adopts and qualifies that exact identity algorithm |
| src/domain/evidence.ts | 43 | zod | Useful evidence model reference; carries REA-specific shapes and identity semantics requiring an explicit translation |
| src/application/investigation/EvidenceLedger.ts | 378 | lossless-json, stream-chain/defs.js, stream-json/core/parser.js, zod | Broad static coupling and in-memory maps/accounting; keep service-side for initial integration; not a ready durable URCA store |
| src/process/ProcessOwnership.ts | 416 | lossless-json, stream-chain/defs.js, stream-json/core/parser.js, zod | Broad platform/lifecycle coupling; keep native ownership with the provider; external operator-owned debugger resources must not be acquired merely by importing ownership code |

Small leaf components are conditional reuse candidates for U0.4, not approved copies. Larger components may be decomposed after their actual behavior and cost justify extraction; their current counts are not a reason to rewrite working algorithms. A native implementation can instead reuse equivalent existing libraries and retain REA's behavior behind its external boundary. No REA source has been copied into the domain core.

## Dependency and license observations

PentAGI's root MIT license, EULA and notice files, REA's MIT-authored source and THIRD_PARTY_NOTICES, and agentgateway's Apache-2.0 root license were inspected as repository inputs. A repository's root license does not qualify every dependency, binary or proprietary tool. Preserve applicable copyright, license and notice material for any redistributed artifact or extracted component.

The cached Go SDK license explicitly records an MIT-to-Apache-2.0 transition with contributions retaining their applicable licenses; keep that actual notice rather than reducing it to a blanket label. Its exact module and go.mod checksums are in the artifact specification. REA's lockfile declares MCP client/server 2.4.0 as Apache-2.0, zod 4.6.7 and lossless-json 4.3.4 as MIT, stream-chain 4.4.2 and stream-json 3.9.0 as BSD-3-Clause, canonicalize 5.1.0 as Apache-2.0, and write-file-atomic 8.0.0 as ISC. These are locked-package metadata observations, not a completed binary bill of materials or redistribution review.

agentgateway's Cargo.lock contains 831 package entries, including seven Git-sourced packages from six exact Git sources. The artifact specification preserves those source revisions. The main MCP dependency is rmcp 3.9.0; the lock also contains a legacy 0.10.0 entry used by other/test paths. Do not report the lock as one MCP runtime version or assume every lock entry is linked into the chosen binary. Actual build dependency selection, native dependencies and artifact attribution remain unverified.

## Gateway artifact choice and feasibility

The clean sibling gateway checkout is `51882729b20d7b99d4197551457bce75c2ba89dc`. A git archive of that exact revision has been prepared privately under `integrations/urca/.local/u031/`: 31,918,080 bytes, SHA-256 `b3aea0c9a4812abb437f3940cf109a71c933ccb3c3d3788912bdd9641d1a9647`. Archive path safety and absence of .git and ui/dist/index.html were checked. No sibling source changes are required.

| Option | Observed feasibility | Decision |
| --- | --- | --- |
| Existing gateway executable/image | No gateway executable on PATH, no sibling release/debug executable, and no matching local gateway/Rust builder image in the inspected Docker listing | No ready artifact to qualify |
| Build using host Rust | Host rustc/cargo are 1.100.1, rustup is absent; source toolchain and Dockerfile pin 1.100.0 | Do not silently substitute the host compiler |
| Full upstream Dockerfile build | Includes UI/Node packaging that the MCP-only experiment does not require | Preserve as a packaging reference; exclude UI work from the first probe |
| Headless source build using pinned Rust builder | The selected commit supports building agentgateway-app without UI when ui/dist is absent; an immutable linux/amd64 builder manifest is available | Selected repeatable recipe; dependency retrieval, compilation and executable behavior remain pending |
| Unverified public gateway release image | No source-equivalent executable/image has been established for this checkout | Do not replace the selected source with a moving release tag |

The selected builder is `docker.io/library/rust@sha256:1e626a07e55b67d7fe19de7a590519e0cf4b75cf3788b058fa75cf4d599d9b5a`, the linux/amd64 platform manifest returned for `rust:1.100.0-trixie`. A read-only registry query succeeded and the decoded manifest's SHA-256 and byte length matched its descriptor. This verifies retrieved metadata integrity, not image execution, publisher signature verification or a successful compiler build. The image was not pulled or run.

The recipe builds agentgateway-app in release mode with Cargo --locked, exact Rust 1.100.0, target x86_64-unknown-linux-gnu and the upstream default allocator/crypto features. It omits the UI feature and requires absent UI build output; this is not a FIPS qualification. The source export is read-only, caches/output are private and writable, the process is nonroot with all capabilities dropped and no-new-privileges, and no host Docker socket or production mounts are permitted. Explicit VERSION and GIT_REVISION stamp the archive build because it has no Git metadata. The artifact specification includes CPU/memory/PID/time/disk bounds and required output identity fields.

Before building, U0.3.2 must verify compiler identity inside the selected image, rustup/toolchain availability under the selected user, writable cache/temp/output paths, native build tools/certificates, dependency access and available resources. Preserve the source's Cargo configuration and exact Git patches. Network acquisition may fail despite a valid lockfile or registry manifest. Runtime loader compatibility, binary SHA-256, version output and unchanged source/lock checks must be recorded after the build. The current recipe is not a proven bit-for-bit reproducible executable.

## Upstream test reuse and remaining measurements

The gateway's [MCP tests](../agentgateway/crates/agentgateway/src/mcp/mcp_tests.rs) provide useful scenarios: multiplex_never_prefix_routes_unprefixed_names, multiplex_never_prefix_drops_ambiguous_names, list_cache_follows_server_hints_and_fallback, multiplex_never_prefix_resolves_names_on_later_pages and stateful_session_cannot_cross_mcp_backends. Existing logging tests also show that expressions can access tool arguments/results; the isolated configuration must be checked for private fixture markers in its actual enabled sinks.

The test retry_policy_retries_mcp_transport_failure exercises discovery failure. It does not establish safe replay of a tool after its effect occurred. The new fixture must count dispatches and distinguish failed transport delivery from execution. Upstream tests were inspected, not executed in this milestone, and do not qualify our selected artifact/configuration.

The Go SDK's streamable/client/server examples and examples/http demonstrate the supplied transport and registration APIs. Adapt those APIs rather than implementing a new MCP protocol stack. Reuse existing PentAGI mock/lifecycle cases as test requirements where applicable, while keeping the fixture independent of REA readiness rules and the running lab. Literal expected data and fixture counters must remain independent of the production implementation being checked.

U0.3.2 must build and identify the gateway, implement the bounded fixture/client and compare direct versus proxied protocol, server/tool/schema/resource identities, pagination, numeric values and opaque evidence. U0.3.3 then measures authority/context isolation; U0.3.4 measures execution/delivery continuity; U0.3.5 checks sinks/limits/cleanup and consolidates results. No debugger, VM, model endpoint, existing flow or production credential is needed for these units.

## Completion limits

U0.3.1 closes the source/version/dependency/license/customization assessment and records a concrete artifact recipe with verified source and builder metadata. It does not close U0.3 or U0, choose domain persistence/language, establish provider interchangeability, or validate gateway runtime behavior. No application implementation or running deployment was changed by this assessment. The next execution unit is U0.3.2.
