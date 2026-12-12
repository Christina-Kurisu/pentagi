import hashlib
import json
from pathlib import Path
import re

from check import ROOT, verify_package


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    manifest = json.loads((ROOT / "URCA_U1_2_VALIDATION.json").read_text())
    assert manifest["milestone"] == "U1.2" and manifest["status"] == "complete_for_context_and_ownership_contracts"
    assert manifest["next_unit"] == "U1.3 authority, grants and private management" and manifest["full_contract_released"] is False
    for name, entry in manifest["artifact_sha256"].items():
        p = ROOT / name
        assert sha(p) == entry["sha256"] and p.stat().st_size == entry["bytes"], name
    for name, digest in manifest["input_sha256"].items():
        assert sha(ROOT / name) == digest, "input drift: " + name
    component = verify_package()
    checks = json.loads((ROOT / "integrations/urca/evidence/u12/checks.json").read_text())
    assert checks["schema_cases"] == checks["cross_engine_schema_decisions"] == 41 and checks["semantic_cases"] == 71
    assert checks["context_manifest_sha256"] == sha(ROOT / "urca/contracts/v0/context-manifest.json")
    assert checks["context_schema_sha256"] == component["artifacts"]["context.schema.json"]["sha256"]
    assert checks["sdk_projection"]["raw_artifact_sha256"] == checks["sdk_bundle_sha256"]
    assert checks["runtime_server_or_locking_qualified"] is False and checks["real_native_attestation_or_exclusive_ownership_proven"] is False
    mutants = json.loads((ROOT / "integrations/urca/evidence/u12/mutations.json").read_text())
    assert len(mutants) == 27 and mutants[0]["baseline_passed"] and all(r["expected_failure_observed"] for r in mutants[1:])
    controls = json.loads((ROOT / "integrations/urca/evidence/u12/package-controls.json").read_text())
    assert len(controls) == 6 and all(r["expected_failure_observed"] for r in controls)
    protected = json.loads((ROOT / "integrations/urca/evidence/u12/protected-inputs.json").read_text())
    for entry in protected["files"]:
        assert sha(ROOT / entry["path"]) == entry["sha256"], "application changed: " + entry["path"]
    assert not (ROOT / "urca/go.mod").exists()
    assert all(p.suffix in (".json", ".md") for p in (ROOT / "urca").rglob("*") if p.is_file())
    for name in manifest["documents_checked"]:
        p = ROOT / name
        text = p.read_text()
        for target in re.findall(r"\]\(([^)]+)\)", text):
            if "://" in target or target.startswith("#"):
                continue
            target = target.split("#", 1)[0]
            assert not target or (p.parent / target).exists(), (name, target)
        if name != "PROJECT_GUIDE.md":
            assert all(line == line.rstrip() for line in text.splitlines()), name
    print(json.dumps({"status":"passed_for_U1.2_contract_reference_only","definitions":14,"schema_cases":41,"semantic_cases":71,"mutations_detected":26,"package_controls_detected":6,"protected_modified_files_unchanged":len(protected["files"]),"full_contract_released":False,"next_at_U1.2_exit":manifest["next_unit"]},indent=2))


if __name__ == "__main__":
    main()
