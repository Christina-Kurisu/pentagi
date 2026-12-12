#!/usr/bin/env python3
import argparse
import importlib.util
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import time
import uuid

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
spec = importlib.util.spec_from_file_location("u032_runner", HERE.parent / "run_probe.py")
baseline = importlib.util.module_from_spec(spec)
spec.loader.exec_module(baseline)
command, sha, IMAGE = baseline.command, baseline.sha, baseline.IMAGE


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, default=HERE.parent / ".local/u034/run")
    parser.add_argument("--profile", choices=("baseline", "retry"), default="baseline")
    args = parser.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False, mode=0o700)
    binary = HERE.parent / ".local/u034/continuity-probe"
    gateway = HERE.parent / ".local/u032/work/target/x86_64-unknown-linux-gnu/release/agentgateway"
    expected = json.loads((ROOT / "URCA_GATEWAY_COMPATIBILITY_VALIDATION.json").read_text())["gateway"]["binary_sha256"]
    assert sha(gateway) == expected
    tag = "urca-u034-" + uuid.uuid4().hex[:12]
    owned = []
    session_key = secrets.token_hex(32)
    record = {"milestone": "U0.3.4", "run_id": tag, "started_at_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "gateway_binary_sha256": sha(gateway), "fixture_client_binary_sha256": sha(binary), "runtime_image": IMAGE, "network": "fixture network=none; gateway shares private namespace; loopback only; no host ports", "config_template_sha256": sha(HERE / "gateway.json"), "profile": args.profile, "cache_profile": "no fallback; private zero-TTL fixture hints"}

    def start(name, executable, mounts, extra, namespace=None):
        cmd = ["docker", "run", "-d", "--name", name, "--label", "urca.probe=" + tag, "--network", "none" if namespace is None else "container:" + namespace, "--read-only", "--user", f"{os.getuid()}:{os.getgid()}", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "1", "--memory", "512m", "--memory-swap", "512m", "--pids-limit", "128", "--tmpfs", "/tmp:rw,noexec,nosuid,size=16777216"]
        for source, target, readonly in mounts:
            cmd += ["--mount", f"type=bind,src={source},dst={target}" + (",readonly" if readonly else "")]
        env = os.environ.copy()
        if namespace:
            env["SESSION_KEY"] = session_key
            cmd += ["-e", "SESSION_KEY"]
        cmd += [IMAGE, "timeout", "--kill-after=5s", "240s", executable, *extra]
        cid = command(cmd, env=env)
        owned.append(cid)
        info = json.loads(command(["docker", "inspect", cid]))[0]
        record.setdefault("containers", []).append({"id": cid, "image_id": info["Image"], "mounts": info["Mounts"], "user": info["Config"]["User"], "host_config": {k: info["HostConfig"][k] for k in ("ReadonlyRootfs", "CapDrop", "SecurityOpt", "Memory", "MemorySwap", "NanoCpus", "PidsLimit", "PortBindings", "NetworkMode")}})
        port, path = (18731, "/state") if namespace is None else (18732, "/mcp")
        for _ in range(50):
            try:
                command(["docker", "exec", cid, "curl", "--head", "--silent", "--show-error", "--max-time", "1", f"http://127.0.0.1:{port}{path}"])
                return cid
            except subprocess.CalledProcessError:
                if command(["docker", "inspect", "--format", "{{.State.Running}}", cid]) != "true":
                    raise RuntimeError("owned container exited before readiness")
                time.sleep(0.1)
        raise RuntimeError("readiness deadline")

    try:
        command([str(binary), "-mode", "setup", "-work", str(out)])
        config = json.loads((HERE / "gateway.json").read_text())
        if args.profile == "retry":
            config["binds"][0]["listeners"][0]["routes"][0]["policies"]["retry"] = {"attempts": 1, "codes": [503], "backoff": "10ms"}
        (out / "config/gateway.json").write_text(json.dumps(config, indent=2) + "\n")
        shutil.copyfile(out / "config/gateway.json", out / "config-initial.json")
        fixture = start(tag + "-fixture", "/probe", [(binary, "/probe", True), (out, "/work", False)], ["-mode", "fixture", "-work", "/work"])
        start(tag + "-gateway", "/gateway", [(gateway, "/gateway", True), (out / "config", "/config", True)], ["-f", "/config/gateway.json"], namespace=fixture)
        command(["docker", "exec", fixture, "/probe", "-mode", "probe", "-work", "/work", "-profile", args.profile], timeout=150)
        record["final_state"] = json.loads(command(["docker", "exec", fixture, "curl", "--silent", "--max-time", "3", "http://127.0.0.1:18731/state"]))
        record["status"] = "measured"
    except Exception as e:
        record["status"] = "failed"
        record["error"] = str(e)
        raise
    finally:
        cleanup = []
        for cid in reversed(owned):
            logs = subprocess.run(["docker", "logs", cid], text=True, capture_output=True, timeout=10)
            (out / (cid[:12] + ".log")).write_text(logs.stdout + logs.stderr)
            result = subprocess.run(["docker", "rm", "-f", cid], text=True, capture_output=True, timeout=15)
            cleanup.append({"container": cid, "removed": result.returncode == 0})
        values = [session_key]
        private = out / "private.json"
        if private.exists():
            m = json.loads(private.read_text())
            values += list(m["tokens"].values()) + [m["private_pem"]]
        sessions = out / "private-sessions.json"
        if sessions.exists():
            values += json.loads(sessions.read_text())
        provider_key = out / "private-provider-key"
        if provider_key.exists():
            values.append(provider_key.read_text())
        for path in [p for p in out.iterdir() if p.is_file() and p.name not in ("private.json", "private-sessions.json", "private-provider-key") and p.suffix in (".json", ".jsonl", ".log")]:
            text = path.read_text()
            for value in values:
                if value:
                    text = text.replace(value, "[redacted-owned-credential]")
            text = re.sub(r"eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+", "[redacted-jwt]", text)
            path.write_text(text)
        for path in (private, sessions, provider_key):
            path.unlink(missing_ok=True)
        record["cleanup"] = cleanup
        record["private_material_removed"] = not private.exists() and not sessions.exists() and not provider_key.exists()
        record["session_key"] = "fresh 32-byte AES key; environment only; value excluded; owned container removed"
        record["finished_at_utc"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        (out / "run.json").write_text(json.dumps(record, indent=2) + "\n")


if __name__ == "__main__":
    main()
