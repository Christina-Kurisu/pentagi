"""Verify saved D1 evidence without starting services or rewriting historical pins."""
import hashlib
import importlib.util
import json
from pathlib import Path
import sys

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / "integrations/urca/evidence/d1"


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def verify():
    if not __debug__:
        raise RuntimeError("verification requires enabled assertions")
    manifest = json.loads((ROOT / "URCA_D1_COMPLETION_VALIDATION.json").read_text())
    baseline = json.loads((BASE / "baseline.json").read_text())
    assert baseline["baseline"] and manifest["milestones"] == ["D1.1", "D1.2", "D1.3", "D1.4"]
    assert set(baseline["predecessors"]) <= manifest["files"].keys()
    for name, digest in manifest["files"].items():
        assert sha(ROOT / name) == digest, name

    def historical(path):
        name = str(path.relative_to(ROOT))
        return sha(BASE / "predecessor-sources" / name if name in baseline["predecessors"] else path)

    for name, digest in baseline["inputs"].items():
        path = ROOT / name
        if digest is None:
            assert not path.exists(), name
        else:
            assert historical(path) == digest, name
    assert sha(ROOT / "URCA_PROVIDER_ORGANIZATION_VALIDATION.json") == baseline["manifest"]
    spec = importlib.util.spec_from_file_location("organization", ROOT / "integrations/urca/organization/verify.py")
    previous = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(previous)
    previous.sha = historical
    assert previous.verify()["passed"]

    log = (BASE / "run.txt").read_text()
    assert baseline["go"] in log and "FAIL" not in log and "go vet passed" in log
    packages = {line.split()[1] for line in log.splitlines() if line.startswith("ok  ")}
    assert len(packages) == 20 and "urca/internal/fileanalysis" in packages
    for result in ("--- PASS: TestDeployment_Open_StandaloneGatewayContinuity", "--- PASS: TestService_Submit_FencesBeforeDispatchAndRejectsOtherOwnersAndBusyRequests", "typed provider_invocations=1 after duplicates and restart", "execution=not_started admission=available provider_invocations=0", "execution=unknown admission=resource_quarantined provider_invocations=1"):
        assert result in log, result
    assert log.count("Mutation detected ") == 3
    receipt, = [json.loads(line.split("D1 receipt ")[1]) for line in log.splitlines() if "D1 receipt " in line]
    assert receipt["operations"] == 1 and receipt["pages_per_pass"] > 1 and receipt["history"] == "history_only"
    assert receipt["operation"].startswith("fo-") and receipt["evidence"].startswith("fe-") and len(bytes.fromhex(receipt["evidence"][3:])) == 32
    assert receipt["rejections"] == ["wrong_credential", "stale_context", "intent_conflict", "history_only"]
    for action in ("open_binary", "analyze_function", "close_binary"):
        assert receipt["native_calls"].count(action) == 1
    return {"passed": True, "historical_verification": True, "packages": len(packages), "receipt": receipt}


if __name__ == "__main__":
    print(json.dumps(verify(), indent=2))
