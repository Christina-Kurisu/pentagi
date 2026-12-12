"""Verify saved R3 acceptance and explicitly preserved predecessor source bytes."""
import hashlib
import base64
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'integrations/urca/evidence/r3'


def read(path):
    return json.loads(path.read_text())


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def predecessors():
    entry = read(BASE / 'entry-inputs.json')
    for name, expected in entry['files'].items():
        assert sha(BASE / 'predecessor-sources' / name) == expected, 'changed archived input: ' + name
    for name, expected in entry['predecessor_manifests'].items():
        assert sha(ROOT / name) == expected
    checked = 0
    def check_files(files, overrides=None):
        nonlocal checked
        for name, expected in files.items():
            if overrides and name in overrides:
                path = overrides[name]
            else:
                path = BASE / 'predecessor-sources' / name if name in entry['files'] else ROOT / name
            assert sha(path) == expected, 'changed predecessor source/evidence: ' + name
            checked += 1
    check_files(read(ROOT / 'URCA_R2_COMPLETION_VALIDATION.json')['files'])
    first_overrides = {name: ROOT / 'integrations/urca/evidence/r2/predecessor-documents' / name for name in ['URCA_CURRENT.md', 'URCA_REMOTE_PROVIDER_IMPLEMENTATION_PLAN.md']}
    check_files(read(ROOT / 'URCA_R1_COMPLETION_VALIDATION.json')['files'], first_overrides)
    check_files(read(ROOT / 'URCA_U7_COMPLETION_VALIDATION.json')['files'])
    inherited = read(ROOT / 'integrations/urca/evidence/u7/entry-inputs.json')['files']
    assert len(inherited) == 1753
    check_files(inherited)
    return checked


def check_browser(directory):
    receipt = read(directory / 'browser.json')
    assert receipt['passed'] and receipt['actual_browser_model_gateway_domain_vm_ida_answer']
    assert receipt['profile_id'] == 'urca-file-analysis-v1' and receipt['cleanup'] == 'confirmed'
    first, follow = read(directory / 'first-turn.json'), read(directory / 'follow-up.json')
    assert first['profile_id'] == follow['profile_id'] == 'urca-file-analysis-v1'
    assert first['id'] == follow['id'] == receipt['conversation']
    assert len(first['turns']) == 1 and len(follow['turns']) == 2
    turn = first['turns'][0]
    assert turn['state'] == 'completed' and len(turn['steps']) == 1
    step = turn['steps'][0]
    assert step['state'] == 'known' and step['tool'] == 'artifact_inspect'
    operation = step['operation']
    assert operation['profile_id'] == 'urca-file-analysis-v1' and operation['phase'] == 'terminal'
    assert operation['operation_ref'] == receipt['operation_ref'] and operation['evidence_ref'] == receipt['evidence_ref']
    assert operation['outcomes']['execution'] == 'completed' and operation['outcomes']['semantic'] == 'succeeded' and operation['outcomes']['retention'] == 'saved'
    assert operation['cleanup'] == 'confirmed' and operation['quarantined'] is False
    facts = operation['result']
    assert facts['artifact_sha256'] == '623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1'
    assert re.search(r'return\s+a1\s*\^\s*0x51A1u\s*;', facts['pseudocode']), 'actual fixture fact'
    assert facts['relationship_coverage']['status'] == 'unknown' and facts['analysis_profile']['parameters']['mode'] == 'headless'
    assert facts['source_evidence_id'] == receipt['source_evidence_id']
    for item in [turn, follow['turns'][1]]:
        assert item['state'] == 'completed' and re.search(r'0x51a1', item['answer'], re.I)
        assert operation['operation_ref'] in item['answer'] and operation['evidence_ref'] in item['answer'], 'real source citations'
        assert not item.get('messages'), 'private model messages exported'
    assert follow['turns'][1]['steps'] == [], 'follow-up repeated analysis'
    assert follow['turns'][0]['steps'][0]['operation']['evidence_ref'] == operation['evidence_ref']
    assert receipt['refreshed_during_active_turn'] and receipt['refresh_preserves_evidence'] and receipt['retained_follow_up_without_analysis']
    assert receipt['stale_revision_refused'] == 409 and receipt['cross_flow_refused'] == 403 and receipt['caller_endpoint_refused'] == 400
    assert receipt['ordinary_docker_selector_preserved'] and receipt['browser_errors'] == []
    return {'operation_ref': operation['operation_ref'], 'evidence_ref': operation['evidence_ref'], 'known_fact': '32-bit argument XOR 0x51a1'}


