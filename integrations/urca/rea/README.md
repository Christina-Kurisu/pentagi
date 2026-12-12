# U4 external REA provider

The additive `urcaread` command composes the U3 original-wire ingress, unchanged agentgateway route and U2 canonical domain core with an external REA MCP adapter. REA owns native parsing, original Evidence, source links, connection ownership and checkpoint publication. URCA owns canonical authority/context, durable intent, effects, outcomes, retained representations and shared-resource quarantine. No PentAGI or REA package is imported into the core. [Completion](../../../URCA_U4_COMPLETION.md) and [validation](../../../URCA_U4_COMPLETION_VALIDATION.json) identify the selected artifacts and actual native scope.

## Selected versions and contracts

The provider is REA 7.0.0 at base `e77c419922491173d9566151d8a949d2f3a12a97` plus the preserved debugger-lab overlay chain. Its source-tree commitment is `7ac6f886301f91a77bcd7861afb65f85e7b44ece7456894b67f1990739839557`; `prepare_lab.py` verifies it against [the source profile](../../../backend/internal/reaqual/testdata/lab-profile.json) before each owned run. The measured prebuilt `dist/` files, Node 24.22.3 and TypeScript MCP SDK 2.4.0 identities are recorded separately. Source and compiled identities do not attest the installed Windows debugger/plugin binaries.

Northbound REA protocol is explicitly `2025-11-25`, server `rea` version `7.0.0`. The adapter commits exactly three approved semantic tools, their input schemas, descriptions and effect annotations: `observe_debugger_status`, `observe_debugger_modules`, `read_debugger_evidence`. Discovery with wrong identity, catalog drift, paging, duplicate/extra tools or changed fixed-owner attestation refuses before observation. URCA still exposes only its five canonical tools. Discovery is not automatic approval.

The unchanged REA adapter selects only `GetDebugState` and `ListModules` downstream, with empty arguments. The selected native format is duty1g server `x64dbg-MCP Server` version `1.9`, protocol `2024-11-05`. REA supplies the parsed readiness, selected PID, bracketing disposition, module coordinates and coverage; URCA does not parse native display strings again. Native reads can drain events, so actual effect rights include possible provider-state mutation, transport, research writes and retained-source reads. No launch/attach/pause/run/step/detach/stop/command/repair capability is added.

## Build and configure

From `urca/`, use the existing Go 1.26.5/CGO toolchain and pinned dependencies:

```sh
CGO_ENABLED=1 go build -trimpath -o bin/urcaread ./cmd/urcaread
CGO_ENABLED=1 go build -trimpath -o bin/urcactl ./cmd/urcactl
```

Start an operator-owned source-pinned REA debugger-lab listener using the [existing lab preparation workflow](../../x64dbg/REAL_WORKFLOW_TEST.md). The downstream credential remains in its existing private file and is read only by the serving REA process. Use a new private REA northbound token, immutable owner/workspace labels and private checkpoint path. Those `X-Pentagi-*` fields are compatibility labels for REA's fixed owner; they do not become a PentAGI database login or URCA origin authority.

Create a private 0600 provider JSON file owned by the service UID. It has exactly `endpoint` (literal loopback HTTP `/mcp`), `credential_file` (absolute private northbound token reference), `headers` (the six fixed tenant/user/flow/workspace/instance/generation labels), `context` (the seven-field canonical live context), `native_endpoint` (the reviewed literal loopback `/` native URL), `expected_pid` and `address_space_ref` (the provisioned coordinate namespace). Select all values from the reviewed owner/context records. They are immutable snapshots, never model arguments or caller-selected transport headers. Do not place token values or signing keys in that file.

Start `bin/urcaread --state /private/new-state --installation installation-a --rea-config /private/rea-provider.json`. It exposes the same three loopback ports as U3 and a separate private Unix management socket. Provision context/resources as usual, with the binding's `realization_ref` set to `rea-lab-v1` and `qualification_ref` to `qualification-rea-lab-v1`. Keep native correspondence unverified, operator cleanup ownership, domain-requests-only coordination and the conservative shared coordination domain. The configured address-space label must agree with the execution context. A PID, process path, connection generation, Evidence ID or module filename is not native attestation.

Use the unchanged [U3 gateway configuration and client rules](../gateway/README.md), replacing only its public JWKS file as documented. Original origin JWTs reach URCA; the fixed REA credential stays downstream. A changed context, server, schema, native endpoint, owner, key, target PID, route, transport or implementation invalidates affected qualification. There is no alternate-provider fallback or automatic research replay.

## Meaning, bytes and failure

