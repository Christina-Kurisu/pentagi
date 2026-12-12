"""Check saved extension receipts without contacting any provider."""
import argparse
import base64
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'urca/contracts/v0'


def read(path):
    return json.loads(path.read_bytes())


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def decoded(row, prefix='original_capsule'):
    raw = base64.b64decode(row[prefix + '_base64'], validate=True)
    assert len(raw) == row[prefix + '_bytes'], 'capsule length'
    assert digest(raw) == row[prefix + '_sha256'], 'capsule digest'
    return raw


def capsule(value, context, alias, realization, facts):
    assert value['format'] == 'urca-registration-v1', 'registration envelope'
    assert value['captured_context'] == context, 'registration context'
    assert value['realization_ref'] == realization == facts['source']['realization_ref'], 'registered identity'
    source = value['original_source']
    assert {k: v for k, v in source.items() if k != 'realization_ref'} == {k: v for k, v in facts['source'].items() if k != 'realization_ref'}, 'original producer'
    original = json.loads(decoded(value))
    if original['format'] == 'urca-composition-v1':
        assert source['provider_ref'] == 'rea-internal-external-composition'
        assert source['realization_ref'] == 'mixed-v1'
        assert original['native_identity'] == 'unverified' and original['native_stop'] == 'not_verified'
        assert original['atomic_snapshot'] is False and original['coordination_scope'] == 'domain_requests_only'
        assert original['captured_context'] == context
        stages = ['before'] if alias == 'runtime_status_observe' else ['before', 'inventory', 'after']
        contributors = original['contributors']
        assert [c['stage'] for c in contributors] == stages, 'composition stages'
        for c in contributors:
            expected_alias = 'runtime_modules_observe' if c['stage'] == 'inventory' else 'runtime_status_observe'
            expected_ref = 'rea-a' if c['stage'] == 'inventory' else 'component-a'
            assert c['requested_alias'] == expected_alias and c['contributor_ref'] == expected_ref
            assert c['captured_context'] == c['facts']['context'] == context
            assert c['execution'] == 'completed' and c['effects'] == 'occurred' and c['error'] is None
            capsule(json.loads(decoded(c)), context, expected_alias, expected_ref, c['facts'])
        return
    internal = original['format'] == 'urca-component-source-closure-v1'
    assert internal or original['format'] == 'urca-rea-source-closure-v1', 'source format'
    assert original['source_closure'] == 'complete' and original['native_identity'] == 'unverified'
    assert original['native_stop'] == 'not_verified'
    assert source['realization_ref'] == ('rea-component-v1' if internal else 'rea-lab-v1')
    assert source['capture_kind'] == ('normalized_json' if internal else 'provider_wire'), 'capture boundary'
    assert source['provider_ref'] == ('rea-component-x64dbg' if internal else 'rea-x64dbg')
    if internal:
        assert original['component'] == 'REA.DebuggerObservationService'
        assert original['representation'] == 'exact_component_serialization_with_decoded_native_originals'
    else:
        assert original['resource_ownership'] == 'operator'
        assert len(original['wire_receipts']) >= 2
        for receipt in original['wire_receipts']:
            raw = base64.b64decode(receipt['body_base64'], validate=True)
            assert digest(raw) == receipt['sha256'] and receipt['status'] == 200, 'wire receipt'
    records = {}
    for row in original['records']:
        raw = base64.b64decode(row['utf8_base64'], validate=True)
        assert len(raw) == row['bytes'] and digest(raw) == row['sha256'], 'record digest'
        record = json.loads(raw)
        assert record['evidence_id'] == row['evidence_id'] and row['evidence_id'] not in records, 'record identity'
        records[row['evidence_id']] = record
    parent = records[original['parent_evidence_id']]
    assert parent['operation'] == ('observe_debugger_status' if alias == 'runtime_status_observe' else 'observe_debugger_modules')
    assert set(parent['evidence_links']) == set(records) - {parent['evidence_id']}, 'complete source links'
    for record in records.values():
        observation = record['normalized_result']['observation']
        assert record['raw_result'] == observation['rawResult'], 'decoded native original'
        normalized = record['normalized_result']
        assert normalized['identity'] == 'unverified' and normalized['processGeneration'] is None and normalized['debuggerGeneration'] is None


