"""Run one production fault per temporary Go module."""
from pathlib import Path
import shutil
import subprocess
import tempfile

root = Path(__file__).resolve().parents[3]
cases = [
    ("application/operations", 'code := "timeout"', 'code := "not_authorized"', "Operations_Submit_RechecksDispatchReason/timeout", "dispatch reason"),
    ("application/operations", "code = e.Error()", 'code = "not_authorized"', "Operations_Submit_RechecksDispatchReason/stale_context", "dispatch reason"),
    ("application/operations", "code = e.Error()", 'code = "unavailable"', "Operations_Submit_QueuedRevocationPreventsDispatch", "not_started"),
    ("application/operations", "result, e = a.present(tx, op)\n\t\t\treturn e", "result = op\n\t\t\treturn nil", "Operations_Submit_NarrowedRightsAndBoundedPresentation", "duplicate exceeded inline bound"),
    ("application/operations", "commitErr != nil && evidenceFailed", "commitErr != nil && !evidenceFailed", "Operations_Submit_PreservesFactsOnBlobFailure", "continuity_failed"),
    ("application/operations", 'out["retention"] = "failed"\n\t\t\tcurrent["quarantined"]', 'out["retention"] = "pending"\n\t\t\tcurrent["quarantined"]', "Operations_Submit_UnknownQuarantinesFreshKeys", "pending"),
    ("application/app", 'out["retention"] = "failed"', 'out["retention"] = "pending"', "App_New_KilledProcessRecoveryWithoutReplay", "uncertain recovery"),
    ("core/execution", 'op["cleanup"] = reply.Cleanup', 'op["cleanup"] = "confirmed"', "Service_Submit_PreservesFactsAfterCleanupFailure", "lost facts after cleanup"),
]
for source, old, new, name, reason in cases:
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        module = base / "urca"
        shutil.copytree(root / "urca", module)
        fixture = Path("integrations/urca/evidence/r1/actual/analysis.json")
        (base / fixture).parent.mkdir(parents=True)
        shutil.copyfile(root / fixture, base / fixture)
        path = module / ("internal/" + source + ".go")
        text = path.read_text()
        if text.count(old) != 1:
            raise RuntimeError(old)
        path.write_text(text.replace(old, new))
        package = "fileanalysis" if source.startswith("core/") else "application"
        test = "Test" + name
        run = subprocess.run(["go", "test", "-race", "-count=1", "-timeout=45s", "./internal/" + package, "-run", "^" + test.replace("/", "$/^") + "$"], cwd=module, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=75)
        if run.returncode != 1 or "--- FAIL: " + test + " (" not in run.stdout or reason not in run.stdout:
            raise RuntimeError(run.stdout[:1300])
        print("Mutation detected", source, test, reason, flush=True)
