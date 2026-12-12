import argparse
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def limits():
    resource.setrlimit(resource.RLIMIT_AS, (536870912, 536870912))
    resource.setrlimit(resource.RLIMIT_CPU, (20, 20))


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--output", type=Path, required=True)
    out = p.parse_args().output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    cases = [
        ("baseline", None, None),
        ("current_access", 'require(request["project_ref"] == access["project_ref"] and access["can_read_record" if mode == "historical" else "can_observe"] is True, "access_denied")', 'require(True, "access_denied")'),
        ("context_revision", 'require(session["context_revision"] == request["context_revision"], "stale_context")', 'require(True, "stale_context")'),
        ("binding_revision", 'require(binding["binding_revision"] == request["binding_revision"], "stale_binding")', 'require(True, "stale_binding")'),
        ("descriptor_dependencies", 'require(session["target_revision_snapshot"] == target["target_revision"] and session["execution_revision_snapshot"] == execution["execution_revision"], "context_dependencies_changed")', 'require(True, "context_dependencies_changed")'),
        ("binding_scope", 'require(binding[field] == request[field], "context_not_accessible")', 'require(True, "context_not_accessible")'),
        ("historical_live_lookup", 'record = registry.get("retained_records", scene["record_ref"], missing_code="record_not_accessible")', 'record = registry.get("retained_records", scene["record_ref"], missing_code="record_not_accessible")\n    registry.get("sessions", record["captured_context"]["research_session_ref"], "ResearchSessionRecord")'),
        ("historical_scope", 'require(record.get("record_ref") == scene["record_ref"] and record.get("project_ref") == request["project_ref"], "record_not_accessible")', 'require(True, "record_not_accessible")'),
        ("historical_assertion", 'require(request["asserted_context"] == record["captured_context"], "historical_assertion_mismatch")', 'require(True, "historical_assertion_mismatch")'),
        ("native_attestation", 'require(basis.get("context") == context and basis.get("resource_ref") == resource and basis.get("identity") == identity, "native_attestation_invalid")', 'require(True, "native_attestation_invalid")'),
        ("native_currentness", 'require(scene["native_assessment_current"] is True, "native_identity_not_current")', 'require(True, "native_identity_not_current")'),
        ("unverified_permission", 'require(scene["access"]["allow_unverified_native"] is True, "native_identity_unverified" if identity["verification"] != "verified" else "native_identity_not_current")', 'require(True, "native_identity_unverified")'),
        ("resource_quarantine", 'require(r["reconciliation_state"] == "clear", "resource_reconciliation_required")', 'require(True, "resource_reconciliation_required")'),
        ("resource_busy", 'require(r["active_operation_ref"] is None, "resource_busy")', 'require(True, "resource_busy")'),
        ("unknown_partition", 'require(resource["coordination_domain_ref"] == fallback, "unverified_partition")', 'require(True, "unverified_partition")'),
        ("partition_basis", 'require(basis.get("current") is True and basis.get("installation_ref") == scene["installation_ref"] and basis.get("resource_ref") == resource["resource_ref"] and basis.get("coordination_domain_ref") == resource["coordination_domain_ref"] and basis.get("disjoint_from_unverified_domain_ref") == fallback, "resource_partition_unverified")', 'require(True, "resource_partition_unverified")'),
        ("correspondence_currentness", 'require(basis.get("current") is True, "resource_correspondence_stale")', 'require(True, "resource_correspondence_stale")'),
        ("native_exclusivity", 'require(not scene["policy"]["require_native_exclusive"], "native_exclusivity_unsupported")', 'require(True, "native_exclusivity_unsupported")'),
        ("known_artifact_mismatch", 'require(artifact["artifact_sha256"] == identity["artifact_sha256"], "native_identity_mismatch")', 'require(True, "native_identity_mismatch")'),
        ("registry_shape", 'if definition and not VALIDATORS[definition].is_valid(value):', 'if False and definition and not VALIDATORS[definition].is_valid(value):'),
        ("ownership_mutation", 'return "context_eligible"', 'resource["owner_kind"] = "domain"\n    return "context_eligible"'),
        ("live_unknown_control", "schema", "live_unknown_control"),
        ("historical_required_project", "schema", "historical_required_project"),
        ("verified_nullable_generation", "schema", "verified_nullable_generation"),
        ("native_coordination_claim", "schema", "native_coordination_claim"),
        ("library_root", "schema", "library_root"),
        ("revision_vocabulary", "schema", "revision_vocabulary"),
    ]
    results = []
    for name, old, new in cases:
        with tempfile.TemporaryDirectory(prefix="urca-u12-mutant-") as tmp:
            root = Path(tmp)
            source = root / "integrations/urca/context"
            source.mkdir(parents=True)
            for f in ("contracts.py", "reference.py", "cases.py", "contracts_test.py", "reference_test.py"):
                shutil.copyfile(HERE / f, source / f)
            wire = root / "integrations/urca/vocabulary"
            wire.mkdir()
            shutil.copyfile(ROOT / "integrations/urca/vocabulary/wire.py", wire / "wire.py")
            contract = root / "urca/contracts/v0"
            shutil.copytree(ROOT / "urca/contracts/v0", contract)
            if old == "schema":
                path = contract / "context.schema.json"
                s = json.loads(path.read_text())
                defs = s["$defs"]
                if new == "live_unknown_control": defs["LiveContext"]["additionalProperties"] = True
                elif new == "historical_required_project": defs["HistoricalAccessContext"]["required"] = []
                elif new == "verified_nullable_generation": defs["VerifiedNativeIdentity"]["properties"]["process_generation"] = {"anyOf":[{"$ref":"urn:urca:contracts:0.1.0:common:1#/$defs/DomainRef"},{"type":"null"}]}
                elif new == "native_coordination_claim": defs["ResourceRecord"]["properties"]["coordination_scope"] = {"enum":["domain_requests_only","native_exclusive"]}
                elif new == "library_root": s["not"] = False
                elif new == "revision_vocabulary": defs["LiveContext"]["properties"]["context_revision"] = {"$ref":"urn:urca:contracts:0.1.0:common:1#/$defs/DomainRef"}
                path.write_text(json.dumps(s))
            elif old:
                path = source / "reference.py"
                text = path.read_text()
                assert text.count(old) == 1, name
                path.write_text(text.replace(old, new))
            env = os.environ.copy()
            env["URCA_U12_CONTRACT_DIR"] = str(contract)
            child = subprocess.Popen([sys.executable,"-m","unittest","discover","-s",str(source),"-p","*_test.py"], cwd=root, env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
            try:
                output, _ = child.communicate(timeout=30)
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL)
                child.communicate()
                raise AssertionError("owned mutant timed out: " + name)
            (out / (name + ".log")).write_text(output)
            detected = child.returncode == 0 if old is None else child.returncode != 0 and "FAIL:" in output
            assert detected, name + "\n" + output[-2000:]
            results.append({"case":name,"exit_code":child.returncode,"baseline_passed" if old is None else "expected_failure_observed":True})
            (out / "results.json").write_text(json.dumps(results,indent=2)+"\n")
            print(name,"passed",flush=True)


if __name__ == "__main__":
    main()
