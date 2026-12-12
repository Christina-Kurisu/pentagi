"""Apply one isolated fault to the manual host at a time."""
import json
from pathlib import Path
import subprocess
import tempfile

host = Path("pkg/urca/manual.go").resolve()
browser = "TestURCA_ManualRun_BrowserRecoversOneConfirmedInspection"
config = "TestManual_OpenManual_SeparatesProjectAccessFromInferenceAndExecution"
cases = [
    (config, "c.Version != 3 || ", "", "invalid manual configuration accepted"),
    (config, "c.Owner.Tenant != tenant || ", "", "wrong tenant"),
    (config, "result.Admission, result.History = m.admission(ctx)", "result.Admission, result.History = \"available\", true", "offline readiness"),
    (browser, "review != m.review || ", "", "Expected: 409"),
]
for test, original, replacement, reason in cases:
    with tempfile.TemporaryDirectory() as tmp:
        source = host.read_text()
        if source.count(original) != 1:
            raise ValueError(original)
        changed = Path(tmp) / host.name
        changed.write_text(source.replace(original, replacement))
        overlay = Path(tmp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(host): str(changed)}}))
        package = "./pkg/urca" if test == config else "./pkg/server/services"
        run = subprocess.run(["go", "test", "-race", "-count=1", "-timeout=80s", "-overlay", str(overlay), package, "-run", "^" + test + "$"], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=120)
        if run.returncode != 1 or "--- FAIL: " + test not in run.stdout or reason not in run.stdout:
            raise RuntimeError(run.stdout[-1200:])
        print("Mutation detected", test, reason, flush=True)
