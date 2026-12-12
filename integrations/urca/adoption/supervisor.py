"""Owned local processes with bounded startup, no replay and no restart loop."""
import json
import http.client
import os
from pathlib import Path
import secrets
import select
import signal
import socket
import subprocess
import time

from configuration import check, check_inputs
from private import Lock, directory, private_bytes, strict, write
from release import sha


def identity(pid):
    path = Path('/proc') / str(pid)
    info = path.stat()
    fields = (path / 'stat').read_text().rsplit(') ', 1)[1].split()
    return {'pid': pid, 'start_ticks': fields[19], 'uid': info.st_uid}


def matches(row):
    try:
        if (Path('/proc') / str(row['pid']) / 'stat').read_text().rsplit(') ', 1)[1].split()[0] == 'Z':
            return False
        return identity(row['pid']) == row and row['uid'] == os.getuid()
    except (OSError, KeyError):
        return False


def owner(root):
    row = strict(root / 'runtime-pid.json')
    assert row['root'] == str(root), 'supervisor belongs to another installation'
    if not matches(row['process']):
        return None
    try:
        command = (Path('/proc') / str(row['process']['pid']) / 'cmdline').read_bytes()
    except FileNotFoundError:
        return None
    if not matches(row['process']):
        return None
    assert sha(command) == row['command_sha256'], 'supervisor command identity changed'
    return row['process']


def ready(port, child, seconds=20):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        assert child.poll() is None, 'owned service exited during startup'
        try:
            with socket.create_connection(('127.0.0.1', port), .2):
                return
        except OSError:
            time.sleep(.05)
    raise AssertionError('owned service readiness deadline')


def free(port):
    with socket.socket() as probe:
        probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        probe.bind(('127.0.0.1', port))


