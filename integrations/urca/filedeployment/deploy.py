"""Operate one explicit local provider-only installation; retain state outside releases."""
import argparse
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import signal
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request

sys.dont_write_bytecode = True

from package import canonical, sha, verify


def private(path):
    path = Path(path)
    assert path.is_absolute() and not path.is_symlink(), 'absolute private regular file required'
    descriptor = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    try:
        info = os.fstat(descriptor)
        assert info.st_uid == os.getuid() and info.st_mode & 0o077 == 0 and __import__('stat').S_ISREG(info.st_mode) and info.st_nlink == 1 and info.st_size <= 65536, 'private file owner/mode/size required'
        return os.read(descriptor, 65537)
    finally:
        os.close(descriptor)


def read(path):
    return json.loads(private(Path(path)))


def write(path, value):
    path = Path(path)
    temporary = path.with_name(path.name + '.new')
    fd = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    try:
        os.write(fd, canonical(value) + b'\n')
        os.fsync(fd)
    finally:
        os.close(fd)
    os.replace(temporary, path)


def checked(root):
    root = Path(root)
    assert root.is_absolute() and not root.is_symlink() and root.is_dir()
    info = root.stat()
    assert info.st_uid == os.getuid() and info.st_mode & 0o777 == 0o700, 'private installation directory required'
    record = read(root / 'deployment.json')
    verify(record['release'], record['release_id'])
    for name, expected in record['inputs'].items():
        assert Path(name).name == name and hashlib.sha256(private(root / name)).hexdigest() == expected, 'changed private installation input: ' + name
    return record


def initialize(root, release, identity, inputs):
    release = Path(release).resolve()
    manifest = verify(release, identity)
    source = read(inputs)
    assert set(source) == {'owner', 'provider', 'model_binding_file', 'application_env_file', 'expected_returned_model', 'procedure', 'artifact_label', 'provider_label', 'ports'}
    owner, provider = source['owner'], source['provider']
    assert set(owner) == {'tenant', 'user', 'flow'} and re.fullmatch(r'[a-z][a-z0-9_]{0,31}', owner['tenant']) and owner['user'] > 0 and owner['flow'] > 0
    model = read(source['model_binding_file'])
    assert model['owner'] == {'tenant_id': owner['tenant'], 'user_id': owner['user'], 'flow_id': owner['flow'], 'provider': 'custom'}
    private(Path(model['credential_file']))
    proof = read(model['qualification_file'])
    assert proof['status'] == 'qualified' and proof['final_answer_verified'] and not proof['mcp_dispatched']
    env = read(source['application_env_file'])
    assert env.get('TENANT_ID') == owner['tenant'] and 'DATABASE_URL' in env, 'application tenant must already be explicitly selected'
    assert provider['allow_analysis_process'] is True and provider['allow_analysis_workspace'] is True and provider['context']['project_ref']
    ports = source['ports']
    assert set(ports) == {'domain', 'gateway', 'web'} and all(type(port) is int and 1024 <= port <= 65535 for port in ports.values()) and len(set(ports.values())) == 3
    root = Path(root)
    assert root.is_absolute() and not root.exists() and not root.resolve().is_relative_to(release), 'select a new private installation outside the release'
    root.mkdir(mode=0o700)
    for name in ['domain', 'history', 'data', 'logs', 'work']:
        (root / name).mkdir(mode=0o700)
    write(root / 'provider.json', provider)
    write(root / 'qualification.json', proof)
    model['qualification_file'] = str(root / 'qualification.json')
    write(root / 'model.json', model)
    token = root / 'domain-token'
    token.write_text(secrets.token_hex(32) + '\n')
    token.chmod(0o600)
    host = {'version': 2, 'role': 'assistant', 'owner': owner, 'state_directory': str(root / 'history'), 'model_binding_file': str(root / 'model.json'), 'allow_model_results': True, 'gateway': f"http://127.0.0.1:{ports['gateway']}/mcp", 'expected_returned_model': source['expected_returned_model'], 'file_analysis': {'profile_id': manifest['schema_profile'], 'credential_file': str(token), 'domain_owner_ref': provider['owner_ref'], 'context': provider['context'], 'artifact_label': source['artifact_label'], 'provider_label': source['provider_label'], 'procedure': source['procedure']}}
    write(root / 'assistant.json', host)
    gateway = {'config': {'adminAddr': 'off', 'statsAddr': 'off', 'readinessAddr': 'off', 'enableIpv6': False, 'workerThreads': 2, 'logging': {'level': 'warn', 'database': {'enabled': False}}}, 'frontendPolicies': {'accessLog': {'filter': 'false'}}, 'gateways': {'file': {'port': ports['gateway'], 'bindAddress': '127.0.0.1'}}, 'routes': [{'name': 'canonical-file', 'matches': [{'path': {'exact': '/mcp'}}], 'gateways': ['file'], 'policies': {'timeout': {'requestTimeout': '10s', 'backendRequestTimeout': '10s', 'responseIdleTimeout': '10s'}, 'retry': {'attempts': 0}, 'backendAuth': {'passthrough': {}}}, 'backends': [{'host': f"127.0.0.1:{ports['domain']}"}]}]}
    write(root / 'gateway.json', gateway)
    env.update(TENANT_ID=owner['tenant'], DATA_DIR=str(root / 'data'), STATIC_DIR=str(release / 'frontend'), URCA_ASSISTANT_CONFIG=str(root / 'assistant.json'), SERVER_HOST='127.0.0.1', SERVER_PORT=str(ports['web']), SERVER_USE_SSL='false', PUBLIC_URL=f"http://127.0.0.1:{ports['web']}", COOKIE_SIGNING_SALT=secrets.token_hex(32), MCP_ENABLED='false', MCP_CONFIG_PATH='', MCP_LOCAL_MODEL_CONFIG_PATH='', DOCKER_WORK_DIR=str(root / 'work'))
    write(root / 'application.json', env)
    names = ['provider.json', 'qualification.json', 'model.json', 'domain-token', 'assistant.json', 'gateway.json', 'application.json']
    record = {'format': 'urca-file-installation-v1', 'owner': owner, 'release': str(release), 'release_id': identity, 'ports': ports, 'previous': [], 'inputs': {name: sha(root / name) for name in names}}
    write(root / 'deployment.json', record)
    return checked(root)


