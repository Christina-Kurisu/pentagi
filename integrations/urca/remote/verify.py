"""Verify saved R1 acceptance, source identities and predecessor preservation."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys

from check import check, read

ROOT = Path(__file__).resolve().parents[3]


def verify():
    manifest = read(ROOT / 'URCA_R1_COMPLETION_VALIDATION.json')
    assert manifest['status'] == 'complete_for_selected_local_vm_provider_baseline'
    assert manifest['milestones'] == ['R1.1', 'R1.2', 'R1.3', 'R1.4', 'R1.5']
    for name, expected in manifest['files'].items():
        path = (ROOT / name).resolve(); assert path.is_relative_to(ROOT) and path.is_file()
        assert hashlib.sha256(path.read_bytes()).hexdigest() == expected, 'changed R1 source/evidence: ' + name
    base = ROOT / 'integrations/urca/evidence/r1'; entry = read(base / 'entry-inputs.json')
    for name, expected in entry['files'].items():
        path = base / 'r0-snapshot' / name if name in manifest['superseded_r0_documents'] else ROOT / name
        assert hashlib.sha256(path.read_bytes()).hexdigest() == expected, 'changed predecessor input: ' + name
    result = check(base / 'actual', manifest['target'])
    assert read(base / 'actual-verification.json') == result
    admitted = read(base / 'capture-admission.json'); assert admitted['passed'] and not admitted['private_state_archived'] and not admitted['credentials_or_transport_session_ids_copied']
    for name, expected in admitted['files'].items():
        assert hashlib.sha256((base / 'actual' / name).read_bytes()).hexdigest() == expected
    binding = read(base / 'provider-binding.json'); assert binding['provider']['id'] == 'ida' and binding['provider']['mode'] == 'headless'
    assert binding['artifact']['path'] == manifest['target'] and binding['artifact']['sha256'] == result['artifact_sha256']
    assert binding['transport']['tls'] is False and binding['transport']['encrypted_tunnel'] is False
    assert manifest['encrypted_remote_transport_qualified'] is False and manifest['domain_static_analysis_implemented'] is False
    missing = read(base / 'missing-file.json'); assert missing['response']['isError'] is True and missing['attempts'] == 1
    error = json.loads(missing['response']['content'][0]['text'])['error']
    assert error['code'] == 'target_unavailable' and error['retryable'] is False and 'ENOENT' in error['message']
    assert error['details']['selection_at_failure'] == {'kind': 'none'} and error['details']['target_at_open_completion'] is None
    assert missing['before_open'] is False and missing['after_open'] is False and missing['after_cleanup_pending'] is False
    assert '# pass 7' in (base / 'run-tests.log').read_text() and '# fail 0' in (base / 'run-tests.log').read_text()
    assert 'Ran 3 tests' in (base / 'check-tests.log').read_text() and (base / 'check-tests.log').read_text().rstrip().endswith('OK')
    for name, count in [('source-mutations.json', 7), ('check-mutations.json', 8)]:
        faults = read(base / name); assert faults['passed'] and len(faults['faults']) == count and all(row['assertion_failure'] for row in faults['faults'])
    return {'status': manifest['status'], 'milestones': 5, 'actual_vm_file_analysis': True, 'verified_fact': result['verified_fact'], 'owned_cleanup_confirmed_by_provider': True, 'source_faults_detected': 15, 'encrypted_remote_transport_qualified': False, 'domain_static_analysis_implemented': False, 'scope': 'saved evidence only; no network, VM control or new analysis'}


if __name__ == '__main__':
    result = verify()
    subprocess.run([sys.executable, str(ROOT / 'integrations/urca/adoption/verify.py'), '--require-adoption'], check=True, stdout=subprocess.DEVNULL)
    print(json.dumps(result, indent=2))
