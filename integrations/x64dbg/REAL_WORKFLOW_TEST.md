# Test the real x64dbg lab workflow

The prepared workflow is operator-triggered and read-only: PentAGI's controller, local scripted performer and executor call the source-pinned host REA semantic tools, which call the duty1g plugin inside the Windows guest. Direct QEMU TCP forwarding is allowed only under the explicitly selected `rea_lab` profile and plaintext acknowledgement. Ordinary agent automation remains disabled for these tools. The production protected-channel requirement remains open.

```mermaid
flowchart LR
    Operator --> P["PentAGI controller / performer / executor"]
    P -->|"Authenticated MCP, /mcp"| R["Host REA, debugger-lab profile"]
    R -->|"Authenticated MCP, / via QEMU"| X["Windows guest x64dbg plugin"]
    R --> E["Original Evidence and source records"]
    P --> O["Private operator report"]
```

## Prerequisites

Keep the VM, QEMU forwarding and x64dbg MCP plugin running at `http://127.0.0.1:9094/`. Load [the owned fixture](.local/fixture/pentagi-rea-observe-x64.exe) and leave it stopped at a debug event. The v1.9 plugin may label this native paused state `LOCKED`; the qualified parser normalizes it to semantic paused while retaining the original result. Do not run or step the target to change that label. The last measured PID was `9052`; use the current PID after any reload or VM restart.

The private downstream token reference is `/home/awkwardly/.config/x64dbg-mcp/token`. It must remain a regular file owned by the serving Linux user, with mode 0600 or stricter. Commands take file references only. The prepared runtime and binaries are ignored local build outputs under `.local/`; Node 24.22.3 was used for qualification.

## One-command full-path smoke test

From the repository root, choose a new output directory:

```bash
python3 integrations/x64dbg/test_workflow.py \
  --output "$PWD/integrations/x64dbg/.local/my-real-test" \
  --expected-pid 9052 \
  --credential-file /home/awkwardly/.config/x64dbg-mcp/token \
  --allow-direct-qemu-lab
```

This command starts an isolated authenticated host REA listener, invokes the compiled production controller/performer/executor test path, checks the fixture filename in module data, retains the workflow report, and closes its owned host processes with a checkpoint. It never launches, runs, pauses, detaches or stops the debuggee. It refuses to overwrite the output directory and does not retry an ambiguous native call.

The qualification harness uses a context-aware database test double with isolated user/flow IDs `7`/`41`; it does not change your application's database. A successful result is `observed_unverified`, four original records with retained source closure, and the expected fixture filename. Module coverage and native identity remain unverified. Read `workflow-report.json` and `workflow.log` in the private output directory. The smoke output's application configuration files are isolated harness data; prepare a real application workspace separately below.

## Test through the actual PentAGI UI

Use an existing flow owned by the signed-in operator, preferably with ordinary flow automation stopped. Obtain its actual user ID, flow ID and tenant from your installation. The MCP startup configuration binds one owner/flow/workspace/instance/generation and cannot be selected or replaced from the UI. Prepare a new private directory with those actual values:

```bash
python3 integrations/x64dbg/prepare_lab.py \
  --root "$PWD/integrations/x64dbg/.local/ui-lab" \
  --user YOUR_USER_ID \
  --flow YOUR_FLOW_ID \
  --tenant YOUR_TENANT \
  --expected-pid 9052 \
  --credential-file /home/awkwardly/.config/x64dbg-mcp/token \
  --allow-direct-qemu-lab
```

Omit `--tenant` when the installation uses the default empty tenant. Replace the symbolic IDs and PID before executing. The preparer verifies the complete runtime source commitment, creates a separate northbound credential, copies exactly the three reviewed contract fingerprints, and initializes fresh private journal state without connecting or reading the downstream token. Invalid IDs, absent plaintext acknowledgement, source drift and an existing output directory refuse.

In one terminal, start host REA:

```bash
./integrations/x64dbg/.local/ui-lab/run-host-rea.sh
```

### Docker-hosted application on Linux

