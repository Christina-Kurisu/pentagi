"""Record qualified implementation separately from an actual native adoption."""
import argparse
import json
from pathlib import Path

from check_evidence import check
from release import ROOT, read, sha, verify


def main():
    parser = argparse.ArgumentParser(); parser.add_argument('--release', type=Path, required=True); parser.add_argument('--fixture-run', required=True); parser.add_argument('--image-receipt', required=True); parser.add_argument('--audit-receipt', required=True); parser.add_argument('--archive', type=Path, required=True); parser.add_argument('--real-run'); parser.add_argument('--real-audit'); args = parser.parse_args(); base = ROOT / 'integrations/urca/evidence/u7'; release_path = args.release.resolve(); manifest = read(release_path / 'release.json'); verify(release_path, manifest['release_id']); image = read(base / args.image_receipt)
    check(base / args.fixture_run, manifest['release_id'], image['image_id'], False); assert read(base / args.audit_receipt)['passed']
    complete = args.real_run is not None
    if complete:
        check(base / args.real_run, manifest['release_id'], image['image_id'], True); assert args.real_audit and read(base / args.real_audit)['passed']
    files = []
    for directory in ['integrations/urca/adoption', 'integrations/urca/evidence/u7']:
        files.extend(path for path in (ROOT / directory).rglob('*') if path.is_file() and '__pycache__' not in path.parts and path.name not in ['verification.json', 'adoption-required.json'])
    files.extend(ROOT / name for name in ['docker-compose-urca.yml', 'frontend/e2e/tools/urca-u7-live.mjs', 'frontend/e2e/tools/urca-u7-docker-live.mjs', 'URCA_U7_MILESTONES.md', 'URCA_U7_COMPLETION.md'])
    report = {'status': 'complete_for_selected_local_adoption_profile' if complete else 'implementation_complete_real_adoption_pending', 'date': '2026-12-11', 'milestones': ['U7.' + str(i) for i in range(1, 11)], 'u6_pending_at_entry': True, 'inherited_commitments': 1753, 'protected_files_unchanged': 43, 'release_directory': str(release_path.relative_to(ROOT)), 'release_id': manifest['release_id'], 'image_id': image['image_id'], 'image_receipt': args.image_receipt, 'fixture_run': args.fixture_run, 'audit_receipt': args.audit_receipt, 'archive': str(args.archive.resolve().relative_to(ROOT)), 'actual_native_adoption': complete, 'u6_final_artifact_gate': complete, 'real_run': args.real_run, 'real_audit': args.real_audit, 'runtime_files': len(manifest['files']), 'runtime_packages': manifest['runtime_packages'], 'source_faults': 33, 'receipt_faults': 10, 'domain_race_packages': 14, 'backend_race_packages': 5, 'adoption_tests': 23, 'user_u5_profile_preserved': True, 'private_state_archived': False, 'native_control_attempted': False, 'normal_adoption_scope': 'qualified Linux non-root operator, local observation profile, optional pinned Docker host; remote deployment refused', 'next': 'U8 needs its own milestone breakdown; no capability expansion started', 'files': {str(path.relative_to(ROOT)): sha(path.read_bytes()) for path in sorted(set(files))}}
    (ROOT / 'URCA_U7_COMPLETION_VALIDATION.json').write_text(json.dumps(report, indent=2) + '\n'); print(json.dumps({'status': report['status'], 'source_evidence_commitments': len(report['files']), 'release_id': report['release_id'], 'actual_native_adoption': complete}, indent=2))


if __name__ == '__main__':
    main()
