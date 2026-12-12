"""Independent canonical and exact contributor proof against the owned package."""
import base64
import copy
import http.client
import importlib.util
import json
from pathlib import Path
import subprocess
import time

from private import strict
from release import ROOT, canonical, read, sha


def check(root, release, output, turn):
    output.mkdir(parents=True, exist_ok=False)
    host = strict(root / 'host-source.json'); claims = copy.deepcopy(host['claims']); now = int(time.time()); claims.update(iat=now - 1, nbf=now - 1, exp=now + 180)
    token = subprocess.run([str(release / 'bin/urcactl'), 'token-issue', '--key', host['issuer_key_file'], '--kid', host['kid']], input=json.dumps(claims), text=True, capture_output=True, check=True).stdout.strip()
    session = None
    def rpc(method, params):
        headers = {'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json', 'Accept': 'application/json, text/event-stream'}
        if session:
            headers.update({'Mcp-Session-Id': session, 'Mcp-Protocol-Version': '2025-11-25'})
        connection = http.client.HTTPConnection('127.0.0.1', 20740, timeout=15); connection.request('POST', '/mcp', json.dumps({'jsonrpc': '2.0', 'id': 1, 'method': method, 'params': params}), headers); response = connection.getresponse(); raw = response.read(65537); response_headers = dict(response.getheaders()); code = response.status; connection.close(); assert code == 200 and len(raw) <= 65536
        return json.loads(raw), response_headers
    initialized, headers = rpc('initialize', {'protocolVersion': '2025-11-25', 'capabilities': {}, 'clientInfo': {'name': 'u7-independent', 'version': '1'}})
    assert initialized['result']['protocolVersion'] == '2025-11-25'; session = next(value for name, value in headers.items() if name.lower() == 'mcp-session-id')
    catalog, _ = rpc('tools/list', {}); tools = catalog['result']['tools']; identities = read(release / 'contracts/catalog-u2.json')['capabilities']; assert len(tools) == 5
    for identity in identities:
        tool = next(item for item in tools if item['name'] == identity['alias']); expected = read(release / 'contracts/compiled' / identity['compiled_file']); expected['type'] = 'object'; assert tool['inputSchema'] == expected
        assert all(tool['_meta']['urca'][key] == value for key, value in identity.items()); assert tool['_meta']['urca']['input_projection_sha256'] == sha(canonical(expected))
    (output / 'catalog.json').write_text(json.dumps(catalog, indent=2) + '\n')
    def call(alias, arguments):
        value, _ = rpc('tools/call', {'name': alias, 'arguments': arguments}); assert not value['result'].get('isError'); return json.loads(value['result']['content'][0]['text'])
    spec = importlib.util.spec_from_file_location('u6_saved_checker', ROOT / 'integrations/urca/extensions/check_evidence.py'); checker = importlib.util.module_from_spec(spec); spec.loader.exec_module(checker)
    operations = []
    for i, step in enumerate(turn['steps']):
        known = step['operation']; operation = call('operation_get', {'context': {'project_ref': 'project-a'}, 'selector': {'client_operation_key': known['client_operation_key']}}); assert operation['operation_ref'] == known['operation_ref'] and operation['evidence_ref'] == known['evidence_ref']; assert operation['outcomes']['execution'] == 'completed' and operation['outcomes']['retention'] == 'retained'
        raw = b''; offset = '0'; representation = expected_sha = None
        while True:
            arguments = {'context': {'project_ref': 'project-a'}, 'evidence_ref': operation['evidence_ref'], 'offset_bytes': offset, 'limit_bytes': 4096}
            if representation:
                arguments.update(representation_ref=representation, expected_sha256=expected_sha)
            page = call('evidence_read', arguments); raw += base64.b64decode(page['data_base64'], validate=True); representation = page['representation_ref']; expected_sha = page['content_sha256']; offset = page['next_offset_bytes']
            if offset is None:
                break
        assert sha(raw) == expected_sha
        checker.capsule(json.loads(raw), operation['context'], operation['capability']['alias'], 'mixed-a', operation['result'])
        assert operation['result']['native_identity']['verification'] == 'unverified'
        if step['tool'] == 'runtime_modules_observe':
            assert operation['result']['coverage']['completeness'] in ['unknown', 'partial']
        (output / f'representation-{i}.json').write_bytes(raw); (output / f'operation-{i}.json').write_text(json.dumps(operation, indent=2) + '\n'); operations.append({'operation_ref': operation['operation_ref'], 'evidence_ref': operation['evidence_ref'], 'sha256': sha(raw), 'bytes': len(raw)})
    assert len(operations) == 2
    result = {'passed': True, 'canonical_tools': 5, 'exact_source_closure': True, 'new_observations': 0, 'operations': operations}; (output / 'probe.json').write_text(json.dumps(result, indent=2) + '\n'); return result
