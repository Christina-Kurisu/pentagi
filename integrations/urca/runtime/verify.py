import argparse
import hashlib
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def load(path):
    return json.loads(path.read_text())


def commitments(base, entries):
    for name, value in entries.items():
        path = base / name
        expected = value if isinstance(value, str) else value['sha256']
        assert digest(path) == expected, 'hash mismatch: ' + str(path)
        if isinstance(value, dict) and 'bytes' in value:
            assert path.stat().st_size == value['bytes'], 'size mismatch: ' + name


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--record', type=Path, default=ROOT / 'URCA_U2_COMPLETION_VALIDATION.json')
    args = parser.parse_args()
    record = load(args.record)
    assert record['status'] == 'complete_for_independent_mock_core'
    assert record['units_complete'] == ['U2.' + str(i) for i in range(1, 9)]
    commitments(ROOT, record['input_sha256'])
    commitments(ROOT, record['artifact_sha256'])
    u1 = load(ROOT / 'URCA_U1_COMPLETION_VALIDATION.json')
    assert u1['status'] == 'complete_for_frozen_contract_baseline'
    commitments(ROOT, u1['input_sha256'])
    commitments(ROOT, u1['artifact_sha256'])
    evidence = ROOT / 'integrations/urca/evidence/u2'
    assert digest(evidence / 'plan-at-entry.md') == u1['u2_plan_at_entry_sha256']
    contracts = ROOT / 'urca/contracts/v0'
    manifest = contracts / 'conformance/manifest.json'
    assert digest(manifest) == u1['contract_manifest_sha256']
    commitments(contracts, load(manifest)['artifacts'])
    profile = load(contracts / 'u2-profile-manifest.json')
    assert profile['profile_id'] == 'urca-u2-first-representation-v1'
    assert profile['predecessor_contract_manifest_sha256'] == digest(manifest)
    commitments(contracts, profile['artifacts'])
    commitments(ROOT, load(evidence / 'acceptance-source-inputs.json')['files'])

    race = record['acceptance']['race']
    rows = [json.loads(line) for line in (ROOT / race['file']).read_text().splitlines()]
    assert rows and not any(row['Action'] == 'fail' for row in rows)
    assert not any('DATA RACE' in row.get('Output', '') for row in rows)
    packages = {row['Package'] for row in rows if row['Action'] == 'pass' and 'Test' not in row}
    assert packages == {
        'urca/internal/adapters/mcp', 'urca/internal/adapters/providers',
        'urca/internal/adapters/sqlite', 'urca/internal/application',
        'urca/internal/domain', 'urca/internal/platform',
    }
    tests = {row['Package'] + '/' + row['Test'] for row in rows
             if row['Action'] == 'pass' and 'Test' in row and '/' not in row['Test']}
    assert len(tests) == race['primary_tests'] == 23
    mutations = ROOT / record['acceptance']['mutations']['file']
    cases = load(mutations)
    assert len(cases) == 34 and len({case['case'] for case in cases}) == 34
    assert cases[0]['case'] == 'baseline' and cases[0]['exit_code'] == 0
    for case in cases[1:]:
        assert case['exit_code'] != 0 and case['expected_assertion_failure'] is True
        output = (mutations.parent / (case['case'] + '.log')).read_text()
        assert '--- FAIL:' in output and 'build failed' not in output
    assert record['acceptance']['mutations']['detected'] == 33
    for name in record['acceptance']['timezones']:
        output = (ROOT / name).read_text()
        assert 'FAIL' not in output and re.search(r'ok\s+urca/internal/application\s+', output)
    assert record['acceptance']['vet']['exit_code'] == 0
    assert (ROOT / record['acceptance']['vet']['file']).read_text() == ''
    assert (evidence / 'module-verification.log').read_text().strip() == 'all modules verified'

    smoke = load(ROOT / record['acceptance']['daemon']['file'])
    assert smoke['status'] == 'passed_real_daemon_generic_mcp'
    assert smoke['protocol'] == '2025-11-25'
    assert smoke['tools'] == ['runtime_status_observe', 'runtime_modules_observe',
                              'evidence_read', 'operation_get', 'operation_cancel']
    assert smoke['durable_counts'] == {'operation': 2, 'intent': 2, 'evidence': 2}
    assert smoke['evidence_bytes'] == '258'
    assert smoke['evidence_sha256'] == '73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6'
    assert smoke['duplicate_operation_preserved'] is True
    assert smoke['lookup_and_cancellation_passed'] is True
    assert smoke['raw_credentials_exported'] is False
    assert smoke['owned_private_state_removed'] is True
    assert smoke['modules']['outcomes']['execution'] == 'completed'
    native = load(evidence / 'native-sqlite.json')
    assert native['version'] == '3.46.1' and native['number'] == 3046001
    assert load(evidence / 'native-source-review.json')['observed_native'] == native
    for license in load(evidence / 'dependency-licenses.json'):
        assert digest(ROOT / license['file']) == license['sha256']
    protected = load(ROOT / 'integrations/urca/evidence/u14/protected-inputs.json')['files']
    assert len(protected) == record['protected_application_files'] == 43
    commitments(ROOT, {item['path']: item['sha256'] for item in protected})
    available_binaries = []
    for name, identity in record['binary_identity'].items():
        path = ROOT / identity['file']
        if path.exists():
            assert digest(path) == identity['sha256'] and path.stat().st_size == identity['bytes']
            available_binaries.append(name)
    for path in (ROOT / 'urca').rglob('*.go'):
        source = path.read_text()
        assert '"pentagi/' not in source and '"rea/' not in source
        if 'internal/domain/' in str(path) or ('internal/application/' in str(path) and not path.name.endswith('_test.go')):
            assert 'github.com/' not in source and 'database/sql' not in source and 'golang.org/' not in source
    plan = (ROOT / 'URCA_U2_MILESTONES.md').read_text()
    assert plan.count('| Complete:') == 8
    print(json.dumps({'status': 'passed_saved_u2_acceptance', 'units': 8,
                      'race_packages': len(packages), 'primary_tests': len(tests),
                      'deliberate_faults_detected': 33, 'protected_files': len(protected),
                      'local_binaries_verified': available_binaries,
                      'scope': 'saved identities and evidence; no live observation replayed'}, indent=2))


if __name__ == '__main__':
    main()
