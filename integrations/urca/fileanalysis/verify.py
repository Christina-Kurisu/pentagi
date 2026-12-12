"""Verify saved canonical R2 evidence and preserved predecessors without network calls."""
import base64
import hashlib
import importlib.util
import json
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'integrations/urca/evidence/r2'


def read(path):
    return json.loads(path.read_text())


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def result(directory, label):
    reply = read(directory / (label + '.json'))
    assert not reply.get('isError'), 'unexpected canonical error'
    return reply['structuredContent']


def check_phase(directory, config):
    catalog = read(directory / 'catalog.json')
    assert sorted(tool['name'] for tool in catalog['tools']) == ['artifact_inspect', 'evidence_read', 'operation_get']
    for tool in catalog['tools']:
        assert tool['_meta']['urca']['profile_id'] == 'urca-file-analysis-v1'
    request = read(directory / 'request.json')
    op = result(directory, 'initial')
    assert op['profile_id'] == 'urca-file-analysis-v1' and op['phase'] == 'terminal'
    assert op['outcomes']['execution'] == 'completed', 'execution classification'
    assert op['outcomes']['semantic'] == 'succeeded' and op['outcomes']['retention'] == 'saved', 'semantic and retention outcome'
    assert op['outcomes']['completeness'] == 'selected_function_only' and op['outcomes']['delivery'] == 'not_confirmed'
    assert op['cleanup'] == 'confirmed' and op['quarantined'] is False, 'owned cleanup classification'
    assert op['context'] == request['context'] == config['context'] and op['owner_ref'] == config['owner_ref']
    assert op['capability'] == request['capability'] and request['intent_codec'] == 'urca-file-intent-v1'
    assert 'request' not in op and op['error'] is None
    facts = op['result']
    expected_hash = '623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1'
    assert facts['artifact_sha256'] == expected_hash == config['sha256'], 'selected artifact hash'
    assert re.search(r'return\s+a1\s*\^\s*0x51A1u\s*;', facts['pseudocode']), 'known XOR fact'
    assert facts['relationship_coverage']['status'] == 'unknown', 'unknown relationship coverage'
    assert facts['provider_ref'] == 'ida' and facts['provider_instance'] == config['server_started_at']
    assert facts['analysis_profile']['parameters']['mode'] == 'headless'
    assert facts['analysis_profile']['parameters']['engine_version'] is None
    assert facts['analysis_profile']['parameters']['registration_digest'] == config['registration_digest']
    duplicate = result(directory, 'duplicate')
    assert duplicate['operation_ref'] == op['operation_ref'] and duplicate['evidence_ref'] == op['evidence_ref']
    for label, code in [('conflict', 'intent_conflict'), ('wrong-context', 'stale_context'), ('wrong-digest', 'digest_mismatch')]:
        reply = read(directory / (label + '.json'))
        assert reply['isError'] and json.loads(reply['content'][0]['text']) == {'code': code, 'retryable': False}
    calls = read(directory / 'calls.json')
    for call in calls:
        reply = read(directory / (call['label'] + '.json'))
        assert call['name'] in ['artifact_inspect', 'operation_get', 'evidence_read']
        assert digest(json.dumps(reply, ensure_ascii=False, separators=(',', ':')).encode()) == call['sdk_result_sha256']
    pages = [call for call in calls if call['label'].startswith('evidence-')]
    assembled = b''
    for index, call in enumerate(pages):
        page = result(directory, call['label'])
        assert page['offset'] == len(assembled) and page['evidence_ref'] == op['evidence_ref']
        assert page['sha256'] == op['evidence_ref'][3:]
        assembled += base64.b64decode(page['data_base64'], validate=True)
        assert page['next_offset'] == (len(assembled) if index + 1 < len(pages) else None)
    assert len(assembled) == page['total_bytes'] and digest(assembled) == op['evidence_ref'][3:]
    evidence = json.loads(assembled)
    assert evidence == read(directory / 'representation.json') and evidence['operation_ref'] == op['operation_ref']
    assert evidence['format'] == 'urca-rea-file-source-v1' and evidence['facts'] == facts
    original_bytes = base64.b64decode(evidence['source_base64'], validate=True)
    assert digest(original_bytes) == evidence['source_sha256'] and len(original_bytes) == evidence['source_bytes']
    original = json.loads(original_bytes)
    assert original['server_instance'] == config['server_started_at'] and original['registration_digest'] == config['registration_digest']
    assert original['cleanup'] == 'confirmed'
    assert [row['tool'] for row in original['records']] == ['analyze_function', 'inspect_analysis_view']
    analysis = original['records'][0]['sdk_result']['structuredContent']
    assert analysis['operation'] == 'analyze_function' and analysis['parameters'] == {'procedure': 'FixtureProbe'}
    assert analysis['evidence_id'] == facts['source_evidence_id'] and analysis['subject']['identity']['sha256'] == expected_hash
    assert analysis['subject']['local_path'] == config['path']
    assert analysis['normalized_result']['pseudocode'] == facts['pseudocode'] and analysis['normalized_result']['assembly'] == facts['assembly']
    assert facts['procedure']['address'] == '0x140001000' and re.fullmatch(r'0x140001002:\s*xor\s+eax,\s*51A1h', facts['assembly'][1])
    assert facts['facet_availability']['callers']['available'] is False and facts['facet_availability']['cfg']['available'] is False
    for key in ['metadata_before', 'metadata_after']:
        assert analysis['raw_result'][key]['input_sha256'] == expected_hash and analysis['raw_result'][key]['auto_analysis_ready'] is True
        assert '\\rea-ida-' in analysis['raw_result'][key]['input_path']
    summary = original['records'][1]['sdk_result']['structuredContent']
    assert summary['normalized_result']['parent_evidence_id'] == analysis['evidence_id'] and summary['normalized_result']['parent_digest'] == analysis['evidence_id'][3:]
    lifecycle = original['lifecycle_projections']
    assert [row['tool'] for row in lifecycle] == ['binary_session', 'open_binary', 'binary_session', 'binary_session', 'close_binary', 'binary_session']
    assert lifecycle[0]['projection']['open'] is False
    for i in [0, 2, 3, 5]:
        assert lifecycle[i]['projection']['server_identity']['server']['started_at'] == config['server_started_at']
    assert lifecycle[1]['projection']['path'] == config['path'] and lifecycle[1]['projection']['sha256'] == expected_hash
    assert lifecycle[3]['projection']['path'] == config['path'] and lifecycle[3]['projection']['sha256'] == expected_hash
    assert lifecycle[4]['projection'] == {'result': None}
    assert lifecycle[5]['projection']['open'] is False and lifecycle[5]['projection']['cleanup_pending'] is False
    acceptance = read(directory / 'acceptance.json')
    assert acceptance['passed'] and acceptance['operation_ref'] == op['operation_ref'] and acceptance['evidence_ref'] == op['evidence_ref']
    return {'operation_ref': op['operation_ref'], 'evidence_ref': op['evidence_ref'], 'source_evidence_id': facts['source_evidence_id'], 'canonical_evidence_bytes': len(assembled), 'source_bytes': len(original_bytes), 'known_fact': '32-bit argument XOR 0x51a1', 'cleanup': 'confirmed'}


