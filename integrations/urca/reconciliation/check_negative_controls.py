#!/usr/bin/env python3
import copy
import importlib.util
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("u05_validator", HERE / "validate.py")
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)


def main():
    baseline = checker.load("URCA_CONTRACT_BASELINE.json")
    checker.validate_model(baseline)
    results = []
    def remove_invariant(m): m["obligations"][:] = [r for r in m["obligations"] if r["id"] != "I26"]
    def remove_owner(m): next(r for r in m["obligations"] if r["id"] == "PA07")["u1"] = []
    def remove_acceptance(m): next(r for r in m["obligations"] if r["id"] == "Q08")["acceptance"] = ""
    def read_allocates(m): m["capabilities"][2]["creates_research_intent"] = True
    def cycle(m): m["u1_milestones"][0]["depends_on"] = ["U1.11"]
    def premature_completion(m): m["u1_milestones"][0]["status"] = "complete"
    def omit_case(m): m["legacy_cases"].pop()
    def change_meaning(m): m["legacy_cases"][15]["expected"] = "read may observe again"
    def omit_new_case(m): m["additional_cases"].pop()
    def waive_gap(m): m["gap_dispositions"][1]["status"] = "resolved_without_test"
    def drift_selection(m): m["implementation_selection"]["sdk"] = "unqualified-latest"
    def freeze_without_evidence(m): m["wire_schemas_frozen"] = True
    def missing_handoff(m): m["gateway_handoff_coverage"].pop()
    for name, mutate in [("missing_invariant", remove_invariant), ("missing_audit_owner", remove_owner), ("missing_gate_acceptance", remove_acceptance), ("pure_read_allocates_intent", read_allocates), ("milestone_cycle", cycle), ("premature_U1_completion", premature_completion), ("missing_legacy_case", omit_case), ("changed_legacy_meaning", change_meaning), ("missing_new_case", omit_new_case), ("waived_ingress_gap", waive_gap), ("selection_drift", drift_selection), ("premature_schema_freeze", freeze_without_evidence), ("missing_gateway_handoff", missing_handoff)]:
        altered = copy.deepcopy(baseline)
        mutate(altered)
        try:
            checker.validate_model(altered)
        except AssertionError as e:
            results.append({"case": name, "expected_failure_observed": True, "reason": str(e)})
        else:
            raise AssertionError("negative control survived: " + name)
    print(json.dumps({"baseline_passed": True, "negative_controls": results, "production_or_frozen_source_mutated": False}, indent=2))


if __name__ == "__main__":
    main()
