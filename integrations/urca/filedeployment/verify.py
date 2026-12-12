"""Verify saved R4 package, lifecycle, retention and preserved predecessor evidence."""
import hashlib
import importlib.util
import json
from pathlib import Path

from package import verify as verify_package

ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'integrations/urca/evidence/r4'


def read(path):
    return json.loads(path.read_text())


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def predecessor_checks():
    r4 = read(BASE / 'entry-inputs.json')
    r3base = ROOT / 'integrations/urca/evidence/r3'
    r3 = read(r3base / 'entry-inputs.json')
    for name, expected in r4['files'].items():
        assert sha(BASE / 'predecessor-sources' / name) == expected
    for name, expected in r4['predecessor_manifest'].items():
        assert sha(ROOT / name) == expected
    count = 0
    def check(manifest, historical=False, oldest=False):
        nonlocal count
        for name, expected in manifest.items():
            if oldest and name in ['URCA_CURRENT.md', 'URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md']:
                path = ROOT / 'integrations/urca/evidence/r2/predecessor-documents' / name
            elif historical and name in r3['files']:
                path = r3base / 'predecessor-sources' / name
            elif name in r4['files']:
                path = BASE / 'predecessor-sources' / name
            else:
                path = ROOT / name
            assert sha(path) == expected, 'changed predecessor source/evidence: ' + name
            count += 1
    check(read(ROOT / 'URCA_R3_COMPLETION_VALIDATION.json')['files'])
    check(read(ROOT / 'URCA_R2_COMPLETION_VALIDATION.json')['files'], True)
    check(read(ROOT / 'URCA_R1_COMPLETION_VALIDATION.json')['files'], True, True)
    check(read(ROOT / 'URCA_U7_COMPLETION_VALIDATION.json')['files'], True)
    check(read(ROOT / 'integrations/urca/evidence/u7/entry-inputs.json')['files'], True)
    return count


def check_lifecycle(directory):
    receipt = read(directory / 'lifecycle.json')
    assert receipt['passed'] and receipt['actual_vm_file_analysis']
    assert receipt['actual_provider_analysis_calls'] == 2 and receipt['history_only_provider_calls'] == 0
    assert receipt['vm_power_state_changed'] is False
    def operation(label):
        return read(directory / 'lifecycle' / (label + '.json'))['operation']
    offline, duplicate = operation('offline'), operation('offline-duplicate')
    assert offline['outcomes']['execution'] == 'not_started' and offline['error'] == 'provider_unavailable'
    assert duplicate['operation_ref'] == offline['operation_ref']
    success = operation('resumed-new-intent')
    assert success['outcomes']['semantic'] == 'succeeded' and success['outcomes']['retention'] == 'saved'
    assert success['cleanup'] == 'confirmed' and 'return a1 ^ 0x51A1u;' in success['result']['pseudocode']
    replaced = operation('replacement')
    assert replaced['outcomes']['execution'] == 'not_started' and replaced['error'] == 'provider_instance_changed'
    lost = operation('lost-response')
    assert lost['outcomes']['execution'] == 'unknown', 'lost execution must remain unknown'
    assert lost['quarantined'] is True and lost['cleanup'] == 'confirmed'
    for label in ['lost-duplicate', 'after-restart', 'history-unknown']:
        current = operation(label)
        assert current['operation_ref'] == lost['operation_ref'] and current['outcomes']['execution'] == 'unknown' and current['quarantined'] is True, 'retained uncertainty changed'
    assert operation('quarantine')['error']['code'] == 'resource_quarantined'
    assert operation('history-submit')['error']['code'] == 'history_only', 'history mode accepted submission'
    assert operation('history-known')['evidence_ref'] == success['evidence_ref']
    offline_history = read(directory / 'offline-history.json')
    assert offline_history['passed'] and offline_history['selected_provider_endpoint_unreachable'] and offline_history['retained_fact_read'] and not offline_history['analysis_submitted']
    return lost['operation_ref']


