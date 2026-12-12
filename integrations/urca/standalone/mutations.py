"""Exercise D1 assertions in isolated source copies."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[3]
shutdown = "TestService_Close_PreservesDispatchBoundaryOnRestart"
gateway = "TestDeployment_Open_StandaloneGatewayContinuity"
cases = [
    (shutdown, 'status = "resource_quarantined"', 'status = "available"', "after restart:"),
    (shutdown, 'unknown := op["phase"] == "fenced"', 'unknown := op["phase"] != "fenced"', "unexpected restart"),
    (gateway, 'status = "history_only"', 'status = "available"', "readiness map"),
]

for test, original, replacement, reason in cases:
    with tempfile.TemporaryDirectory() as directory:
        base = Path(directory)
        module = base / "urca"
        shutil.copytree(ROOT / "urca", module)
        for item in ("integrations/urca/evidence/r1/actual/analysis.json", "integrations/urca/standalone/gateway.json"):
            (base / item).parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(ROOT / item, base / item)
        source = module / "internal/core/service.go"
        body = source.read_text()
        if body.count(original) != 1:
            raise RuntimeError(original)
        source.write_text(body.replace(original, replacement))
        env = os.environ.copy()
        if test == gateway:
            env["URCA_D1_BINARY"] = str(base / "urcafile")
            subprocess.run(["go", "build", "-race", "-o", env["URCA_D1_BINARY"], "./cmd/urcafile"], cwd=module, check=True, timeout=90)
        run = subprocess.run(["go", "test", "-race", "-count=1", "-timeout=65s", "-run", "^" + test + "$", "./internal/fileanalysis"], cwd=module, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=90)
        if run.returncode != 1 or "--- FAIL: " + test + " (" not in run.stdout or reason not in run.stdout:
            raise RuntimeError(run.stdout)
        print("Mutation detected", original, "by", test, "with", reason)
