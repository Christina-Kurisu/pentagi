"""Verify D2 identities, dependency rules, catalog compatibility and prior evidence."""
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / "integrations/urca/evidence/d2"


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def dependencies():
    env = dict(os.environ, GOPROXY="off", GOTOOLCHAIN="local", GOMODCACHE=str(ROOT / "integrations/urca/.local/go-mod"), GOCACHE=str(ROOT / "integrations/urca/.local/go-cache"))
    go = ROOT / "integrations/x64dbg/.local/toolchains/go/bin/go"
    packages = ["application", "core", "domain", "ports", "capabilities/functionanalysis", "capabilities/runtimeobservation"]
    args = [go, "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}"] + ["./internal/" + name for name in packages]
    imports = set(subprocess.check_output(args, cwd=ROOT / "urca", env=env, text=True).split())
    allowed = {"urca/internal/" + name for name in packages} | {"urca/contracts", "github.com/google/jsonschema-go/jsonschema"}
    assert imports == allowed, sorted(imports ^ allowed)
    direct = subprocess.check_output([go, "list", "-f", "{{join .Imports \" \"}}", *args[5:]], cwd=ROOT / "urca", env=env, text=True).split()
    assert not any(item.startswith(("net/", "database/")) or item == "net" for item in direct)
    return sorted(imports)


def catalogs():
    host = ROOT / "backend/pkg/urca/contracts"
    domain = ROOT / "urca/contracts/v0"
    profile = host / "file-profile.json"
    assert sha(profile) == sha(ROOT / "urca/internal/fileanalysis/profile.json") == sha(ROOT / "urca/internal/capabilities/functionanalysis/profile.json")
    file = json.loads(profile.read_text())
    assert file["version"] == "1.0.0" and set(file["tool_schemas"]) == {"artifact_inspect", "operation_get", "evidence_read"}
    assert sha(domain / "catalog-u2.json") == sha(host / "catalog.json")
    entries = json.loads((host / "catalog.json").read_text())["capabilities"]
    names = {"runtime_status_observe", "runtime_modules_observe", "operation_get", "operation_cancel", "evidence_read"}
    assert len(entries) == 5 and {entry["alias"] for entry in entries} == names
    for entry in entries:
        assert entry["contract_version"] == "0.1.0"
        schema = ("evidence_read-u2" if entry["alias"] == "evidence_read" else entry["alias"]) + ".json"
        assert sha(domain / "compiled" / schema) == sha(host / schema), schema
    return {"file": sorted(file["tool_schemas"]), "observation": sorted(names)}


def verify():
    if not __debug__:
        raise RuntimeError("verification requires enabled assertions")
    manifest = json.loads((ROOT / "URCA_D2_COMPLETION_VALIDATION.json").read_text())
    assert manifest["milestones"] == ["D2.1", "D2.2", "D2.3", "D2.4"]
    for name, digest in manifest["files"].items():
        assert sha(ROOT / name) == digest, name
    entry = json.loads((BASE / "entry.json").read_text())
    assert entry["d1_verified"]
    archived = {name for name in entry["files"] if name.startswith("urca/")}
    assert len(archived) == 5 and archived <= manifest["files"].keys()

    def previous_sha(path):
        name = str(path.relative_to(ROOT))
        return sha(BASE / "predecessor-sources" / name if name in archived else path)

    for name, digest in entry["files"].items():
        assert previous_sha(ROOT / name) == digest, name
    spec = importlib.util.spec_from_file_location("d1", ROOT / "integrations/urca/standalone/verify.py")
    d1 = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(d1)
    d1.sha = previous_sha
    assert d1.verify()["passed"]
    log = (BASE / "run.txt").read_text()
    assert "FAIL" not in log and "go vet passed" in log
    packages = {line.split()[1] for line in log.splitlines() if line.startswith("ok  ")}
    assert len(packages) == 20
    for result in ["reason=timeout", "reason=stale_context", "revoked reason=map[code:not_authorized retryable:false] calls=0", "evidence=<nil> calls=1", "inline omitted", "cleanup=unverified", "cancel after fence=true", "cancel after fence=false", "--- PASS: TestApp_New_KilledProcessRecoveryWithoutReplay", "--- PASS: TestOperations_Submit_TerminalWriteFailurePreservesFenceAndQuarantine", "--- PASS: TestDeployment_Open_StandaloneGatewayContinuity"]:
        assert result in log, result
    mutations = (BASE / "mutations.txt").read_text().splitlines()
    assert len(set(mutations)) == 8 and all(line.startswith("Mutation detected ") for line in mutations)
    return {"passed": True, "d1_verified": True, "race_packages": len(packages), "mutations": len(mutations), "catalogs": catalogs(), "dependencies": dependencies()}


if __name__ == "__main__":
    print(json.dumps(verify(), indent=2))