The [local lab Compose override](../../docker-compose-x64dbg-lab.yml) keeps PentAGI Docker-hosted and selects Linux host networking so the backend can reach host REA's loopback listener. It binds the UI to loopback, points PostgreSQL at the normal host-published database port, mounts private configuration read-only and grants only the state subdirectory a writable bind. It builds the image from this modified repository. Use it with your local lab installation's normal `.env` settings:

```bash
export PENTAGI_REA_LAB_DIR="$PWD/integrations/x64dbg/.local/ui-lab"
docker compose -f docker-compose.yml -f docker-compose-x64dbg-lab.yml config --quiet
docker compose -f docker-compose.yml -f docker-compose-x64dbg-lab.yml up -d --build pgvector pentagi
```

This overlay changes networking for the lab's PentAGI container; default bridge networking remains unchanged when the overlay is omitted. Optional service URLs must be reachable from the host network if enabled. Compose structure was validated here, but the Docker daemon was unavailable, so actual container/database/UI acceptance remains an operator check. Do not include `docker-compose-mcp.yml` with this overlay: the lab override already mounts the generated files at the exact absolute references they contain.

### Host-native development alternative

For a host-native backend, load your normal application/database settings and then the generated MCP settings:

```bash
set -a
. ./integrations/x64dbg/.local/ui-lab/pentagi-lab.env
set +a
STATIC_DIR="$PWD/frontend/dist" ./integrations/x64dbg/.local/bin/pentagi
```

Keep the regular PostgreSQL, Docker and other application prerequisites running. Use a host-reachable `DATABASE_URL`; a Docker-only service hostname such as `pgvector` is not automatically a host-native address. The source, backend binary and frontend bundle were built here; a deployed UI/PostgreSQL/Docker run was not performed.

Open the normal application URL and the configured flow's **MCP** tab:

1. Confirm disclosure `rea_lab`, the expected owner binding and native readiness `unverified`.
2. Select **Prepare real x64dbg lab**. A correct catalog and current individual approvals produce `rea_lab_ready`; this means contract readiness, not native identity attestation.
3. Select **Observe debugger status**. Verify the target is the expected stopped process.
4. Select **Investigate loaded modules**. The adapter requires the selected PID and paused state before reading modules, then checks status again.
5. Select **View retained result** on the primary invocation. Inspect `workflow_report`, original records, source links, literal producer data and limitations.
6. Select **Halt MCP** when finished. This seals further requests and closes the backend connection. Stop the separately owned host REA process with Ctrl+C to retain its checkpoint; the operator owns debugger closure.

Do not use the `rea_mock` profile for the real plugin. A new debugger target/PID or changed owner requires a new reviewed lab configuration and host runtime. Do not delete or overwrite an existing journal to force recovery; halted or restored bindings retain their owner and require the documented reconciliation/recovery process, or a separately prepared new lab instance.

## Expected observations and refusal cases

| Condition | Required behavior |
| --- | --- |
| Correct stopped fixture/PID | Original before/inventory/after Evidence and an `observed_unverified` report |
| No target, running target or wrong selected PID | Block module dispatch; retain the status and operator preparation requirement |
| Changed target/location during reads | Preserve observations and report changed/limited state |
| Missing/wrong token, foreign owner or stale generation | Deny before semantic operations |
| Catalog/schema/fingerprint drift | Refuse preparation or dispatch |
| Dropped/ambiguous reply | Preserve unknown outcome, seal further work and do not replay |
| Repeated request identity | Return/retain the prior disposition without native redispatch |
| Operator halt | Local closure truthfully recorded; remote cancellation remains unconfirmed |

The current profile does not independently attest the guest executable's hash, process creation time, debugger generation or complete inventory. It does not qualify native restart identity, external model providers, container networking, kernel/Hyper-V workflows or Stage 5 completion. The [implementation and validation record](../../backend/docs/mcp-x64dbg-real-lab.md) owns the exact tested scope.

## Chat and direct MCP form

The [web request guide](../../backend/docs/mcp-web.md) adds an explicit MCP execution target in Assistant and an approved direct tool form in the MCP tab. It records the isolated Docker/PostgreSQL browser acceptance against the real VM, private test login location, expected results and remaining production/model qualification. The reviewed catalog approvals are endpoint-bound to host REA port 19094; changing this URL requires a reviewed catalog.
