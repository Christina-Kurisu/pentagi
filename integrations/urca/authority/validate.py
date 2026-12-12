#!/usr/bin/env python3
import argparse
import base64
import json
from pathlib import Path
import re


def require(value, message):
    if not value:
        raise AssertionError(message)


def delta(step, field, key=None):
    before, after = step["before"][field], step["after"][field]
    return after - before if key is None else after.get(key, 0) - before.get(key, 0)


def result(step):
    value = step["result"]
    if "http_status" in value and isinstance(value.get("body"), dict):
        return value["body"].get("result", value["body"])
    return value


def facts(step):
    return result(step).get("structuredContent", {})


def validate(directory):
    run = json.loads((directory / "run.json").read_text())
    report = json.loads((directory / "report.json").read_text())
    steps = {s["name"]: s for s in report["steps"]}
    require(len(steps) == len(report["steps"]), "unique step identities")
    require(run["status"] == "measured", "runtime completed")
    require(run["private_material_removed"] and all(c["removed"] for c in run["cleanup"]), "owned cleanup and private material removal")
    require(not (directory / "private.json").exists() and not (directory / "private-sessions.json").exists(), "no private credential files")
    require(report["protocol"] == "2025-11-25", "selected client protocol")
    cached = run["cache_profile"] == "scoped-20s"
    observations = {
        "alice_observe": ("alice", "project-a", "1", "alice"),
        "bob_observe": ("bob", "project-b", "1", "bob"),
        "direct_authorized": ("alice", "project-a", "1", "alice"),
        "forged_header_valid_bob": ("bob", "project-b", "1", "bob"),
        "fresh_grant_observe": ("alice", "project-a", "1", "alice-grant2"),
        "new_context_observe": ("alice", "project-a", "2", "alice-context2"),
        "gateway_reload_alice_allowed": ("alice", "project-a", "2", "alice-context2"),
        "restored_bob_observe": ("bob", "project-b", "1", "bob"),
        "idle_session_reuse": ("bob", "project-b", "1", "bob"),
        "reconnect_bob_observe": ("bob", "project-b", "1", "bob"),
    }
    denial_codes = {
        "direct_cross_project": "context_or_authority_mismatch",
        "forged_body_authority": "arguments_invalid",
        "cross_project": "context_or_authority_mismatch",
        "cross_research_session": "context_or_authority_mismatch",
        "stale_binding": "context_or_authority_mismatch",
        "stale_context": "context_or_authority_mismatch",
        "cross_evidence": "record_not_accessible",
        "cross_operation": "record_not_accessible",
        "effect_not_granted": "effect_not_granted",
        "old_context_evidence": "record_not_accessible",
        "old_context_operation": "record_not_accessible",
    }
    http_denials = {
        "direct_unauthenticated": 401,
        "forged_header_no_token": 401,
        "wrong_signed_project": 401,
        "stolen_session_call": 403,
        "stolen_session_get": 403,
        "grant_changed_session_reuse": 403,
        "revoked_observe": 401,
        "revoked_evidence": 401,
        "revoked_operation": 401,
        "old_authority_after_reload": 401,
    }
    for alias in ("wrong-audience", "wrong-issuer", "expired", "future", "missing-exp", "forged-signature"):
        http_denials["invalid_token/" + alias] = 401
    for name, expected in observations.items():
        step = steps[name]
        require(delta(step, "observations") == 1, name + " one observation")
        f = facts(step)
        require((f.get("principal"), f.get("project_ref"), f.get("context_revision")) == expected[:3], name + " verified actor/context")
        require(f.get("execution") == "completed" and f.get("retention") == "retained" and f.get("native_identity") == "synthetic_unverified", name + " fixture outcome")
    for name, code in denial_codes.items():
        value = result(steps[name])
        require(value.get("isError") is True and value["structuredContent"] == {"code": code, "execution": "not_started", "effects": "none"}, name + " exact domain denial")
    for name, status in http_denials.items():
        require(steps[name]["result"].get("http_status") == status, name + " HTTP denial")
    for name in ("context_changed_old_token", "gateway_reload_denied_call"):
        text = steps[name]["result"].get("error", "")
        require(("Unauthorized" if name == "context_changed_old_token" else "Forbidden") in text, name + " authenticated rejection")
    for name in set(denial_codes) | set(http_denials) | {"context_changed_old_token", "gateway_reload_denied_call"}:
        require(delta(steps[name], "observations") == 0, name + " no observation")
        dispatch = {k: v - steps[name]["before"]["dispatches"].get(k, 0) for k, v in steps[name]["after"]["dispatches"].items()}
        require(all(v == 0 for v in dispatch.values()), name + " no admitted fixture work")
    for name in ("revoked_observe", "revoked_evidence", "revoked_operation"):
        require(delta(steps[name], "requests", "tools/call") == 1, name + " reached independent fixture authentication")
    for name in ["invalid_token/" + v for v in ("wrong-audience", "wrong-issuer", "expired", "future", "missing-exp", "forged-signature")] + ["forged_header_no_token", "gateway_reload_denied_call"]:
        require(steps[name]["before"]["requests"] == steps[name]["after"]["requests"], name + " stopped at gateway")

    def catalog(name, subject, context="1", grant="1"):
        tools = result(steps[name])["tools"]
        require(sorted(t["name"] for t in tools) == [subject + ".only", "evidence.read", "operation.get", "status.observe"], name + " private catalog names")
        project = "project-a" if subject == "alice" else "project-b"
        require(all(t["description"] == f"Synthetic catalog: principal={subject} project={project} context={context} grant={grant}" for t in tools), name + " exact catalog scope marker")

    for subject in ("alice", "bob"):
        catalog(subject + "_catalog_cold", subject)
        catalog(subject + "_catalog_hot", subject)
        require(delta(steps[subject + "_catalog_cold"], "requests", "tools/list") == 1, subject + " cold upstream list")
        require(delta(steps[subject + "_catalog_hot"], "requests", "tools/list") == (0 if cached else 1), subject + " selected cache behavior")
    catalog("fresh_grant_catalog", "alice", grant="2")
    catalog("new_context_catalog", "alice", context="2", grant="2")
    require(delta(steps["fresh_grant_catalog"], "requests", "tools/list") == 1 and delta(steps["new_context_catalog"], "requests", "tools/list") == 1, "grant/context cache partitions")
    if cached:
        catalog("revoked_catalog", "alice")
        catalog("stolen_session_catalog", "bob")
        require(delta(steps["revoked_catalog"], "requests", "tools/list") == 0 and delta(steps["stolen_session_catalog"], "requests", "tools/list") == 0, "cache bypasses fixture catalog revalidation")
    else:
        require("Unauthorized" in steps["revoked_catalog"]["result"].get("error", ""), "uncached revoked catalog rejected")
        require(steps["stolen_session_catalog"]["result"].get("http_status") == 403, "uncached stolen catalog rejected")
    for subject, index in (("alice", 1), ("bob", 2)):
        f = facts(steps[subject + "_operation_get"])
        require(f == {"operation_ref": f"op-{subject}-{index}", "execution": "completed", "retention": "retained", "principal": subject, "context_revision": "1"}, subject + " positive operation read")
    for name, subject, expected in (("read_only_evidence", "alice", b"synthetic:alice:1:1"), ("fresh_grant_historical_evidence", "alice", b"synthetic:alice:1:1"), ("retained_evidence_after_idle", "bob", b"synthetic:bob:1:2")):
        f = facts(steps[name])
        require(f.get("principal") == subject and base64.b64decode(f["data_base64"], validate=True) == expected, name + " exact authorized retained bytes")
        require(delta(steps[name], "observations") == 0, name + " no re-observation")
    require(steps["owned_session_get"]["result"].get("http_status") == 200, "owner GET positive control")
    require(steps["stolen_session_delete"]["result"].get("http_status") == 202, "measured cross-caller DELETE acceptance")
    require(steps["victim_session_after_delete"]["result"].get("http_status") == 200, "victim ping remained available after DELETE")
    require(steps["gateway_reload_deny_bob"]["result"].get("http_status") == 403 and steps["gateway_reload_restore"]["result"].get("http_status") == 200, "live route authorization reload/restore")
    late = steps["late_session_reuse"]
    late_delta = delta(late, "observations")
    require(late_delta in (0, 1), "bounded late reuse effect")
    if late_delta:
        require(facts(late).get("principal") == "bob" and facts(late).get("context_revision") == "1", "late reuse current authority")
    else:
        require(late["result"].get("http_status") == 404, "late session refusal")
    for name, step in steps.items():
        if name not in observations and name != "late_session_reuse":
            require(delta(step, "observations") == 0, name + " no extra observation")
        require(step["before"]["provisioned_research_contexts"] == 2 and step["after"]["provisioned_research_contexts"] == 2, name + " no implicit context provisioning")
    require(run["final_state"]["observations"] == 10 + late_delta, "exact final observation count")
    require(run["final_state"]["policies"] == {"alice": {"Project": "project-a", "Session": "research-a", "Context": "2", "Grant": "2"}, "bob": {"Project": "project-b", "Session": "research-b", "Context": "1", "Grant": "1"}}, "reload/reconnect preserved authoritative fixture policy")
    audit = [json.loads(line) for line in (directory / "fixture.jsonl").read_text().splitlines()]
    observed = [r for r in audit if r.get("event") == "observation"]
    require(len(observed) == 10 + late_delta and [r["observation_count"] for r in observed] == list(range(1, 11 + late_delta)), "independent counted fixture audit")
    sequence = [v for name, v in observations.items() if name != "reconnect_bob_observe"]
    if late_delta:
        sequence.append(("bob", "project-b", "1", "bob"))
    sequence.append(observations["reconnect_bob_observe"])
    for event, expected in zip(observed, sequence):
        require((event["principal"], event["project"], event["context"]) == expected[:3], "audit verified origin/context")
        require(event["token_sha256"] == report["token_identities"][expected[3]]["token_sha256"], "exact original signed token reached fixture observation")
    require(any(r.get("asserted_subject") == "alice" and r.get("token_sha256") == report["token_identities"]["bob"]["authorization_header_sha256"] for r in audit), "forged asserted header observed independently of verified Bob")
    for path in list(directory.glob("*.json")) + list(directory.glob("*.jsonl")) + list(directory.glob("*.log")):
        text = path.read_text()
        require("BEGIN RSA PRIVATE KEY" not in text and '"private_pem"' not in text and not re.search(r"eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+", text), "credential-free evidence: " + path.name)
    return {"status": "passed_with_measured_limitations", "profile": run["cache_profile"], "steps": len(steps), "verified_observations": len(observed), "origin_token_passthrough": "exact SHA-256 matched at every counted observation", "cross_scope_and_revocation_denials": "no admitted fixture work or observations", "catalog_after_revocation": "stale cached scope marker returned" if cached else "current fixture authority rejected", "stolen_session_catalog": "requester's own cached catalog returned" if cached else "fixture session user mismatch rejected", "cross_caller_delete_http_status": 202, "owner_ping_after_cross_caller_delete": 200, "idle_8_second_reuse": "accepted with one newly requested authorized observation", "late_reuse_after_additional_48_seconds": {"http_status": late["result"].get("http_status"), "observations": late_delta}, "research_records_after_idle": "original bytes readable with current authority; no observation", "route_policy_reload": "Bob denied, Alice allowed, Bob restored; stale Alice grant remains denied", "scope": "synthetic fixture feasibility only; no production authority choice, provider attestation, delegation chain, generic session ownership, native-stop or safe-retry guarantee"}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("directory", type=Path)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    text = json.dumps(validate(args.directory), indent=2) + "\n"
    if args.output:
        args.output.write_text(text)
    print(text)


if __name__ == "__main__":
    main()
