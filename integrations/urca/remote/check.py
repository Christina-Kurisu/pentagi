"""Check retained R1 fixture analysis without contacting the provider."""
import argparse
import hashlib
import json
from pathlib import Path
import re


def read(path):
    return json.loads(path.read_text())


def value(directory, label):
    result = read(directory / (label + '.json'))
    assert not result.get('isError'), 'provider tool error'
    structured = result['structuredContent']
    assert 'error' not in structured, 'provider operation error'
    return structured['result'] if 'result' in structured else structured


def check(directory, target):
    expected = '623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1'
    selection = read(directory / 'selection.json')
    assert selection['server'] == {'name': 'rea', 'version': '7.1.0'}
    assert selection['target'] == target and selection['expected_sha256'] == expected
    names = [row['name'] for row in selection['selected_tools']]
    assert len(names) == 5 and set(names) == {'binary_session', 'open_binary', 'analyze_function', 'inspect_analysis_view', 'close_binary'}
    before, opened, after = value(directory, 'before'), value(directory, 'open'), value(directory, 'after')
    assert before['open'] is False and before['cleanup_pending'] is False
    assert before['server_identity']['package']['version'] == '7.1.0'
    assert re.match(r'^[A-Za-z]:\\', before['server_identity']['package']['root_path'])
    assert opened == {'path': target, 'sha256': expected, 'kind': 'executable', 'format': 'pe', 'architecture': 'x86_64'}
    bound = value(directory, 'opened')
    assert bound['analysis_provider_binding']['provider']['id'] == 'ida'
    assert bound['analysis_provider_binding']['analysis_profile']['parameters']['mode'] == 'headless'
    analysis = value(directory, 'analysis')
    assert analysis['operation'] == 'analyze_function' and analysis['parameters'] == {'procedure': 'FixtureProbe'}
    assert analysis['subject']['identity']['sha256'] == expected and analysis['subject']['local_path'] == target
    assert analysis['provider']['id'] == 'ida' and analysis['evidence_id'].startswith('ev_')
    assert analysis['analysis_profile']['parameters']['engine_version'] is None
    assert analysis['analysis_profile']['parameters']['upstream_distribution_version'] is None
    facts = analysis['normalized_result']
    assert facts['procedure']['name'] == 'FixtureProbe' and facts['procedure']['address'] == '0x140001000'
    assert re.search(r'return\s+a1\s*\^\s*0x51A1u\s*;', facts['pseudocode']), 'fixture XOR pseudocode fact'
    assert len(facts['assembly']) == 3
    assert re.fullmatch(r'0x140001002:\s*xor\s+eax,\s*51A1h', facts['assembly'][1]), 'fixture XOR instruction fact'
    assert facts['facet_availability']['pseudocode']['available'] is True
    assert facts['facet_availability']['callers']['available'] is False
    assert facts['facet_availability']['cfg']['available'] is False and analysis['relationship_coverage']['status'] == 'unknown'
    raw = analysis['raw_result']
    for label in ['metadata_before', 'metadata_after']:
        assert raw[label]['input_sha256'] == expected and raw[label]['auto_analysis_ready'] is True
        assert raw[label]['input_path'] != target and '\\rea-ida-' in raw[label]['input_path']
    queries = [row['arguments']['query'] for row in raw['observations']]
    assert queries == ['lookup_funcs', 'disasm', 'decompile', 'callees']
    assert raw['worker_backend'] == 'idat'
    assert all(row['tool'] == 'execute_python' for row in raw['observations'])
    summary = value(directory, 'retained-summary')
    assert summary['normalized_result']['parent_evidence_id'] == analysis['evidence_id']
    assert summary['normalized_result']['parent_digest'] == analysis['evidence_id'][3:]
    assert summary['evidence_links'] == [analysis['evidence_id']]
    assert summary['normalized_result']['summary']['counts']['callers'] is None
    assert value(directory, 'close') is None
    assert after['open'] is False and after['cleanup_pending'] is False
    cleanup = read(directory / 'cleanup.json')
    assert cleanup['owned_target_released'] is True and cleanup['previous_open'] is False
    assert cleanup['target_execution_requested'] is False and cleanup['debugger_control_requested'] is False
    calls = read(directory / 'calls.json')
    assert [row['label'] for row in calls] == ['before', 'open', 'opened', 'analysis', 'retained-summary', 'before-cleanup', 'close', 'after']
    assert [row['name'] for row in calls] == ['binary_session', 'open_binary', 'binary_session', 'analyze_function', 'inspect_analysis_view', 'binary_session', 'close_binary', 'binary_session']
    for row in calls:
        assert row['state'] == 'response_received' and 0 <= row['elapsed_ms'] < 180000
        response = read(directory / (row['label'] + '.json'))
        encoded = json.dumps(response, ensure_ascii=False, separators=(',', ':')).encode()
        assert hashlib.sha256(encoded).hexdigest() == row['response_sha256'], 'captured response changed'
    return {'passed': True, 'actual_vm_file_analysis': True, 'server': selection['server'], 'provider': 'ida', 'mode': 'headless', 'artifact_sha256': expected, 'target': target, 'procedure': 'FixtureProbe', 'procedure_address': '0x140001000', 'verified_fact': '32-bit argument XOR 0x51a1', 'evidence_id': analysis['evidence_id'], 'retained_evidence_read': True, 'owned_cleanup_confirmed_by_provider': True, 'target_executed': False, 'attached_ida_gui_save_or_close_requested': False, 'engine_version': analysis['analysis_profile']['parameters']['engine_version'], 'relationship_coverage': 'unknown', 'timings_ms': {row['label']: row['elapsed_ms'] for row in calls}, 'scope': 'saved provider SDK results; no new analysis or network calls'}


if __name__ == '__main__':
    parser = argparse.ArgumentParser(); parser.add_argument('directory', type=Path); parser.add_argument('--target', required=True); args = parser.parse_args()
    print(json.dumps(check(args.directory, args.target), indent=2))
