# U1.2 context contract reference harness

[The context component](../../../urca/contracts/v0/context-and-ownership.md) reuses frozen common revision 1 and its strict decoder. This independent harness validates record shapes through an offline Python registry, then evaluates a deterministic eligibility procedure over synthetic trusted state. Access decisions, currentness flags and native/correspondence/partition attestations are prior trusted test inputs. They are not caller claims, actual native verification, tokens, a database, an atomic scheduler or the production server.

`reference.evaluate` is the public model entry. It checks current live relationships/revisions and conservative shared-resource state, or historical record access/assertions without consulting live native registries. Its lookup trace is private diagnostic evidence, not a public error envelope. Tests assert literal verdicts, unchanged supplied state and exact historical lookup separation. Schema cases distinguish structural validity from attestation and ownership.

`check.py` validates the published cross-file schema in Python and derives a separately identified standalone bundle for the unchanged U1.1 SDK diagnostic executable. Bundling rewrites only approved reference targets and namespaces the frozen common definitions. Both engines must agree on the independent literal schema cases. The bundle is not the published schema or its artifact identity; no MCP tool/server is registered.

From the repository root, with the existing pinned Python environment and U1.1 race-instrumented SDK executable:

```bash
python3 -m unittest discover -s integrations/urca/context -p '*_test.py' -v
python3 integrations/urca/context/check.py --output integrations/urca/.local/u12/checks.json --sdk-bundle integrations/urca/.local/u12/context-sdk-bundle.json
python3 integrations/urca/context/check_mutations.py --output integrations/urca/.local/u12/reproduction-mutations
python3 integrations/urca/context/verify.py
```

Create the ignored `.local/u12` output directory first; mutation output directories must be new. Use the pinned U1.1 harness instructions if its diagnostic executable must be rebuilt. Python jsonschema 4.26.0/referencing 0.37.0 and the Go SDK/schema engines from U1.1 identify the selected validation environment; no new dependency or runtime module is introduced.

Mutation proofs use disposable source/schema copies and the public tests. Child processes run sequentially in isolated process groups with 512 MiB address space, 20 CPU seconds and a 30-second wall deadline; timeouts kill only the owned group. The working schemas, frozen common artifacts and existing application/provider state are preserved. No test uses local time, a model, live provider, native process or network service.

Current policy is an assumption of this reference model. U1.3 defines its actual authority/management contracts; U2 implements atomic registry/resource admission and fencing; U4 supplies genuine native/correspondence/partition evidence. Historical reads here qualify context eligibility only, not evidence byte retrieval, source closure or verification of an old native claim; those remain U1.8 and later work.