def process_identity(pid):
    try:
        raw = Path(f'/proc/{pid}/stat').read_text()
        fields = raw[raw.rfind(')') + 2:].split()
        if fields[0] == 'Z':
            return None
        return {'pid': pid, 'start_ticks': fields[19], 'boot': Path('/proc/sys/kernel/random/boot_id').read_text().strip()}
    except FileNotFoundError:
        return None


def signal_owned(identity, number):
    current = process_identity(identity['pid'])
    if current is None:
        return False
    assert current == identity, 'process identity changed; signal refused'
    descriptor = os.pidfd_open(identity['pid'])
    try:
        assert process_identity(identity['pid']) == identity
        signal.pidfd_send_signal(descriptor, number)
    finally:
        os.close(descriptor)
    return True


def ready(process, url):
    for _ in range(300):
        assert process.poll() is None, 'owned service exited; inspect private log'
        try:
            with urllib.request.urlopen(url, timeout=1):
                return
        except urllib.error.HTTPError as error:
            if error.code in [401, 405]:
                return
        except OSError:
            pass
        time.sleep(0.1)
    raise RuntimeError('owned service readiness timeout')


def run(root):
    root = Path(root)
    record = checked(root)
    lock = (root / 'supervisor.lock').open('a+b')
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    if (root / 'active.json').exists():
        old = read(root / 'active.json')
        assert not any(process_identity(item['pid']) is not None for item in [old['supervisor'], *old['children'].values()]), 'recorded processes still exist; use stop and inspect before restart'
    if (root / 'ready.json').exists():
        (root / 'ready.json').unlink()
    release = Path(record['release'])
    env = read(root / 'application.json')
    children = []
    active = {'release_id': record['release_id'], 'supervisor': process_identity(os.getpid()), 'children': {}}
    write(root / 'active.json', active)
    def start(name, args, environment=None):
        log = (root / 'logs' / (name + '.log')).open('ab')
        child = subprocess.Popen([str(release / 'bin' / name), *args], cwd=root, env=environment, stdout=log, stderr=log, start_new_session=True)
        children.append((name, child, log))
        active['children'][name] = process_identity(child.pid)
        write(root / 'active.json', active)
        return child
    def stop_signal(*_):
        raise KeyboardInterrupt
    signal.signal(signal.SIGTERM, stop_signal)
    try:
        domain = start('urcafile', ['--state', str(root / 'domain'), '--config', str(root / 'provider.json'), '--token-file', str(root / 'domain-token'), '--listen', f"127.0.0.1:{record['ports']['domain']}"])
        ready(domain, f"http://127.0.0.1:{record['ports']['domain']}/mcp")
        gateway = start('agentgateway', ['-f', str(root / 'gateway.json')], {**os.environ, 'SESSION_KEY': secrets.token_hex(32)})
        ready(gateway, f"http://127.0.0.1:{record['ports']['gateway']}/mcp")
        app = start('pentagi', [], {**os.environ, **env})
        ready(app, f"http://127.0.0.1:{record['ports']['web']}/api/v1/info")
        write(root / 'ready.json', {'ready': True, 'release_id': record['release_id'], 'web': env['PUBLIC_URL']})
        print(json.dumps({'ready': True, 'web': env['PUBLIC_URL'], 'release_id': record['release_id']}), flush=True)
        while True:
            assert all(child.poll() is None for _, child, _ in children), 'owned service failed; preserving state and stopping siblings'
            time.sleep(0.2)
    except KeyboardInterrupt:
        pass
    finally:
        for name, child, log in reversed(children):
            if child.poll() is None:
                signal_owned(active['children'][name], signal.SIGTERM)
            try:
                child.wait(timeout=35)
            except subprocess.TimeoutExpired:
                signal_owned(active['children'][name], signal.SIGKILL)
                child.wait(timeout=5)
            log.close()
        if (root / 'ready.json').exists():
            (root / 'ready.json').unlink()
        write(root / 'cleanup.json', {'owned_processes_stopped': all(child.poll() is not None for _, child, _ in children), 'provider_or_vm_stop_requested': False, 'state_preserved': True})


