# Research Domain Server modules

The existing architecture is PentAGI → agentgateway → Research Domain Server → an explicitly bound remote provider. The domain process exposes canonical MCP tools and calls the provider through a typed adapter. Files, native analysis engines and provider-owned sessions stay in their existing environment.

| Module | Responsibility |
| --- | --- |
| `internal/core` | Common binding/owner checks, strict configuration decoding, durable operation admission, immutable-intent deduplication, pre-dispatch fencing, resource serialization, bounded outcomes/evidence, recovery and offline history |
| `internal/capabilities/functionanalysis` | Existing file-profile input schemas and identity, deterministic intent codec, typed `Inspection`/`Provider` port, declared effects/limits and normalized result validation |
| `internal/capabilities/runtimeobservation` | Existing debugger profile catalog, capability identities and input-schema projections |
| `internal/providers/rea` | REA/IDA-specific settings, selected native tool schemas, server/registration checks, open/query/evidence/owned-close lifecycle and native response translation |
| `internal/providers` | Immutable, explicitly constructed registry of typed function-analysis adapter factories |
| `internal/fileanalysis` | File-profile composition, compatibility constructors/configuration and authenticated canonical MCP interface |
| `internal/application`, `internal/adapters` | Existing debugger authorization/application path, durable storage, MCP interface and qualified provider compositions |

The core imports no provider implementation, capability module or MCP transport. Capability modules depend on common types and contract utilities, and import no native provider or transport. The composition layer connects a selected capability to a registered typed adapter. `core.Definition` is an in-process hook for validated canonical operations; it is not a remote execution protocol, arbitrary command interface or dynamic plugin loader.

## Existing capabilities

The file profile keeps `artifact_inspect`, `operation_get` and `evidence_read`. Its inspection is analysis of one requested function in the configured artifact. The debugger profile keeps `runtime_status_observe`, `runtime_modules_observe`, `operation_get`, `operation_cancel` and its versioned `evidence_read`. Their input schemas, identities and tool catalogs retain their existing projections. Function inspection does not gain a cancellation tool or target execution through this change.

Function analysis owns the internal [normalized result schema](internal/capabilities/functionanalysis/result.json). Successful facts must contain nonempty pseudocode; supplied procedure, assembly, artifact identity and coverage facets must have the declared shapes. Unsupported facets can remain unavailable or omitted. The adapter remains responsible for native provenance and subject validation. Results are kept as objects to preserve additional provider facets and historical data. This is validation of a common minimum contract, not a claim that every analysis engine exposes identical information. The public MCP catalog is unchanged; the internal result schema is not newly advertised as a wire `outputSchema`.

## Explicit registration

A new function-analysis provider implements `functionanalysis.Provider.Inspect(context.Context, Inspection) Reply`. It translates the approved canonical function name into its own native requests and maps established facts back to the capability result. Its factory owns provider-specific option validation. Constructors perform no network calls or native operations; execution begins after the core persists its dispatch fence.

Register a `providers.FunctionAdapter` with a unique adapter ID, a factory, an evidence format and a truthful source-capture description. The registry copies registrations during construction and has no runtime registration endpoint. Duplicate/incomplete registrations and unknown adapter IDs are refused. The selected profile is checked independently of adapter identity. Do not infer capability authority from a remote `tools/list` response.

`fileanalysis.DefaultRegistry` registers `rea-ida-v1`. Add another reviewed factory there when a concrete real provider is selected. A dedicated MCP fixture with a different server identity, one `read_function` native tool and a different native result shape proves the extension point in `deployment_test.go`; it is registered only in tests and is not a shipped real-provider integration.

The debugger profile retains its existing typed `ports.Provider.Observe` boundary and qualified provider admission. Its capability definitions now have a focused module, but its authority model and native session semantics remain in their existing implementation. This change does not claim that a function-analysis adapter can implement debugger control or that every provider family shares one result type.

## Configuration and compatibility

`urcafile --config` accepts the original flat REA configuration unchanged. Existing sealed installations continue using that configuration. The command now constructs its provider through the static registry instead of directly constructing REA.

For a new explicit installation, use this shape and fill in the existing approved REA option values:

```json
{
  "profile_id": "urca-file-analysis-v1",
  "owner_ref": "operator-a",
  "context": {
    "project_ref": "project-a",
    "artifact_ref": "artifact-a",
    "environment_ref": "windows-a",
    "provider_binding_ref": "rea-ida-a",
    "binding_revision": "1"
  },
  "provider": {
    "adapter": "rea-ida-v1",
    "options": {
      "endpoint": "http://127.0.0.1:8765/mcp",
      "path": "C:\\samples\\fixture.exe",
      "sha256": "<approved artifact SHA-256>",
      "server_started_at": "<approved REA instance>",
      "server_path": "<absolute Windows REA command path>",
      "registration_digest": "<approved IDA registration SHA-256>",
      "allow_analysis_process": true,
      "allow_analysis_workspace": true
    }
  }
}
```

The complete reviewed configuration is sealed into the private store. Changing the adapter, its options, the context or even the configuration representation requires a new reviewed state binding; an existing flat configuration is not silently rewritten into the explicit representation. Both flat and explicit formats are tested. `--history-only` reads the original sealed binding without a registry or provider connection and refuses all new submissions.

The existing selected R4 deployment generator continues producing its qualified flat REA configuration. New provider integrations can use the explicit `urcafile` configuration and update their deployment recipe when selected. Endpoint protection, credentials, local paths and cleanup semantics belong to that provider's reviewed mapping; the current REA adapter retains its restricted host-loopback Windows/headless IDA scope.

## Verification

Run the domain suite with the repository's pinned Go toolchain: `go test -race -count=1 ./...` from `urca/`. Host contract checks remain `go test -race -count=1 ./pkg/urca` from `backend/`. Set `URCA_PREDECESSOR_FILE_BINARY` to the verified prior `urcafile` wrapper to run `TestDeployment_Open_RetainsReleasedBinaryJournalWithoutReplay` against that release and a local synthetic provider. This optional test checks retained operation/evidence compatibility without a real VM connection. Source moves and test consolidation retain the existing compatibility facade: submission/query tests are now in `internal/fileanalysis/service_test.go`, while the extracted core source owns operation behavior. Dedicated capability and provider tests accompany their source files.

Saved successor verification is `python3 integrations/urca/organization/verify.py` from the repository root. It checks current source/evidence and explicitly preserved predecessor revisions. Historical stage manifests and the released R4 package remain immutable. This source organization is tested with fixtures and regression checks; it does not replace the recorded real VM/model qualification or deploy a new release.
