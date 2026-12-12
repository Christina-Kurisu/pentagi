#!/usr/bin/env python3
import json
import os
from pathlib import Path
import shutil
import subprocess
import time

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


def main():
    out = HERE / ".local/u032/mutations"
    out.mkdir(parents=True, exist_ok=False)
    image = json.loads((ROOT / "URCA_PROBE_ARTIFACT_SPEC.json").read_text())["builder"]["immutable_reference"]
    cases = [
        ("baseline", None, None),
        ("paused_state", 'state = "paused"', 'state = "running"'),
        ("decimal_address", 'pc = fmt.Sprintf("0x%x", v)', 'pc = fmt.Sprintf("0x%x", v+1)'),
        ("coverage", '"inventory_coverage": "unknown"', '"inventory_coverage": "complete"'),
        ("numeric_result", 'r := result(json.RawMessage(req.Params.Arguments))', 'r := result(map[string]any{"integers": []any{0, 0, 0, 0, "rounded"}})'),
        ("evidence_bytes", 'base64.StdEncoding.EncodeToString(f.evidence[offset:end])', 'base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0}, end-offset))'),
        ("paging_observation", 'f.count(name, false)', 'f.count(name, name == "evidence.read")'),
    ]
    results = []
    for label, old, new in cases:
        case = out / label
        package = case / "integrations/urca"
        package.mkdir(parents=True)
        for name in ("main.go", "fixture.go", "probe.go", "fixture_test.go", "go.mod", "go.sum"):
            shutil.copyfile(HERE / name, package / name)
        shutil.copyfile(ROOT / "URCA_INITIAL_CONTRACT_EXAMPLES.json", case / "URCA_INITIAL_CONTRACT_EXAMPLES.json")
        if old:
            path = package / "fixture.go"
            text = path.read_text()
            assert old in text, label
            path.write_text(text.replace(old, new))
        name = "urca-u032-mutant-" + str(time.time_ns())
        cmd = ["docker", "run", "--rm", "--name", name, "--network", "none", "--read-only", "--user", f"{os.getuid()}:{os.getgid()}", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", "2g", "--memory-swap", "2g", "--pids-limit", "256", "--tmpfs", "/tmp:rw,exec,nosuid,size=536870912", "--mount", f"type=bind,src={case},dst=/case,readonly", "--mount", f"type=bind,src={ROOT}/integrations/x64dbg/.local/toolchains/go,dst=/go,readonly", "--mount", f"type=bind,src={HERE}/.local/go-mod,dst=/mod,readonly", "--mount", f"type=bind,src={HERE}/.local/go-cache,dst=/cache", "--workdir", "/case/integrations/urca", "-e", "GOTOOLCHAIN=local", "-e", "GOPROXY=off", "-e", "GOMODCACHE=/mod", "-e", "GOCACHE=/cache", "-e", "GOPATH=/tmp/gopath", image, "timeout", "--kill-after=5s", "120s", "/go/bin/go", "test", "-race", "-count=1", "./..."]
        try:
            run = subprocess.run(cmd, text=True, capture_output=True, timeout=130)
            text = run.stdout + run.stderr
            (out / (label + ".log")).write_text(text)
            passed = run.returncode == 0 if old is None else run.returncode != 0 and "--- FAIL: TestFixture_Handle_PreservesWireAndCounts" in text
            results.append({"case": label, "exit_code": run.returncode, "expected_failure_observed" if old else "baseline_passed": passed, "production_mutation": {"from": old, "to": new} if old else None})
            print(label, "passed" if passed else "FAILED", flush=True)
            assert passed, text[-3000:]
        finally:
            subprocess.run(["docker", "rm", "-f", name], capture_output=True)
            (out / "results.json").write_text(json.dumps(results, indent=2) + "\n")


if __name__ == "__main__":
    main()