def verify():
    manifest = read(ROOT / 'URCA_R4_COMPLETION_VALIDATION.json')
    assert manifest['status'] == 'complete_for_selected_provider_only_deployment'
    assert manifest['milestones'] == ['R4.1', 'R4.2', 'R4.3', 'R4.4', 'R4.5']
    for name, expected in manifest['files'].items():
        path = (ROOT / name).resolve()
        assert path.is_relative_to(ROOT) and sha(path) == expected, 'changed R4 input: ' + name
    predecessors = predecessor_checks()
    released = read(BASE / 'release.json')
    package = verify_package(ROOT / released['release_directory'], released['release_id'])
    assert sha(ROOT / released['archive']) == released['archive_sha256'] and released['deterministic_archive'] and released['extracted_release_verified']
    assert package == read(BASE / 'selected-package.json') and package['history_only_supported'] and not package['provider_runtime_included']
    repeated = read(BASE / 'package-repeatability.json')
    assert repeated['passed'] and repeated['identical_manifest_and_payload'] and package['release_id'] == repeated['release_id']
    for name in ['deploy.py', 'package.py']:
        assert package['files']['tools/' + name]['sha256'] == sha(Path(__file__).parent / name)
    spec = importlib.util.spec_from_file_location('r3_saved', ROOT / 'integrations/urca/fileassistant/verify.py')
    prior = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(prior)
    browser = prior.check_browser(BASE / 'browser')
    canonical = prior.check_canonical(BASE / 'canonical', read(BASE / 'selected-provider.json'))
    assert browser['operation_ref'] == canonical['operation_ref'] and browser['evidence_ref'] == canonical['evidence_ref']
    check_lifecycle(BASE)
    repeat = read(BASE / 'restart-upgrade-rollback.json')
    assert repeat['passed'] and len(repeat['cases']) == 4 and len(repeat['retained_state']['operations']) == 1
    assert [row['case'] for row in repeat['cases']] == ['restart', 'upgrade', 'rollback', 'selected-final']
    assert repeat['cases'][-1]['release_id'] == package['release_id']
    assert all(row['retained_operation_evidence_and_conversations_unchanged'] and not row['new_analysis_submitted'] for row in repeat['cases'])
    crash = read(BASE / 'supervisor-crash.json')
    assert crash['passed'] and crash['release_id'] == package['release_id'] and crash['stale_readiness_refused'] and crash['restart_with_orphans_refused'] and crash['recorded_orphans_stopped'] and crash['state_unchanged'] and not crash['new_analysis_submitted']
    fresh = read(BASE / 'fresh-readiness.json')
    assert fresh['passed'] and fresh['authenticated_host_ready'] and fresh['empty_fresh_host_history'] and not fresh['new_analysis_submitted']
    audit = read(BASE / 'audit.json')
    assert audit['passed'] and audit['credential_marker_hits'] == 0 and audit['compact_jwt_hits_in_selected_captures_and_logs'] == 0 and audit['fixture_body_hits_in_operational_logs'] == 0
    assert not audit['private_state_archived'] and audit['owned_services_stopped'] and not audit['vm_or_debugger_stop_requested']
    faults = read(BASE / 'source-mutations.json')
    assert faults['passed'] and len(faults['faults']) == 14 and all(row['assertion_failure'] for row in faults['faults'])
    checker_faults = read(BASE / 'check-mutations.json')
    assert checker_faults['passed'] and len(checker_faults['faults']) == 2 and all(row['assertion_failure'] for row in checker_faults['faults'])
    receipt_tests = (BASE / 'receipt-tests.log').read_text()
    assert 'Ran 2 tests' in receipt_tests and receipt_tests.rstrip().endswith('OK')
    tests = (BASE / 'domain-race.log').read_text()
    assert 'FAIL' not in tests and 'ok  \turca/internal/fileanalysis' in tests and 'ok  \turca/internal/adapters/rea' in tests
    assert 'Ran 5 tests' in (BASE / 'deployment-tests.log').read_text() and (BASE / 'deployment-tests.log').read_text().rstrip().endswith('OK')
    assert (BASE / 'domain-vet.log').read_text() == '' and manifest['encrypted_remote_transport_qualified'] is False
    return {'status': manifest['status'], 'milestones': 5, 'package_files': len(package['files']), 'actual_packaged_browser_model_vm_analysis': True, 'restart_upgrade_rollback_cases': 4, 'supervisor_crash_recovery': True, 'history_with_provider_offline': True, 'uncertain_execution_replayed': False, 'source_faults_detected': 14, 'preserved_predecessor_commitments': predecessors, 'private_state_archived': False, 'owned_services_stopped': True, 'encrypted_remote_transport_qualified': False, 'scope': 'saved package/captures and preserved predecessor identities; no live deployment or VM attestation'}


if __name__ == '__main__':
    print(json.dumps(verify(), indent=2))
