# R4 selected provider-only deployment

This package runs the PentAGI file Assistant, agentgateway and the canonical file domain on a Linux amd64 control host. REA/IDA stays in the operator-managed Windows VM. No local REA child, VM manager, automatic worker registry or remote shell is required. The existing mixed debugger profile remains separate.

## Package and prerequisites

The content-addressed release contains measured host executables, their selected ELF loader/shared-library closure, the compiled frontend, canonical schemas, dependency/project notices and these deployment tools. It contains no credentials, private journals, database URI, guest REA installation or target executable. Host Python 3.11+ on Linux with pidfd support, the already configured PostgreSQL/application services and a separately prepared/qualified local model are prerequisites. The selected connection remains the existing host-loopback VM lab; encryption or authenticated wider remote deployment is not claimed.

`package.py build --runtime /selected/public-runtime --output /new/release --label LABEL --notices /selected/frontend-notices --go-licenses /selected/go-notices --project-licenses /selected/project-notices` packages explicit runtime inputs named `pentagi`, `urcafile`, `localmodelqual`, `agentgateway` and `fe/`. It returns a release ID. Verify it with `package.py verify /new/release --release-id <recorded-id>`. The ID is an integrity commitment, not a signature or proof of publisher authenticity; retain the expected ID from the reviewed build outside the package.

The `bin/` wrappers use the bundled loader/library path. The package records byte hashes, sizes and executable modes; unexpected files, missing files, symlinks, altered content/modes or an unselected release are refused. Releases are replaceable runtime inputs; mutable state and credentials belong in a separate 0700 installation directory. Do not modify a release in place.

## Explicit installation inputs

Create a private 0600 input JSON file owned by the service UID with exactly these fields:

```json
{
  "owner": {"tenant": "your_tenant", "user": 1, "flow": 123},
  "provider": {"owner_ref": "your-domain-owner", "context": {"project_ref": "project-a", "artifact_ref": "artifact-a", "environment_ref": "windows-vm", "provider_binding_ref": "rea-ida", "binding_revision": "1"}, "endpoint": "http://127.0.0.1:8765/mcp", "path": "C:\\Research\\selected.exe", "sha256": "<approved-sha256>", "server_started_at": "<observed-REA-instance>", "server_path": "<observed-REA-server-Windows-path>", "registration_digest": "<reviewed-IDA-registration-digest>", "allow_analysis_process": true, "allow_analysis_workspace": true},
  "model_binding_file": "/private/qualified-model.json",
  "application_env_file": "/private/selected-application-environment.json",
  "expected_returned_model": "the-qualified-advertised-model",
  "procedure": "FixtureProbe",
  "artifact_label": "selected.exe",
  "provider_label": "Windows REA / headless IDA",
  "ports": {"domain": 18751, "gateway": 18752, "web": 18453}
}
```

Use the [R2 provider contract](../fileanalysis/README.md) and [R3 model/host contract](../fileassistant/README.md). Model binding, private credential reference and successful qualification must match the actual endpoint, model, owner, reasoning, timeout and output budget. The application environment must explicitly select the same already provisioned tenant and contain its database/service settings. The deployment tool does not discover database passwords, seed user accounts or provision flows. The selected flow must already belong to the configured user and select the matching custom model. Provider Windows paths are never interpreted as control-host paths.

Initialize once with `python3 /release/tools/deploy.py init --root /private/new-install --release /release --release-id <recorded-id> --inputs /private/inputs.json`. It creates private configuration, a new domain credential, stable listeners and separate domain/history/data/log directories. Model qualification is retained privately; the model credential remains an explicit private reference. The host pins the configuration and token. Initialization does not contact or attest REA or execute analysis; the canonical adapter checks the live selected schemas, provider instance, headless binding and artifact identity before accepting facts.

