#!/usr/bin/env python3
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import time

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
IMAGE = json.loads((ROOT / "URCA_PROBE_ARTIFACT_SPEC.json").read_text())["builder"]["immutable_reference"]


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--output", type=Path, required=True)
    out = p.parse_args().output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    results = []
    for label, old, new in [
        ("baseline", None, None),
        ("signal_bytes", 'base64.StdEncoding.EncodeToString(b)', 'base64.StdEncoding.EncodeToString([]byte("changed"))'),
        ("signal_path", '"path": r.URL.Path', '"path": "/v1/unknown"'),
        ("body_bound", 'len(b) > 1048576', 'len(b) > 1048577'),
        ("request_capacity", 'c.requests >= 64', 'c.requests >= 65'),
        ("storage_capacity", 'c.bytes+len(b) > 8388608', 'c.bytes+len(b) > 8388609'),
        ("capture_write_failure", 'err != nil {\n\t\thttp.Error(w, "collector write failed"', 'err != nil && false {\n\t\thttp.Error(w, "collector write failed"'),
    ]:
        case = out / label
        case.mkdir()
        for name in ("go.mod", "main.go", "main_test.go"):
            shutil.copyfile(HERE / name, case / name)
        if old:
            path = case / "main.go"
            source = path.read_text()
            assert source.count(old) == 1, label
            path.write_text(source.replace(old, new))
        name = "urca-u035-mutant-" + str(time.time_ns())
        cmd = ["docker", "run", "--rm", "--name", name, "--network", "none", "--read-only", "--user", f"{os.getuid()}:{os.getgid()}", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "2g", "--memory-swap", "2g", "--pids-limit", "256", "--tmpfs", "/tmp:rw,exec,nosuid,size=536870912", "--mount", f"type=bind,src={case},dst=/case,readonly", "--mount", f"type=bind,src={ROOT}/integrations/x64dbg/.local/toolchains/go,dst=/go,readonly", "--mount", f"type=bind,src={HERE.parent}/.local/go-cache,dst=/cache", "--workdir", "/case", "-e", "GOTOOLCHAIN=local", "-e", "GOPROXY=off", "-e", "GOCACHE=/cache", "-e", "GOPATH=/tmp/gopath", IMAGE, "timeout", "--kill-after=5s", "90s", "/go/bin/go", "test", "-race", "-count=1", "./..."]
        try:
            run = subprocess.run(cmd, text=True, capture_output=True, timeout=100)
            text = run.stdout + run.stderr
            (out / (label + ".log")).write_text(text)
            passed = run.returncode == 0 if old is None else run.returncode != 0 and "--- FAIL: TestMain_ServeHTTP_RecordsBoundedSignals" in text
            results.append({"case": label, "exit_code": run.returncode, "baseline_passed" if old is None else "expected_failure_observed": passed, "mutation": {"from": old, "to": new} if old else None})
            print(label, "passed" if passed else "FAILED", flush=True)
            assert passed, text[-2500:]
        finally:
            subprocess.run(["docker", "rm", "-f", name], capture_output=True, timeout=15)
            (out / "results.json").write_text(json.dumps(results, indent=2) + "\n")


if __name__ == "__main__":
    main()
