"""Check D5 fixture receipts and the unmodified D4 acceptance separately."""
import hashlib
import importlib.util
import json
from pathlib import Path
import re
import shutil
import sys
import tempfile

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / "integrations/urca/evidence/d5"


def read(path):
    return json.loads(path.read_bytes())


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def previous(entry):
    assert entry["d4_verified"] and entry["predecessor"] == sha(ROOT / "URCA_D4_COMPLETION_VALIDATION.json")
    with tempfile.TemporaryDirectory() as tmp:
        tree = Path(tmp)
        for name in ("urca", "integrations/urca", "backend/pkg/urca"):
            shutil.copytree(ROOT / name, tree / name, symlinks=True, ignore=shutil.ignore_patterns(".local", "__pycache__", "node_modules"))
        for name in ("integrations/x64dbg/.local", "integrations/urca/.local"):
            path = tree / name
            path.parent.mkdir(exist_ok=True, parents=True)
            path.symlink_to(ROOT / name)
        for path in ROOT.glob("URCA*"):
            if path.is_file():
                shutil.copyfile(path, tree / path.name)
        for manifest in [*ROOT.glob("URCA*VALIDATION.json"), ROOT / "integrations/urca/evidence/u7/entry-inputs.json"]:
            for name in read(manifest).get("files", {}):
                if not isinstance(name, str) or ".local" in Path(name).parts or not name.startswith(("backend/", "frontend/", "integrations/", "docker-compose-urca", "IMPLEMENTATION_PLAN.md", "INTEGRATION_ARCHITECTURE.md", "PROJECT_GUIDE.md")):
                    continue
                dest = tree / name
                assert dest.resolve().is_relative_to(tree)
                if not dest.exists() and (ROOT / name).is_file():
                    dest.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copyfile(ROOT / name, dest)
        for name, digest in entry["files"].items():
            archived = BASE / "predecessor-sources" / name
            dest = tree / name
            assert dest.resolve().is_relative_to(tree) and sha(archived) == digest
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(archived, dest)
        spec = importlib.util.spec_from_file_location("d4", tree / "integrations/urca/d4/verify.py")
        d4 = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(d4)
        assert d4.verify()["passed"]


def verify():
    if not __debug__:
        raise RuntimeError("assertions required")
    entry = read(BASE / "entry.json")
    manifest = read(ROOT / "URCA_D5_FIXTURE_VALIDATION.json")
    assert manifest["live_release"] == "pending" and entry["files"].keys() <= manifest["files"].keys()
    for name, digest in manifest["files"].items():
        assert sha(ROOT / name) == digest, name
    previous(entry)
    run = (BASE / "run.txt").read_text()
    for package in ("urca", "controller", "server/services"):
        assert "ok  \tpentagi/pkg/" + package + "\t" in run
    assert "host vet passed" in run and "FAIL" not in run
    for receipt in (run, (BASE / "browser.txt").read_text()):
        ids = re.findall(r"browser (?:live|history) (fe-[0-9a-f]{64})", receipt)
        assert len(ids) == 2 and ids[0] == ids[1]
        assert "provider_calls=1 model_runtime_absent=true" in receipt
        assert "--- PASS: TestURCA_ManualRun_BrowserRecoversOneConfirmedInspection" in receipt
    frontend = (BASE / "frontend.txt").read_text()
    assert "frontend checks passed" in frontend and "5 passed" in frontend
    faults = (BASE / "mutations.txt").read_text().splitlines()
    assert len(set(faults)) == 4 and all(line.startswith("Mutation detected ") for line in faults)
    return {"fixture_passed": True, "d4_verified": True, "browser_runs": 2, "mutations": 4, "live_release": "pending"}


if __name__ == "__main__":
    print(json.dumps(verify(), indent=2))
