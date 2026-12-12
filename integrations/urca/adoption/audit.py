"""Audit only the selected owned deployment, public image and preserved user profile."""
import argparse
import io
import json
from pathlib import Path
import re
import secrets
import socket
import subprocess
import tarfile
import tempfile

from private import strict
from release import ROOT, read, sha, verify


def main():
    parser = argparse.ArgumentParser(); parser.add_argument('--root', type=Path, required=True); parser.add_argument('--run', type=Path, required=True); parser.add_argument('--release', type=Path, required=True); parser.add_argument('--image', required=True); parser.add_argument('--output', type=Path, required=True); args = parser.parse_args(); root = args.root.resolve(); instance = root / 'instance'; run = read(args.run / 'result.json'); release = args.release.resolve(); manifest = verify(release, run['release_id'])
    status = strict(instance / 'run.json'); assert status['owned_processes_stopped'] and status['state'] == 'stopped'
    markers = set()
    for path in [root / 'native.token', root / 'session.key', root / 'rea/northbound.token', Path.home() / '.config/x64dbg-mcp/token']:
        if path.is_file():
            markers.add(path.read_text().strip())
    markers.add(strict(Path('/tmp/pentagi-u5-final/login.json'))['password']); model = strict(Path('/tmp/pentagi-u5-manual-20261211/model.json')); markers.add(Path(model['credential_file']).read_text().strip())
    for name, value in strict(root / 'app-env.json').items():
        if re.search(r'PASSWORD|SECRET|SALT|API_KEY|TOKEN', name) and len(value) >= 8:
            markers.add(value)
    markers = {value.encode() for value in markers if len(value) >= 8}
    logs, private_hits, jwt_hits, native_hits = {}, 0, 0, 0
    for path in [*instance.glob('logs/*.log'), instance / 'supervisor.log']:
        raw = path.read_bytes(); hits = sum(marker in raw for marker in markers); tokens = len(re.findall(rb'eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{20,}\.[A-Za-z0-9_-]{20,}', raw)); bodies = sum(marker in raw for marker in [b'synthetic.exe', b'pentagi-rea-observe-x64.exe', b'original_capsule_base64', b'"instruction_pointer"'])
        logs[path.name] = {'bytes': len(raw), 'sha256': sha(raw), 'credential_marker_hits': hits, 'compact_jwt_hits': tokens, 'native_body_marker_hits': bodies}; private_hits += hits; jwt_hits += tokens; native_hits += bodies
    assert private_hits == jwt_hits == native_hits == 0, 'selected service log disclosure'
    artifact_hits = 0
    for path in args.run.rglob('*'):
        if path.is_file() and path.suffix != '.png':
            artifact_hits += sum(marker in path.read_bytes() for marker in markers)
    assert artifact_hits == 0, 'credential in published acceptance artifacts'
    image = json.loads(subprocess.check_output(['docker', 'image', 'inspect', args.image]))[0]; assert image['Id'] == args.image and image['Config']['Labels']['org.pentagi.urca.release'] == run['release_id']; assert image['Config']['Labels']['com.pentagi.version'] == 'ce'; assert all(value == 'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin' for value in image['Config'].get('Env') or [])
    name = 'urca-u7-image-audit-' + secrets.token_hex(6); container = subprocess.check_output(['docker', 'create', '--name', name, '--network', 'none', '--label', 'org.pentagi.urca.audit=true', args.image], text=True).strip(); image_hits = verified = 0
    try:
        with tempfile.TemporaryDirectory(prefix='urca-u7-public-image-') as temporary:
            archive = Path(temporary) / 'public-image.tar'; subprocess.run(['docker', 'export', '--output', str(archive), container], check=True, capture_output=True)
            with tarfile.open(archive) as tar:
                for member in tar:
                    if not member.isfile():
                        continue
                    raw = tar.extractfile(member).read(); image_hits += sum(marker in raw for marker in markers)
                    if member.name == 'opt/pentagi/bin/pentagi':
                        assert sha(raw) == manifest['files']['bin/pentagi']['sha256']; verified += 1
                    elif member.name.startswith('opt/pentagi/fe/'):
                        key = 'host/fe/' + member.name.removeprefix('opt/pentagi/fe/'); assert key in manifest['files'] and sha(raw) == manifest['files'][key]['sha256']; verified += 1
                    elif member.name.startswith('opt/pentagi/licenses/'):
                        key = 'licenses/' + member.name.removeprefix('opt/pentagi/licenses/'); assert key in manifest['files'] and sha(raw) == manifest['files'][key]['sha256']; verified += 1
            assert image_hits == 0 and verified > 500, 'public image disclosure or file mismatch'
    finally:
        subprocess.run(['docker', 'rm', container], check=True, capture_output=True)
    sandboxes = []
    for mode in ['ordinary-native-host', 'ordinary-docker-host']:
        flow = read(args.run / mode / 'docker.json')['flow']; name = 'u5lab-pentagi-terminal-' + flow; result = subprocess.run(['docker', 'inspect', name], capture_output=True)
        if result.returncode == 0:
            value = json.loads(result.stdout)[0]; assert not value['State']['Running'], 'owned test sandbox remains running'
            sandboxes.append({'flow': flow, 'container': value['Id'], 'image': value['Image'], 'stopped': True})
        else:
            sandboxes.append({'flow': flow, 'removed_by_finish_flow': True})
    user = Path('/tmp/pentagi-u5-manual-20261211'); before = read(ROOT / 'integrations/urca/evidence/u6/user-profile-before-closure.json')
    for row in before['processes'].values():
        assert (Path('/proc') / str(row['pid']) / 'stat').read_text().split()[21] == row['start_ticks'], 'user process replaced'
    for name, expected in before['config_sha256'].items():
        assert sha((user / name).read_bytes()) == expected, 'user configuration changed'
    listeners = {}
    for port in [18443, 18740, 18741, 18742, 20443, 20740, 20741, 20742, 20994]:
        try:
            with socket.create_connection(('127.0.0.1', port), .3):
                listeners[str(port)] = True
        except OSError:
            listeners[str(port)] = False
    assert all(listeners[str(p)] for p in [18443, 18740, 18741, 18742]) and not any(listeners[str(p)] for p in [20443, 20740, 20741, 20742, 20994])
    report = {'passed': True, 'credential_marker_hits': private_hits + artifact_hits + image_hits, 'compact_jwt_hits': jwt_hits, 'native_log_body_hits': native_hits, 'logs': logs, 'image_files_verified': verified, 'image_environment_keys': ['PATH'], 'image_audit_container_removed_without_starting': True, 'sandbox_cleanup': sandboxes, 'user_processes_and_configuration_preserved': True, 'listeners': listeners, 'owned_stack_stopped': True, 'private_state_preserved_in_original_directory': str(root), 'private_state_archived': False, 'native_control_attempted': False}
    args.output.write_text(json.dumps(report, indent=2) + '\n'); print('U7 selected logs/image/privacy/user-profile/owned-cleanup audit passed')


if __name__ == '__main__':
    main()
