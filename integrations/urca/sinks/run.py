#!/usr/bin/env python3
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import sqlite3
import subprocess
import time
import uuid

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
ASSETS = HERE.parent / ".local"
IMAGE = json.loads((ROOT / "URCA_PROBE_ARTIFACT_SPEC.json").read_text())["builder"]["immutable_reference"]


def digest(data):
    return hashlib.sha256(data).hexdigest()


def command(args, **kwargs):
    return subprocess.run(args, capture_output=True, text=True, check=True, timeout=kwargs.pop("timeout", 30), **kwargs).stdout.strip()


def configuration(profile):
    c = json.loads((HERE.parent / "continuity/gateway.json").read_text())
    c["binds"][0]["listeners"][0]["routes"][0]["name"] = "urca-u035-sinks"
    if profile != "minimal":
        c["config"].update(adminAddr="127.0.0.1:18733", statsAddr="127.0.0.1:18734", readinessAddr="127.0.0.1:18735")
        c["config"]["logging"] = {"level": "info", "format": "json", "database": {"enabled": True, "url": "sqlite:///sink/request-logs.db"}}
        log = {"filter": "true", "add": {"selected_tool": "mcp.tool.name"}}
        export = {"batch": {"interval": "100ms", "maxRecords": 32, "maxBytes": 262144}, "queue": {"maxRecords": 128, "maxBytes": 1048576}}
        log["otlp"] = {"host": "127.0.0.1:18736", "protocol": "http", "path": "/v1/logs", "export": export}
        trace = {"host": "127.0.0.1:18736", "protocol": "http", "path": "/v1/traces", "randomSampling": True, "attributes": {"selected_tool": "mcp.tool.name"}, "export": export}
        if profile == "capture":
            log["add"].update(captured_arguments="mcp.tool.arguments", captured_result="mcp.tool.result", captured_authorization='request.headers["authorization"]')
            trace["attributes"].update(log["add"])
        c["frontendPolicies"]["accessLog"] = log
        c["frontendPolicies"]["tracing"] = trace
    return c


def decode_http(raw):
    head, sep, body = raw.partition("\r\n\r\n")
    if not sep:
        head, sep, body = raw.partition("\n\n")
    headers = {}
    for line in head.splitlines()[1:]:
        if ":" in line:
            k, v = line.split(":", 1)
            headers[k.lower()] = v.strip()
    status = int(head.split()[1]) if head.startswith("HTTP/") else None
    decoded = None
    try:
        decoded = json.loads(body)
    except ValueError:
        for line in body.splitlines():
            if line.startswith("data: "):
                decoded = json.loads(line[6:])
    return status, headers, body, decoded


