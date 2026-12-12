"""Run the public restoration test with one mutated Go source overlay at a time."""
import json
from pathlib import Path
import subprocess
import tempfile

source = Path("pkg/urca/project.go").resolve()
body = source.read_text()
test = "TestProject_OpenProject_RestoresVerifiedHistoryAcrossConversations"
cases = [
    ("p.read(ctx, o) != nil", "false", "revoked read"),
    ('"note", "hypothesis", "proposal"', '"note", "hypothesis", "proposal", "finding"', "unreviewed finding"),
    ('result.SourceSHA256 = digest(source)', 'result.SourceSHA256 = sha', "provenance lost"),
    ("if ref.Scope != p.scope", "if false", "changed binding accepted"),
    ('len(in.Links) < 2 || strings.TrimSpace(in.Basis) == "" || strings.TrimSpace(in.Limitations) == "" || strings.TrimSpace(in.Validity) == ""', 'false', "unsupported correlation"),
    ('return RetainedRecord{}, errors.Join(ErrProjectEvidence, e)', 'return result, nil', "missing evidence silently replaced"),
]
for original, replacement, message in cases:
    with tempfile.TemporaryDirectory() as tmp:
        if body.count(original) != 1:
            raise ValueError(original)
        path = Path(tmp) / "project.go"
        path.write_text(body.replace(original, replacement))
        overlay = Path(tmp) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(source): str(path)}}))
        run = subprocess.run(["go", "test", "-race", "-count=1", "-timeout=75s", "-overlay", str(overlay), "./pkg/urca", "-run", "^" + test + "$"], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=100)
        if run.returncode != 1 or "--- FAIL: " + test not in run.stdout or message not in run.stdout:
            raise RuntimeError(run.stdout[:1500])
        print("Mutation detected", message, flush=True)
