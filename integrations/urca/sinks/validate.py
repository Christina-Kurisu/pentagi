#!/usr/bin/env python3
import argparse
import base64
import hashlib
import json
from pathlib import Path
import re


def validate(out):
    def load(name):
        return json.loads((out / name).read_text())
    run, cases = load("run.json"), load("cases.json")
    profile = run["profile"]
    assert run["status"] == "measured", "run incomplete"
    assert run["private_material_removed"], "private cleanup"
    assert len(run["cleanup"]) == 3 and all(c["removed"] and c["verified_absent"] for c in run["cleanup"]), "owned containers remain"
    assert run["final_state"]["workers"] == 0 and run["final_state"]["provider"]["active"] == 0, "unfinished owned work"
    config = load("config-initial.json")
    assert config["binds"][0]["listeners"][0]["routes"][0]["policies"]["retry"]["attempts"] == 0, "retry setting"
    assert config["config"]["mcp"]["sessionTtl"] == "60s", "session profile"
    for c in run["containers"]:
        h = c["host_config"]
        assert c["user"] != "0:0" and h["ReadonlyRootfs"] and h["CapDrop"] == ["ALL"], "container privilege"
        assert "no-new-privileges" in h["SecurityOpt"] and not h["PortBindings"], "namespace escape"
        assert h["Memory"] == 536870912 and h["PidsLimit"] == 128 and h["NanoCpus"] == 1000000000, "resource setting"
        assert h["NetworkMode"] == "none" if c["role"] == "fixture" else h["NetworkMode"].startswith("container:"), "network setting"
        assert all(m["Destination"] != "/var/run/docker.sock" for m in c["mounts"]), "socket mount"
    marker = "URCA_NATIVE_MARKER_" + profile
    evidence = ("synthetic-provider:alice:" + marker + ":1").encode()
    encoded = base64.b64encode(evidence).decode()
    assert run["markers"] == {"arguments": "URCA_ARGUMENT_MARKER_" + profile, "native": marker, "evidence_base64": encoded, "evidence_sha256": hashlib.sha256(evidence).hexdigest()}, "marker identity"
    def selected(name):
        rows = [c for c in cases if c["name"] == name]
        assert len(rows) == 1, "missing/ambiguous case " + name
        return rows[0]
    def result(c):
        return (c["response"]["json"] or {}).get("result", {}).get("structuredContent", {})
    def delta(c, field="effects"):
        if field == "operations":
            return c["after"][field] - c["before"][field]
        return c["after"]["provider"]["total_effects"] - c["before"]["provider"]["total_effects"]
    reads = selected("read-marker")
    assert result(reads)["data_base64"] == encoded and result(reads)["content_sha256"] == hashlib.sha256(evidence).hexdigest(), "evidence bytes"
    assert delta(reads) == 0, "read reobserved"
    refused = selected("cross-scope-read")
    assert result(refused)["code"] == "operation_not_accessible" and encoded not in json.dumps(refused["response"]), "cross-scope disclosure"
    assert delta(refused) == 0 and delta(refused, "operations") == 0, "cross-scope work"
    expired = selected("unauthenticated-marker")
    assert expired["response"]["status"] == 401 and delta(expired) == 0 and delta(expired, "operations") == 0, "expired token"
    assert len(cases) == (83 if profile == "minimal" else 4), "case inventory"
    surfaces = ["config-dump", "effective-config", "log-search", "log-level", "metrics", "readiness"]
    observed_sinks = ["gateway-stdout", "fixture-stdout", "collector-stdout", "otlp-logs", "otlp-traces"]
    for name in surfaces:
        c = load(name + ".json")
        assert c["status"] is None and c["curl_exit"] == 7 if profile == "minimal" else c["status"] == 200 and c["curl_exit"] == 0, "admin surface " + name
        assert marker not in json.dumps(c) and encoded not in json.dumps(c), "unexpected admin body marker"
    for sink in observed_sinks:
        text = json.dumps(load(sink + ".json"))
        body_expected = profile == "capture" and sink in ("gateway-stdout", "otlp-logs", "otlp-traces")
        for m in (marker, run["markers"]["arguments"], encoded):
            assert (m in text) == body_expected, "sink marker mismatch " + sink
        hits = run["raw_credential_hits"][sink]
        assert hits["provider_key"] == hits["aes_session_keys"] == hits["signing_private_key"] == 0, "private authority exposure"
        assert (hits["bearer_tokens"] > 0) == body_expected, "bearer capture mismatch " + sink
        sessions_expected = profile != "minimal" and sink in ("gateway-stdout", "otlp-logs", "otlp-traces")
        assert (hits["logged_sessions"] > 0) == sessions_expected, "session capture mismatch " + sink
    signals = load("otlp.json")
    assert sorted(json.dumps(x, sort_keys=True) for x in signals) == sorted(json.dumps(x, sort_keys=True) for x in load("otlp-logs.json") + load("otlp-traces.json")), "signal projections"
    if profile == "minimal":
        assert signals == [] and not (out / "database.json").exists(), "disabled exporters"
    else:
        assert {s["path"] for s in signals} == {"/v1/logs", "/v1/traces"}, "missing signal positive control"
        assert all(s["content_type"] == "application/x-protobuf" and 0 < s["bytes"] <= 1048576 and re.fullmatch(r"[a-f0-9]{64}", s["sha256"]) for s in signals), "signal receipt"
        assert load("database.json") == {"request_logs": [], "request_log_payloads": []}, "unexpected MCP persistence"
        assert load("log-search.json")["json"] == {"logs": [], "nextCursor": None}, "admin database search"
    if profile == "minimal":
        for name in ["payload-256", "payload-utf8-256", "key-64", "budget-50", "budget-5000"]:
            c = selected(name)
            assert result(c)["execution"] == "completed" and delta(c) == 1 and delta(c, "operations") == 1, "accepted boundary " + name
        for name in ["payload-257", "payload-utf8-258", "key-65", "budget-49", "budget-5001"]:
            c = selected(name)
            assert result(c)["code"] == "intent_invalid" and delta(c) == delta(c, "operations") == 0, "rejected boundary " + name
        for port in (18731, 18732):
            for size in (16383, 16384, 16385):
                c = selected(f"padded-body-{port}-{size}")
                assert c["response"]["request_bytes"] == size, "body measurement"
                expected = 413 if port == 18731 and size == 16385 else 200
                assert c["response"]["status"] == expected and delta(c) == delta(c, "operations") == 0, "body boundary outcome"
            c = selected(f"oversized-arguments-{port}")
            assert c["response"]["status"] == 413 and "body bound" in c["response"]["body"] and delta(c) == delta(c, "operations") == 0, "oversized forwarded arguments"
        overflow = selected("capacity-overflow")
        assert result(overflow)["code"] == "operation_budget_exhausted" and delta(overflow) == delta(overflow, "operations") == 0, "capacity overflow"
        duplicates = [c for c in cases if c["name"] == marker]
        assert len(duplicates) == 2 and result(duplicates[0])["duplicate"] is False and result(duplicates[1])["duplicate"] is True, "duplicate at capacity"
        assert result(duplicates[0])["operation_ref"] == result(duplicates[1])["operation_ref"] and delta(duplicates[1]) == 0, "duplicate effect"
        assert result(selected("read-at-capacity"))["data_base64"] == encoded and delta(selected("read-at-capacity")) == 0, "read at capacity"
    n = 64 if profile == "minimal" else 1
    assert run["final_state"]["operations"] == n and run["final_state"]["provider"]["total_effects"] == n, "counted total"
    rows = [json.loads(s) for s in (out / "provider.jsonl").read_text().splitlines()]
    assert len(rows) == n and all(r["effect_for_operation"] == 1 for r in rows), "provider ledger"
    for path in out.rglob("*"):
        if path.is_file():
            b = path.read_bytes()
            assert not re.search(rb"eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+|-----BEGIN RSA PRIVATE KEY-----", b), "private exported material " + str(path)
            assert path.name not in ("private.json", "private-provider-key", "private-sessions.json", "private-otlp.jsonl", "request-logs.db"), "private export " + str(path)
    return {"status": "passed_with_measured_limitations", "profile": profile, "cases": len(cases), "accepted_operations": n, "counted_provider_effects": n, "marker_bytes_sha256": hashlib.sha256(evidence).hexdigest(), "selected_admin_surfaces": "off/refused" if profile == "minimal" else "six reachable without authentication inside owned namespace", "body_capture_sinks": ["stdout", "OTLP logs", "OTLP traces"] if profile == "capture" else [], "sessions_in_metadata": profile != "minimal", "owned_cleanup_verified": True}


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("directory", type=Path)
    args = p.parse_args()
    print(json.dumps(validate(args.directory.resolve()), indent=2))