def verify():
    manifest = read(ROOT / 'URCA_R2_COMPLETION_VALIDATION.json')
    assert manifest['status'] == 'complete_for_selected_local_vm_file_analysis_profile'
    assert manifest['milestones'] == ['R2.1', 'R2.2', 'R2.3', 'R2.4', 'R2.5']
    for name, expected in manifest['files'].items():
        path = (ROOT / name).resolve()
        assert path.is_relative_to(ROOT) and digest(path.read_bytes()) == expected, 'changed R2 input: ' + name
    entry = read(BASE / 'entry-inputs.json')
    for name, expected in entry['files'].items():
        assert digest((BASE / 'predecessor-documents' / name).read_bytes()) == expected
    predecessor = read(BASE / 'predecessor-documents/URCA_R1_COMPLETION_VALIDATION.json')
    assert predecessor == read(ROOT / 'URCA_R1_COMPLETION_VALIDATION.json')
    for name, expected in predecessor['files'].items():
        path = BASE / 'predecessor-documents' / name if name in ['URCA_CURRENT.md', 'URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md'] else ROOT / name
        assert digest(path.read_bytes()) == expected, 'changed R1 input: ' + name
    spec = importlib.util.spec_from_file_location('r1_check', ROOT / 'integrations/urca/remote/check.py')
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    assert module.check(ROOT / 'integrations/urca/evidence/r1/actual', manifest['target'])['passed']
    config = read(BASE / 'selected-provider.json')
    first, restarted = [check_phase(BASE / phase, config) for phase in ['initial', 'restarted']]
    assert first == restarted
    lab = read(BASE / 'lab.json')
    assert lab['passed'] and lab['retained_after_process_restart'] and lab['same_operation_and_evidence'] and lab['unauthenticated_requests_refused'] and lab['owned_domain_stopped_cleanly']
    faults = read(BASE / 'source-mutations.json')
    assert faults['passed'] and len(faults['faults']) == 20 and all(row['assertion_failure'] for row in faults['faults'])
    faults = read(BASE / 'check-mutations.json')
    assert faults['passed'] and len(faults['faults']) == 4 and all(row['assertion_failure'] for row in faults['faults'])
    admission = read(BASE / 'capture-admission.json')
    assert admission['passed'] and not admission['private_state_archived'] and not admission['credential_values_copied']
    for name, expected in admission['files'].items():
        assert digest((BASE / name).read_bytes()) == expected
    tests = (BASE / 'domain-race-tests.log').read_text()
    assert 'FAIL' not in tests and 'ok  \turca/internal/fileanalysis' in tests and 'ok  \turca/internal/adapters/rea' in tests and 'ok  \turca/cmd/urcafile' in tests
    assert manifest['model_ui_static_analysis_implemented'] is False and manifest['encrypted_remote_transport_qualified'] is False
    return {'status': manifest['status'], 'milestones': 5, 'actual_vm_file_analysis': True, 'generic_canonical_mcp_client': True, 'retained_after_process_restart': True, 'known_fact': first['known_fact'], 'owned_cleanup_confirmed_by_provider': True, 'source_faults_detected': 20, 'model_ui_static_analysis_implemented': False, 'encrypted_remote_transport_qualified': False, 'scope': 'saved artifacts only; no provider, model, VM control or new analysis'}


if __name__ == '__main__':
    result = verify()
    subprocess.run([sys.executable, str(ROOT / 'integrations/urca/adoption/verify.py'), '--require-adoption'], check=True, stdout=subprocess.DEVNULL)
    print(json.dumps(result, indent=2))
