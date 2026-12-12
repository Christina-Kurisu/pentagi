"""Admit scoped public R3 receipts after owned-service cleanup; never archive private state."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import sqlite3

ROOT = Path(__file__).resolve().parents[3]


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', required=True, type=Path)
    args = parser.parse_args()
    root = args.root.resolve()
    output = ROOT / 'integrations/urca/evidence/r3'
    cleanup = json.loads((root / 'cleanup.json').read_text())
    assert cleanup['owned_processes_stopped'] and not cleanup['vm_or_debugger_stopped']
    state = sqlite3.connect('file:' + str(root / 'domain/state.db') + '?mode=ro', uri=True)
    operations = state.execute("SELECT body FROM records WHERE kind='file.operation'").fetchall()
    assert len(operations) == 1
    operation = json.loads(operations[0][0])
    assert operation['phase'] == 'terminal' and operation['cleanup'] == 'confirmed' and operation['outcomes']['execution'] == 'completed'
    before = json.loads((root / 'operation-count-before-retained.json').read_text())['count']
    assert before == len(operations) == 1
    secrets = [(root / 'domain-token').read_text().strip(), json.loads((root / 'login.json').read_text())['password'], json.loads((root / 'app-env.json').read_text())['COOKIE_SIGNING_SALT']]
    selected = [path for directory in ['browser', 'canonical'] for path in (output / directory).iterdir() if path.is_file()]
    logs = [root / (name + '.log') for name in ['app', 'domain', 'gateway']]
    for path in selected + logs:
        raw = path.read_bytes()
        assert not any(value.encode() in raw for value in secrets), 'credential in selected export/log: ' + str(path)
        assert not re.search(rb'eyJ[A-Za-z0-9_-]{15,}\.[A-Za-z0-9_-]{15,}\.[A-Za-z0-9_-]{15,}', raw), 'JWT candidate: ' + str(path)
    for path in logs:
        assert b'return a1 ^ 0x51A1u' not in path.read_bytes(), 'research result in operational log'
    gateway = json.loads((root / 'gateway.json').read_text())
    route = gateway['routes'][0]
    assert route['policies']['retry']['attempts'] == 0 and route['policies']['backendAuth'] == {'passthrough': {}} and 'mcp' not in route['backends'][0]
    assert gateway['config']['logging']['database']['enabled'] is False and gateway['frontendPolicies']['accessLog']['filter'] == 'false'
    artifacts = {}
    for name in ['pentagi', 'urcafile']:
        path = root / name
        artifacts[name] = {'sha256': hashlib.sha256(path.read_bytes()).hexdigest(), 'bytes': path.stat().st_size}
    artifacts['frontend'] = {str(path.relative_to(root / 'fe')): hashlib.sha256(path.read_bytes()).hexdigest() for path in (root / 'fe').rglob('*') if path.is_file()}
    (output / 'artifacts.json').write_text(json.dumps(artifacts, indent=2) + '\n')
    receipt = {'passed': True, 'canonical_operations_after_browser': before, 'canonical_operations_after_retained_client': len(operations), 'operation_ref': operation['operation_ref'], 'credential_marker_hits': 0, 'compact_jwt_hits': 0, 'research_body_hits_in_selected_service_logs': 0, 'owned_services_stopped': True, 'vm_or_debugger_stopped': False, 'ordinary_application_modified': False, 'private_state_archived': False, 'model_messages_exported': False, 'scope': 'selected benign-fixture SDK/browser exports and owned service logs; private state retained locally', 'admitted_files': {str(path.relative_to(output)): hashlib.sha256(path.read_bytes()).hexdigest() for path in selected}}
    (output / 'audit.json').write_text(json.dumps(receipt, indent=2) + '\n')
    print(json.dumps({'passed': True, 'canonical_operations': 1, 'credential_marker_hits': 0, 'owned_services_stopped': True}))