def stop(root):
    root = Path(root)
    checked(root)
    active = read(root / 'active.json')
    if signal_owned(active['supervisor'], signal.SIGTERM):
        for _ in range(200):
            if process_identity(active['supervisor']['pid']) is None:
                break
            time.sleep(0.2)
        else:
            raise RuntimeError('supervisor did not exit; inspect before further action')
    else:
        for identity in reversed(list(active['children'].values())):
            signal_owned(identity, signal.SIGTERM)
        for _ in range(200):
            if all(process_identity(identity['pid']) is None for identity in active['children'].values()):
                break
            time.sleep(0.2)
        else:
            raise RuntimeError('owned orphan cleanup unconfirmed')
        write(root / 'cleanup.json', {'owned_processes_stopped': True, 'provider_or_vm_stop_requested': False, 'state_preserved': True})
        if (root / 'ready.json').exists():
            (root / 'ready.json').unlink()


def select(root, release, identity):
    root = Path(root)
    record = checked(root)
    verify(release, identity)
    if (root / 'active.json').exists():
        active = read(root / 'active.json')
        assert all(process_identity(item['pid']) is None for item in [active['supervisor'], *active['children'].values()]), 'stop owned services before selecting a release'
    env = read(root / 'application.json')
    env['STATIC_DIR'] = str(Path(release).resolve() / 'frontend')
    record['previous'].append({'release': record['release'], 'release_id': record['release_id']})
    record['release'] = str(Path(release).resolve())
    record['release_id'] = identity
    write(root / 'application.json', env)
    record['inputs']['application.json'] = sha(root / 'application.json')
    write(root / 'deployment.json', record)
    return checked(root)


def status(root):
    root = Path(root)
    record = checked(root)
    live = False
    if (root / 'ready.json').exists() and (root / 'active.json').exists():
        active = read(root / 'active.json')
        identities = [active['supervisor'], *active['children'].values()]
        live = active['release_id'] == record['release_id'] and set(active['children']) == {'urcafile', 'agentgateway', 'pentagi'} and all(process_identity(item['pid']) == item for item in identities)
    return {'valid': True, 'release_id': record['release_id'], 'ready': live}


if __name__ == '__main__':
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest='command', required=True)
    for command in ['init', 'run', 'stop', 'status', 'select']:
        p = sub.add_parser(command)
        p.add_argument('--root', required=True, type=Path)
        if command in ['init', 'select']:
            p.add_argument('--release', required=True, type=Path)
            p.add_argument('--release-id', required=True)
        if command == 'init':
            p.add_argument('--inputs', required=True, type=Path)
    args = parser.parse_args()
    if args.command == 'init':
        record = initialize(args.root, args.release, args.release_id, args.inputs)
        print(json.dumps({'initialized': True, 'release_id': record['release_id']}))
    elif args.command == 'run':
        run(args.root)
    elif args.command == 'stop':
        stop(args.root)
        print(json.dumps({'stopped': True, 'state_preserved': True}))
    elif args.command == 'select':
        record = select(args.root, args.release, args.release_id)
        print(json.dumps({'selected': True, 'release_id': record['release_id'], 'state_preserved': True}))
    else:
        print(json.dumps(status(args.root)))
