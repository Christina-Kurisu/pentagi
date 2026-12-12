#!/usr/bin/env python3
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import time

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


def digest(path):
    with open(path, "rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--work", type=Path, default=HERE / ".local/u032")
    parser.add_argument("--memory-gib", type=int, choices=(4, 12), default=12)
    args = parser.parse_args()
    spec = json.loads((ROOT / "URCA_PROBE_ARTIFACT_SPEC.json").read_text())
    work = args.work.resolve()
    source = work / "source"
    cache = work / "work"
    archive = ROOT / spec["source"]["archive_reference"]
    if not archive.exists():
        archive.parent.mkdir(parents=True, exist_ok=True)
        with archive.open("wb") as f:
            subprocess.run(["git", "-C", str(ROOT.parent / "agentgateway"), "archive", "--format=tar", spec["source"]["revision"]], stdout=f, check=True)
    assert digest(archive) == spec["source"]["archive_sha256"]
    if not source.exists():
        source.mkdir(parents=True)
        with tarfile.open(archive) as tar:
            tar.extractall(source, filter="data")
    with tarfile.open(archive) as tar:
        expected_files = {m.name: hashlib.sha256(tar.extractfile(m).read()).hexdigest() for m in tar if m.isfile()}

    def hashes():
        actual_files = {str(p.relative_to(source)) for p in source.rglob("*") if p.is_file() and not p.is_symlink()}
        assert actual_files == set(expected_files)
        values = {name: digest(source / name) for name in expected_files}
        assert values == expected_files
        return {"regular_files": len(values), "file_hash_manifest_sha256": hashlib.sha256(json.dumps(values, sort_keys=True, separators=(",", ":")).encode()).hexdigest()}

    assert {name: expected_files[name] for name in spec["source"]["required_input_sha256"]} == spec["source"]["required_input_sha256"]
    assert not (source / "ui/dist").exists()
    assert shutil.disk_usage(work).free >= 12 * 1024**3
    for folder in ("cargo", "target", "tmp"):
        (cache / folder).mkdir(parents=True, exist_ok=True)
    image = spec["builder"]["immutable_reference"]
    name = "urca-u032-build-" + str(time.time_ns())
    common = ["docker", "run", "--name", name, "--read-only", "--user", f"{os.getuid()}:{os.getgid()}", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "2", "--memory", f"{args.memory_gib}g", "--memory-swap", f"{args.memory_gib}g", "--pids-limit", "256", "--mount", f"type=bind,src={source},dst=/source,readonly", "--mount", f"type=bind,src={cache},dst=/work", "--workdir", "/source"]
    for key, value in spec["build_recipe"]["environment"].items():
        common += ["-e", key + "=" + value]
    preflight = common + [image, "sh", "-ec", "rustc +1.100.0 -vV; cargo +1.100.0 -V; for t in cc c++ make pkg-config git; do command -v $t; done; test -f /etc/ssl/certs/ca-certificates.crt; test -w /work/tmp; test ! -e /var/run/docker.sock"]
    record = {"source_revision": spec["source"]["revision"], "image": image, "memory_gib": args.memory_gib, "jobs": 1, "source_before": hashes()}
    try:
        record["preflight"] = subprocess.check_output(preflight, text=True, timeout=60)
        subprocess.run(["docker", "rm", name], check=True, capture_output=True)
        cmd = common + [image, "timeout", "--signal=TERM", "--kill-after=10s", "1800s", "cargo", "+1.100.0", "build", "--locked", "--release", "--package", "agentgateway-app", "--bin", "agentgateway", "--target", "x86_64-unknown-linux-gnu", "--jobs", "1"]
        record["command"] = cmd
        with (work / "build.log").open("w") as log:
            result = subprocess.run(cmd, stdout=log, stderr=subprocess.STDOUT, timeout=1830)
        record["exit_code"] = result.returncode
        record["source_after"] = hashes()
        assert record["source_after"] == record["source_before"]
        result.check_returncode()
        binary = cache / "target/x86_64-unknown-linux-gnu/release/agentgateway"
        record["binary_sha256"] = digest(binary)
    finally:
        subprocess.run(["docker", "rm", "-f", name], capture_output=True)
        (work / "build.json").write_text(json.dumps(record, indent=2) + "\n")


if __name__ == "__main__":
    main()
