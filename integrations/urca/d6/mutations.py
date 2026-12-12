"""Run isolated fault checks from the backend module."""
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

source = Path("pkg/urca/assisted.go").resolve()
test = "TestAssisted_Assist_StopsAtOneHistoricalAnswer"
for fault, case in [
    ("reply.Truncated || ", "truncation"),
    ("len(reply.Calls) != 0 || ", "unexpected_action"),
    (" || out.Citation != r.Ref.Evidence", "fabrication"),
    (" || embeddedReference.MatchString(out.Answer)", "embedded_citation"),
]:
    with tempfile.TemporaryDirectory() as tmp:
        changed = Path(tmp) / source.name
        original = source.read_text()
        if original.count(fault) != 1:
            raise ValueError(fault)
        changed.write_text(original.replace(fault, ""))
        overlay = Path(tmp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(source): str(changed)}}))
        run = subprocess.run(["go", "test", "-race", "-count=1", "-overlay", str(overlay), "./pkg/urca", "-run", "^"+test+"$"], capture_output=True, text=True, timeout=90)
        if run.returncode != 1 or "--- FAIL: "+test+"/"+case not in run.stdout:
            raise RuntimeError((run.stdout + run.stderr)[-1200:])
        print("Mutation detected", case, flush=True)

frontend = Path("../frontend").resolve()
panel = frontend / "src/features/flows/urca/manual-research.tsx"
with tempfile.TemporaryDirectory(dir=frontend / "src", prefix="test-assistance-") as tmp:
    new = Path(tmp) / panel.name
    new.write_text(panel.read_text().replace("disabled={busy || !configured}", "disabled={busy}"))
    spec = panel.with_suffix(".test.tsx")
    shutil.copyfile(spec, Path(tmp) / spec.name)
    run = subprocess.run(["node_modules/.bin/vitest","run",str(Path(tmp)/spec.name)], cwd=frontend, capture_output=True, text=True, timeout=60)
    if run.returncode != 1 or "toBeDisabled" not in run.stdout+run.stderr:
        raise RuntimeError((run.stdout+run.stderr)[-1200:])
    print("Mutation detected disabled assistance control")

service = Path("pkg/server/services/urca.go").resolve()
with tempfile.TemporaryDirectory() as tmp:
    prefix, handler = service.read_text().split("func (s *URCAService) ManualAssist")
    changed = Path(tmp) / service.name
    changed.write_text(prefix + "func (s *URCAService) ManualAssist" + handler.replace("s.manual(c, true)", "s.manual(c, false)"))
    overlay = Path(tmp) / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(service): str(changed)}}))
    run = subprocess.run(["go", "test", "-race", "-count=1", "-overlay", str(overlay), "./pkg/server/services", "-run", "^TestURCA_ManualAssist_"], capture_output=True, text=True, timeout=120)
    if run.returncode != 1 or "--- FAIL: TestURCA_ManualAssist_RejectsUnreviewedFieldsAndMissingAccess/view_only" not in run.stdout:
        raise RuntimeError((run.stdout+run.stderr)[-1200:])
    print("Mutation detected edit authorization")
