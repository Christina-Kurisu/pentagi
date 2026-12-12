"""Check D3 saved evidence and D2 compatibility without starting services."""
import hashlib
import importlib.util
import json
from pathlib import Path
import re
import sys

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / "integrations/urca/evidence/d3"


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def verify():
    if not __debug__:
        raise RuntimeError("enable assertions")
    manifest = json.loads((ROOT / "URCA_D3_COMPLETION_VALIDATION.json").read_text())
    assert manifest["milestones"] == ["D3.1", "D3.2", "D3.3", "D3.4"]
    for name, digest in manifest["files"].items():
        assert sha(ROOT / name) == digest, name
    entry = json.loads((BASE / "entry.json").read_text())
    assert entry["d2_verified"] and entry["predecessor"] == sha(ROOT / "URCA_D2_COMPLETION_VALIDATION.json")
    spec = importlib.util.spec_from_file_location("d2", ROOT / "integrations/urca/d2/verify.py")
    d2 = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(d2)
    assert d2.verify()["passed"]
    log = (BASE / "run.txt").read_text()
    assert "FAIL" not in log and "host vet passed" in log
    assert "--- PASS: TestProject_OpenProject_RestoresVerifiedHistoryAcrossConversations" in log
    for package in ("urca", "controller", "server/services"):
        assert "ok  \tpentagi/pkg/" + package + "\t" in log
    match = re.search(r"restored operation=(fo-[a-f0-9]{32}) evidence=(fe-[a-f0-9]{64}) source=([a-f0-9]{64}) newer=(fe-[a-f0-9]{64}) entries=6 provider_starts=0", log)
    assert match and match[2] != match[4] and match[3] == hashlib.sha256(b"1" * 18000).hexdigest()
    mutations = (BASE / "mutations.txt").read_text().splitlines()
    assert mutations.pop(0) == log.splitlines()[0]
    assert len(set(mutations)) == 6 and all(line.startswith("Mutation detected ") for line in mutations)
    return {"passed": True, "d2_verified": True, "evidence": match[2], "source": match[3], "mutations": len(mutations)}


if __name__ == "__main__":
    print(json.dumps(verify(), indent=2))
