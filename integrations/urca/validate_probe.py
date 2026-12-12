#!/usr/bin/env python3
import argparse
import base64
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def require(condition, message):
    if not condition:
        raise AssertionError(message)


def messages(trace):
    for line in trace.read_text().splitlines():
        row = json.loads(line)
        if not row["request"]:
            continue
        request = json.loads(row["request"])
        text = row["response"]
        if text.startswith("{"):
            yield request, json.loads(text), row
        else:
            for event in text.splitlines():
                if event.startswith("data: "):
                    yield request, json.loads(event[6:]), row


def validate(directory, direct_only=False):
    examples = json.loads((ROOT / "URCA_INITIAL_CONTRACT_EXAMPLES.json").read_text())
    evidence = examples["evidence_fixture"]
    literal_bytes = evidence["record_text"].encode()
    reports = {}
    checks = []
    expected_wire = {"integers": [9007199254740991, 9007199254740992, 9007199254740993, 9223372036854775807, 18446744073709551615, -9223372036854775808], "decimal_u64": "18446744073709551615", "location": {"kind": "runtime_virtual_address", "address_space_ref": "space-demo", "value": "0xffff800000001000"}, "text": "<untrusted> 雪🙂\0\r\n", "null_value": None}
    expected_tools = ["evidence.read", "fixture.error", "modules.list", "status.observe", "wire.echo"]
    for name in (["direct"] if direct_only else ["direct", "gateway"]):
        r = json.loads((directory / (name + ".json")).read_text())
        reports[name] = r
        require(r["initialize"]["protocolVersion"] == "2025-11-25", name + " negotiated protocol")
        require(r["initialize"]["serverInfo"] == {"name": "urca-counted-fixture", "version": "u032-1"}, name + " server identity")
        require(sorted(t["name"] for t in r["tools"]) == expected_tools, name + " tool identities")
        schema = next(t["inputSchema"] for t in r["tools"] if t["name"] == "wire.echo")
        require(schema["properties"]["integers"]["items"] == {"type": "integer", "minimum": -9223372036854776000, "maximum": 18446744073709552000}, name + " measured SDK schema rounding limitation")
        require(schema["properties"]["location"] == {"$ref": "#/$defs/location"}, name + " schema reference")
        require(len(r["tool_pages"]) == 5 and all(len(p["tools"]) == 1 for p in r["tool_pages"]), name + " tool pagination")
        require(len(r["resource_pages"]) == 2 and all(len(p["resources"]) == 1 for p in r["resource_pages"]), name + " resource pagination")
        require([v["uri"] for v in r["resources"]] == ["fixture://urca/evidence/a", "fixture://urca/evidence/b"], name + " resource URI identity")
        require(r["resource_templates"]["resourceTemplates"][0]["uriTemplate"] == "fixture://urca/page/{offset}", name + " resource template identity")
        for uri, read in r["resource_reads"].items():
            content = read["contents"][0]
            require(content["uri"] == uri and content["mimeType"] == "application/octet-stream", name + " resource content identity")
            require(base64.b64decode(content["blob"], validate=True) == literal_bytes, name + " opaque resource bytes")
        calls = r["calls"]
        for fixture in examples["fixtures"]:
            for capability, tool in (("status", "status.observe"), ("modules", "modules.list")):
                actual = calls[fixture["fixture_id"] + "/" + tool]
                require(actual["structuredContent"] == fixture["expected_normalized_" + capability], name + " " + fixture["fixture_id"] + " normalized " + capability)
                require(json.loads(actual["content"][0]["text"]) == actual["structuredContent"], name + " normalized text/structured agreement")
        require(calls["wire"]["structuredContent"] == expected_wire, name + " numeric and text wire vectors")
        require(json.loads(calls["wire"]["content"][0]["text"]) == expected_wire, name + " numeric text envelope")
        require(calls["wire"]["content"][1]["uri"] == "fixture://urca/evidence/a", name + " tool resource link")
        assembled = b""
        for expected in evidence["pages"]:
            page = calls["page/" + expected["offset_bytes"]]["structuredContent"]
            for field in ("offset_bytes", "data_base64", "next_offset_bytes"):
                require(page[field] == expected[field], name + " evidence " + field)
            part = base64.b64decode(page["data_base64"], validate=True)
            require(page["returned_bytes"] == str(len(part)) and page["total_bytes"] == "258", name + " evidence byte lengths")
            require(page["content_sha256"] == "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6", name + " evidence digest identity")
            require(page["complete"] == (expected["next_offset_bytes"] is None), name + " evidence completion")
            assembled += part
        require(assembled == literal_bytes and hashlib.sha256(assembled).hexdigest() == evidence["content_sha256"], name + " reconstructed evidence")
        split = calls["utf8_split"]["structuredContent"]
        require(split["data_base64"] == "qg==" and split["next_offset_bytes"] == "251", name + " split UTF-8 byte")
        eof = calls["eof"]["structuredContent"]
        require(eof["data_base64"] == "" and eof["returned_bytes"] == "0" and eof["complete"] and eof["next_offset_bytes"] is None, name + " EOF byte page")
        require(calls["tool_error"]["isError"] and calls["tool_error"]["structuredContent"] == {"code": "fixture_refused", "execution": "not_started", "effects": "none", "retention": "not_attempted", "delivery": "returned"}, name + " independent error outcomes")
        require("unknown tool" in calls["unknown_tool"]["error"], name + " unknown tool error")
        for key, text in (("wrong_digest", "evidence_range_or_digest_invalid"), ("bad_offset", "evidence_range_or_digest_invalid"), ("invalid_shape", "fixture_shape_invalid")):
            require(calls[key]["isError"] and calls[key]["content"][0]["text"] == text, name + " " + key)
        require(r["counts_after_evidence"]["observations"] - r["counts_after_discovery"]["observations"] == 4, name + " exact observation count")
        require(r["counts_after_evidence"]["observations"] == r["counts_before_evidence"]["observations"], name + " evidence paging has no observations")
        delta = {k: v - r["counts_after_discovery"]["dispatches"].get(k, 0) for k, v in r["counts_after_evidence"]["dispatches"].items()}
        require(delta == {"status.observe": 3, "modules.list": 2, "wire.echo": 1, "fixture.error": 1, "evidence.read": 15}, name + " exact dispatch counts")
        cache_metadata = []
        raw_schema_seen = False
        wire_seen = False
        unknown_error = None
        for req, res, row in messages(directory / (name + ".jsonl")):
            require(res.get("id") == req.get("id"), name + " wire request/result correlation")
            if req.get("method") in ("tools/list", "resources/list", "resources/templates/list", "resources/read"):
                hints = {k: v for k, v in res["result"].items() if k in ("ttlMs", "cacheScope")}
                require(hints == ({"ttlMs": 0, "cacheScope": "public"} if name == "direct" else {}), name + " measured cache metadata transformation")
                cache_metadata.append({"method": req["method"], "wire_hints": hints, "content_type": row["content_type"]})
            if req.get("method") == "tools/list":
                for tool in res.get("result", {}).get("tools", []):
                    if tool["name"] == "wire.echo":
                        bounds = tool["inputSchema"]["properties"]["integers"]["items"]
                        require(bounds == {"type": "integer", "minimum": -9223372036854775808, "maximum": 18446744073709551615}, name + " raw schema numeric bounds")
                        raw_schema_seen = True
            if req.get("method") == "tools/call" and req["params"]["name"] == "wire.echo":
                require(req["params"]["arguments"] == expected_wire and res["result"]["structuredContent"] == expected_wire, name + " raw wire numeric preservation")
                wire_seen = True
            if req.get("method") == "tools/call" and req["params"]["name"] == "fixture.unknown":
                unknown_error = res.get("error")
        require(raw_schema_seen and wire_seen and unknown_error is not None, name + " raw response evidence")
        checks.append({"route": name, "protocol": r["initialize"]["protocolVersion"], "server_info": r["initialize"]["serverInfo"], "tool_pages": len(r["tool_pages"]), "resource_pages": len(r["resource_pages"]), "observations": 4, "dispatch_delta": delta, "unknown_tool_error": unknown_error, "result": "passed", "cache_metadata": cache_metadata})
    if not direct_only:
        a, b = reports["direct"], reports["gateway"]
        for key in ("tools", "resources"):
            require(a[key] == b[key], "direct/gateway semantic equality: " + key)
        def without_cache(value):
            return {k: v for k, v in value.items() if k not in ("ttlMs", "cacheScope")}
        require(without_cache(a["resource_templates"]) == without_cache(b["resource_templates"]), "direct/gateway resource template content")
        require({k: without_cache(v) for k, v in a["resource_reads"].items()} == {k: without_cache(v) for k, v in b["resource_reads"].items()}, "direct/gateway resource read content")
        for key in a["calls"]:
            left, right = a["calls"][key], b["calls"][key]
            if key == "wire":
                left, right = json.loads(json.dumps(left)), json.loads(json.dumps(right))
                left["content"][0]["text"] = json.loads(left["content"][0]["text"])
                right["content"][0]["text"] = json.loads(right["content"][0]["text"])
            require(left == right, "direct/gateway call semantics: " + key)
    upstream = []
    for req, res, row in messages(directory / "upstream.jsonl"):
        require(res.get("id") == req.get("id"), "upstream request/result correlation")
        if req.get("method") == "initialize":
            require(res["result"]["protocolVersion"] == "2025-11-25", "upstream negotiated baseline")
            upstream.append({"offered": req["params"]["protocolVersion"], "negotiated": res["result"]["protocolVersion"], "server_info": res["result"]["serverInfo"], "client_info": req["params"]["clientInfo"], "client_capabilities": req["params"]["capabilities"]})
        if req.get("method") == "tools/call" and req["params"]["name"] == "wire.echo":
            require(req["params"]["arguments"] == expected_wire and res["result"]["structuredContent"] == expected_wire, "upstream numeric wire preservation")
    require(len(upstream) >= (1 if direct_only else 2), "both hop initialization evidence")
    run = json.loads((directory / "run.json").read_text())
    require(run["status"] == "measured" and all(v.get("removed") for v in run["cleanup"]), "owned runtime cleanup")
    return {"status": "passed_with_limitations", "schema_decode_limitation": {"owner": "Go MCP SDK v1.9.0 Tool.InputSchema decoding", "wire_minimum": -9223372036854775808, "wire_maximum": 18446744073709551615, "sdk_reserialized_minimum": -9223372036854776000, "sdk_reserialized_maximum": 18446744073709552000, "disposition": "Do not use decoded schema numbers as exact integer constraints; retain raw schemas or qualify a lossless decoder before any such use"}, "checks": checks, "upstream_initializations": upstream, "limits": ["one fixture target; synthetic unauthenticated loopback namespace", "no authority/cache/revocation/fault/cancellation/sink qualification", "gateway changes JSON response framing to SSE and omits ttlMs/cacheScope on legacy catalog/resource replies; upstream client capabilities differ", "JSON semantics and retained fixture bytes; no transparent transport byte claim", "fixture adapters only; no real provider interchangeability or domain implementation decision"]}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("directory", type=Path)
    parser.add_argument("--direct-only", action="store_true")
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    result = validate(args.directory, args.direct_only)
    text = json.dumps(result, indent=2) + "\n"
    if args.output:
        args.output.write_text(text)
    print(text)


if __name__ == "__main__":
    main()
