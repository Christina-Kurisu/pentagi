"""Compare the public projections and verify D3 against its original source tree."""
import hashlib
import importlib.util
import json
from pathlib import Path
import shutil
import sys
import tempfile

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / "integrations/urca/evidence/d4"


def read(path):
    return json.loads(path.read_bytes())


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def load(path):
    spec = importlib.util.spec_from_file_location("stage", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def predecessor(entry):
    assert entry["d3_verified"] and sha(ROOT / "URCA_D3_COMPLETION_VALIDATION.json") == entry["predecessor"]
    with tempfile.TemporaryDirectory() as tmp:
        tree = Path(tmp)
        for directory in ("urca", "backend/pkg/urca", "integrations/urca"):
            shutil.copytree(ROOT / directory, tree / directory, ignore=shutil.ignore_patterns(".local", "__pycache__", "node_modules"), symlinks=True)
        for path in ROOT.glob("URCA*"):
            if path.is_file():
                shutil.copyfile(path, tree / path.name)
        for manifest in [*ROOT.glob("URCA*VALIDATION.json"), ROOT / "integrations/urca/evidence/u7/entry-inputs.json"]:
            for name in read(manifest).get("files", {}):
                if isinstance(name, str) and name.startswith(("backend/", "frontend/", "integrations/", "docker-compose-urca", "IMPLEMENTATION_PLAN.md", "INTEGRATION_ARCHITECTURE.md", "PROJECT_GUIDE.md")):
                    target = tree / name
                    assert target.resolve().is_relative_to(tree)
                    if not target.exists() and (ROOT / name).is_file():
                        target.parent.mkdir(parents=True, exist_ok=True)
                        shutil.copyfile(ROOT / name, target)
        for name, expected in entry["files"].items():
            saved = BASE / "predecessor-sources" / name
            assert sha(saved) == expected and (tree / name).resolve().is_relative_to(tree / "urca")
            shutil.copyfile(saved, tree / name)
        for name in ("integrations/x64dbg/.local/toolchains/go", "integrations/urca/.local/go-cache", "integrations/urca/.local/go-mod", "integrations/urca/.local/r4-provider-release-v2", "integrations/urca/.local/r4-provider-release-v2.tar.gz"):
            (tree / name).parent.mkdir(parents=True, exist_ok=True)
            (tree / name).symlink_to(ROOT / name)
        assert load(tree / "integrations/urca/d3/verify.py").verify()["passed"]


def catalog():
    checks = load(ROOT / "integrations/urca/d2/verify.py")
    checks.dependencies()
    checks.catalogs()
    file = ROOT / "urca/internal/capabilities/functionanalysis"
    profile = read(file / "profile.json")
    tools = profile["tool_schemas"]
    definitions = tools["artifact_inspect"]["properties"]["capability"]["properties"]
    rows = []
    for alias, schema in tools.items():
        rows.append(dict(profile=profile["profile_id"], alias=alias, version=profile["version"],
                         capability_metadata=definitions["capability_id"]["const"],
                         input_json_sha256=hashlib.sha256(json.dumps(schema, sort_keys=True, separators=(",", ":")).encode()).hexdigest(),
                         handler={"artifact_inspect": "Submit", "operation_get": "Get", "evidence_read": "Read"}[alias]))
    contracts = ROOT / "urca/contracts/v0"
    for tool in read(contracts / "catalog-u2.json")["capabilities"]:
        assert sha(contracts / tool["schema_file"]) == tool["schema_sha256"]
        projection = contracts / "compiled" / tool["compiled_file"]
        assert sha(projection) == sha(ROOT / "backend/pkg/urca/contracts" / tool["compiled_file"])
        rows.append(dict(profile="urca-u2-first-representation-v1", compiled_file_sha256=sha(projection), **tool))
    assert len(rows) == 8
    return {"public": rows, "file_result_schema_sha256": sha(file / "result.json"), "file_effects": profile["declared_effects"], "file_limits": profile["limits"]}


def verify():
    if not __debug__:
        raise RuntimeError("assertions required")
    manifest = read(ROOT / "URCA_D4_COMPLETION_VALIDATION.json")
    entry = read(BASE / "entry.json")
    assert manifest["milestones"] == ["D4.1", "D4.2", "D4.3", "D4.4"]
    assert entry["files"].keys() <= manifest["files"].keys()
    for name, expected in manifest["files"].items():
        assert sha(ROOT / name) == expected, name
    assert catalog() == read(BASE / "catalog.json")
    predecessor(entry)
    log = (BASE / "run.txt").read_text()
    assert "FAIL" not in log and "go vet passed" in log
    packages = {line.split()[1] for line in log.splitlines() if line.startswith("ok  ")}
    assert len(packages) == 21 and "pentagi/pkg/urca" in packages
    faults = (BASE / "mutations.txt").read_text().splitlines()
    assert len(set(faults)) == 10
    for line in faults:
        assert line.startswith("Detected ") and "--- PASS: " + line.split()[2] + " (" in log
    for test in ("TestRegistry_New_RejectsAmbiguousOrIncompleteRegistrations", "TestComposition_New_RefusesIncompatibleNativeScopeAndEffects", "TestOperations_Submit_PrincipalNamespaceAndFixtureReplacement", "TestClient_Observe_ChecksCanonicalIdentityAndPreservesOperation", "TestFile_Client_PinsCanonicalCatalogScopeAndStaticArguments", "TestDeployment_Open_StandaloneGatewayContinuity"):
        assert "--- PASS: " + test + " (" in log
    return dict(passed=True, d3_verified=True, file_tools=3, observation_tools=5, race_packages=len(packages), mutations=len(faults))


if __name__ == "__main__":
    print(json.dumps(verify(), indent=2))