Status keeps exact canonical hexadecimal coordinates, explicit no-target/unknown facts and unverified identity. Modules preserve parsed paths and unsigned sizes, requested row bounds, changed/blocked dispositions and partial/unknown coverage. Empty or truncated data never establishes a complete inventory. The address-space reference is an operator-provisioned coordinate namespace, not a verified native generation.

A successful canonical representation is explicitly `urca-rea-source-closure-v1`. It contains the original parent and ordered linked Evidence JSON texts as exact UTF-8/base64 with byte counts and SHA-256, plus bounded unmodified MCP response entity/SSE bytes as separately hashed wire receipts. It is a labeled container, not a claim that one normalized JSON document is the original provider HTTP message. The REA Evidence IDs, URCA evidence/representation IDs and each digest remain separate. Source authority, confidence, native limitations, connection facts and original native results remain in those records.

The retained-source reader counts UTF-16 code units; URCA evidence pages count bytes. The adapter reads bounded overlapping text pages, dropping and rereading the final rune of every non-final page so a surrogate pair split by REA is restored before UTF-8 retention. The wire's structural validation projection permits that page boundary only; original receipt bytes are retained. The complete reconstructed record passes strict JSON validation. A public-entry test pins an emoji split exactly at that boundary.

Budgets are one MiB per upstream response and canonical representation, 256 KiB per reconstructed REA record, 64 upstream receipts with 512 KiB aggregate response bytes, 64 pages per source, at most three linked source records and at most 256 canonical module rows. Existing five-second operation budgets include all source reads; the gateway stays at ten seconds. Exceeding a source/capture budget fails closed rather than silently dropping sources or reobserving. These are logical bounds, not whole-process or filesystem-size guarantees.

Once a research call may have been sent, transport/protocol uncertainty seals the adapter and returns unknown execution/effects. A positive REA response with a retained Evidence reference establishes known completion; later malformed facts, missing sources or failed retention keep completed execution with failed semantic/retention outcomes and quarantine. No successful evidence reference is invented. Best-effort private `rea-diagnostics/<attempt>.json` captures preserve bounded original receipts under the same private state, with explicit incomplete source closure and native-stop limitations. They are forensic diagnostics, not an authoritative canonical Evidence result. A failed diagnostic write remains an error and does not release the fence or quarantine. Retain partial files for operator review.

Existing keys and retained canonical reads use current authority and local state without provider work. Fresh keys, aliases, another realization or process restart cannot release durable shared-resource quarantine. Closing the adapter closes only its own northbound SDK connection. The operator owns the guest/debuggee; the separately owned REA process must drain and publish its checkpoint when shut down. No transport close, cancellation or server exit proves native stop or resource release. Reconciliation review does not clear uncertainty automatically.

## Reproduce qualification

The controlled runner starts the actual source-pinned compiled REA service, domain composition and unchanged gateway with new state/credentials, then supplies an owned native-shaped HTTP fixture. Modes are `normal`, `partial`, `changed`, `no-target` and `wrong-pid`. The partial mode includes a malformed row; the producer retains valid rows and labels partial coverage. The wrong-PID and no-target modes issue no module inventory read. Counters measure the owned fixture's actual allowed native reads, separately from canonical attempts and retained-source calls.

```sh
python3 integrations/urca/rea/run.py --mode normal --output /absolute/new/u4-normal
python3 integrations/urca/rea/check_evidence.py --evidence /absolute/new/u4-normal
python3 integrations/urca/rea/check_mutations.py --output /absolute/new/u4-faults
python3 integrations/urca/rea/verify.py
```

The real run additionally needs the operator-prepared benign target paused, the current PID and the private downstream credential reference:

```sh
python3 integrations/urca/rea/run.py --mode real --expected-pid CURRENT_PID --credential-file /absolute/private/downstream-token --acknowledge-local-qemu --output /absolute/new/u4-real
```

The explicit direct QEMU plaintext exception is local-lab scoped; remote protection and deployment adoption remain unqualified. The completion evidence records PID 8480 and the benign fixture filename. The reusable runner accepts the current PID, while the frozen independent checker deliberately asserts the PID and module count of that accepted run; update qualification evidence rather than treating a new target as the same measurement. The real plugin has no independent effect ledger here; native-read counters are recorded as unmeasured, and no fixture counter is presented as a real debugger counter.

The runner verifies exact byte commitments and absence of known transport credentials in decoded records/receipts, scans operational logs, retains original records and REA checkpoint evidence, stops only owned local processes and removes only their temporary private state. The existing downstream token and guest/debugger are preserved. Use the full module race/vet checks with the same actual-gateway test environment as U3. U5 host/model/turn delivery and U7 remote protection, packaging, backup/adoption remain separate stages.
