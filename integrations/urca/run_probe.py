#!/usr/bin/env python3
import argparse
import hashlib
import json
import os
import secrets
from pathlib import Path
import subprocess
import time
import uuid

ROOT = Path(__file__).resolve().parents[2]
HERE = Path(__file__).resolve().parent
SPEC = json.loads((ROOT / "URCA_PROBE_ARTIFACT_SPEC.json").read_text())
IMAGE = SPEC["builder"]["immutable_reference"]


def sha(path):
    return hashlib.file_digest(open(path, "rb"), "sha256").hexdigest()


def command(args, **kwargs):
    return subprocess.run(args, check=True, text=True, capture_output=True, timeout=kwargs.pop("timeout", 30), **kwargs).stdout.strip()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, default=HERE / ".local/u032/run")
    parser.add_argument("--fixture-binary", type=Path, default=HERE / ".local/u032/urca-probe")
    parser.add_argument("--direct-only", action="store_true")
    args = parser.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    fixture_binary = args.fixture_binary.resolve()
    gateway = HERE / ".local/u032/work/target/x86_64-unknown-linux-gnu/release/agentgateway"
    tag = "urca-u032-" + uuid.uuid4().hex[:12]
    namespace_owner = None
    owned = []
    record = {"milestone": "U0.3.2", "run_id": tag, "started_at_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "builder_runtime": IMAGE, "fixture_binary_sha256": sha(fixture_binary), "config_sha256": sha(HERE / "gateway.json"), "direct_only": args.direct_only}

    def start(name, port, mounts, executable, extra=()):
        cmd = ["docker", "run", "-d", "--name", name, "--label", "urca.probe=" + tag, "--network", "none" if namespace_owner is None else "container:" + namespace_owner, "--read-only", "--user", f"{os.getuid()}:{os.getgid()}", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "1", "--memory", "512m", "--memory-swap", "512m", "--pids-limit", "128", "--tmpfs", "/tmp:rw,noexec,nosuid,size=16777216"]
        for source, target, readonly in mounts:
            cmd += ["--mount", f"type=bind,src={source},dst={target}" + (",readonly" if readonly else "")]
        child_env = os.environ.copy()
        if port == 18732:
            child_env["SESSION_KEY"] = secrets.token_hex(32)
            cmd += ["-e", "SESSION_KEY"]
            record["session_key"] = "fresh 32-byte random AES key; env-only; value excluded; destroyed with gateway container"
        cmd += [IMAGE, "timeout", "--signal=TERM", "--kill-after=5s", "180s", executable, *extra]
        cid = command(cmd, env=child_env)
        owned.append(cid)
        info = json.loads(command(["docker", "inspect", cid]))[0]
        record.setdefault("containers", []).append({"id": cid, "name": name, "image_id": info["Image"], "host_config": {k: info["HostConfig"][k] for k in ("ReadonlyRootfs", "CapDrop", "SecurityOpt", "Memory", "MemorySwap", "NanoCpus", "PidsLimit", "PortBindings", "NetworkMode")}, "mounts": info["Mounts"]})
        deadline = time.monotonic() + 15
        while time.monotonic() < deadline:
            try:
                command(["docker", "exec", cid, "curl", "--head", "--silent", "--show-error", "--max-time", "1", f"http://127.0.0.1:{port}/mcp"])
                return port
            except subprocess.CalledProcessError:
                if command(["docker", "inspect", "--format", "{{.State.Running}}", cid]) != "true":
                    raise RuntimeError("owned container exited before readiness")
                time.sleep(0.1)
        raise RuntimeError("owned container listener did not become ready")

    def counts(port):
        return json.loads(command(["docker", "exec", namespace_owner, "curl", "--silent", "--show-error", "--max-time", "3", f"http://127.0.0.1:{port}/counts"]))

    try:
        record["network"] = "private network namespace; network=none; only loopback; no host ports"
        direct_port = start(tag + "-fixture", 18731, [(fixture_binary, "/probe", True), (ROOT / "URCA_INITIAL_CONTRACT_EXAMPLES.json", "/examples.json", True), (out, "/out", False)], "/probe", ["-mode", "fixture", "-address", "127.0.0.1:18731", "-examples", "/examples.json", "-trace", "/out/upstream.jsonl"])
        namespace_owner = owned[0]
        record["initial_counts"] = counts(direct_port)
        routes = [("direct", direct_port)]
        if not args.direct_only:
            record["gateway_binary_sha256"] = sha(gateway)
            record["gateway_version"] = json.loads(command(["docker", "run", "--rm", "--network", "none", "--read-only", "--user", f"{os.getuid()}:{os.getgid()}", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--mount", f"type=bind,src={gateway},dst=/gateway,readonly", IMAGE, "/gateway", "--version"]))
            gateway_port = start(tag + "-gateway", 18732, [(gateway, "/gateway", True), (HERE / "gateway.json", "/config.json", True)], "/gateway", ["-f", "/config.json"])
            routes.append(("gateway", gateway_port))
        for name, port in routes:
            record[name + "_counts_before"] = counts(direct_port)
            command(["docker", "exec", namespace_owner, "/probe", "-endpoint", f"http://127.0.0.1:{port}/mcp", "-counts-endpoint", "http://127.0.0.1:18731/counts", "-trace", "/out/" + name + ".jsonl", "-output", "/out/" + name + ".json"], timeout=100)
            record[name + "_counts_after"] = counts(direct_port)
        record["status"] = "measured"
    except Exception as e:
        record["status"] = "failed"
        record["error"] = str(e)
        raise
    finally:
        cleanup = []
        for cid in reversed(owned):
            try:
                logs = subprocess.run(["docker", "logs", cid], text=True, capture_output=True, timeout=10)
                (out / (cid[:12] + ".log")).write_text(logs.stdout + logs.stderr)
                command(["docker", "rm", "-f", cid])
                cleanup.append({"container": cid, "removed": True})
            except Exception as e:
                cleanup.append({"container": cid, "error": str(e)})
        record["cleanup"] = cleanup
        record["finished_at_utc"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        (out / "run.json").write_text(json.dumps(record, indent=2) + "\n")


if __name__ == "__main__":
    main()
