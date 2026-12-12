#!/usr/bin/env python3
import hashlib
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    manifest = json.loads((ROOT / "URCA_IMPLEMENTATION_DECISIONS_VALIDATION.json").read_text())
    assert manifest["milestone"] == "U0.4" and manifest["status"] == "complete_for_implementation_selection"
    assert manifest["next_unit"] == "U0.5 contract reconciliation and U1 milestone plan"
    doc = (ROOT / "URCA_IMPLEMENTATION_DECISIONS.md").read_text()
    ids = re.findall(r"^## (D\d{2}) —", doc, re.M)
    assert ids == [f"D{i:02}" for i in range(1, 13)], "decision headings"
    assert ids == [d["id"] for d in manifest["decisions"]], "decision inventory"
    for decision in manifest["decisions"]:
        assert decision["choice"] and decision["alternatives"] and decision["consequences"]
        assert decision["evidence"] and decision["runtime_gate_owners"] and decision["runtime_qualified"] is False
        for name in decision["evidence"]:
            assert name in manifest["input_sha256"], (decision["id"], name)
    for name, value in manifest["input_sha256"].items():
        assert sha(ROOT / name) == value, name
    for name, value in manifest["artifact_sha256"].items():
        path = ROOT / name
        assert sha(path) == value["sha256"] and path.stat().st_size == value["bytes"], name
    protected = json.loads((ROOT / "integrations/urca/evidence/u04/protected-inputs.json").read_text())
    for entry in protected["files"]:
        assert sha(ROOT / entry["path"]) == entry["sha256"], "protected application change: " + entry["path"]
    selected = manifest["selected_profile"]
    assert selected["module_path"] == "urca/" and selected["implementation"] == "Go 1.26.5"
    assert selected["sdk"] == "github.com/modelcontextprotocol/go-sdk v1.9.0"
    assert selected["protocol"] == "2025-11-25" and selected["canonical_target_count"] == 1
    assert selected["gateway_automatic_retries"] == 0 and selected["fallback_list_cache"] is False
    assert selected["telemetry_body_exports"] is False and selected["gateway_admin_listeners"] is False
    assert selected["origin_token_passthrough"] and selected["domain_current_grant_checks"] and selected["management_socket"] == "private Unix socket"
    assert selected["store"] == "SQLite; local volume; single writer; immutable BLOB representations"
    assert manifest["production_files_changed"] is False and manifest["runtime_work_performed"] is False
    sink = json.loads((ROOT / "URCA_GATEWAY_SINKS_VALIDATION.json").read_text())
    for gap in sink["handoff_gaps"]:
        rows = [r for r in manifest["gateway_gap_disposition"] if r["finding"] == gap["finding"]]
        assert len(rows) == 1 and rows[0]["decision_ids"] and rows[0]["runtime_gate_owners"], gap["finding"]
        assert all(d in ids for d in rows[0]["decision_ids"])
    for name in manifest["documents_checked"]:
        path = ROOT / name
        text = path.read_text()
        for target in re.findall(r"\]\(([^)]+)\)", text):
            if "://" in target or target.startswith("#"):
                continue
            target = target.split("#", 1)[0]
            assert not target or (path.parent / target).exists(), (name, target)
        if name != "PROJECT_GUIDE.md":
            assert all(line == line.rstrip() for line in text.splitlines()), "trailing whitespace: " + name
    print(json.dumps({"status": "passed_for_decision_record", "decisions": len(ids), "gateway_gaps_dispositioned": len(manifest["gateway_gap_disposition"]), "protected_modified_files_unchanged": len(protected["files"]), "input_identities_verified": len(manifest["input_sha256"]), "runtime_qualification": "not performed by U0.4", "U0": "in_progress", "next": manifest["next_unit"]}, indent=2))


if __name__ == "__main__":
    main()
