#!/usr/bin/env python3
import argparse
import base64
import hashlib
import json
from pathlib import Path
import re


def require(value, message):
    if not value:
        raise AssertionError(message)


def facts(step):
    value = step["result"]
    if "http_status" in value and isinstance(value.get("body"), dict):
        value = value["body"].get("result", value["body"])
    return value.get("structuredContent", {})


def effects(step):
    return step["after"]["provider"]["total_effects"] - step["before"]["provider"]["total_effects"]


def lines(path):
    return [json.loads(v) for v in path.read_text().splitlines() if v.strip()]


def validate(directory):
    run = json.loads((directory / "run.json").read_text())
    report = json.loads((directory / "report.json").read_text())
    steps = {v["name"]: v for v in report["steps"]}
    require(len(steps) == len(report["steps"]), "unique measured case names")
    require(run["status"] == "measured" and run["private_material_removed"] and all(v["removed"] for v in run["cleanup"]), "runtime and owned credential cleanup")
    require(all(not (directory / p).exists() for p in ("private.json", "private-sessions.json", "private-provider-key")), "no private files")
    require(all(v and v["protocolVersion"] == "2025-11-25" and v["serverInfo"] == {"name": "urca-continuity-fixture", "version": "u034-1"} for v in report["client_initializations"]), "actual SDK negotiations/server identity")
    ledger = lines(directory / "operations.jsonl")
    audit = lines(directory / "audit.jsonl")
    provider = lines(directory / "provider.jsonl")
    accepted = {v["operation"]["operation_ref"]: v["operation"] for v in ledger if v["event"] == "accepted"}
    final = {v["operation"]["operation_ref"]: v["operation"] for v in ledger if v["event"] == "terminal"}
    require(len(accepted) == len([v for v in ledger if v["event"] == "accepted"]), "one committed intent per operation")
    require(set(accepted) == set(final), "every accepted fixture operation has a terminal record")
    require([v["sequence"] for v in audit] == list(range(1, len(audit) + 1)), "ordered independent audit")
    require([v["effect_number"] for v in provider] == list(range(1, len(provider) + 1)), "independent provider effect sequence")
    require(len(provider) == run["final_state"]["provider"]["total_effects"], "provider ledger matches actual counter")
    require(run["final_state"]["workers"] == 0 and run["final_state"]["provider"]["active"] == 0, "all owned fixture jobs settled")
    require(run["final_state"]["provisioned_bindings"] == 2, "no implicit native binding creation")
    for ref, op in accepted.items():
        require(op["state"] == "pending" and op["execution"] == "not_started" and op["effects"] == "none", "intent committed before execution: " + ref)
        require(op["attempt_ref"] == ref + "-attempt-1" and op["client_key"], "separate operation/attempt/key identities")
        rows = [v for v in ledger if v["operation"]["operation_ref"] == ref]
        require(all(v["operation"]["intent_sha256"] == op["intent_sha256"] for v in rows), "immutable intent: " + ref)
        expected_project, expected_session = ("project-a", "research-a") if op["principal"] == "alice" else ("project-b", "research-b")
        require((op["project_ref"], op["research_session_ref"], op["context_revision"]) == (expected_project, expected_session, "1"), "qualified scope: " + ref)
        budget = 100 if op["client_key"] == "pending-deadline" else 2000 if op["client_key"] == "provider-deadline" else 5000
        expected = ["observe", "1", expected_project, expected_session, "1", "1", "literal-request", budget]
        digest = hashlib.sha256(json.dumps(expected, separators=(",", ":")).encode()).hexdigest()
        require(op["intent_sha256"] == digest, "literal intent commitment: " + ref)
        intent_events = [v for v in audit if v.get("event") == "intent_committed" and v.get("operation_ref") == ref]
        require(len(intent_events) == 1, "single admission audit: " + ref)
        alias = "bob" if op["principal"] == "bob" else "alice-grant2" if op["client_key"] in ("client-timeout", "gateway-timeout", "concurrent-key", "mcp-cancel", "independent-binding", "provider-deadline") else "alice"
        require(intent_events[0]["token_sha256"] == report["token_sha256"][alias], "verified original-token admission: " + ref)
        native = [v for v in provider if v["operation_ref"] == ref]
        require(len(native) <= 1, "protected operation has at most one counted effect: " + ref)
        for event in native:
            require((event["subject"], event["project"], event["attempt_ref"], event["client_key"]) == (op["principal"], op["project_ref"], op["attempt_ref"], op["client_key"]), "provider attempt ownership")
            effect_event = next(v for v in audit if v.get("event") == "provider_effect" and v.get("operation_ref") == ref)
            dispatch = next(v for v in audit if v.get("event") == "provider_dispatch" and v.get("operation_ref") == ref)
            require(intent_events[0]["sequence"] < dispatch["sequence"] < effect_event["sequence"], "commit/dispatch/effect order")
    raw_ref = "raw-alice-raw-replay" if report["profile"] == "baseline" else "raw-alice-retry-unprotected"
    require(all(v["operation_ref"] in accepted or v["operation_ref"] == raw_ref for v in provider), "no unattributed provider effects")
    require(sum(v["operation_ref"] in accepted for v in provider) == (12 if report["profile"] == "baseline" else 2), "exact protected effect count")
    require(sum(v["operation_ref"] == raw_ref for v in provider) == 2, "exact diagnostic effect count")
    requests = run["final_state"]["provider"]["requests"]
    require(all(requests.get(ref, 0) <= 1 for ref in accepted), "no repeated protected provider dispatch, including typed refusal")
    for ref, op in final.items():
        native = [v for v in provider if v["operation_ref"] == ref]
        if op["execution"] == "completed":
            require(len(native) == 1 and op["effects"] == "confirmed" and op["provider_counter"] == str(native[0]["effect_number"]), "known reply matches counted provider effect")
        if op["execution"] in ("not_started", "cancelled"):
            require(not native, "refused/cancelled execution has no provider effect")
        if op.get("code") in ("cancelled_before_dispatch", "deadline_before_dispatch", "authority_changed_before_dispatch"):
            require(requests.get(ref, 0) == 0, "pre-dispatch refusal has no provider request")
        if op.get("evidence_ref"):
            b = (directory / (op["evidence_ref"] + ".bin")).read_bytes()
            expected = f"synthetic-provider:{op['principal']}:{op['client_key']}:{op['provider_counter']}".encode()
            require(b == expected and hashlib.sha256(b).hexdigest() == op["evidence_sha256"], "exact retained representation: " + ref)
        if op["execution"] == "unknown":
            require(op["effects"] == "unknown" and op["retention"] == "unknown" and not op.get("provider_counter") and not op.get("evidence_ref"), "unknown provider reply has no manufactured facts")

    def outcome(name, execution, effect, retention, duplicate=None):
        f = facts(steps[name])
        require((f.get("execution"), f.get("effects"), f.get("retention")) == (execution, effect, retention), name + " independent axes")
        if duplicate is not None:
            require(f["duplicate"] is duplicate, name + " duplicate flag")
        return f

    def code(name, expected):
        value = steps[name]["result"]
        require(value.get("isError") is True and facts(steps[name]).get("code") == expected, name + " exact admission error")
        require(effects(steps[name]) == 0, name + " no provider effect")

    if report["profile"] == "retry":
        require(len(steps) == 9 and len(provider) == 4 and len(accepted) == 2, "retry matrix totals")
        for key in ("retry-pre", "retry-post", "retry-unprotected"):
            submit = steps[key + "/submit"]
            require("Service Unavailable" in submit["result"].get("error", ""), key + " observed transport 503")
            attempt_key = "alice|project-a|" + key + "|" + ("fixture.unprotected" if key == "retry-unprotected" else "operation.observe")
            require(submit["after"]["attempts"].get(attempt_key, 0) - submit["before"]["attempts"].get(attempt_key, 0) == 1, key + " no configured automatic retry observed")
        require(effects(steps["retry-pre/submit"]) == 0 and effects(steps["retry-pre/manual-replay"]) == 1, "pre-dispatch refusal then explicit replay")
        code("retry-pre/inspect", "operation_not_accessible")
        outcome("retry-pre/manual-replay", "completed", "confirmed", "retained", False)
        require(effects(steps["retry-post/submit"]) == 1 and effects(steps["retry-post/manual-replay"]) == 0, "post-effect protected replay")
        outcome("retry-post/inspect", "completed", "confirmed", "retained")
        outcome("retry-post/manual-replay", "completed", "confirmed", "retained", True)
        require(effects(steps["retry-unprotected/submit"]) == 1 and effects(steps["retry-unprotected/manual-replay"]) == 1, "unprotected post-effect replay repeats effect")
        summary = {"configured_http_retries": 1, "automatic_per_tool_503_retries_observed": 0, "unprotected_replay_effects": 2, "protected_post_effect_replay_adds_effects": 0}
    else:
        require(len(steps) == 69 and len(provider) == 14 and len(accepted) == 16, "baseline matrix totals")
        for name in ("normal_submit", "normal_duplicate", "current_authority_historical_replay"):
            outcome(name, "completed", "confirmed", "retained", name != "normal_submit")
            require(facts(steps[name])["operation_ref"] == "op-0001" and facts(steps[name])["admitted_grant_revision"] == "1", name + " retained original identity/authority")
        require(effects(steps["normal_submit"]) == 1 and effects(steps["normal_duplicate"]) == 0 and effects(steps["current_authority_historical_replay"]) == 0, "historical replay does not observe")
        for name in ("conflicting_payload", "conflicting_budget"):
            code(name, "intent_conflict")
        code("cross_scope_inspection", "operation_not_accessible")
        require(facts(steps["same_key_other_principal"])["operation_ref"] == "op-0002" and facts(steps["same_key_other_principal"])["principal"] == "bob" and effects(steps["same_key_other_principal"]) == 1, "key scoped by verified principal/project")
        code("journal_failure", "intent_journal_unavailable")
        for name in ("journal_failure_lookup", "pre-route/inspect", "cancel_before_send_lookup"):
            code(name, "operation_not_accessible")
        require(effects(steps["pre-route/submit"]) == 0 and "Service Unavailable" in steps["pre-route/submit"]["result"].get("error", ""), "pre-domain transport refusal")
        for key, text in (("lost-reply", "Internal Server Error"), ("post-503", "Service Unavailable")):
            require(effects(steps[key + "/submit"]) == 1 and text in steps[key + "/submit"]["result"].get("error", ""), key + " lost delivery after counted effect")
            outcome(key + "/inspect", "completed", "confirmed", "retained")
            outcome(key + "/duplicate", "completed", "confirmed", "retained", True)
            require(effects(steps[key + "/inspect"]) == 0 and effects(steps[key + "/duplicate"]) == 0, key + " inspection/replay no effect")
        outcome("provider-refused/submit", "not_started", "none", "not_applicable")
        outcome("provider-refused/duplicate", "not_started", "none", "not_applicable", True)
        require(effects(steps["provider-refused/submit"]) == 0, "typed provider refusal before effect")
        for name in ("retention-failed/submit", "retention-failed/inspect", "retention-failed/duplicate"):
            f = outcome(name, "completed", "confirmed", "failed")
            require(not f.get("evidence_ref") and f["code"] == "evidence_retention_failed", name + " truthful failed retention")
        require(effects(steps["retention-failed/submit"]) == 1 and effects(steps["retention-failed/duplicate"]) == 0, "known effect not re-created for retention")
        code("retention_failure_evidence", "evidence_not_retained")
        b = base64.b64decode(facts(steps["lost_reply_evidence"])["data_base64"], validate=True)
        require(b == b"synthetic-provider:alice:lost-reply:3" and hashlib.sha256(b).hexdigest() == facts(steps["lost_reply_evidence"])["content_sha256"], "retained bytes after lost delivery")
        require("context canceled" in steps["cancel_before_send"]["result"].get("error", "") and effects(steps["cancel_before_send"]) == 0, "client cancellation before send")
        code("cross_scope_cancel", "operation_not_accessible")
        code("read_only_cancel", "effect_not_granted")
        outcome("pending_cancel", "cancelled", "none", "not_applicable")
        outcome("pending_release_after_cancel", "cancelled", "none", "not_applicable")
        for name, expected in (("pending_deadline_terminal", "deadline_before_dispatch"), ("pending_deadline_release", "deadline_before_dispatch"), ("revoke_then_release", "authority_changed_before_dispatch")):
            outcome(name, "not_started", "none", "not_applicable")
            require(facts(steps[name])["code"] == expected and effects(steps[name]) == 0, name + " refusal before provider dispatch")
        require(steps["revoked_operation_replay"]["result"]["http_status"] == 401 and effects(steps["revoked_operation_replay"]) == 0, "current authority precedes duplicate lookup")
        for key, text in (("client-timeout", "context deadline exceeded"), ("gateway-timeout", "Gateway Timeout")):
            require(text in steps[key + "/delivery"]["result"].get("error", "") and effects(steps[key + "/delivery"]) == 1, key + " delivery deadline after effect")
            outcome(key + "/running", "running", "unknown", "not_applicable")
            outcome(key + "/release", "completed", "confirmed", "retained")
            outcome(key + "/duplicate", "completed", "confirmed", "retained", True)
            require(effects(steps[key + "/release"]) == 0 and effects(steps[key + "/duplicate"]) == 0, key + " no replay on timeout")
        f = outcome("cancel_after_effect", "running", "unknown", "not_applicable")
        require(f["cancellation_requested"] is True and f["native_stop"] == "unverified" and facts(steps["client-timeout/release"])["cancellation_requested"] is True, "cancel requested is not native stop")
        outcome("concurrent_duplicate", "running", "unknown", "not_applicable", True)
        outcome("concurrent_release", "completed", "confirmed", "retained")
        require(effects(steps["concurrent_duplicate"]) == 0, "in-flight key does not create another provider attempt")
        notification = steps["mcp_cancel_notification"]["result"]
        require(notification["http_status"] == 202 and effects(steps["mcp_cancel_notification"]) == 0, "MCP cancellation acknowledgment")
        native_call = next(v for v in audit if v.get("event") == "mcp_request_received" and v.get("tool") == "operation.observe" and v.get("client_key") == "mcp-cancel")
        native_cancel = next(v for v in audit if v.get("method") == "notifications/cancelled")
        require(native_call["id"] == native_cancel["cancelled_request_id"] == notification["cancelled_request_id"] and native_call["session_sha256"] == native_cancel["session_sha256"], "per-session request/cancel correlation")
        require(native_call["token_sha256"] == native_cancel["token_sha256"], "same verified origin for forwarded cancellation")
        require("context canceled" in steps["mcp_cancel_waiter_result"]["result"].get("error", ""), "MCP cancellation stopped waiting")
        outcome("mcp_cancel_release", "completed", "confirmed", "retained")
        require(facts(steps["mcp_cancel_release"])["cancellation_requested"] is False, "MCP transport cancellation is separate from domain operation cancellation")
        for name in ("unprotected_first", "unprotected_same_rpc_replay"):
            require(effects(steps[name]) == 1 and steps[name]["result"]["body"]["id"] == 9001, name + " diagnostic effect")
        require(steps["unprotected_first"]["result"]["request_session_sha256"] == steps["unprotected_same_rpc_replay"]["result"]["request_session_sha256"], "same session and JSON-RPC ID does not deduplicate work")
        for name in ("unknown_provider_submit", "unknown_provider_inspect", "unknown_duplicate", "provider_deadline_terminal", "provider_deadline_release"):
            outcome(name, "unknown", "unknown", "unknown")
        require(effects(steps["unknown_provider_submit"]) == 1 and effects(steps["unknown_duplicate"]) == 0, "lost provider reply distinct from lost gateway delivery")
        for name in ("unknown_fresh_key", "provider_deadline_fresh_key"):
            code(name, "binding_reconciliation_required")
        code("unknown_forged_context", "context_or_authority_mismatch")
        code("unknown_provider_override", "arguments_invalid")
        outcome("other_binding_after_unknown", "completed", "confirmed", "retained")
        require(effects(steps["other_binding_after_unknown"]) == 1, "uncertainty quarantine scoped to affected binding")
        require(run["final_state"]["quarantined_bindings"] == {"project-a|research-a|binding-1": True, "project-b|research-b|binding-1": True}, "both unknown bindings remain quarantined")
        require(run["final_state"]["provider"]["request_context_done"][facts(steps["provider_deadline_terminal"])["operation_ref"]] is True, "provider observed cancelled HTTP context after counted effect")
        traces = [v for group in report["client_http_traces"] for v in group]
        cancelled = [v for v in traces if v.get("client_key") == "cancel-unsent" and v.get("tool") == "operation.observe"]
        require(cancelled and all("context canceled" in v.get("transport_error", "") for v in cancelled), "cancelled request construction stopped at HTTP transport")
        require(not any(v.get("client_key") == "cancel-unsent" and v.get("tool") == "operation.observe" for v in audit), "cancelled client operation never reached fixture")
        summary = {"configured_http_retries": 0, "protected_provider_effects": 12, "unprotected_manual_replay_effects": 2, "accepted_operations": 16, "mcp_cancel_forwarded": True, "mcp_cancel_does_not_cancel_domain_worker": True, "gateway_timeout_observed": True, "unknown_bindings_quarantined": 2}
    for path in list(directory.glob("*.json")) + list(directory.glob("*.jsonl")) + list(directory.glob("*.log")):
        text = path.read_text()
        require("BEGIN RSA PRIVATE KEY" not in text and '"private_pem"' not in text and not re.search(r"eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+", text), "credential-free projection: " + path.name)
    return {"status": "passed_with_measured_limitations", "profile": report["profile"], "cases": len(steps), "counted_provider_effects": len(provider), "summary": summary, "limits": ["single running synthetic fixture; no restart/crash recovery guarantee", "synced intent and domain deduplication are fixture behavior, not gateway exactly-once delivery", "no native debugger or native-stop qualification", "no configured alternate target/failover or generic retry/cancellation guarantee", "phase durations include connection setup/teardown; no hard timing bound inferred", "full sink/limit/consolidation checks remain U0.3.5"]}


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
