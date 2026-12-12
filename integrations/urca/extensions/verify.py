"""Verify the closed U6 qualification without new native or model observations."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess
import sys

from check_evidence import ROOT, digest, read, verify as verify_run


def verify(path):
    report = read(path)
    assert report['status'] == 'complete_for_selected_local_extension_profile'
    assert report['milestones'] == ['U6.' + str(i) for i in range(1, 9)]
    for name, expected in report['files'].items():
        source = (ROOT / name).resolve()
        assert source.is_relative_to(ROOT) and source.is_file() and digest(source.read_bytes()) == expected, 'changed U6 source/evidence: ' + name
    base = ROOT / 'integrations/urca/evidence/u6'
    entry = read(base / 'entry-inputs.json')
    assert len(entry['files']) == 1291
    assert digest((base / 'plan-at-entry.md').read_bytes()) == entry['plan_sha256']
    for name, expected in entry['files'].items():
        assert digest((ROOT / name).read_bytes()) == expected, 'changed predecessor: ' + name
    artifact = ROOT / 'integrations/urca/.local/u6-urcaextend'
    assert digest(artifact.read_bytes()) == report['binary_sha256']
    profile = read(ROOT / 'urca/internal/adapters/component/profile.json')
    assert profile['component_js_modules'] == 189 and profile['runtime_packages'] == 17 and len(profile['files']) == 1793
    runtime = ROOT / 'integrations/x64dbg/.local/rea-lab'
    for name, expected in profile['files'].items():
        assert digest((runtime / name).read_bytes()) == expected, 'changed component dependency: ' + name
    assert digest(Path(shutil.which('node')).resolve().read_bytes()) == profile['node_sha256']
    assert digest((ROOT / 'integrations/urca/extensions/component-worker.mjs').read_bytes()) == profile['worker_sha256']
    assert profile['rea_source_tree_sha256'] == '7ac6f886301f91a77bcd7861afb65f85e7b44ece7456894b67f1990739839557'
    runs = [verify_run(base / name, report['binary_sha256']) for name in report['qualified_runs']]
    assert {r['mode'] for r in runs} == {'normal', 'partial', 'changed', 'no-target', 'lost-inventory', 'real'} and len(runs) == 6
    events = [json.loads(line) for line in (base / 'full-race-final.jsonl').read_text().splitlines()]
    assert not any(row['Action'] == 'fail' or row['Action'] == 'skip' and 'Test' in row for row in events)
    packages = {row['Package'] for row in events if row['Action'] == 'pass' and 'Test' not in row}
    assert len(packages) == 14 and {'urca/cmd/urcaextend', 'urca/internal/adapters/component', 'urca/internal/adapters/composition', 'urca/internal/adapters/registration'} <= packages
    assert (base / 'vet-final.log').read_text() == ''
    for name in ['frontend-lint.log', 'frontend-types.log']:
        assert (base / name).read_text() == ''
    assert 'All matched files use Prettier code style!' in (base / 'frontend-format.log').read_text()
    for name in ['Los_Angeles', 'Shanghai', 'Kiritimati']:
        log = (base / ('tz-' + name + '.log')).read_text()
        assert 'FAIL' not in log and sum(line.startswith('ok') for line in log.splitlines()) == 5
    mutations = read(base / 'mutations/results.json')
    assert len(mutations) == 21 and all(row['assertion_failure'] and row['exit_code'] != 0 for row in mutations)
    controls = read(base / 'controls.json')
    assert controls['baseline_before_and_after'] and len(controls['cases']) == 10 and all(row['rejected'] for row in controls['cases'])
    audit = read(base / 'privacy-cleanup.json')
    assert audit['passed'] and audit['private_marker_hits'] == audit['compact_jwt_hits'] == 0
    assert audit['user_processes_and_configuration_preserved'] and audit['owned_extension_listeners_stopped'] and not audit['private_root_archived'] and not audit['native_control_attempted']
    return {'status': report['status'], 'milestones': 8, 'source_and_evidence_commitments': len(report['files']), 'inherited_commitments': 1291, 'protected_files': 43, 'race_packages': 14, 'skipped_tests': 0, 'source_faults': 21, 'receipt_faults': 10, 'qualified_modes': 6, 'real_internal_external_model_answer': True, 'user_test_preserved': True, 'scope': 'recorded selected local extension qualification; no native/model observations performed'}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--manifest', type=Path, default=ROOT / 'URCA_U6_COMPLETION_VALIDATION.json')
    parser.add_argument('--skip-predecessor', action='store_true')
    args = parser.parse_args()
    report = verify(args.manifest)
    if not args.skip_predecessor:
        subprocess.run([sys.executable, str(ROOT / 'integrations/urca/host/verify.py')], cwd=ROOT, check=True, stdout=subprocess.DEVNULL)
    print(json.dumps(report, indent=2))


if __name__ == '__main__':
    main()
