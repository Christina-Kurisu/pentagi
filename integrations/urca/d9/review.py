"""Run the host comparison against a disposable copy of the Assisted fixture."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

root = Path(__file__).resolve().parents[3]
source = root / "backend/pkg/urca/assisted_test.go"
cases = [
    "manual", "assisted", "bounded", "no opt in", "expired review",
    "duplicate", "partial", "lost response", "cancel before", "cancel after",
    "foreign owner", "changed subject", "changed after", "expired after", "revoked",
]
test = "TestAssisted_Assist_BoundedReview"
env = dict(os.environ, GOPROXY="off", GOTOOLCHAIN="local")
for name in ("URCA_D7_WIDE", "URCA_D7_PROBE_DIR"):
    env.pop(name, None)
local = root / "integrations/x64dbg/.local"
go = local / "toolchains/go/bin/go"
if go.exists():
    env.update(GOMODCACHE=str(local / "go-work/pkg/mod"),
               GOCACHE=str(root / "integrations/urca/.local/go-cache"))
else:
    go = shutil.which("go") or "go"


def replace_once(body, anchor, replacement):
    if body.count(anchor) != 1:
        raise ValueError(f"Fixture changed at {anchor}")
    return body.replace(anchor, replacement)


def fixture():
    setup, marker, _ = source.read_text().partition("id, e := m.Run(ctx, owner, review.Review)")
    if not marker:
        raise ValueError("Missing review setup")
    edits = [
        ("func TestAssisted_Assist_StopsAtOneHistoricalAnswer(t *testing.T) {",
         "func trial(t *testing.T, scenario string) {"),
        ("var inspections atomic.Int32", "var inspections, lookups, pages atomic.Int32"),
        ('if req.Params.Name == "evidence_read" {', """
            if req.Params.Name == "operation_get" { lookups.Add(1) }
            if req.Params.Name == "evidence_read" {
                pages.Add(1)
                if scenario == "partial" { return nil, ErrUnavailable }"""),
        ("allow := func(c context.Context, _ Owner) error { return c.Err() }", """
            revoked := false
            allow := func(c context.Context, _ Owner) error {
                if revoked { return ErrDenied }
                return c.Err()
            }"""),
        ('key.Store(args["client_operation_key"])', """
            key.Store(args["client_operation_key"])
            if scenario == "lost response" { return nil, ErrUnavailable }"""),
    ]
    for anchor, replacement in edits:
        setup = replace_once(setup, anchor, replacement)
    setup += Path(__file__).with_name("review.go.inc").read_text()
    setup += f"func {test}(t *testing.T) {{\n"
    for case in cases:
        name = json.dumps(case)
        setup += f"t.Run({name}, func(t *testing.T) {{ trial(t, {name}) }})\n"
    return setup + "}\n"


def run(folder, case="", mutation=None):
    copy = folder / source.name
    copy.write_text(fixture())
    replacements = {str(source): str(copy)}
    if mutation:
        manual = source.with_name("manual.go")
        changed = folder / manual.name
        changed.write_text(replace_once(manual.read_text(), *mutation))
        replacements[str(manual)] = str(changed)
    overlay = folder / "overlay.json"
    overlay.write_text(json.dumps({"Replace": replacements}))
    pattern = f"^{test}$" + (f"/^{case}$" if case else "")
    return subprocess.run(
        [go, "test", "-race", "-count=1", "-timeout=90s", "-overlay", overlay,
         "-v", "./pkg/urca", "-run", pattern],
        env=env, cwd=root / "backend", capture_output=True, text=True, timeout=120,
    )


with tempfile.TemporaryDirectory() as directory:
    folder = Path(directory)
    result = run(folder)
    if result.returncode:
        raise SystemExit(result.stdout + result.stderr)
    lines = [line.split("scenario=", 1)[1] for line in result.stdout.splitlines() if "scenario=" in line]
    if [line.partition(" submissions=")[0] for line in lines] != cases:
        raise SystemExit("Incomplete comparison")
    mutations = {
        "expired_review": (" || !time.Now().Before(m.expires)", ""),
        "lost_response": ("return review, nil\n\t}", 'return "", ErrConflict\n\t}'),
    }
    for case, mutation in mutations.items():
        fault = run(folder, case, mutation)
        if fault.returncode != 1 or f"--- FAIL: {test}/{case}" not in fault.stdout:
            raise SystemExit(f"Mutation check failed for {case}\n" + fault.stdout + fault.stderr)
        lines.append("Mutation detected " + case)
    print(*lines, sep="\n")
