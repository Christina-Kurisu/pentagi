"""Inspect selected R4 credential/result sinks and preserve only reviewed public evidence."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import sqlite3

ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'integrations/urca/evidence/r4'


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', required=True, type=Path)
    args = parser.parse_args()
    root = args.root.resolve()
    secrets = []
    logs = []
    for installation in ['installation', 'fresh-installation']:
        selected = root / installation
        secrets += [(selected / 'domain-token').read_text().strip(), json.loads((selected / 'application.json').read_text())['COOKIE_SIGNING_SALT']]
        cleanup = json.loads((selected / 'cleanup.json').read_text())
        assert cleanup['owned_processes_stopped'] and not cleanup['provider_or_vm_stop_requested']
        logs += list((selected / 'logs').glob('*.log'))
    secrets.append((root / 'lifecycle-final/token').read_text().strip())
    secrets.append(json.loads(Path('/tmp/urca-r3-qualified/login.json').read_text())['password'])
    logs += [root / 'lifecycle-final/domain.log']
    public = [p for p in BASE.rglob('*') if p.is_file() and p.suffix != '.pyc' and 'predecessor-sources' not in p.parts]
    for path in public + logs:
        raw = path.read_bytes()
        assert not any(secret.encode() in raw for secret in secrets), 'credential marker: ' + str(path)
        assert not re.search(rb'eyJ[A-Za-z0-9_-]{15,}\.[A-Za-z0-9_-]{15,}\.[A-Za-z0-9_-]{15,}', raw), 'JWT candidate: ' + str(path)
    for path in logs:
        assert b'return a1 ^ 0x51A1u' not in path.read_bytes(), 'research body in operational log'
    release_receipt = json.loads((BASE / 'release.json').read_text())
    release = ROOT / release_receipt['release_directory']
    for path in release.rglob('*'):
        if path.is_file():
            assert not any(secret.encode() in path.read_bytes() for secret in secrets), 'credential in public package: ' + str(path)
    state = sqlite3.connect('file:' + str(root / 'installation/domain/state.db') + '?mode=ro', uri=True)
    assert state.execute("SELECT count(*) FROM records WHERE kind='file.operation'").fetchone()[0] == 1
    fresh = sqlite3.connect('file:' + str(root / 'fresh-installation/domain/state.db') + '?mode=ro', uri=True)
    assert fresh.execute("SELECT count(*) FROM records WHERE kind='file.operation'").fetchone()[0] == 0
    a = json.loads((BASE / 'browser-package.json').read_text())
    selected = json.loads((BASE / 'selected-package.json').read_text())
    for name in ['payload/pentagi', 'payload/localmodelqual', 'payload/agentgateway']:
        assert a['files'][name] == selected['files'][name]
    for name, entry in a['files'].items():
        if name.startswith('frontend/'):
            assert selected['files'][name] == entry
    assert selected['history_only_supported'] and not a['history_only_supported']
    receipt = {'passed': True, 'credential_marker_hits': 0, 'compact_jwt_hits_in_selected_captures_and_logs': 0, 'fixture_body_hits_in_operational_logs': 0, 'private_state_archived': False, 'whole_private_directories_copied': False, 'selected_package_has_no_known_credentials': True, 'retained_installation_operations': 1, 'fresh_installation_operations': 0, 'browser_application_and_frontend_payload_match_selected_package': True, 'history_capable_domain_qualified_separately': True, 'owned_services_stopped': True, 'vm_or_debugger_stop_requested': False, 'ordinary_deployment_modified': False, 'scope': 'selected public receipts, owned operational logs and known private markers across the public package; no global sink/VM attestation'}
    (BASE / 'audit.json').write_text(json.dumps(receipt, indent=2) + '\n')
    print(json.dumps(receipt))
