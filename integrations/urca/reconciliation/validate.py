#!/usr/bin/env python3
import hashlib
import importlib.util
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]


def load(name):
    return json.loads((ROOT / name).read_text())


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def validate_model(model):
    assert model["status"] == "reconciled_initial_draft_not_schema_frozen"
    assert model["wire_schemas_frozen"] is False and model["runtime_qualified"] is False, "premature conformance claim"
    decision = load("URCA_IMPLEMENTATION_DECISIONS_VALIDATION.json")
    assert model["implementation_selection"] == decision["selected_profile"], "implementation decision drift"
    caps = model["capabilities"]
    assert [c["id"] for c in caps] == ["urca.runtime.status", "urca.runtime.modules", "urca.evidence.read", "urca.operation.get", "urca.operation.cancel"]
    assert [c["alias"] for c in caps] == ["runtime_status_observe", "runtime_modules_observe", "evidence_read", "operation_get", "operation_cancel"]
    for i, c in enumerate(caps):
        assert c["creates_research_intent"] == c["provider_observation_dispatch_allowed"] == c["key_required"] == (i < 2), "read/control allocates research work"
    assert caps[3]["rights"] == "read_operation_state" and caps[4]["rights"] == "request_operation_cancellation", "control authority drift"
    assert model["budget_targets"]["durable_research_intent_records_per_initial_store"] == 64
    assert model["budget_targets"]["pure_reads_control_allocate_research_intent"] is False
    units = model["u1_milestones"]
    ids = [u["id"] for u in units]
    assert ids == [f"U1.{i}" for i in range(1, 12)], "U1 inventory"
    seen = set()
    for u in units:
        assert u["status"] == "planned" and u["runtime_qualification"] is False, "premature U1 completion"
        assert set(u["depends_on"]) <= seen, "cyclic/missing prerequisite " + u["id"]
        assert all(u[k] for k in ("objective", "affected_source_contracts", "deliverables", "reuse", "validation", "failure_and_exit")), "incomplete unit " + u["id"]
        seen.add(u["id"])
    assert units[0]["depends_on"] == [] and units[-1]["depends_on"] == ["U1.10"]
    assert "URCA_U2_MILESTONES.md" in units[-1]["deliverables"], "missing later-stage breakdown gate"
    valid = set(ids)
    def owners(value):
        assert value and set(value) <= valid, "missing/invalid U1 owner"
    expected = [f"I{i:02}" for i in range(1, 27)] + [f"PA{i:02}" for i in range(1, 15)] + [f"Q{i:02}" for i in range(1, 11)]
    assert [r["id"] for r in model["obligations"]] == expected, "incomplete/duplicate I/PA/Q inventory"
    labels = dict(re.findall(r"\| (I\d{2}) \| ([^|]+) \|", (ROOT / "URCA_v0.4_Architecture_and_Workflows.md").read_text()))
    for r in model["obligations"]:
        owners(r["u1"])
        assert r["runtime_owners"] and set(r["runtime_owners"]) <= {f"U{i}" for i in range(2, 9)}, "missing runtime owner"
        assert r["acceptance"] and r["status"] == "contract_obligation_assigned_runtime_pending", "missing acceptance/scope"
        if r["id"].startswith("I"):
            assert r["label"] == labels[r["id"]].strip(), "architectural label drift"
    original = load("URCA_INITIAL_CONTRACT_EXAMPLES.json")
    assert [r["id"] for r in model["legacy_cases"]] == [f"C{i:02}" for i in range(1, 25)], "legacy case coverage"
    for r, old in zip(model["legacy_cases"], original["cases"], strict=True):
        owners(r["u1"])
        assert r["corpus_owner"] == "U1.10" and r["runtime_qualified_by_contract_examples"] is False
        assert (r["source_scenario"], r["expected"], r["counting_scope"]) == (old["scenario"], old["expected"], old["counting_scope"]), "legacy case meaning drift"
    assert [r["id"] for r in model["additional_cases"]] == [f"X{i:02}" for i in range(1, 13)], "reconciliation case coverage"
    for r in model["additional_cases"]:
        owners(r["u1"])
        assert r["expected"] and r["runtime_owners"] and r["runtime_qualified"] is False
    assert [r["id"] for r in model["reconciliation"]] == [f"R{i:02}" for i in range(1, 13)]
    for r in model["reconciliation"]:
        owners(r["u1"])
        assert r["historical"] and r["selected"] and r["decisions"] and set(r["decisions"]) <= {f"D{i:02}" for i in range(1, 13)}
    gaps = model["gap_dispositions"]
    assert [g["id"] for g in gaps] == [f"G{i:02}" for i in range(1, 11)]
    for g in gaps:
        owners(g["u1"])
        assert g["status"] in {"blocks_dependent_qualification", "explicitly_unsupported_until_qualified", "explicitly_deferred"}, "unsupported gap resolution claim"
        assert g["runtime_owners"] and g["blocks"] and g["resolution"], "unowned dependent blocker"
    assert "U1 completion" in gaps[-1]["blocks"] and "U2 runtime implementation entry" in gaps[-1]["blocks"], "missing contract/runtime entry gate"
    coverage = model["gateway_handoff_coverage"]
    prior = decision["gateway_gap_disposition"]
    assert [c["source_finding"] for c in coverage] == [g["finding"] for g in prior], "lost gateway handoff finding"
    for c, old in zip(coverage, prior, strict=True):
        owners(c["u1"])
        assert c["prior_decisions"] == old["decision_ids"] and c["runtime_owners"] and c["runtime_closed_by_assignment"] is False
        assert c["reconciliation_ids"] and set(c["reconciliation_ids"]) <= {r["id"] for r in model["reconciliation"]}
        assert c["gap_ids"] and set(c["gap_ids"]) <= {g["id"] for g in gaps}
    assert model["unsupported_features"] and all(f["owners"] and f["policy"] for f in model["unsupported_features"])
    evidence = original["evidence_fixture"]
    assert len(evidence["record_text"].encode()) == 258
    assert hashlib.sha256(evidence["record_text"].encode()).hexdigest() == "73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6"
    candidate = model["candidate_examples"]["historical_evidence_without_live_binding"]
    assert candidate["context"] == {"project_ref": "project-demo"} and candidate["new_research_intent"] is False
    assert candidate["arguments"]["expected_sha256"] == evidence["content_sha256"] and candidate["native_readiness_required"] is False


