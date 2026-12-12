"""Run against disposable copies from the backend directory."""
from pathlib import Path
import tempfile
import subprocess
import json

source = Path("pkg/urca/assisted.go").resolve()
for old,new,marker in [
    ("tokens > limit","tokens > limit+1","over budget"),
    ("!workstation.TryLock()", "false","busy"),
]:
    with tempfile.TemporaryDirectory() as directory:
        target=Path(directory)/source.name
        body=source.read_text()
        if body.count(old)!=1:
            raise ValueError(old)
        if marker=="busy":
            body=body.replace("defer workstation.Unlock()", "")
        target.write_text(body.replace(old,new))
        overlay=Path(directory)/"overlay.json"
        overlay.write_text(json.dumps({"Replace":{str(source):str(target)}}))
        run=subprocess.run(["go","test","-race","-overlay",str(overlay),"-count=1","./pkg/urca","-run","^TestAssisted_"],text=True,capture_output=True,timeout=100)
        if run.returncode!=1 or "--- FAIL: TestAssisted_" not in run.stdout or marker not in run.stdout:
            raise RuntimeError((run.stdout+run.stderr)[-1000:])
        print("Mutation detected",marker)

for filename,old,new,package,test,reason in [
    ("pkg/urca/workstation.go","b.Maximum+output <= b.Context","b.Maximum <= b.Context","./pkg/urca","TestManual_OpenManual_RejectsMismatchedWorkstationLimitsWithoutBlockingProjectView","no_output_reserve"),
    ("pkg/providers/localmodel/connection.go","selected.Timeout > 240*time.Second","selected.Timeout > 241*time.Second","./pkg/providers/localmodel","TestConnection_Open_RejectsInvalidLimitsAndCredentialConfiguration","large_timeout"),
    ("pkg/urca/assisted.go","if in.Extended {\n\t\treturn empty, ErrDenied","if false {\n\t\treturn empty, ErrDenied","./pkg/urca","TestAssisted_Assist_StopsAtOneHistoricalAnswer","unconfigured extension"),
]:
    with tempfile.TemporaryDirectory() as directory:
        path=Path(filename).resolve()
        copy=Path(directory)/path.name
        source=path.read_text()
        if source.count(old)!=1:
            raise ValueError(old)
        copy.write_text(source.replace(old,new))
        overlay=Path(directory)/"overlay.json"
        overlay.write_text(json.dumps({"Replace":{str(path):str(copy)}}))
        run=subprocess.run(["go","test","-race","-overlay",str(overlay),"-count=1",package,"-run","^"+test+"$"],text=True,capture_output=True,timeout=100)
        if run.returncode!=1 or "--- FAIL: "+test not in run.stdout or reason not in run.stdout:
            raise RuntimeError((run.stdout+run.stderr)[-1200:])
        print("Mutation detected",reason)

import shutil
frontend=Path("../frontend").resolve()
panel=frontend/"src/features/flows/urca/manual-research.tsx"
with tempfile.TemporaryDirectory(dir=frontend/"src",prefix="test-budget-") as folder:
    (Path(folder)/panel.name).write_text(panel.read_text().replace("extended: true","extended: false"))
    spec=panel.with_suffix(".test.tsx")
    shutil.copyfile(spec,Path(folder)/spec.name)
    run=subprocess.run(["node_modules/.bin/vitest","run",str(Path(folder)/spec.name)],cwd=frontend,capture_output=True,text=True,timeout=60)
    if run.returncode!=1 or "uses the selected token budget" not in run.stdout+run.stderr:
        raise RuntimeError((run.stdout+run.stderr)[-1200:])
    print("Mutation detected extended excerpt choice")
