# U7 measured local installation and adoption

This additive package installs the existing observation profile on the qualified Linux x86-64 host and can run PentAGI as an opt-in Docker application. Read [the milestone plan](../../../URCA_U7_MILESTONES.md). Existing application services, U5 manual-test configuration and original journals remain their own owners. U8 capabilities and public/remote deployment are separate work. A native MCP connection is not proof of a working native/model round trip.

## Release and trust boundary

`build.py` builds the domain, management CLI and application with the qualified Go toolchain and frozen dependency caches. The domain artifact matches the U6 final binary. The application uses the same U5 source/UI with a measured build; its default edition is `ce`. `notices.py` retains installed production frontend notices without a network fetch. `release.py` packages only explicit public artifacts, their runtime dependency closure, contracts, UI, notices and deployment tools. Its manifest measures every file, mode, source identity and required host ABI library. The component worker, Node executable and original 1793-file component profile remain pinned. External REA also needs its larger selected service dependency closure; its CommonJS dependencies are included explicitly.

The release ID is the SHA-256 of canonical manifest content excluding its own ID. The manifest has one canonical representation, and the payload rejects extra files, changed bytes, modes and symlinks. Deterministic archives normalize ownership and time. Runtime files/directories are read-only, and the packaged Python management entry disables bytecode writes. Optimized Python execution is refused before installation writes so admission checks remain active. The qualified host ABI is checked at stage/start; the package does not silently replace the operating system's libraries. This is a measured Linux profile, not a portable claim across arbitrary libc, Node, architecture or operating-system versions.

`image.py` builds from the release's pinned Dockerfile, approved application/UI files, exact shared libraries and shipped notices. The base is `scratch`, the build network is disabled, and no deployment credentials enter the context. The local image is selected by `sha256:` identity and carries release, application SHA and matching Community Edition labels. Mutable tags do not qualify an installation. Build receipts, payload IDs, archive digests and image IDs are separate identities; preserve them together.

```sh
python3 integrations/urca/adoption/build.py --output /absolute/new/public-build
python3 integrations/urca/adoption/notices.py --output /absolute/new/public-build/frontend-licenses
python3 integrations/urca/adoption/release.py build --binaries /absolute/new/public-build --output /absolute/new/public-release
python3 integrations/urca/adoption/release.py verify /absolute/new/public-release --expected-id APPROVED_RELEASE_SHA256
python3 integrations/urca/adoption/release.py archive /absolute/new/public-release --expected-id APPROVED_RELEASE_SHA256 --output /absolute/new/release.tar
python3 /absolute/new/public-release/tools/adoption/image.py --release /absolute/new/public-release --expected-id APPROVED_RELEASE_SHA256 --receipt /absolute/new/public-image-receipt.json
```

The source build tools require this qualified checkout/toolchain/cache layout. The bundled installer, verifier and image builder run from the measured release. Archives contain public payload files only; never archive an existing private test root, credentials, key directory or journal as a release.

## Private instance configuration

Use an empty precreated owner-only directory, or a nonexistent path whose parent you own, for a new instance. Keep it short enough for `domain/management.sock` to fit Linux's Unix socket limit. Use persistent storage for an ordinary installation; `/tmp/urca7-*` is acceptance state only. An unmanaged nonempty directory is refused before its data is modified. A marked installation is bound to its canonical root and current UID. Moving or importing an old manual installation is not an automatic upgrade path.

The private version-1 JSON specification has exactly these fields. Paths are absolute canonical file references, owned by the operator, regular, unlinked, bounded and private. A public HTTPS certificate may be readable by others, but cannot be writable by others or contain private key material. Certificates and private keys must match. Secret files stay outside served application/static directories; the existing host independently enforces that boundary.

| Field | Meaning |
| --- | --- |
| `version`, `installation`, `tier`, `release_id` | Version 1, matching canonical installation/issuer identity, `fixture` or explicit `local-lab`, and the approved full payload digest |
| `ports` | Four distinct `edge`, `domain`, `gateway`, `web` ports; current U5/application/model/native ports are reserved; all new listeners remain literal loopback |
| `providers_file` | Existing U6 version-1 component/external/composition selection; native endpoint, selected PID, address-space reference and complete context must match each recipe |
| `external_profiles` | Each external contributor reference maps to its existing private REA lab configuration; fixed native selection and northbound port must match the provider selection |
| `jwks_file`, `gateway_session_key_file` | Current public keys and a private 64-hex session key reference; issuer/audience, route, zero retries, private catalog profile and disabled sinks come from the measured template |
| `host_file` | Existing U5 assistant-role profile with one exact tenant/user/flow, current human/grant/context claims, explicit model-result authorization, qualified model binding and private issuer key |
| `app_env_file` | Private JSON of application environment strings, including the selected existing database/provider settings and HTTPS files; debug/profiling/telemetry exports are refused |
| `host_mode`, `image_id` | `native` with null image, or `docker` with an exact approved local image ID |
| `private_mounts` | Exactly the host issuer key, model binding/credential/qualification files and HTTPS key/certificate; native credentials and domain journals are excluded from the application container |
| `bootstrap_file` | Private version-1 initial canonical management commands, limited to reviewed initial record puts with null expected revisions |

The normal application continues to use its established database, provider configuration and Docker API. The operator must supply matching user/flow records and grants; the installer does not create accounts, change user passwords, widen scopes or pick native targets. The acceptance harness uses only the existing isolated `u5lab` owner/fixtures. Local native and model plaintext exceptions stay explicit. Remote native URLs, remote canonical routes, unqualified TLS transport and discovery-based tool approval are not enabled by this package.

## Install, qualify and adopt

