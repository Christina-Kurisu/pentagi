import json
import re

from check import ROOT, sha, verify_package


def main():
    record = json.loads((ROOT / 'URCA_U1_3_VALIDATION.json').read_text())
    assert record['milestone'] == 'U1.3' and record['status'] == 'complete_for_authority_and_private_management_contracts'
    assert record['next_unit'] == 'U1.4 submission and immutable intent codec'
    assert record['full_contract_released'] is False
    for name, entry in record['artifact_sha256'].items():
        path = ROOT / name
        assert sha(path) == entry['sha256'] and path.stat().st_size == entry['bytes'], 'artifact drift: ' + name
    for name, digest in record['input_sha256'].items():
        assert sha(ROOT / name) == digest, 'input drift: ' + name
    verify_package()
    evidence = ROOT / 'integrations/urca/evidence/u13'
    checks = json.loads((evidence / 'checks.json').read_text())
    assert checks == record['measurement']
    assert checks['schema_cases'] == checks['cross_engine_schema_decisions'] == 128
    assert checks['semantic_cases'] == len(checks['semantic_results']) == 146
    assert checks['manifest_sha256'] == sha(ROOT / 'urca/contracts/v0/authority-manifest.json')
    for component in ('authority', 'management'):
        assert checks[component + '_schema_sha256'] == sha(ROOT / ('urca/contracts/v0/' + component + '.schema.json'))
    assert checks['sdk_projection']['raw_artifact_sha256'] == checks['sdk_bundle_sha256'] == sha(evidence / 'authority-sdk-bundle.json')
    assert checks['cryptography_socket_or_revocation_races_qualified'] is False and checks['full_contract_released'] is False
    mutants = json.loads((evidence / 'mutations.json').read_text())
    assert len(mutants) == 47 and mutants[0]['baseline_passed'] and mutants[0]['exit_code'] == 0
    assert len({row['case'] for row in mutants}) == 47
    for row in mutants[1:]:
        assert row['expected_failure_observed'] and row['exit_code'] != 0
        assert 'FAIL:' in (evidence / ('mutations-' + row['case'] + '.log')).read_text(), row['case']
    controls = json.loads((evidence / 'package-controls.json').read_text())
    assert len(controls) == len({row['case'] for row in controls}) == 8
    assert all(row['expected_failure_observed'] and row['exit_code'] != 0 for row in controls)
    protected = json.loads((evidence / 'protected-inputs.json').read_text())
    for entry in protected['files']:
        assert sha(ROOT / entry['path']) == entry['sha256'], 'application changed: ' + entry['path']
    assert len(protected['files']) == 43
    proof = json.loads((evidence / 'proof-inputs.json').read_text())
    for name, digest in proof['source_and_contract_sha256'].items():
        assert sha(ROOT / name) == digest, 'proof input drift: ' + name
    assert not (ROOT / 'urca/go.mod').exists()
    assert all(path.suffix in ('.json', '.md') for path in (ROOT / 'urca').rglob('*') if path.is_file())
    for name in record['documents_checked']:
        path = ROOT / name
        text = path.read_text()
        for target in re.findall(r'\]\(([^)]+)\)', text):
            if '://' in target or target.startswith('#'):
                continue
            target = target.split('#', 1)[0]
            assert not target or (path.parent / target).exists(), (name, target)
        if name != 'PROJECT_GUIDE.md':
            assert all(line == line.rstrip() for line in text.splitlines()), name
    print(json.dumps({'status': 'passed_for_U1.3_contract_reference_only', 'authority_definitions': 15, 'management_definitions': 24, 'schema_cases': 128, 'semantic_cases': 146, 'mutations_detected': 46, 'package_controls_detected': 8, 'protected_modified_files_unchanged': 43, 'full_contract_released': False, 'next_at_U1.3_exit': record['next_unit']}, indent=2))


if __name__ == '__main__':
    main()