def verify(directory, binary_sha256=None):
    report = read(directory / 'result.json')
    mode = report['mode']
    assert report['passed'] and len(report['cases']) == (10 if mode == 'lost-inventory' else 22 if mode == 'real' else 21)
    assert all(row['passed'] for row in report['cases'])
    assert report['native_identity'] == 'unverified' and report['native_control_calls'] == 0
    if binary_sha256:
        assert report['binary_sha256'] == binary_sha256, 'qualified binary'
    cleanup = read(directory / 'cleanup.json')
    assert cleanup == {'owned_processes_stopped': True, 'native_stop_attempted': False, 'user_u5_profile_untouched': True, 'private_state_removed': True}
    counts = {'normal': 14, 'partial': 14, 'changed': 8, 'no-target': 8, 'lost-inventory': 4, 'real': None}
    assert report['native_reads'] == counts[mode], 'independent native count'
    if mode != 'real':
        ledger = [json.loads(line) for line in (directory / 'native-ledger.jsonl').read_text().splitlines()]
        assert len(ledger) == counts[mode]
        assert all(row['tool'] in ['GetDebugState', 'ListModules'] for row in ledger), 'native control'
    catalog = read(BASE / 'catalog-u2.json')['capabilities']
    listed = read(directory / 'catalog.json')['result']['tools']
    assert len(listed) == 5 and {t['name'] for t in listed} == {c['alias'] for c in catalog}
    for tool in listed:
        item = next(c for c in catalog if c['alias'] == tool['name'])
        compiled = 'evidence_read-u2.json' if item['alias'] == 'evidence_read' else item['compiled_file']
        expected_schema = read(BASE / 'compiled' / compiled)
        expected_schema['type'] = 'object'
        assert tool['inputSchema'] == expected_schema, 'unchanged schema'
        meta = tool['_meta']['urca']
        assert all(meta[k] == v for k, v in item.items()), 'canonical metadata'
        assert meta['profile_id'] == 'urca-u2-first-representation-v1'
        assert meta['input_projection_sha256'] == digest(json.dumps(expected_schema, sort_keys=True, separators=(',', ':'), ensure_ascii=False).encode())
        assert item['schema_sha256'] == digest((BASE / item['schema_file']).read_bytes())
    if mode == 'lost-inventory':
        names = {row['case'] for row in report['cases']}
        assert {'restart_preserves_shared_quarantine', 'uncertain_key_is_not_replayed', 'no_alternate_provider_after_uncertainty'} <= names
        manifests = list(directory.glob('diagnostic-*.json'))
        assert len(manifests) == 1
        manifest = read(manifests[0])
        assert manifest['disposition'] == 'inventory_failed'
        assert [c['execution'] for c in manifest['contributors']] == ['completed', 'unknown']
        for contributor in manifest['contributors']:
            raw = (directory / 'retained-sources/composition-mixed-a' / contributor['private_source_ref']).read_bytes()
            assert len(raw) == contributor['original_capsule_bytes'] and digest(raw) == contributor['original_capsule_sha256']
            if raw:
                capsule(json.loads(raw), contributor['captured_context'], contributor['requested_alias'], contributor['contributor_ref'], contributor['facts'])
        uncertain = list((directory / 'retained-sources/external-rea-a').glob('*.json'))
        assert len(uncertain) == 1
        uncertainty = read(uncertain[0])
        assert uncertainty['source_closure'] == 'not_established' and uncertainty['execution'] == 'unknown'
        assert uncertainty['native_ownership'] == 'operator' and uncertainty['native_stop'] == 'not_verified'
        for receipt in uncertainty['wire_receipts']:
            assert digest(base64.b64decode(receipt['body_base64'], validate=True)) == receipt['sha256']
        return {'mode': mode, 'passed': True, 'operations': 2, 'native_reads': 4}
    for i in range(6):
        operation = read(directory / f'operation-{i}.json')
        facts = operation['result']
        assert operation['phase'] == 'terminal' and operation['outcomes']['execution'] == 'completed' and operation['outcomes']['retention'] == 'retained'
        assert operation['quarantined'] is False and operation['coordination_domain_ref'] == 'coordination-unknown'
        assert all(operation['declared_effects'].values()), 'aggregate effects'
        assert facts['context'] == operation['context']
        identity = facts['native_identity']
        assert identity['verification'] == 'unverified'
        assert all(identity[k] is None for k in ['artifact_sha256', 'process_generation', 'debugger_generation', 'verification_basis_ref']), 'native identity upgrade'
        ref = 'mixed-a' if i < 2 else 'rea-b' if i == 2 else 'component-c'
        capsule(read(directory / f'representation-{i}.json'), operation['context'], operation['capability']['alias'], ref, facts)
        if operation['capability']['alias'] == 'runtime_modules_observe':
            expected = 'partial' if mode == 'partial' or i == 1 and mode in ['changed', 'no-target'] else 'unknown'
            assert facts['coverage']['completeness'] == expected and facts['coverage']['omitted_count'] is None, 'truthful coverage'
            if mode in ['normal', 'partial']:
                assert [m['size_bytes'] for m in facts['modules']] == (['8192', '12288'] if mode == 'normal' else ['8192'])
            if mode in ['changed', 'no-target'] and i == 1:
                assert facts['context_validity'] == ('changed' if mode == 'changed' else 'unknown')
    if mode == 'real':
        browser = read(directory / 'host/browser.json')
        assert browser['passed'] and browser['actual_native_pid'] == report['expected_pid'] == '1888'
        assert browser['mixed_realization'] and browser['web_model_gateway_urca_rea_native_model_answer'] and browser['existing_docker_selector']
        assert browser['browser_errors'] == [] and browser['retained_follow_up_without_reobserve'] and browser['refreshed_during_running_turn']
        assert [browser[k] for k in ['revision_denial', 'cross_flow_denial', 'caller_endpoint_denial']] == [409, 403, 400]
        turn = read(directory / 'host/first-turn.json')['turns'][0]
        assert turn['state'] == 'completed' and len(turn['steps']) == 2
        assert {s['tool'] for s in turn['steps']} == {'runtime_status_observe', 'runtime_modules_observe'}
        for step in turn['steps']:
            op = step['operation']
            assert op['result']['source']['realization_ref'] == 'mixed-a'
            assert op['operation_ref'] in turn['answer'] and op['evidence_ref'] in turn['answer'] and step['delivery']['untrusted']
        assert all(word in turn['answer'] for word in ['1888', 'paused', 'pentagi-rea-observe-x64.exe', 'unverified'])
    return {'mode': mode, 'passed': True, 'operations': 6, 'native_reads': report['native_reads']}


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('directory', type=Path)
    parser.add_argument('--binary-sha256')
    args = parser.parse_args()
    print(json.dumps(verify(args.directory, args.binary_sha256), indent=2))