def serve(root, generation_id, qualification_only):
    children, logs, container = [], [], None
    ending = False
    def requested(*_):
        nonlocal ending
        ending = True
    signal.signal(signal.SIGTERM, requested); signal.signal(signal.SIGINT, requested)
    with Lock(root / 'runtime'):
        generation = check(root, generation_id); spec = generation['spec']; release = Path(generation['release_directory']); selected = root / 'generations' / generation_id
        write(root / 'runtime-pid.json', {'root': str(root), 'process': identity(os.getpid()), 'command_sha256': sha(Path('/proc/self/cmdline').read_bytes())})
        env = {'PATH': '/usr/bin:/bin', 'HOME': str(root), 'LC_ALL': 'C.UTF-8'}
        status = {'version': 1, 'state': 'starting', 'generation_id': generation_id, 'qualification_only': qualification_only, 'supervisor': identity(os.getpid()), 'processes': {}}
        def publish():
            write(root / 'run.json', status)
        def start(name, command, extra=None, pipe=False):
            directory(root / 'logs'); path = root / 'logs' / (name + '.log')
            fd = os.open(path, os.O_CREAT | os.O_WRONLY | os.O_APPEND | os.O_NOFOLLOW, 0o600); log = os.fdopen(fd, 'ab'); logs.append(log)
            child = subprocess.Popen(command, env={**env, **(extra or {})}, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE if pipe else log, stderr=log, start_new_session=True)
            children.append((name, child, identity(child.pid))); status['processes'][name] = children[-1][2]; publish(); return child
        publish()
        try:
            for port in spec['ports'].values():
                free(port)
            for ref, path in spec['external_profiles'].items():
                config = strict(path); free(config['port'])
                child = start('rea-' + ref, [str(release / 'bin/node'), str(release / 'runtime/rea/scripts/rea-x64dbg-lab.mjs'), '--config', path], pipe=True)
                raw = b''; deadline = time.monotonic() + 12
                while b'\n' not in raw:
                    assert child.poll() is None and time.monotonic() < deadline and len(raw) <= 65536, 'external readiness failed'
                    if select.select([child.stdout], [], [], .1)[0]:
                        part = os.read(child.stdout.fileno(), 4096); assert part, 'external readiness missing'; raw += part
                reply = json.loads(raw.split(b'\n', 1)[0]); assert reply['endpoint'] == f"http://127.0.0.1:{config['port']}/mcp" and reply['native_identity'] == 'unverified'
            domain = start('domain', [str(release / 'bin/urcaextend'), '--providers', str(selected / 'providers.json'), '--state', str(root / 'domain'), '--installation', spec['installation'], '--listen', '127.0.0.1:' + str(spec['ports']['edge']), '--domain', '127.0.0.1:' + str(spec['ports']['domain']), '--gateway', 'http://127.0.0.1:' + str(spec['ports']['gateway']) + '/mcp'])
            ready(spec['ports']['domain'], domain, 30)
            bootstrap = root / 'bootstrap.json'
            bootstrap_sha = sha(private_bytes(spec['bootstrap_file']))
            if bootstrap.exists():
                previous = strict(bootstrap); assert previous['state'] == 'complete' and previous['sha256'] == bootstrap_sha, 'bootstrap incomplete or changed; operator review required'
            else:
                write(bootstrap, {'state': 'started', 'sha256': bootstrap_sha})
                class Unix(http.client.HTTPConnection):
                    def connect(self):
                        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM); self.sock.settimeout(5); self.sock.connect(str(root / 'domain/management.sock'))
                for command in strict(spec['bootstrap_file'])['commands']:
                    connection = Unix('unix'); connection.request('POST', '/v1/commands', json.dumps({'protocol': 'urca-management-v1', 'request_ref': 'adoption-bootstrap', 'command': command}), {'Content-Type': 'application/json'}); response = connection.getresponse(); value = json.loads(response.read(65537)); connection.close(); assert value['status'] == 'accepted', 'private bootstrap refused'
                write(bootstrap, {'state': 'complete', 'sha256': bootstrap_sha})
            key = private_bytes(spec['gateway_session_key_file'], 4096).decode().strip()
            gateway = start('gateway', [str(release / 'bin/agentgateway'), '-f', str(selected / 'gateway.json')], {'SESSION_KEY': key})
            ready(spec['ports']['gateway'], gateway)
            app_env = strict(selected / 'app-env.json')
            if spec['host_mode'] == 'native':
                host = start('host', [str(release / 'bin/pentagi')], app_env); ready(spec['ports']['web'], host)
            else:
                image = json.loads(subprocess.check_output(['docker', 'image', 'inspect', spec['image_id']]))[0]
                assert image['Id'] == spec['image_id'] and image['Config']['Labels']['org.pentagi.urca.release'] == generation['release_id'], 'image identity mismatch'
                assert image['Config']['Labels']['org.pentagi.urca.host-sha256'] == sha((release / 'bin/pentagi').read_bytes())
                container = 'urca-' + sha(str(root).encode())[:16]
                nonce = secrets.token_hex(16); status['container'] = {'name': container, 'nonce': nonce}
                command = ['docker', 'run', '--rm', '--name', container, '--label', 'org.pentagi.urca.owner=' + nonce, '--network', 'host', '--read-only', '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges', '--log-driver', 'none', '--memory', '1536m', '--pids-limit', '256', '--user', str(os.getuid()) + ':' + str(os.getgid()), '--group-add', str(Path('/var/run/docker.sock').stat().st_gid), '--tmpfs', '/tmp:rw,nosuid,nodev,size=64m', '--mount', f'type=bind,src={release},dst={release},readonly', '--mount', 'type=bind,src=/var/run/docker.sock,dst=/var/run/docker.sock']
                for name in ['hoststate', 'appdata', 'work']:
                    path = root / name; command += ['--mount', f'type=bind,src={path},dst={path}']
                for path in sorted(set(spec['private_mounts']) | {str(selected / 'host.json')}):
                    command += ['--mount', f'type=bind,src={path},dst={path},readonly']
                for name, value in sorted(app_env.items()):
                    command += ['--env', name]
                command += [spec['image_id']]
                host = start('host-docker', command, app_env); ready(spec['ports']['web'], host)
            status['state'] = 'ready'; publish()
            while not ending:
                assert all(child.poll() is None for _, child, _ in children), 'owned service exited; no automatic restart'
                check_inputs(root, generation)
                time.sleep(.2)
        except BaseException:
            status['state'] = 'failed'; status['reason'] = 'owned_service_failed_or_configuration_refused'; raise
        finally:
            if container:
                found = subprocess.run(['docker', 'inspect', container], capture_output=True, timeout=10)
                if found.returncode == 0:
                    value = json.loads(found.stdout)[0]
                    if value['Config']['Labels'].get('org.pentagi.urca.owner') == status['container']['nonce']:
                        subprocess.run(['docker', 'stop', '--time', '15', container], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=25)
            for name, child, owner in reversed(children):
                if child.poll() is None and matches(owner):
                    try:
                        os.killpg(child.pid, signal.SIGTERM)
                    except ProcessLookupError:
                        pass
                try:
                    child.wait(timeout=16)
                except subprocess.TimeoutExpired:
                    if matches(owner):
                        try:
                            os.killpg(child.pid, signal.SIGKILL)
                        except ProcessLookupError:
                            pass
                    child.wait(timeout=5)
            for log in logs:
                log.close()
            status['state'] = 'stopped' if status['state'] != 'failed' else 'failed'; status['owned_processes_stopped'] = all(c.poll() is not None for _, c, _ in children); status['native_control_attempted'] = False; publish()
