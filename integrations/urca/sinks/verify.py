#!/usr/bin/env python3
import hashlib
import importlib.util
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def verify():
    manifest = json.loads((ROOT / "URCA_GATEWAY_SINKS_VALIDATION.json").read_text())
    def matches(path, expected):
        data = path.read_bytes()
        assert hashlib.sha256(data).hexdigest() == expected["sha256"], str(path)
        if "bytes" in expected:
            assert len(data) == expected["bytes"], str(path)
    for name, expected in manifest["artifact_sha256"].items():
        matches(ROOT / name, expected)
    frozen = set()
    for previous in manifest["consolidated_qualification"]["prior_manifests"]:
        path = ROOT / previous["path"]
        matches(path, {"sha256": previous["sha256"]})
        value = json.loads(path.read_text())
        assert len(value["artifact_sha256"]) == previous["frozen_artifacts_verified"]
        for name, expected in value["artifact_sha256"].items():
            matches(ROOT / name, expected if isinstance(expected, dict) else {"sha256": expected})
            frozen.add(name)
    assert len(frozen) == 140, "historical artifact count"
    spec = importlib.util.spec_from_file_location("sink_validator", HERE / "validate.py")
    checker = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(checker)
    for name, profile in manifest["profiles"].items():
        directory = ROOT / profile["evidence"]
        actual = checker.validate(directory)
        assert actual == profile["validation"] == json.loads((directory / "validation.json").read_text()), name
        run = json.loads((directory / "run.json").read_text())
        assert run["runner_sha256"] == manifest["artifact_sha256"]["integrations/urca/sinks/run.py"]["sha256"], "runner drift"
        assert run["gateway_binary_sha256"] == manifest["gateway"]["binary_sha256"]
        assert run["fixture_binary_sha256"] == manifest["fixture"]["binary_sha256"]
        assert run["collector_binary_sha256"] == manifest["collector"]["binary_sha256"]
    assert sum(p["validation"]["cases"] for p in manifest["profiles"].values()) == 91
    proofs = ROOT / "integrations/urca/evidence/u035"
    mutations = json.loads((proofs / "collector-mutations.json").read_text())
    assert len(mutations) == 7 and mutations[0]["baseline_passed"] and all(m["expected_failure_observed"] for m in mutations[1:]), "source proofs"
    evidence = json.loads((proofs / "evidence-mutations.json").read_text())
    assert evidence["baseline_profiles_passed"] == 3 and len(evidence["mutations"]) == 8 and all(m["expected_failure_observed"] for m in evidence["mutations"]), "checker proofs"
    print(json.dumps({"status": "passed_with_measured_limitations", "U0.3": "complete_for_isolated_feasibility", "U0": "in_progress", "next": "U0.4 implementation and trust decisions", "frozen_prior_artifacts": len(frozen), "new_artifacts": len(manifest["artifact_sha256"]), "cases": 91}, indent=2))


if __name__ == "__main__":
    verify()