All private input files must be regular, UID-owned, single-link files without final symlinks or group/other access. The host enforces its additional protected data/static-root checks. `deploy.py status --root /private/install` verifies pinned package/config identities. Listener readiness during startup is not model/provider qualification; authenticated UI readiness and the real operation provide that proof.

## Start, stop and restart

Run `python3 /release/tools/deploy.py run --root /private/install` in the foreground under the service UID. It starts only the three owned services, checks listeners and records process identities using PID, kernel start ticks and boot ID. It keeps app/domain/gateway logs private and disables gateway access/database telemetry. A sibling exit stops the remaining owned services and preserves journals; nothing restarts or resubmits automatically.

Use `python3 /release/tools/deploy.py stop --root /private/install` for a controlled stop. It verifies recorded process identity and uses pidfds before signaling. A reused PID is refused. If the supervisor has died, the command signals only still-matching recorded children and checks their exit. Unknown cleanup remains an error requiring inspection. The VM, REA, debugger, local model, database and ordinary deployment are never stopped by these commands.

Start again with the same `run` command. Stable private configuration, ports, domain operation keys, canonical evidence and host conversation history are reused. Domain dispatch fences recover as unknown/quarantined rather than executing again. Refresh, lookup and retained evidence reads cannot submit fresh analysis. Private model/credential changes disable the host binding until explicitly reviewed/restarted; do not rewrite saved evidence to make a changed provider appear qualified.

## Provider disconnect and replacement

A pre-dispatch connection failure yields a retained not-started operation; submitting the same key returns that operation after connectivity returns. A response lost after dispatch remains unknown, even if cleanup can be confirmed. Unknown execution or unconfirmed cleanup blocks fresh keys. A network timeout, VM pause or HTTP failure is not evidence that IDA stopped. The selected real fault qualification uses an owned relay, leaving VM power/state untouched; it does not claim a physical VM pause/resume test.

For provider instance/registration replacement, retain the original installation and journals. Inspect the actual provider through its supported status/inventory interface and confirm any outstanding owned cleanup separately. Choose an explicit new binding revision and a new installation/domain state using reviewed current identity. Do not mutate the sealed old binding or clear its quarantine. Preserve the old domain state for lookup and source-evidence access, and preserve the old host history for authenticated reading. A new installation is a new selected authority/state boundary, not permission to replay an old uncertain intent.

Serve old canonical history with a current `urcafile` binary using `--state /private/old-install/domain --token-file /private/old-install/domain-token --listen 127.0.0.1:<separate-port> --history-only`. Omit `--config`; it loads the sealed historical binding. The store's writer lock requires the original domain service to be stopped first. This mode recovers interrupted metadata, serves operation/evidence reads, refuses every submission with `history_only`, and never opens a provider connection. It does not clear quarantine. Use the original context and keys when reading that history. Older releases may not support this additional flag; consult their manifest or use the reviewed current history-capable binary.

## Release selection and rollback

Stop owned services, verify the reviewed compatible release, then run `deploy.py select --root /private/install --release /reviewed/release --release-id <id>`. Selection preserves mutable state, updates only the selected runtime/frontend path and records the prior release identity. Restart with `run`. Roll back by explicitly selecting the prior recorded release path and expected ID while stopped. This profile changes no database migration/schema version; arbitrary future schema downgrades are not qualified. Preserve private state backups before upgrades that change storage semantics.

Do not edit pinned configuration in place during operation. For a revised owner/artifact/provider/model binding, initialize a separate reviewed installation and keep historical state intact. Stop/restart ownership, source retention and selected credential sinks are part of qualification; they are not a universal service manager, fleet scheduler or package update channel.

## Qualification

[R4 milestones](../../../URCA_R4_MILESTONES.md) and completion record the actual tested packages, runtime identities, private installation controls, real selected file analysis, retained restart/rollback behavior and scoped disconnect/uncertainty tests. Offline unit and mutation checks use disposable copies and synthetic servers. Real fault tests alter only an owned relay. No credential-bearing installation directory is included in public evidence.
