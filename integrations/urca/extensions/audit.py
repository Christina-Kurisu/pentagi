"""Audit qualification artifacts and the preserved local user test instance."""
import hashlib
import json
from pathlib import Path
import re
import socket

from check_evidence import ROOT, read


def main():
    evidence = ROOT / 'integrations/urca/evidence/u6'
    private = Path('/tmp/pentagi-u5-manual-20261211')
    before = read(evidence / 'user-profile-before-closure.json')
    for row in before['processes'].values():
        stat = (Path('/proc') / str(row['pid']) / 'stat').read_text().split()
        assert stat[21] == row['start_ticks'], 'user service replaced'
    for name, expected in before['config_sha256'].items():
        assert hashlib.sha256((private / name).read_bytes()).hexdigest() == expected, 'user configuration changed'
    assert read(private / 'provider.json')['expected_pid'] == '8480'
    listeners = {}
    for port in [18443, 18740, 18741, 18742, 19443, 19740, 19741, 19742]:
        try:
            with socket.create_connection(('127.0.0.1', port), .5):
                listeners[str(port)] = True
        except OSError:
            listeners[str(port)] = False
    assert all(listeners[str(p)] for p in [18443, 18740, 18741, 18742]), 'user listener unavailable'
    assert not any(listeners[str(p)] for p in [19443, 19740, 19741, 19742]), 'owned extension listener remains'
    markers = [(Path.home() / '.config/x64dbg-mcp/token').read_text().strip(), read(Path('/tmp/pentagi-u5-final/login.json'))['password']]
    model = read(private / 'model.json')
    markers.append(Path(model['credential_file']).read_text().strip())
    for key, value in read(private / 'app-env.json').items():
        if re.search(r'PASSWORD|SECRET|SALT|API_KEY|TOKEN', key) and isinstance(value, str) and len(value) >= 8:
            markers.append(value)
    private_hits = jwt_hits = files = 0
    for path in evidence.rglob('*'):
        if not path.is_file() or path.suffix == '.png' or path.name == 'privacy-cleanup.json':
            continue
        raw = path.read_bytes(); files += 1
        private_hits += sum(marker.encode() in raw for marker in set(markers) if len(marker) >= 8)
        jwt_hits += len(re.findall(rb'eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{20,}\.[A-Za-z0-9_-]{20,}', raw))
    assert private_hits == jwt_hits == 0, 'private value in qualification artifacts'
    report = {'passed': True, 'files_checked': files, 'private_marker_hits': private_hits, 'compact_jwt_hits': jwt_hits, 'user_processes_and_configuration_preserved': True, 'user_native_binding_unchanged': '8480', 'listeners': listeners, 'owned_extension_listeners_stopped': True, 'private_root_archived': False, 'native_control_attempted': False}
    (evidence / 'privacy-cleanup.json').write_text(json.dumps(report, indent=2) + '\n')
    print('U6 privacy, cleanup and preserved user profile passed')


if __name__ == '__main__':
    main()
