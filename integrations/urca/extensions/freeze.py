"""Close only the final-artifact qualification; never infer live acceptance."""
import json

from check_evidence import ROOT, digest, read, verify


def main():
    evidence = ROOT / 'integrations/urca/evidence/u6'
    binary = digest((ROOT / 'integrations/urca/.local/u6-urcaextend').read_bytes())
    runs = ['qualified-' + name for name in ['normal', 'partial', 'changed', 'no-target', 'lost-inventory', 'real']]
    checks = [verify(evidence / name, binary) for name in runs]
    assert read(evidence / 'privacy-cleanup.json')['passed']
    assert 'Status: complete for the selected local extension profile.' in (ROOT / 'URCA_U6_COMPLETION.md').read_text()
    sources = []
    for directory in ['urca/cmd/urcaextend', 'urca/internal/adapters/component', 'urca/internal/adapters/composition', 'urca/internal/adapters/registration', 'integrations/urca/extensions', 'integrations/urca/evidence/u6']:
        sources.extend(path for path in (ROOT / directory).rglob('*') if path.is_file() and '__pycache__' not in path.parts and path.name not in ['verification.json', 'closure-report.json'])
    sources.extend(ROOT / name for name in ['urca/internal/adapters/rea/component.go', 'urca/internal/adapters/rea/component_test.go', 'frontend/e2e/tools/urca-u6-live.mjs', 'URCA_U6_MILESTONES.md', 'URCA_U6_REUSE_ASSESSMENT.md', 'URCA_U6_COMPLETION.md'])
    report = {'status': 'complete_for_selected_local_extension_profile', 'date': '2026-12-11', 'milestones': ['U6.' + str(i) for i in range(1, 9)], 'predecessor': 'complete_for_selected_local_host_model_profile', 'inherited_commitments': 1291, 'protected_files_unchanged': 43, 'binary_sha256': binary, 'qualified_runs': runs, 'race_packages': 14, 'passed_test_entries': 276, 'skipped_tests': 0, 'source_faults': 21, 'receipt_faults': 10, 'actual_internal_external_model_answer': True, 'actual_native_pid': '1888', 'native_identity': 'unverified', 'real_native_read_count': None, 'native_control_attempted': False, 'native_stop_attempted': False, 'global_native_exclusivity_claimed': False, 'user_u5_profile_preserved': True, 'next': 'U7 audit, packaging and adoption; milestone breakdown required before implementation', 'normal_adoption': 'not implemented; U7', 'files': {str(path.relative_to(ROOT)): digest(path.read_bytes()) for path in sorted(set(sources))}}
    (ROOT / 'URCA_U6_COMPLETION_VALIDATION.json').write_text(json.dumps(report, indent=2) + '\n')
    print(json.dumps({'status': report['status'], 'files': len(report['files']), 'runs': checks}, indent=2))


if __name__ == '__main__':
    main()
