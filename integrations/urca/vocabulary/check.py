import argparse
import base64
import hashlib
import importlib.metadata
import json
from pathlib import Path
import re
import subprocess

from jsonschema import Draft202012Validator
import wire

ROOT = Path(__file__).resolve().parents[3]


def sha(data):
    return hashlib.sha256(data).hexdigest()


def lint_schema(schema, profile):
    definitions = schema["$defs"]

    def walk(s):
        if isinstance(s, bool):
            return
        assert isinstance(s, dict), "invalid schema object"
        assert set(s) <= set(profile["allowed_keywords"]), "unapproved schema keyword"
        if "$schema" in s:
            assert s["$schema"] == "https://json-schema.org/draft/2020-12/schema", "dialect drift"
        if "$ref" in s:
            ref = s["$ref"]
            assert ref.startswith("#/$defs/") and ref[8:] in definitions, "unapproved schema reference"
        if "pattern" in s:
            pattern = s["pattern"]
            assert all(ord(c) < 128 for c in pattern), "unapproved regex subset"
            assert "(?" not in pattern.replace("(?:", "") and not re.search(r"\\[1-9dDsSwWpP]", pattern), "unapproved regex subset"
        for key in ("properties", "$defs"):
            for value in s.get(key, {}).values():
                walk(value)
        for key in ("not", "additionalProperties"):
            if key in s:
                walk(s[key])
        for key in ("allOf", "anyOf", "oneOf"):
            for value in s.get(key, []):
                walk(value)

    walk(schema)
    def refs(value):
        if isinstance(value, dict):
            return ({value["$ref"][8:]} if "$ref" in value else set()).union(*(refs(v) for v in value.values()))
        if isinstance(value, list):
            return set().union(*(refs(v) for v in value))
        return set()
    graph = {name: refs(s) for name, s in definitions.items()}
    complete = set()
    def visit(name, active):
        assert name not in active, "cyclic common reference"
        if name in complete:
            return
        for target in graph[name]:
            visit(target, active | {name})
        complete.add(name)
    for name in graph:
        visit(name, set())
    assert schema["not"] == {}, "library root must reject requests"
    Draft202012Validator.check_schema(schema)


def package(base):
    manifest = wire.load((base / "manifest.json").read_bytes(), max_bytes=65536)
    assert manifest["status"] == "common_vocabulary_frozen_full_release_pending" and manifest["full_contract_released"] is False
    for name, entry in manifest["artifacts"].items():
        p = (base / name).resolve()
        assert p.is_relative_to(base.resolve()) and p.is_file(), "unapproved artifact path"
        raw = p.read_bytes()
        assert sha(raw) == entry["sha256"] and len(raw) == entry["bytes"], "raw artifact digest: " + name
    assert set(manifest["artifacts"]) == {"common.schema.json", "json-profile.json", "compatibility.md", "fixtures/vocabulary-vectors.json"}
    schema = wire.load((base / "common.schema.json").read_bytes(), max_bytes=65536)
    profile = wire.load((base / "json-profile.json").read_bytes())
    assert schema["$id"] == manifest["common_schema_id"]
    assert profile["profile_id"] == manifest["json_profile"] == "urca-json-v1"
    assert profile["schema_dialect"] == manifest["schema_dialect"] == schema["$schema"]
    assert profile["format_assertions_used"] is False
    assert manifest["mcp_protocol_version"] == "2025-11-25" and manifest["contract_release_target"] == "0.1.0"
    lint_schema(schema, profile)
    return manifest, schema


def schema_validator(schema, definition):
    if definition == "__root__":
        return Draft202012Validator(schema)
    return Draft202012Validator({"$schema": schema["$schema"], "$defs": schema["$defs"], "$ref": "#/$defs/" + definition})


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--package", type=Path, default=ROOT / "urca/contracts/v0")
    parser.add_argument("--sdk-binary", type=Path, default=ROOT / "integrations/urca/.local/u11/vocabulary-sdk-check")
    parser.add_argument("--check-package-only", action="store_true")
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    manifest, schema = package(args.package)
    if args.check_package_only:
        print(json.dumps({"status": "package_integrity_only", "full_release": False}))
        return
    assert importlib.metadata.version("jsonschema") == "4.26.0", "unqualified Python validator version"
    validators = {name: schema_validator(schema, name) for name in [*schema["$defs"], "__root__"]}
    source = json.loads((args.package / "fixtures/vocabulary-vectors.json").read_text())["cases"]
    request, expected = [], {}
    wire_rejections = 0
    for c in source:
        raw = base64.b64decode(c["raw_base64"], validate=True)
        try:
            value = wire.load(raw)
        except wire.WireError as e:
            assert c["stage"] == "wire" and str(e) == c["code"], c["id"]
            wire_rejections += 1
            continue
        assert c["stage"] != "wire", "accepted invalid raw input: " + c["id"]
        verdict = validators[c["definition"]].is_valid(value)
        assert verdict == (c["stage"] == "accepted"), c["id"]
        if "expected_value" in c:
            assert value == c["expected_value"], c["id"]
        request.append({"id": c["id"], "definition": c["definition"], "value": value})
        expected[c["id"]] = verdict
    samples = {0, -1, 1, 18446744073709551615, 18446744073709551616, -9223372036854775808, -9223372036854775809, 9223372036854775807, 9223372036854775808}
    for n in range(67):
        for offset in (-1, 0, 1):
            samples.update((2 ** n + offset, -(2 ** n) + offset))
    for bound in ("18446744073709551615", "9223372036854775807", "9223372036854775808"):
        for i in range(len(bound)):
            for digit in "0123456789":
                samples.add(int(bound[:i] + digit + bound[i+1:]))
    for i, n in enumerate(sorted(samples)):
        for name, want in (("DecimalU64", 0 <= n <= 18446744073709551615), ("DecimalI64", -9223372036854775808 <= n <= 9223372036854775807)):
            id = "range-" + name + "-" + str(i)
            assert validators[name].is_valid(str(n)) == want, id
            request.append({"id": id, "definition": name, "value": str(n)})
            expected[id] = want
    run = subprocess.run([str(args.sdk_binary.resolve()), str((args.package / "common.schema.json").resolve())], input=json.dumps({"cases": request}, ensure_ascii=False), text=True, capture_output=True, timeout=45, check=True)
    sdk = json.loads(run.stdout)
    assert sdk["decisions"] == expected, "Go/Python schema decisions differ"
    assert sdk["schema_values_preserved"] and sdk["raw_artifact_sha256"] == sha((args.package / "common.schema.json").read_bytes())
    sdk.pop("decisions")
    report = {"status": "passed_for_U1.1_vocabulary_only", "literal_vectors": len(source), "raw_profile_rejections": wire_rejections, "range_sweep_samples": len(samples), "cross_engine_schema_decisions": len(request), "python_jsonschema": importlib.metadata.version("jsonschema"), "go_schema_engine": "github.com/google/jsonschema-go v0.4.3", "sdk": "github.com/modelcontextprotocol/go-sdk v1.9.0", "sdk_binary_sha256": sha(args.sdk_binary.read_bytes()), "sdk_projection": sdk, "manifest_sha256": sha((args.package / "manifest.json").read_bytes()), "full_contract_released": False, "server_or_gateway_runtime_qualified": False}
    if args.output:
        args.output.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
