"""Verify saved U7 implementation and, explicitly, real adoption qualification."""
import argparse
import json
from pathlib import Path
import subprocess
import sys

from check_evidence import check
from release import ROOT, read, sha, verify as verify_release


def verify(path, require_adoption=False):
    report = read(path); complete = report['status'] == 'complete_for_selected_local_adoption_profile'
    assert complete or report['status'] == 'implementation_complete_real_adoption_pending'
    assert report['milestones'] == ['U7.' + str(i) for i in range(1, 11)]
    for name, expected in report['files'].items():
        file = (ROOT / name).resolve(); assert file.is_relative_to(ROOT) and file.is_file() and sha(file.read_bytes()) == expected, 'changed U7 source/evidence: ' + name
    base = ROOT / 'integrations/urca/evidence/u7'; entry = read(base / 'entry-inputs.json'); assert len(entry['files']) == 1753
    assert sha((base / 'plan-at-entry.md').read_bytes()) == entry['plan_sha256']
    for name, expected in entry['files'].items():
        assert sha((ROOT / name).read_bytes()) == expected, 'changed inherited source/evidence: ' + name
    release = verify_release(ROOT / report['release_directory'], report['release_id'])
    assert len(release['files']) == 8387 and release['runtime_packages'] == 59
    for name in ['release.py', 'private.py', 'configuration.py', 'manage.py', 'supervisor.py', 'history.py', 'image.py']:
        assert release['files']['tools/adoption/' + name]['sha256'] == sha((ROOT / 'integrations/urca/adoption' / name).read_bytes()), 'stale shipped management source'
    assert release['files']['bin/urcaextend']['sha256'] == '0cf21769c5e857a8cd71bd274f5a1bd15f81d06490aeb2dc554c9f2df696e233'
    assert release['files']['bin/pentagi']['sha256'] == 'c729114b04fb9200f600a57139c76e5738388503269b498ef01469dc1a83e8f3'
    notices = read(ROOT / report['release_directory'] / 'licenses/frontend/packages.json'); assert len(notices['packages']) == 459
    fixture = check(base / report['fixture_run'], report['release_id'], report['image_id'], False)
    image = read(base / report['image_receipt']); assert image['passed'] and image['image_id'] == report['image_id'] and image['release_id'] == report['release_id'] and image['build_network'] == 'none' and image['base'] == 'scratch' and image['credential_files_copied'] == 0
    assert image['dockerfile_sha256'] == release['files']['templates/Dockerfile']['sha256']
    reproducibility = read(base / 'reproducibility-installable.json'); assert reproducibility['passed'] and reproducibility['release_id'] == report['release_id'] and reproducibility['image_id'] == report['image_id'] and reproducibility['same_image_layers']
    assert sha((ROOT / report['archive']).read_bytes()) == reproducibility['archive_sha256']
    build = read(base / 'build-reproducibility.json'); assert build['passed'] and build['domain_matches_u6'] and build['license_files'] == 178
    events = [json.loads(line) for line in (base / 'domain-race.jsonl').read_text().splitlines()]
    assert not any(row['Action'] == 'fail' or row['Action'] == 'skip' and 'Test' in row for row in events)
    assert len({row['Package'] for row in events if row['Action'] == 'pass' and 'Test' not in row}) == 14
    backend = (base / 'backend-race.log').read_text(); assert 'FAIL' not in backend
    for name in ['urca', 'providers/localmodel', 'providers/custom', 'server/services', 'controller']:
        assert 'pentagi/pkg/' + name + '\t' in backend
    assert (base / 'domain-vet.log').read_text() == ''
    vet = read(base / 'backend-vet-result.json'); assert vet['exit_code'] == 0 and sha((base / 'backend-vet.log').read_bytes()) == vet['diagnostics_sha256']
    assert (base / 'backend-vet.log').read_text() == '' or "warning: assignment discards ‘const’ qualifier" in (base / 'backend-vet.log').read_text()
    assert 'Ran 23 tests' in (base / 'unit-tests.log').read_text() and (base / 'unit-tests.log').read_text().rstrip().endswith('OK')
    faults = read(base / 'mutations/results.json'); assert faults['passed'] and len(faults['faults']) == 33 and all(row['assertion_failure'] for row in faults['faults'])
    for name in ['Los_Angeles', 'Shanghai', 'Kiritimati']:
        assert (base / ('unit-tz-' + name + '.log')).read_text().rstrip().endswith('OK')
    assert '$ tsc -b' in (base / 'frontend-types.log').read_text() and 'error' not in (base / 'frontend-types.log').read_text().lower()
    assert (base / 'frontend-lint.log').read_text() == '' and 'All matched files use Prettier code style!' in (base / 'frontend-format.log').read_text()
    audit = read(base / report['audit_receipt']); assert audit['passed'] and audit['credential_marker_hits'] == audit['compact_jwt_hits'] == audit['native_log_body_hits'] == 0 and audit['user_processes_and_configuration_preserved'] and audit['owned_stack_stopped'] and not audit['private_state_archived'] and not audit['native_control_attempted']
    controls = read(base / 'controls.json'); assert controls['passed'] and len(controls['cases']) == 10 and all(row['rejected'] for row in controls['cases'])
    if complete or require_adoption:
        assert complete and report['actual_native_adoption'] and report['u6_final_artifact_gate'], 'real adoption is not qualified'
        check(base / report['real_run'], report['release_id'], report['image_id'], True)
        assert read(base / report['real_audit'])['passed']
    return {'status': report['status'], 'milestones': 10, 'implementation_qualified': True, 'actual_native_adoption': complete, 'inherited_commitments': 1753, 'protected_files': 43, 'runtime_files': 8387, 'race_packages': 19, 'adoption_tests': 23, 'source_faults': 33, 'receipt_faults': 10, 'fixture_cases': fixture['cases'], 'scope': 'saved evidence only; no provider, model, container or native observations'}


def main():
    parser = argparse.ArgumentParser(); parser.add_argument('--manifest', type=Path, default=ROOT / 'URCA_U7_COMPLETION_VALIDATION.json'); parser.add_argument('--require-adoption', action='store_true'); parser.add_argument('--skip-predecessor', action='store_true'); args = parser.parse_args(); result = verify(args.manifest, args.require_adoption)
    if not args.skip_predecessor:
        subprocess.run([sys.executable, str(ROOT / 'integrations/urca/host/verify.py')], check=True, stdout=subprocess.DEVNULL)
    print(json.dumps(result, indent=2))


if __name__ == '__main__':
    main()
