# URCA U1.1: version identity and exact JSON vocabulary

Status: complete for common contract vocabulary on 2026-12-10. [The package manifest](urca/contracts/v0/manifest.json), [common schema](urca/contracts/v0/common.schema.json) and [compatibility policy](urca/contracts/v0/compatibility.md) provide the required deliverables. [The validation record](URCA_U1_1_VALIDATION.json) pins source/artifact identities and independent checks. U1 is in progress; U1.2 research context and shared-resource ownership is next. No full `0.1.0` contract, capability schema, server module or runtime is released here.

## Frozen component

Common revision 1 uses JSON Schema 2020-12 and the restricted `urca-json-v1` profile. Its twelve named definitions cover domain references/keys, exact unsigned/signed decimal strings, positive revisions, lowercase hexadecimal values/digests, safe bare integers, scalar Unicode text, bounded semantic-version spelling and closed capability/server identities. The library root rejects requests; clients must select the intended definition or a later closed capability schema.

Five reserved semantic ID/alias mappings preserve the selected first surface. Contract target `0.1.0`, server `urca-research-domain` and explicit MCP `2025-11-25` are separate from implementation, schema, JSON profile, codec, storage, gateway and provider/adapter identities. Capability identity records require a raw schema artifact digest; passing the grammar is not approval, authority or evidence of a registered tool. Exact intent encoding remains U1.4.

The schema uses string patterns for int64/uint64 limits, avoiding large numeric schema bounds that the SDK can round. Schema keywords and references are linted before validation; optional formats, external retrieval, cycles and unsupported regex features cannot silently weaken the profile. Original request/control JSON rejects duplicate decoded keys, malformed UTF-8, BOM, lone surrogates, fractions/exponents, negative zero, nonstandard constants and unsafe numeric literals. Valid scalar text, escaped NUL, surrogate pairs, literal U+FFFD and Unicode normalization distinctions are preserved.

The earlier raw-u64 fixture vectors remain historical transport evidence and original retained bytes. They are not silently rewritten. The selected canonical control profile instead requires strings outside the safe bare-number range; opaque provider representations do not become canonical control input merely because their bytes contain JSON. Current authority/context and actual ingress enforcement remain later tests.

## Qualification

| Check | Observed result |
| --- | --- |
| Literal corpus | 103 independent cases: 34 accepted, 45 schema-denied and 24 rejected at the raw profile boundary |
| Numeric range sweep | 904 independently generated integers around powers, prefix substitutions and int64/uint64 limits; expectations use integer arithmetic against literal bounds |
| Two-engine decisions | All 1,887 wire-admitted literal/range cases match their independent expected verdicts in Python jsonschema 4.26.0 and Go jsonschema-go v0.4.3 |
| SDK projection | Go MCP SDK v1.9.0 preserves this schema's values through tool-schema serialization/decoding; projected bytes have a different digest |
| Decoder/schema mutations | All 15 deliberately broken guards/schema behaviors fail the public byte-entry tests in throwaway copies |
| Package controls | All six altered packages fail for exact-byte digest drift, unknown keyword, external reference, cyclic reference, regex extension or unsafe schema numeric literal |
| Go diagnostic | The SDK checker is built and exercised with `-race`; `go vet` passes; no live SDK session/server or gateway is started |

The [harness](integrations/urca/vocabulary/README.md), [measurement summary](integrations/urca/evidence/u11/checks.json), [mutation record](integrations/urca/evidence/u11/mutations.json) and [package controls](integrations/urca/evidence/u11/package-controls.json) preserve the checks. The Python decoder is a contract reference, not the future Go runtime boundary. The Go diagnostic uses the selected real SDK/schema APIs after the raw profile has admitted each value. It does not claim that Go's default JSON decoder itself rejects the profile's prohibited spellings.

Every source/schema mutant runs sequentially in its own process group with 512 MiB address space, 20 CPU seconds and a 30-second wall bound. Owned groups are killed on timeout; temporary copies select their contract directory explicitly and are removed. The final baseline and all mutations pass their expected verdicts. No working contract/source was left mutated. Tests do not depend on local dates/timezone.

## Exact schema commitment

The raw common-schema artifact digest is `de237be8fd621ad68569b4aaf154ee83c820426a02eec0bcbde65c8cff4bc17e`. The SDK projection digest is `8cc4a8cb55e4d5a49ef5ce8d499f760b7db450ae0082fba966de5a0c6d5a2e5e`. Both are recorded under their actual representations. Raw artifact hashing includes file whitespace and final newline; it is not the hash of a reserialized map or a claim of byte-transparent MCP transport. A whitespace-only schema change fails commitment verification even when its parsed JSON meaning is unchanged.

The component manifest commits its four payload artifacts and deliberately does not hash itself. The U1.1 validation record commits that manifest separately. Subsequent context/capability schemas are added alongside common revision 1; a changed common meaning needs an explicit revision/ID and retained prior bytes. The later aggregate release manifest must not turn this common-only component into a full contract by assumption.

## Preservation and handoff

The contract directory contains only JSON and Markdown. The independent diagnostic module remains under `integrations/urca/vocabulary/`; there is no `urca/go.mod`, server executable, signing key, database, network change or lab/provider/model operation. Existing application/deployment changes and U0 frozen artifacts remain intact. The active [U1 plan](URCA_U1_MILESTONES.md) records this completion while U0's initial entry snapshot stays unchanged.

U1.2 consumes these definitions to freeze research references, live versus historical access, binding revisions and shared-resource ownership. U1.3–U1.10 still own authority/management, intent/lifecycle, actual capabilities, evidence, complete profile budgets/sinks and the release corpus. U1.11 closes the full contract and supplies U2's implementation milestones. Actual Go raw admission, original-client gateway rejection, persistence recovery and real provider/model behavior remain unqualified until their owning stages.

Run `python3 integrations/urca/vocabulary/verify.py` for saved artifact/input integrity and completion checks. Run the full commands in the harness README to reproduce both schema engines and failure proofs.