def main():
    manifest = load("URCA_U0_COMPLETION_VALIDATION.json")
    assert manifest["milestone"] == "U0.5" and manifest["major_stage"] == "U0"
    assert manifest["stage_status"] == "complete_for_planning_selection_and_isolated_feasibility"
    assert manifest["next_unit"] == "U1.1 version identity and exact JSON vocabulary"
    model = load("URCA_CONTRACT_BASELINE.json")
    validate_model(model)
    negatives = load("integrations/urca/evidence/u05/negative-controls.json")
    assert negatives["baseline_passed"] and len(negatives["negative_controls"]) == 13
    assert all(r["expected_failure_observed"] for r in negatives["negative_controls"]), "checker negative controls"
    for name, digest in manifest["input_sha256"].items():
        assert sha(ROOT / name) == digest, "input drift: " + name
    for name, info in manifest["artifact_sha256"].items():
        assert sha(ROOT / name) == info["sha256"] and (ROOT / name).stat().st_size == info["bytes"], "artifact drift: " + name
    protected = load("integrations/urca/evidence/u05/protected-inputs.json")
    for info in protected["files"]:
        assert sha(ROOT / info["path"]) == info["sha256"], "protected application change: " + info["path"]
    assert [m["id"] for m in manifest["milestone_exit_evidence"]] == ["U0.1", "U0.2", "U0.3.1", "U0.3.2", "U0.3.3", "U0.3.4", "U0.3.5", "U0.4", "U0.5"]
    for m in manifest["milestone_exit_evidence"]:
        assert m["exit_scope"] and m["evidence"] and m["complete_at_declared_scope"] is True
        for name in m["evidence"]:
            assert (ROOT / name).is_file(), "missing milestone evidence: " + name
    spec = importlib.util.spec_from_file_location("u05_renderer", ROOT / "integrations/urca/reconciliation/render.py")
    renderer = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(renderer)
    initial = load("integrations/urca/evidence/u05/initial-documents.json")["documents"]
    for name, text in renderer.render(model).items():
        assert initial[name] == text, "initial plan/traceability drift: " + name
        assert (ROOT / name).is_file(), "missing active execution document: " + name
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
    print(json.dumps({"status": "passed_for_U0_closure_and_U1_entry", "U0": "complete_for_planning_selection_and_isolated_feasibility", "U1_entry_snapshot": "eleven planned units; current progress belongs to the active U1 plan", "obligations_assigned": 50, "legacy_cases": 24, "additional_cases": 12, "gaps_dispositioned": 10, "protected_modified_files_unchanged": len(protected["files"]), "runtime_implementation_or_qualification_performed_by_U0.5": False, "next_at_U0_exit": manifest["next_unit"]}, indent=2))


if __name__ == "__main__":
    main()
