#!/usr/bin/env python3
import argparse
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import time

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
spec = importlib.util.spec_from_file_location("u032_runner", HERE.parent / "run_probe.py")
baseline = importlib.util.module_from_spec(spec)
spec.loader.exec_module(baseline)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, default=HERE.parent / ".local/u033/mutations")
    args = parser.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    cases = [
        ("baseline", None, None),
        ("audience", 'jwt.WithAudience("urn:urca:fixture"), ', ""),
        ("current_grant", "c.Grant != p.Grant", "false"),
        ("research_session", "a.Session != p.Session || ", ""),
        ("record_scope", "r.Subject != c.Subject || r.Project != c.Project || r.Context != c.Context", "false"),
        ("effect_grant", '!slices.Contains(c.Effects, "observe_target")', "false"),
        ("body_authority", "d.DisallowUnknownFields()", ""),
        ("session_binding", 'c.Issuer + "|" + c.Subject + "|" + c.Project + "|" + c.Context + "|" + c.Grant', '""'),
    ]
    results = []
    for label, old, new in cases:
        case = out / label
        case.mkdir()
        for name in ("main.go", "identity.go", "fixture.go", "client.go", "fixture_test.go", "go.mod", "go.sum"):
            shutil.copyfile(HERE / name, case / name)
        if old:
            path = case / "fixture.go"
            text = path.read_text()
            assert old in text, label
            path.write_text(text.replace(old, new))
        name = "urca-u033-mutant-" + str(time.time_ns())
        cmd = ["docker", "run", "--rm", "--name", name, "--network", "none", "--read-only", "--user", f"{os.getuid()}:{os.getgid()}", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "2g", "--memory-swap", "2g", "--pids-limit", "256", "--tmpfs", "/tmp:rw,exec,nosuid,size=536870912", "--mount", f"type=bind,src={case},dst=/case,readonly", "--mount", f"type=bind,src={ROOT}/integrations/x64dbg/.local/toolchains/go,dst=/go,readonly", "--mount", f"type=bind,src={HERE.parent}/.local/go-mod,dst=/mod,readonly", "--mount", f"type=bind,src={HERE.parent}/.local/go-cache,dst=/cache", "--workdir", "/case", "-e", "GOTOOLCHAIN=local", "-e", "GOPROXY=off", "-e", "GOMODCACHE=/mod", "-e", "GOCACHE=/cache", "-e", "GOPATH=/tmp/gopath", baseline.IMAGE, "timeout", "--kill-after=5s", "120s", "/go/bin/go", "test", "-race", "-count=1", "./..."]
        try:
            run = subprocess.run(cmd, text=True, capture_output=True, timeout=130)
            text = run.stdout + run.stderr
            (out / (label + ".log")).write_text(text)
            passed = run.returncode == 0 if old is None else run.returncode != 0 and "--- FAIL: TestFixture_Handle_RejectsAuthorityAndContext" in text
            results.append({"case": label, "exit_code": run.returncode, "baseline_passed" if old is None else "expected_failure_observed": passed, "mutation": {"from": old, "to": new} if old else None})
            print(label, "passed" if passed else "FAILED", flush=True)
            assert passed, text[-3000:]
        finally:
            subprocess.run(["docker", "rm", "-f", name], capture_output=True)
            (out / "results.json").write_text(json.dumps(results, indent=2) + "\n")


if __name__ == "__main__":
    main()
