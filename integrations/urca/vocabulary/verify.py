import hashlib
import json
from pathlib import Path
import re

import check

ROOT = Path(__file__).resolve().parents[3]


def main():
    manifest = json.loads((ROOT / "URCA_U1_1_VALIDATION.json").read_text())
    assert manifest["milestone"] == "U1.1" and manifest["status"] == "complete_for_common_vocabulary"
    assert manifest["full_contract_released"] is False and manifest["next_unit"] == "U1.2 research context and shared-resource ownership"
    for name, entry in manifest["artifact_sha256"].items():
        p = ROOT / name
        assert hashlib.sha256(p.read_bytes()).hexdigest() == entry["sha256"] and p.stat().st_size == entry["bytes"], name
    for name, digest in manifest["input_sha256"].items():
        assert hashlib.sha256((ROOT / name).read_bytes()).hexdigest() == digest, "input drift: " + name
    package, schema = check.package(ROOT / "urca/contracts/v0")
    assert len(schema["$defs"]) == 12 and package["full_contract_released"] is False
    record = json.loads((ROOT / "integrations/urca/evidence/u11/checks.json").read_text())
    assert record["literal_vectors"] == 103 and record["range_sweep_samples"] == 904 and record["cross_engine_schema_decisions"] == 1887
    assert record["manifest_sha256"] == hashlib.sha256((ROOT / "urca/contracts/v0/manifest.json").read_bytes()).hexdigest()
    assert record["sdk_projection"]["raw_artifact_sha256"] == package["artifacts"]["common.schema.json"]["sha256"]
    assert record["full_contract_released"] is False and record["server_or_gateway_runtime_qualified"] is False
    mutations = json.loads((ROOT / "integrations/urca/evidence/u11/mutations.json").read_text())
    assert len(mutations) == 16 and mutations[0]["baseline_passed"] and all(r["expected_failure_observed"] for r in mutations[1:])
    controls = json.loads((ROOT / "integrations/urca/evidence/u11/package-controls.json").read_text())
    assert len(controls) == 6 and all(r["expected_failure_observed"] for r in controls)
    protected = json.loads((ROOT / "integrations/urca/evidence/u11/protected-inputs.json").read_text())
    for entry in protected["files"]:
        assert hashlib.sha256((ROOT / entry["path"]).read_bytes()).hexdigest() == entry["sha256"], "application changed: " + entry["path"]
    assert not (ROOT / "urca/go.mod").exists()
    assert all(p.suffix in (".json", ".md") for p in (ROOT / "urca").rglob("*") if p.is_file()), "runtime source in contract directory"
    for name in manifest["documents_checked"]:
        path = ROOT / name
        text = path.read_text()
        for target in re.findall(r"\]\(([^)]+)\)", text):
            if "://" in target or target.startswith("#"):
                continue
            target = target.split("#", 1)[0]
            assert not target or (path.parent / target).exists(), (name, target)
        if name != "PROJECT_GUIDE.md":
            assert all(line == line.rstrip() for line in text.splitlines()), name
    print(json.dumps({"status": "passed_for_U1.1_vocabulary_only", "definitions": 12, "literal_vectors": 103, "cross_engine_decisions": 1887, "mutations_detected": 15, "package_controls_detected": 6, "protected_modified_files_unchanged": len(protected["files"]), "U1": "in_progress", "full_contract_released": False, "next_at_U1.1_exit": manifest["next_unit"]}, indent=2))


if __name__ == "__main__":
    main()