def verify():
    manifest = read(ROOT / 'URCA_R3_COMPLETION_VALIDATION.json')
    assert manifest['status'] == 'complete_for_selected_local_file_assistant_profile'
    assert manifest['milestones'] == ['R3.1', 'R3.2', 'R3.3', 'R3.4']
    for name, expected in manifest['files'].items():
        path = (ROOT / name).resolve()
        assert path.is_relative_to(ROOT) and sha(path) == expected, 'changed R3 input: ' + name
    historical = predecessors()
    result = check_browser(BASE / 'browser')
    canonical = check_canonical(BASE / 'canonical', read(BASE / 'selected-provider.json'))
    assert canonical['operation_ref'] == result['operation_ref'] and canonical['evidence_ref'] == result['evidence_ref']
    audit = read(BASE / 'audit.json')
    assert audit['passed'] and audit['canonical_operations_after_browser'] == audit['canonical_operations_after_retained_client'] == 1
    assert audit['private_state_archived'] is False and audit['credential_marker_hits'] == audit['compact_jwt_hits'] == 0
    assert audit['owned_services_stopped'] and not audit['vm_or_debugger_stopped']
    for name, expected in audit['admitted_files'].items():
        assert sha(BASE / name) == expected
    layout = read(BASE / 'browser/layout.json')
    assert layout['passed'] and layout['retained_answers'] == 2 and layout['evidence_reference_fits_panel'] and not layout['new_analysis_submitted']
    assert (ROOT / 'backend/pkg/urca/contracts/file-profile.json').read_bytes() == (ROOT / 'urca/internal/fileanalysis/profile.json').read_bytes()
    qualification = read(BASE / 'model-qualification.json')
    assert qualification['status'] == 'qualified' and qualification['model_calls'] == 2 and qualification['fixture_calls'] == 1 and qualification['final_answer_verified'] and not qualification['mcp_dispatched']
    timeout = read(BASE / 'model-timeout-retention.json')
    assert timeout['passed'] and len(timeout['cases']) == 1 and timeout['cases'][0]['execution'] == 'completed' and timeout['cases'][0]['retention'] == 'saved'
    for name, count in [('source-mutations.json', 13), ('frontend-mutations.json', 3)]:
        faults = read(BASE / name)
        assert faults['passed'] and len(faults['faults']) == count and all(row['assertion_failure'] for row in faults['faults'])
    faults = read(BASE / 'check-mutations.json')
    assert faults['passed'] and len(faults['faults']) == 3 and all(row['assertion_failure'] for row in faults['faults'])
    assert 'ok  \tpentagi/pkg/urca' in (BASE / 'host-tests.log').read_text()
    logs = (BASE / 'backend-race.log').read_text()
    assert 'FAIL' not in logs
    for package in ['controller', 'server/services', 'providers/localmodel', 'providers/custom']:
        assert 'ok  \tpentagi/pkg/' + package in logs
    assert (BASE / 'frontend-lint.log').read_text() == '' and (BASE / 'frontend-types.log').read_text() == ''
    assert '5 passed' in (BASE / 'frontend-tests.log').read_text() and 'built in' in (BASE / 'frontend-build.log').read_text()
    assert manifest['encrypted_remote_transport_qualified'] is False
    return {'status': manifest['status'], 'milestones': 4, 'actual_browser_model_gateway_domain_vm_analysis': True, 'retained_follow_up_without_analysis': True, 'source_faults_detected': 16, 'preserved_predecessor_commitments': historical, 'known_fact': result['known_fact'], 'owned_services_stopped': True, 'encrypted_remote_transport_qualified': False, 'scope': 'saved evidence and archived predecessor identities; no provider/model calls or current deployment attestation'}


