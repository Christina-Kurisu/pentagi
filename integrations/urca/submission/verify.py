import json
import re

from check import ROOT, sha, verify_package


def main():
    record = json.loads((ROOT / 'URCA_U1_4_VALIDATION.json').read_text())
    assert record['milestone'] == 'U1.4' and record['status'] == 'complete_for_submission_and_immutable_intent_contracts'
    assert record['full_contract_released'] is False
    assert record['next_unit'] == 'U1.5 lifecycle, lookup, cancellation and reconciliation'
    for name, entry in record['artifact_sha256'].items():
        path = ROOT / name
        assert sha(path) == entry['sha256'] and path.stat().st_size == entry['bytes'], 'artifact drift: ' + name
    for name, digest in record['input_sha256'].items():
        assert sha(ROOT / name) == digest, 'input drift: ' + name
    verify_package()
    evidence = ROOT / 'integrations/urca/evidence/u14'
    checks = json.loads((evidence / 'checks.json').read_text())
    assert checks == record['measurement']
    assert checks['schema_cases'] == checks['cross_engine_schema_decisions'] == 89
    assert checks['grammar_vectors'] == 25 and checks['codec_vectors'] == 14
    assert len(checks['literal_digests']) == 35
    assert checks['semantic_cases'] == len(checks['semantic_results']) == 60
    assert checks['manifest_sha256'] == sha(ROOT / 'urca/contracts/v0/submission-manifest.json')
    assert checks['schema_sha256'] == sha(ROOT / 'urca/contracts/v0/submission.schema.json')
    assert checks['sdk_projection']['raw_artifact_sha256'] == checks['sdk_bundle_sha256'] == sha(evidence / 'submission-sdk-bundle.json')
    assert checks['runtime_store_or_dispatch_qualified'] is False and checks['full_contract_released'] is False
    mutants = json.loads((evidence / 'mutations.json').read_text())
    assert len(mutants) == len({row['case'] for row in mutants}) == 42
    assert mutants[0]['baseline_passed'] and mutants[0]['exit_code'] == 0
    for row in mutants[1:]:
        assert row['expected_failure_observed'] and row['exit_code'] != 0
        assert 'FAIL:' in (evidence / ('mutations-' + row['case'] + '.log')).read_text(), row['case']
    controls = json.loads((evidence / 'package-controls.json').read_text())
    assert len(controls) == len({row['case'] for row in controls}) == 9
    assert all(row['expected_failure_observed'] and row['exit_code'] != 0 for row in controls)
    protected = json.loads((evidence / 'protected-inputs.json').read_text())
    assert len(protected['files']) == 43
    for entry in protected['files']:
        assert sha(ROOT / entry['path']) == entry['sha256'], 'application changed: ' + entry['path']
    proof = json.loads((evidence / 'proof-inputs.json').read_text())
    for name, digest in proof['source_and_contract_sha256'].items():
        assert sha(ROOT / name) == digest, 'proof input drift: ' + name
    assert not (ROOT / 'urca/go.mod').exists()
    assert all(path.suffix in ('.json','.md') for path in (ROOT / 'urca').rglob('*') if path.is_file())
    for name in record['documents_checked']:
        path = ROOT / name
        text = path.read_text()
        for target in re.findall(r'\]\(([^)]+)\)', text):
            if '://' in target or target.startswith('#'):
                continue
            target = target.split('#',1)[0]
            assert not target or (path.parent / target).exists(), (name,target)
        if name != 'PROJECT_GUIDE.md':
            assert all(line == line.rstrip() for line in text.splitlines()), name
    print(json.dumps({'status':'passed_for_U1.4_contract_reference_only','definitions':17,'schema_cases':89,'grammar_vectors':25,'codec_vectors':14,'semantic_cases':60,'mutations_detected':41,'package_controls_detected':9,'protected_modified_files_unchanged':43,'full_contract_released':False,'next_at_U1.4_exit':record['next_unit']},indent=2))


if __name__ == '__main__':
    main()