def protobuf_strings(data, depth=0):
    if depth > 20:
        raise ValueError("protobuf nesting bound")
    index, strings = 0, []
    def varint():
        nonlocal index
        value = 0
        for shift in range(0, 70, 7):
            b = data[index]
            index += 1
            value |= (b & 127) << shift
            if b < 128:
                return value
        raise ValueError("protobuf varint bound")
    while index < len(data):
        tag = varint()
        if tag < 8:
            raise ValueError("protobuf field zero")
        wire = tag & 7
        if wire == 0:
            varint()
        elif wire in (1, 5):
            index += 8 if wire == 1 else 4
        elif wire == 2:
            n = varint()
            chunk = data[index:index+n]
            if len(chunk) != n:
                raise ValueError("protobuf length")
            index += n
            try:
                text = chunk.decode("utf-8")
                if all(c.isprintable() or c in "\r\n\t" for c in text):
                    strings.append(text)
                    continue
            except UnicodeDecodeError:
                pass
            try:
                strings.extend(protobuf_strings(chunk, depth + 1))
            except (ValueError, IndexError):
                pass
        else:
            raise ValueError("protobuf wire type")
    if index != len(data):
        raise ValueError("protobuf fixed length")
    return strings


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--profile", choices=("minimal", "metadata", "capture"), default="minimal")
    args = parser.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False, mode=0o700)
    gateway = ASSETS / "u032/work/target/x86_64-unknown-linux-gnu/release/agentgateway"
    fixture = ASSETS / "u034/continuity-probe"
    prior = json.loads((ROOT / "URCA_GATEWAY_CONTINUITY_VALIDATION.json").read_text())
    assert digest(gateway.read_bytes()) == prior["gateway"]["binary_sha256"]
    assert digest(fixture.read_bytes()) == prior["fixture_client"]["binary_sha256"]
    tag = "urca-u035-" + uuid.uuid4().hex[:12]
    owned, credentials, sessions, aes_keys = [], [], {}, []
    tokens, provider_key, private = {}, "", {}
    record = {"milestone": "U0.3.5", "run_id": tag, "profile": args.profile, "runtime_image": IMAGE, "gateway_binary_sha256": digest(gateway.read_bytes()), "fixture_binary_sha256": digest(fixture.read_bytes()), "runner_sha256": digest(Path(__file__).read_bytes()), "started_at_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())}
    captures, cases = {}, []

    def start(role, binary, mounts, extra, namespace=None):
        cmd = ["docker", "run", "-d", "--name", tag + "-" + role, "--label", "urca.probe=" + tag, "--network", "container:" + namespace if namespace else "none", "--read-only", "--user", f"{os.getuid()}:{os.getgid()}", "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--cpus", "1", "--memory", "512m", "--memory-swap", "512m", "--pids-limit", "128", "--log-driver", "json-file", "--log-opt", "max-size=5m", "--log-opt", "max-file=1", "--tmpfs", "/tmp:rw,noexec,nosuid,size=16777216"]
        for source, target, readonly in mounts:
            cmd += ["--mount", f"type=bind,src={source},dst={target}" + (",readonly" if readonly else "")]
        env = os.environ.copy()
        if role == "gateway":
            env["SESSION_KEY"] = secrets.token_hex(32)
            credentials.append(env["SESSION_KEY"])
            aes_keys.append(env["SESSION_KEY"])
            cmd += ["-e", "SESSION_KEY"]
        cid = command(cmd + [IMAGE, "timeout", "--kill-after=5s", "240s", binary, *extra], env=env)
        owned.append((role, cid))
        info = json.loads(command(["docker", "inspect", cid]))[0]
        record.setdefault("containers", []).append({"role": role, "id": cid, "image_id": info["Image"], "user": info["Config"]["User"], "mounts": info["Mounts"], "host_config": {k: info["HostConfig"][k] for k in ("NetworkMode", "ReadonlyRootfs", "CapDrop", "SecurityOpt", "Memory", "MemorySwap", "NanoCpus", "PidsLimit", "PortBindings", "LogConfig")}})
        port = 18736 if role == "collector" else 18732 if namespace else 18731
        for _ in range(75):
            path = "/healthz" if role == "collector" else "/mcp"
            result = subprocess.run(["docker", "exec", cid, "curl", "-sI", "--max-time", "1", f"http://127.0.0.1:{port}{path}"], capture_output=True, timeout=5)
            if result.returncode == 0:
                return cid
            if command(["docker", "inspect", "--format", "{{.State.Running}}", cid]) != "true":
                raise RuntimeError(role + " exited before readiness")
            time.sleep(0.1)
        raise RuntimeError(role + " readiness deadline")

    def http(port, path, method="GET", body=None, token=None, session=None):
        opts = ["silent", "show-error", "include", "max-time = 5", "max-filesize = 1048576", "url = " + json.dumps(f"http://127.0.0.1:{port}{path}"), "request = " + json.dumps(method)]
        for h in ["Accept: application/json, text/event-stream", "Content-Type: application/json", "Mcp-Protocol-Version: 2025-11-25"] + (["Authorization: Bearer " + token] if token else []) + (["Mcp-Session-Id: " + session] if session else []):
            opts.append("header = " + json.dumps(h))
        if body is not None:
            opts.append("data-binary = " + json.dumps(body))
        r = subprocess.run(["docker", "exec", "-i", fixture_id, "curl", "--config", "-"], input="\n".join(opts) + "\n", text=True, capture_output=True, timeout=10)
        status, headers, text, decoded = decode_http(r.stdout)
        return {"status": status, "curl_exit": r.returncode, "headers": headers, "body": text, "json": decoded, "request_bytes": len(body.encode()) if body is not None else 0}

    def rpc(port, method, params, alias="alice", padding=0):
        body = json.dumps({"jsonrpc": "2.0", "id": len(cases) + 1, "method": method, "params": params}, separators=(",", ":")) + " " * padding
        return http(port, "/mcp", "POST", body, tokens[alias], sessions.get((port, alias)))

    def call(name, tool="operation.observe", changes=None, port=18732, alias="alice", padding=0):
        a = {"project_ref": "project-a", "research_session_ref": "research-a", "context_revision": "1", "binding_revision": "1", "version": "1", "client_key": name, "payload": "synthetic", "budget_ms": 5000, "wait": True}
        a.update(changes or {})
        before = http(18731, "/state")["json"]
        r = rpc(port, "tools/call", {"name": tool, "arguments": a}, alias, padding)
        after = http(18731, "/state")["json"]
        cases.append({"name": name, "tool": tool, "port": port, "alias": alias, "arguments": a, "response": r, "before": before, "after": after})
        return r

    try:
        command([str(fixture), "-mode", "setup", "-work", str(out)])
        private = json.loads((out / "private.json").read_text())
        tokens = private["tokens"]
        provider_key = (out / "private-provider-key").read_text()
        credentials.extend([*tokens.values(), private["private_pem"], provider_key])
        config = configuration(args.profile)
        (out / "config/gateway.json").write_text(json.dumps(config, indent=2) + "\n")
        (out / "config-initial.json").write_text(json.dumps(config, indent=2) + "\n")
        sink = out / "gateway-sink"
        sink.mkdir(mode=0o700)
        fixture_id = start("fixture", "/probe", [(fixture, "/probe", True), (out, "/work", False)], ["-mode", "fixture", "-work", "/work"])
        collector = ASSETS / "u035/sink-collector"
        record["collector_binary_sha256"] = digest(collector.read_bytes())
        start("collector", "/collector", [(collector, "/collector", True), (out, "/work", False)], ["-work", "/work"], fixture_id)
        gateway_id = start("gateway", "/gateway", [(gateway, "/gateway", True), (out / "config", "/config", True), (sink, "/sink", False)], ["-f", "/config/gateway.json"], fixture_id)
        for port, alias in [(18732, "alice"), (18732, "bob"), (18731, "alice")]:
            r = rpc(port, "initialize", {"protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": "urca-sink-probe", "version": "u035-1"}}, alias)
            assert r["status"] == 200 and r["json"]["result"]["protocolVersion"] == "2025-11-25", "initialization"
            session = r["headers"].get("mcp-session-id")
            assert session, "missing session"
            sessions[port, alias] = session
            credentials.append(session)
            body = json.dumps({"jsonrpc": "2.0", "method": "notifications/initialized"})
            http(port, "/mcp", "POST", body, tokens[alias], session)
        marker = "URCA_NATIVE_MARKER_" + args.profile
        payload = "URCA_ARGUMENT_MARKER_" + args.profile
        r = call(marker, changes={"payload": payload})
        op = r["json"]["result"]["structuredContent"]
        assert op["execution"] == "completed", r
        r = call("read-marker", "evidence.read", {"operation_ref": op["operation_ref"]})
        evidence = base64.b64decode(r["json"]["result"]["structuredContent"]["data_base64"])
        assert evidence == f"synthetic-provider:alice:{marker}:1".encode()
        record["markers"] = {"arguments": payload, "native": marker, "evidence_base64": base64.b64encode(evidence).decode(), "evidence_sha256": digest(evidence)}
        call("cross-scope-read", "evidence.read", {"operation_ref": op["operation_ref"], "project_ref": "project-b", "research_session_ref": "research-b"}, alias="bob")
        call("unauthenticated-marker", changes={"payload": payload}, alias="expired")
        if args.profile == "minimal":
            for name, change in [("payload-256", {"payload": "x" * 256}), ("payload-257", {"payload": "x" * 257}), ("payload-utf8-256", {"payload": "é" * 128}), ("payload-utf8-258", {"payload": "é" * 129}), ("key-64", {"client_key": "k" * 64}), ("key-65", {"client_key": "k" * 65}), ("budget-49", {"budget_ms": 49}), ("budget-50", {"budget_ms": 50}), ("budget-5000", {"budget_ms": 5000}), ("budget-5001", {"budget_ms": 5001})]:
                call(name, changes=change)
            for port in (18731, 18732):
                for size in (16383, 16384, 16385):
                    params = {"name": "operation.get", "arguments": {"project_ref": "project-a", "research_session_ref": "research-a", "context_revision": "1", "binding_revision": "1", "client_key": marker}}
                    n = len(json.dumps({"jsonrpc": "2.0", "id": len(cases) + 1, "method": "tools/call", "params": params}, separators=(",", ":")))
                    before = http(18731, "/state")["json"]
                    r = rpc(port, "tools/call", params, padding=size - n)
                    after = http(18731, "/state")["json"]
                    cases.append({"name": f"padded-body-{port}-{size}", "port": port, "response": r, "before": before, "after": after})
                call(f"oversized-arguments-{port}", changes={"payload": "z" * 17000}, port=port)
            state = http(18731, "/state")["json"]
            for i in range(64 - state["operations"]):
                call(f"capacity-{i:02}")
            call("capacity-overflow")
            call(marker, changes={"payload": payload})
            call("read-at-capacity", "evidence.read", {"operation_ref": op["operation_ref"]})
        for name, port, path, method, body in [("config-dump", 18733, "/config_dump", "GET", None), ("effective-config", 18733, "/api/config/effective", "GET", None), ("log-search", 18733, "/api/logs/search", "POST", '{"includeAttributes":true}'), ("log-level", 18733, "/logging", "POST", None), ("metrics", 18734, "/metrics", "GET", None), ("readiness", 18735, "/healthz/ready", "GET", None)]:
            captures[name] = http(port, path, method, body)
        state = http(18731, "/state")["json"]
        assert state["workers"] == 0 and state["provider"]["active"] == 0, "unsettled owned work"
        record["final_state"] = state
        if args.profile != "minimal":
            for _ in range(50):
                raw = (out / "private-otlp.jsonl").read_text()
                if '"/v1/logs"' in raw and '"/v1/traces"' in raw:
                    break
                time.sleep(0.1)
            else:
                raise RuntimeError("selected signals not received")
        record["status"] = "measured"
    finally:
        cleanup = []
        for role, cid in reversed(owned):
            logs = subprocess.run(["docker", "logs", cid], text=True, capture_output=True, timeout=10)
            captures[role + "-stdout"] = logs.stdout + logs.stderr
            removed = subprocess.run(["docker", "rm", "-f", cid], capture_output=True, timeout=15).returncode == 0
            absent = subprocess.run(["docker", "inspect", cid], capture_output=True, timeout=10).returncode != 0
            cleanup.append({"role": role, "container": cid, "removed": removed, "verified_absent": absent})
        db = out / "gateway-sink/request-logs.db"
        if db.exists():
            con = sqlite3.connect(db)
            captures["database"] = {table: con.execute('SELECT * FROM "' + table + '"').fetchall() for (table,) in con.execute("SELECT name FROM sqlite_master WHERE type='table' AND name LIKE 'request_log%'")}
            con.close()
        otlp = out / "private-otlp.jsonl"
        captures["otlp"] = []
        if otlp.exists():
            for line in otlp.read_text().splitlines():
                row = json.loads(line)
                data = base64.b64decode(row["body_base64"])
                captures["otlp"].append({"path": row["path"], "content_type": row["content_type"], "bytes": len(data), "sha256": digest(data), "strings": protobuf_strings(data)})
        captures["otlp-logs"] = [row for row in captures["otlp"] if row["path"] == "/v1/logs"]
        captures["otlp-traces"] = [row for row in captures["otlp"] if row["path"] == "/v1/traces"]
        captured_sessions = []
        for line in captures.get("gateway-stdout", "").splitlines():
            try:
                s = json.loads(line).get("mcp.session.id")
                if s:
                    captured_sessions.append(s)
            except ValueError:
                pass
        credentials.extend(captured_sessions)
        groups = {"bearer_tokens": list(tokens.values()), "client_sessions": list(sessions.values()), "logged_sessions": captured_sessions, "provider_key": [provider_key], "aes_session_keys": aes_keys, "signing_private_key": [private.get("private_pem", "")]}
        record["raw_credential_hits"] = {name: {kind: sum(bool(c) and (c in json.dumps(value) or json.dumps(c)[1:-1] in json.dumps(value)) for c in set(values)) for kind, values in groups.items()} for name, value in captures.items()}
        def scrub(text):
            for c in sorted(credentials, key=len, reverse=True):
                if c:
                    text = text.replace(c, "[redacted-owned-credential]")
            return re.sub(r"eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+", "[redacted-jwt]", text)
        for name, value in captures.items():
            (out / (name + ".json")).write_text(scrub(json.dumps(value, indent=2)) + "\n")
        (out / "cases.json").write_text(scrub(json.dumps(cases, indent=2)) + "\n")
        for path in (out / "private.json", out / "private-provider-key", out / "private-sessions.json", otlp):
            path.unlink(missing_ok=True)
        for path in (out / "gateway-sink").glob("*"):
            path.unlink()
        for path in out.glob("*.jsonl"):
            path.write_text(scrub(path.read_text()))
        record["cleanup"] = cleanup
        record["private_material_removed"] = all(not (out / n).exists() for n in ("private.json", "private-provider-key", "private-sessions.json", "private-otlp.jsonl")) and not list((out / "gateway-sink").glob("*"))
        record["finished_at_utc"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        (out / "run.json").write_text(json.dumps(record, indent=2) + "\n")
    print(json.dumps({"profile": args.profile, "cases": len(cases), "status": record["status"], "cleanup": cleanup}))


if __name__ == "__main__":
    main()
