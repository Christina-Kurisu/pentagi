# URCA common vocabulary revision 1

Status: U1.1 common vocabulary frozen for dependent contract work. The target full contract is `0.1.0`, server identity `urca-research-domain`, with MCP protocol `2025-11-25`. The five capability names in [manifest.json](manifest.json) are reserved; no capability schema, registration, runtime or full release is qualified here. U1.2–U1.11 retain their own exits. The Go server module remains U2 work.

## Dialect and validation order

Use [JSON Schema 2020-12](https://json-schema.org/draft/2020-12/json-schema-core) with the explicit keyword subset in [json-profile.json](json-profile.json). [common.schema.json](common.schema.json) is a definitions library: its root rejects instances. Consumers select a named definition or reference it from a closed capability schema. An accepted primitive is not an authorized request or a registered capability.

Validation has three boundaries: bounded original UTF-8 bytes and strict JSON token decoding; schema constraints; and operation-specific domain authority/context/meaning. A schema engine sees decoded values and cannot recover discarded duplicate keys, malformed Unicode or number spellings. Repeat the checks on each applicable hop; actual original-client rejection before gateway reserialization remains a U3 gate. Do not claim that a downstream validator rejected bytes it never received.

Resolution is offline. Common revision 1 references only its own `$defs`; later package schemas may reference an explicitly pinned local artifact under its declared ID. Do not retrieve URLs from schema/request content, silently substitute an unknown dialect or resolve a missing reference to an empty permissive schema. Formats, dynamic references and custom assertion keywords are excluded. `format` is not an assertion used by this profile; the [validation specification](https://json-schema.org/draft/2020-12/json-schema-validation) distinguishes format annotation and assertion behavior.

Patterns use ASCII literals/classes, ordinary groups, alternation, anchors and repetition shared by Python's regex engine and the selected Go engine. No lookaround, backreferences or Unicode character categories are required. Explicit alphabet guards reject terminal newlines even where an engine's `$` can match before a final newline. String lengths in JSON Schema count characters, not UTF-8 bytes; ASCII-only identifiers/digits make those units equal for their own bounds. Unicode text/body/event byte budgets require byte accounting separately.

## Strict JSON profile

[RFC 8259](https://www.rfc-editor.org/rfc/rfc8259) is the JSON syntax/interoperability basis. URCA selects stricter admission rules: UTF-8 without BOM, exactly one JSON value with optional JSON whitespace, unique decoded member names at every depth, Unicode scalar strings and integer numeric lexemes within the interoperable safe range. These are URCA restrictions, not claims that the RFC universally forbids every broader spelling. A later request schema requires an object; primitive conformance vectors intentionally exercise individual non-object definitions.

Reject malformed/overlong UTF-8 and literal or escaped lone surrogates. Correct surrogate escape pairs decode to one scalar. Preserve literal U+FFFD, escaped NUL, composed/decomposed text and untrusted target content as data. Do not replace invalid bytes, apply NFC/NFKC, case-fold arbitrary text or reconstruct original provider bytes by decoding/reencoding. Member uniqueness is checked after escape decoding: `"a"` and `"\u0061"` are duplicates. Canonically equivalent Unicode spellings remain distinct scalar sequences; closed control schemas and ASCII identifiers apply separately.

Bare JSON numbers use integer tokens only, from `-9007199254740991` through `9007199254740991`. Reject negative zero, fractions, exponent notation, nonstandard NaN/Infinity and larger numeric literals before an engine can round/coerce them. In particular, `1.0` may satisfy a schema engine's mathematical integer type but fails this raw profile. Use typed strings for wider values. Booleans are never integers. Leading-zero bare numbers and trailing values are syntax errors.

The reference checker bounds original control input to 16,384 bytes, depth to 32 edges from root depth zero, and nodes to 4,096 including the root, container members and decoded property names. Reply/event callers must select their applicable raw bound; 65,536 bytes remains an acceptance target for later complete replies, not a new runtime guarantee. Source/provider representations are opaque bytes under their own contracts; this control profile does not relabel or rewrite them. Parsing budgets prevent this checker from advertising unbounded acceptance but do not prove a production memory/time limit.

## Definitions

| Definition | Frozen meaning |
| --- | --- |
| `DomainRef` | 1–128 ASCII characters, first alphanumeric and remainder alphanumeric or `._:-`; opaque identity, not a URL/path or proof of existence |
| `ClientOperationKey` | Same lexical shape; issuer/subject/project scope and immutable-intent meaning are U1.4 obligations |
| `DecimalU64` | Canonical decimal string from `0` to `18446744073709551615`; no sign or leading zero |
| `DecimalI64` | Canonical decimal string from `-9223372036854775808` to `9223372036854775807`; no plus, negative zero or leading zero |
| `Revision` | Positive `DecimalU64`; zero is reserved, overflow cannot wrap; revision ownership/change rules remain U1.2 |
| `HexU64` | `0x0` or `0x` plus 1–16 lowercase hex digits without leading zero; no implicit address space or native identity |
| `DigestSha256` | Exactly 64 lowercase hexadecimal characters; a digest does not establish evidence ownership, native truth or authorization |
| `SafeInteger` | Decoded integer within the bare-number range; strict token validation still runs first |
| `UnicodeText` | A string of valid Unicode scalar values; byte budgets, trust and allowed destinations remain separate |
| `SemanticVersion` | Three canonical decimal components, each 0–999999; no `v`, prerelease or build suffix; implementation build/revision identity is recorded separately |
| `CapabilityIdentity` | Closed semantic ID/alias/contract version/raw schema artifact digest binding for the five reserved capability mappings and target `0.1.0` |
| `ServerProtocolIdentity` | Closed server name, independently versioned implementation and explicitly negotiated `2025-11-25`; not a contract approval |

Decimal range limits are encoded entirely as ASCII patterns and lengths, rather than unsafe large JSON numeric schema bounds or optional format checks. Literal boundary/overflow cases and independent integer-arithmetic sweeps qualify those patterns. Coordinate tagging, nullable native facts, contexts, outcomes, evidence pages and actual request/result envelopes belong to subsequent schemas; `HexU64` alone is not a runtime address object.

## Identity, commitments and evolution

Keep semantic capability ID, exposed alias, capability contract version, schema artifact digest, server implementation version, MCP protocol, JSON profile, intent codec, store schema, gateway profile and provider/adapter qualification separate. `0.1-draft` is a historical source, not an alias for this vocabulary or the future released API. The implementation can change version without changing a contract, but affected qualification still needs evidence. A discovered identity/digest is not automatically approved.

SHA-256 binds the exact distributed schema file bytes, including UTF-8 encoding, whitespace and final newline. [The component manifest](manifest.json) records each artifact's length/digest and does not hash itself. The U1.1 validation record independently commits the manifest. Editing formatting changes the artifact identity even when schema semantics are unchanged. Never compute this digest from an SDK-decoded map, normalized JSON or a different serialization.

SDK transport can compact/reorder a schema object. The checker tests that this selected safe schema subset preserves values through SDK serialization and validates identically in Python and Go; it records the projection digest separately. That is not raw-byte preservation or authentication of a catalog assertion. U1.9/U3 must bind the actual catalog's qualified meaning to the approved artifact/profile, without trusting SDK-decoded large numeric bounds.

Common revision 1 is an immutable component baseline. Add later context/capability schemas alongside it. The aggregate full release manifest belongs to U1.11 and must not mark this partial component as a released server API. A changed common definition requires an explicit new component revision/ID, retained prior bytes and dependent revalidation; do not silently redefine the existing commitment. Do not add optional control fields to closed schemas under the assumption that every client tolerates them.

Breaking pre-1.0 semantic/effect/context/outcome changes require a new minor contract version and explicit compatibility/approval. Patch or formatting changes still alter affected artifact/configuration fingerprints and require their applicable checks. An unchanged alias does not permit substitution of new semantics. Intent codec/version evolution must preserve existing key interpretation rather than reopening old operations; U1.4 freezes its exact encoding. Data/store migrations cannot recreate evidence by executing the target again.

## Evidence and limits

[Literal vectors](fixtures/vocabulary-vectors.json) cover strict token admission, exact numeric strings, Unicode, IDs, versions, closed identities and library-root denial. The diagnostic checker and tests are in [the independent vocabulary harness](../../../integrations/urca/vocabulary/README.md). They exercise local schema/SDK APIs, not a server, gateway session or provider. The complete release corpus remains U1.10 work.

Python jsonschema 4.26.0 and the SDK's pinned `github.com/google/jsonschema-go v0.4.3` are the selected checker engines; the SDK is v1.9.0 and the diagnostic Go toolchain is 1.26.5. Versions identify the tested artifacts rather than asserting equivalence for every 2020-12 feature. Unknown keywords and unapproved references are rejected by the profile linter before validation; engine permissiveness is not a profile extension mechanism.