```sh
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE install --release PUBLIC_RELEASE --expected-id APPROVED_RELEASE_SHA256
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE stage --release-id APPROVED_RELEASE_SHA256 --config PRIVATE_SPEC_JSON
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE qualify --generation STAGED_GENERATION_SHA256
```

Staging remaps the approved runtime paths into the installed release and creates immutable measured generation files. Credentials remain references. A separate generation seal detects metadata edits. Starting verifies source, ABI, original input and generated configuration hashes. An in-place change stops the owned stack and requires review; there is no supported hot reload or automatic requalification. Initial bootstrap records a started marker before administrative writes. If bootstrap is interrupted or its source changes, preserve the state and inspect it; the service does not silently replay partially acknowledged administrative commands.

`qualify` starts a candidate for acceptance; it does not adopt it. Qualify the complete actual path, source closure, shared-resource policy, continuity, normal Docker behavior and selected sinks. A trusted operator's private version-1 receipt must bind the release ID, generation ID, exact generation-file SHA, tier, passed status and seven checks: `catalog`, `source_closure`, `shared_resource`, `continuity`, `host_model`, `ordinary_docker`, `sink_audit`. A `local-lab` receipt also requires actual native acceptance and the U6 final-artifact gate. The receipt SHA is supplied explicitly at adoption. Fixture evidence cannot promote a real profile. A receipt is an operator trust input, not an automatically discovered approval or a cryptographic attestation of the native process.

```sh
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE stop
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE activate --generation STAGED_GENERATION_SHA256 --qualification PRIVATE_QUALIFICATION_JSON --expected-qualification-sha256 REVIEWED_RECEIPT_SHA256
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE start
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE status
```

The supervisor owns only its exact process identities and labeled application container. It does not inherit ambient credentials, interpolate shell commands, restart failed services or replay research operations. A child exit stops its siblings. Shutdown drains bounded owned processes and never stops the operator's debugger or debuggee. Process readiness and research readiness are distinct: the host may preserve readable history while its model or canonical route is unavailable. A completed real acceptance receipt is required for adoption.

## Upgrade and rollback

Stop the owned stack before staging or changing a generation. With writers stopped, activation checks SQLite integrity, nonterminal work, unknown/quarantined native effects, unresolved host turns and dispatches. Unresolved work prevents cutover. Inspect known operations and use the established recovery path; a fresh key or generation is not a recovery mechanism. The installer does not clear quarantine, downgrade a database, reset a journal or force past an uncertain native effect.

Activation requires compatible journal-owner and canonical-catalog hashes plus a newly measured qualification receipt. It records a durable transition and switches only the active generation pointer. Previous release/configuration/qualification references and all original journals remain in place. Historical row/blob fingerprints must remain unchanged. Future binary/schema changes still need their own affected qualification and any explicit migration; the version-1 format number alone is not compatibility proof.

```sh
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE history
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE stop
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE rollback
python3 PUBLIC_RELEASE/tools/adoption/manage.py --root PRIVATE_INSTANCE start
```

Rollback validates the retained previous generation and its original qualification rather than reusing changed keys/configuration under an old identity. Preserve old key and model-source files when rotating them. An interrupted install/transition leaves its private or public temporary files for review and refuses unsafe continuation. There is no secret archive or automatic database restoration. HTTPS certificate and gateway-key changes invalidate the affected generation; a different key must also be registered through the domain's existing private authority management before it can be used legitimately.

## Docker and scope

The supervisor's Docker mode uses the pinned image, host networking on Linux for the existing loopback profile, the current operator UID/GID, a read-only root filesystem, dropped capabilities, no new privileges, bounded memory/PIDs and disabled daemon log retention. It mounts only host state/data/work, the read-only approved release and explicit host inputs. Existing ordinary Docker tools still require the established Docker socket authority. This local trusted-operator profile does not claim tenant isolation from Docker administrators or global native exclusivity against the operator, another domain or independent native clients.

`manage.py compose --generation ID --output PRIVATE_COMPOSE_JSON` emits the equivalent private application definition without starting anything; output must be a new file under `PRIVATE_INSTANCE/operator/`. It includes necessary runtime environment values, so keep it owner-only. The additive root `docker-compose-urca.yml` extends that private definition under the `urca` profile. Do not run a Compose application and the supervisor application on the same ports. The existing base Compose stack is unchanged.

```sh
URCA_COMPOSE_FILE=PRIVATE_COMPOSE_JSON docker compose -f docker-compose-urca.yml --profile urca config --quiet
```

`qualify.py` exercises a separate installation, actual local model/browser, exact contributor representations, normal Docker assistant through native and Docker hosts, controlled host interruption, cutover, history, certificate/key changes, drift refusal and rollback. `--native fixture` records independently counted synthetic reads; `--native real --expected-pid CURRENT_BENIGN_PID` requires the prepared benign x64dbg target. Real native read counts remain unmeasured and native identity remains unverified. No acceptance mode controls the native target. Private test state remains in its original directory; only selected sanitized evidence is published.

Use `--model-binding /absolute/private/model.json` to select a separately qualified model binding for acceptance. Changing its timeout or output budget requires a fresh harmless connector qualification; preserve the existing binding and proof. A failed model request leaves its known operations retained and the failed test instance in place. A fresh counted-fixture run is a separate test; it does not continue or replay the failed conversation.

The saved-evidence checker and stage verifier make no model or native calls. Mutation tests run one compiling fault at a time in disposable source copies, with memory/time/process-group limits. Inspect actual selected logs, listeners, container configuration and image contents; disabled sink configuration alone is not evidence of absent disclosure. U7 does not promote a real instance while the predecessor's final native/model gate is unresolved.
