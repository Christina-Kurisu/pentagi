"""Verify receipts and historical source identities without using the GPU."""
from hashlib import sha256
from pathlib import Path
import json
import re

root = Path(__file__).resolve().parents[3]
base = root / "integrations/urca/evidence/d7"
if not __debug__:
    raise RuntimeError("assertions required")
wide=base.parent/"d7-64k"
for stage in ("D7_64K","D7","D6"):
    manifest=json.loads((root/f"URCA_{stage}_FIXTURE_VALIDATION.json").read_text())
    for name,digest in manifest["files"].items():
        archive=base/(name+".snapshot")
        path=archive if stage=="D6" and archive.is_file() else root/name
        if stage!="D7_64K" and path==root/name and (wide/(name+".snapshot")).is_file():
            path=wide/(name+".snapshot")
        assert path.resolve().is_relative_to(root)
        assert sha256(path.read_bytes()).hexdigest()==digest,name
trial=(base/"trials.txt").read_text()
assert trial.count("protocol qualified")==2
assert trial.count("overlap rejected before second generation")==2
assert trial.count("answer Fixture observation citation matched true")==6
assert trial.count("samples, peak GPU")==2
assert "reference correct False" in (base/"stream.txt").read_text()
repeat=(base/"delimited.txt").read_text()
assert repeat.count("reference correct True")==2
assert repeat.count("answer Fixture observation citation matched true")==6
assert len(re.findall("first content seconds [0-9.]+",repeat))==2
run=(wide/"combined.txt").read_text()
assert "cancel to idle" in run and "PASS: TestAssisted_" in run
assert "overlap rejected before second generation" in run
matches=re.findall(r"extended (true|false) elapsed (\S+) tokens (\d+) partial (true|false) cited true error <nil>",run)
assert len(matches)==2
assert matches[0][0]=="false" and matches[0][3]=="true" and 3328<int(matches[0][2])<=16384
assert matches[1][0]=="true" and matches[1][3]=="false" and 16384<int(matches[1][2])<=57344
metrics=json.loads(run.splitlines()[-1])
assert metrics["exit_code"]==0 and metrics["samples"]>1 and metrics["guest_host_kib_before"]
assert len(set((wide/"mutations.txt").read_text().splitlines()))==6
print("Verified D7 64K evidence and previous D7/D6 identities. Live guest acceptance pending.")