def check_canonical(directory, config):
    calls = read(directory / 'calls.json')
    op = read(directory / 'operation.json')['structuredContent']
    assert calls[0]['name'] == 'operation_get'
    assembled = b''
    for call in calls:
        assert call['name'] in ['operation_get', 'evidence_read']
        reply = read(directory / (call['label'] + '.json'))
        assert not reply.get('isError')
        assert hashlib.sha256(json.dumps(reply, ensure_ascii=False, separators=(',', ':')).encode()).hexdigest() == call['sdk_result_sha256']
        if call['name'] == 'evidence_read':
            page = reply['structuredContent']
            assert page['offset'] == len(assembled) and page['sha256'] == op['evidence_ref'][3:]
            assembled += base64.b64decode(page['data_base64'], validate=True)
    assert page['next_offset'] is None and page['total_bytes'] == len(assembled)
    assert hashlib.sha256(assembled).hexdigest() == op['evidence_ref'][3:]
    evidence = json.loads(assembled)
    assert evidence == read(directory / 'representation.json') and evidence['operation_ref'] == op['operation_ref']
    source_bytes = base64.b64decode(evidence['source_base64'], validate=True)
    assert len(source_bytes) == evidence['source_bytes'] and hashlib.sha256(source_bytes).hexdigest() == evidence['source_sha256']
    source = json.loads(source_bytes)
    assert source['server_instance'] == config['server_started_at'] and source['registration_digest'] == config['registration_digest']
    assert [row['tool'] for row in source['records']] == ['analyze_function', 'inspect_analysis_view']
    analysis = source['records'][0]['sdk_result']['structuredContent']
    assert analysis['subject']['identity']['sha256'] == config['sha256'] and analysis['subject']['local_path'] == config['path']
    assert analysis['evidence_id'] == op['result']['source_evidence_id']
    assert re.search(r'return\s+a1\s*\^\s*0x51A1u\s*;', analysis['normalized_result']['pseudocode'])
    assert re.fullmatch(r'0x140001002:\s*xor\s+eax,\s*51A1h', analysis['normalized_result']['assembly'][1])
    assert analysis['normalized_result']['pseudocode'] == op['result']['pseudocode'] and analysis['relationship_coverage']['status'] == 'unknown'
    for key in ['metadata_before', 'metadata_after']:
        assert analysis['raw_result'][key]['input_sha256'] == config['sha256'] and analysis['raw_result'][key]['auto_analysis_ready'] is True
    summary = source['records'][1]['sdk_result']['structuredContent']['normalized_result']
    assert summary['parent_evidence_id'] == analysis['evidence_id'] and summary['parent_digest'] == analysis['evidence_id'][3:]
    lifecycle = source['lifecycle_projections']
    assert [row['tool'] for row in lifecycle] == ['binary_session', 'open_binary', 'binary_session', 'binary_session', 'close_binary', 'binary_session']
    assert lifecycle[0]['projection']['open'] is False and lifecycle[3]['projection']['sha256'] == config['sha256']
    assert lifecycle[4]['projection'] == {'result': None} and lifecycle[5]['projection']['open'] is False and lifecycle[5]['projection']['cleanup_pending'] is False and source['cleanup'] == 'confirmed'
    acceptance = read(directory / 'acceptance.json')
    assert acceptance['passed'] and acceptance['analysis_submissions'] == 0 and acceptance['retained_reads_only']
    return op


if __name__ == '__main__':
    print(json.dumps(verify(), indent=2))
