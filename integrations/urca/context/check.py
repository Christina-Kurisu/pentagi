import argparse
import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys

from cases import DATA, scene
from contracts import BASE, COMMON, ROOT, SCHEMA, VALIDATORS, wire
from reference import evaluate

sys.path.insert(0, str(ROOT / "integrations/urca/vocabulary"))
spec = importlib.util.spec_from_file_location("urca_u11_checker", ROOT / "integrations/urca/vocabulary/check.py")
vocabulary = importlib.util.module_from_spec(spec)
spec.loader.exec_module(vocabulary)
sys.path.pop(0)


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def bundle():
    assert not any(name.startswith("Common_") for name in SCHEMA["$defs"]), "bundle namespace collision"
    common_id = COMMON["$id"]
    def rewrite(value, common=False):
        if isinstance(value, dict):
            output = {}
            for key, child in value.items():
                if key == "$ref":
                    if child.startswith(common_id + "#/$defs/"):
                        child = "#/$defs/Common_" + child[len(common_id + "#/$defs/"):]
                    elif child.startswith("#/$defs/"):
                        child = "#/$defs/" + ("Common_" if common else "") + child[8:]
                    else:
                        raise AssertionError("unapproved context reference")
                    output[key] = child
                else:
                    output[key] = rewrite(child, common)
            return output
        if isinstance(value, list):
            return [rewrite(v, common) for v in value]
        return value
    result = {"$schema": SCHEMA["$schema"], "$id": "urn:urca:diagnostic:context-sdk-bundle:1", "$defs": rewrite(SCHEMA["$defs"]), "not": {}}
    result["$defs"].update({"Common_" + k: rewrite(v, True) for k, v in COMMON["$defs"].items()})
    vocabulary.lint_schema(result, wire.load((BASE / "json-profile.json").read_bytes()))
    return result


def verify_package():
    manifest = wire.load((BASE / "context-manifest.json").read_bytes(), max_bytes=65536)
    assert manifest["status"] == "context_contract_frozen_full_release_pending" and manifest["full_contract_released"] is False
    assert manifest["schema_id"] == SCHEMA["$id"] == "urn:urca:contracts:0.1.0:context:1"
    assert manifest["common_schema_sha256"] == digest(BASE / "common.schema.json"), "common import drift"
    assert manifest["common_manifest_sha256"] == digest(BASE / "manifest.json"), "common manifest drift"
    vocabulary.package(BASE)
    assert set(manifest["artifacts"]) == {"context.schema.json", "context-and-ownership.md", "fixtures/context-registry.json", "fixtures/context-vectors.json"}
    for name, entry in manifest["artifacts"].items():
        path = (BASE / name).resolve()
        assert path.is_relative_to(BASE.resolve()) and path.is_file(), "unapproved artifact path"
        assert digest(path) == entry["sha256"] and path.stat().st_size == entry["bytes"], "context artifact drift: " + name
    return manifest


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--output", type=Path)
    p.add_argument("--sdk-bundle", type=Path)
    p.add_argument("--check-package-only", action="store_true")
    p.add_argument("--sdk-binary", type=Path, default=ROOT / "integrations/urca/.local/u11/vocabulary-sdk-check")
    args = p.parse_args()
    verify_package()
    bundled = bundle()
    if args.check_package_only:
        print(json.dumps({"status":"context_package_integrity_only","runtime_qualified":False}))
        return
    assert args.output and args.sdk_bundle, "full checks require --output and --sdk-bundle"
    args.sdk_bundle.write_text(json.dumps(bundled, indent=2) + "\n")
    request, expected = [], {}
    for c in DATA["schema_cases"]:
        assert VALIDATORS[c["definition"]].is_valid(c["value"]) == c["valid"], c["id"]
        request.append({"id": c["id"], "definition": c["definition"], "value": c["value"]})
        expected[c["id"]] = c["valid"]
    results = []
    for c in DATA["semantic_cases"]:
        value = scene(c)
        before = copy.deepcopy(value)
        result = evaluate(value)
        assert value == before, "reference procedure changed registry: " + c["id"]
        assert {k: result[k] for k in ("eligible", "code")} == c["expected"], c["id"]
        if c.get("expected_lookups") is not None:
            assert result["lookups"] == c["expected_lookups"], c["id"]
        results.append({"id": c["id"], **result})
    run = subprocess.run([str(args.sdk_binary.resolve()), str(args.sdk_bundle.resolve())], input=json.dumps({"cases": request}), text=True, capture_output=True, check=True, timeout=45)
    sdk = json.loads(run.stdout)
    assert sdk["decisions"] == expected and sdk["schema_values_preserved"] and sdk["raw_artifact_sha256"] == digest(args.sdk_bundle), "context schema engine mismatch"
    sdk.pop("decisions")
    report = {"status": "passed_for_U1.2_contract_reference_only", "schema_cases": len(request), "semantic_cases": len(results), "cross_engine_schema_decisions": len(request), "common_schema_sha256": digest(BASE / "common.schema.json"), "context_schema_sha256": digest(BASE / "context.schema.json"), "context_manifest_sha256": digest(BASE / "context-manifest.json"), "sdk_binary_sha256": digest(args.sdk_binary), "sdk_bundle_sha256": digest(args.sdk_bundle), "sdk_projection": sdk, "semantic_results": results, "real_native_attestation_or_exclusive_ownership_proven": False, "runtime_server_or_locking_qualified": False}
    args.output.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps({k: v for k, v in report.items() if k != "semantic_results"}, indent=2))


if __name__ == "__main__":
    main()
