"""Run an owned R3 app/gateway/domain lab with existing REA and the qualified model."""
import argparse
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import subprocess
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[3]


def private(path, value):
    path.write_text(json.dumps(value, indent=2) + '\n')
    path.chmod(0o600)


def free_port():
    with socket.socket() as selected:
        selected.bind(('127.0.0.1', 0))
        return selected.getsockname()[1]


def read_env(path):
    return {key: value.strip('"\'') for line in path.read_text().splitlines() if line and not line.startswith('#') and '=' in line for key, value in [line.split('=', 1)]}


def ready(process, url):
    for _ in range(300):
        assert process.poll() is None, 'Owned process exited; inspect its private log'
        try:
            with urllib.request.urlopen(url, timeout=1):
                return
        except urllib.error.HTTPError as error:
            if error.code in [401, 405]:
                return
        except OSError:
            pass
        time.sleep(0.1)
    raise RuntimeError('Owned service readiness timeout')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', required=True, type=Path)
    parser.add_argument('--readiness', required=True, type=Path)
    args = parser.parse_args()
    root = args.root.resolve()
    assert root.is_dir() and not (root / 'host.json').exists(), 'Use a newly prepared root; preserve old analysis state'
    os.umask(0o077)
    model_proof = json.loads((root / 'model-probe.json').read_text())
    assert model_proof['status'] == 'qualified' and model_proof['final_answer_verified'] and not model_proof['mcp_dispatched']
    (root / 'model-probe.json').chmod(0o600)
    selected = json.loads(args.readiness.read_text())
    status = selected['status']
    candidate = next(row for row in status['analysis_provider_candidates'] if row['provider']['id'] == 'ida')
    assert status['open'] is False and status['cleanup_pending'] is False and candidate['availability']['status'] == 'available' and candidate['availability']['diagnostics']['mode'] == 'headless'
    server = status['server_identity']['server']
    previous = json.loads((ROOT / 'integrations/urca/evidence/r2/selected-provider.json').read_text())
    previous.update(owner_ref='pentagi-r3lab-user1-flow96001', server_started_at=server['started_at'], server_path=server['command_path'])
    previous['context'] = {'project_ref': 'r3-owned-fixture', 'artifact_ref': 'r3-observe-x64', 'environment_ref': 'r3-windows-vm', 'provider_binding_ref': 'r3-rea-ida', 'binding_revision': '1'}
    private(root / 'provider.json', previous)
    (root / 'domain-token').write_text(secrets.token_hex(32) + '\n')
    old_model = json.loads((ROOT / 'integrations/x64dbg/.local/a13/model.json').read_text())
    descriptor = model_proof['connection']
    model = {**old_model, 'owner': {'tenant_id': 'r3lab', 'user_id': 1, 'flow_id': 96001, 'provider': 'custom'}, 'endpoint': descriptor['endpoint'], 'model': descriptor['requested_model'], 'qualification_file': str(root / 'model-probe.json'), 'timeout_seconds': 120, 'max_output_tokens': 4096}
    private(root / 'model.json', model)
    for name in ['hoststate', 'appdata', 'work']:
        (root / name).mkdir(mode=0o700)
    domain_port, gateway_port, app_port = free_port(), free_port(), free_port()
    private(root / 'host.json', {'version': 2, 'role': 'assistant', 'owner': {'tenant': 'r3lab', 'user': 1, 'flow': 96001}, 'state_directory': str(root / 'hoststate'), 'model_binding_file': str(root / 'model.json'), 'allow_model_results': True, 'gateway': f'http://127.0.0.1:{gateway_port}/mcp', 'expected_returned_model': descriptor['requested_model'], 'file_analysis': {'profile_id': 'urca-file-analysis-v1', 'credential_file': str(root / 'domain-token'), 'domain_owner_ref': previous['owner_ref'], 'context': previous['context'], 'artifact_label': 'pentagi-rea-observe-x64.exe', 'provider_label': 'Windows REA / headless IDA', 'procedure': 'FixtureProbe'}})
    gateway = json.loads((ROOT / 'integrations/urca/gateway/gateway.json').read_text())
    gateway['gateways']['urca']['port'] = gateway_port
    route = gateway['routes'][0]
    route['name'] = 'r3-canonical-file-http'
    route['policies'].pop('jwtAuth')
    route['backends'] = [{'host': f'127.0.0.1:{domain_port}'}]
    private(root / 'gateway.json', gateway)
    env = read_env(ROOT / 'integrations/x64dbg/.local/a13/app-final.env')
    info = json.loads(subprocess.check_output(['docker', 'inspect', 'pgvector'], timeout=10))[0]
    database = dict(item.split('=', 1) for item in info['Config']['Env'] if '=' in item)
    env.update(DATABASE_URL='postgres://' + urllib.parse.quote(database.get('POSTGRES_USER', 'pentagiuser'), safe='') + ':' + urllib.parse.quote(database['POSTGRES_PASSWORD'], safe='') + '@127.0.0.1:5432/' + database.get('POSTGRES_DB', 'pentagidb') + '?sslmode=disable', TENANT_ID='r3lab', DATA_DIR=str(root / 'appdata'), STATIC_DIR=str(root / 'fe'), URCA_ASSISTANT_CONFIG=str(root / 'host.json'), MCP_ENABLED='false', MCP_CONFIG_PATH='', MCP_LOCAL_MODEL_CONFIG_PATH='', DOCKER_HOST='unix:///var/run/docker.sock', DOCKER_SOCKET='/var/run/docker.sock', DOCKER_WORK_DIR=str(root / 'work'), DOCKER_PORTS_BASE='35000', SERVER_HOST='127.0.0.1', SERVER_PORT=str(app_port), SERVER_USE_SSL='false', PUBLIC_URL=f'http://127.0.0.1:{app_port}', COOKIE_SIGNING_SALT=secrets.token_hex(32))
    private(root / 'app-env.json', env)
    children = []
    def start(name, command, env=None):
        log = (root / (name + '.log')).open('ab')
        process = subprocess.Popen(command, cwd=ROOT, env=env, stdout=log, stderr=log, start_new_session=True)
        children.append((name, process, log))
        return process
    try:
        domain = start('domain', [str(root / 'urcafile'), '--state', str(root / 'domain'), '--config', str(root / 'provider.json'), '--token-file', str(root / 'domain-token'), '--listen', f'127.0.0.1:{domain_port}'])
        ready(domain, f'http://127.0.0.1:{domain_port}/mcp')
        routed = start('gateway', [str(ROOT / 'integrations/urca/.local/u032/work/target/x86_64-unknown-linux-gnu/release/agentgateway'), '-f', str(root / 'gateway.json')], {**os.environ, 'SESSION_KEY': secrets.token_hex(32)})
        ready(routed, f'http://127.0.0.1:{gateway_port}/mcp')
        app = start('app', [str(root / 'pentagi')], {**os.environ, **env})
        ready(app, f'http://127.0.0.1:{app_port}/api/v1/info')
        go = ROOT / 'integrations/x64dbg/.local/toolchains/go/bin/go'
        build_env = {**os.environ, 'GOTOOLCHAIN': 'local', 'GOPROXY': 'off', 'GOMODCACHE': str(ROOT / 'integrations/x64dbg/.local/go-work/pkg/mod'), 'GOCACHE': str(ROOT / 'integrations/urca/.local/go-cache')}
        subprocess.run([str(go), 'run', str(ROOT / 'integrations/urca/fileassistant/seed.go'), str(root / 'login.json'), str(root / 'seed.sql'), model['model']], cwd=ROOT / 'backend', env=build_env, check=True, stdout=subprocess.DEVNULL, timeout=60)
        with (root / 'seed.sql').open('rb') as sql:
            seeded = subprocess.run(['docker', 'exec', '-i', 'pgvector', 'psql', '-v', 'ON_ERROR_STOP=1', '-U', database.get('POSTGRES_USER', 'pentagiuser'), '-d', database.get('POSTGRES_DB', 'pentagidb')], stdin=sql, capture_output=True, timeout=15)
            assert seeded.returncode == 0, 'Isolated r3lab seed failed; credentials and SQL remain private'
        private(root / 'lab.json', {'ready': True, 'supervisor_pid':os.getpid(),'tenant': 'r3lab', 'flow': 96001, 'web': f'http://127.0.0.1:{app_port}', 'gateway': f'http://127.0.0.1:{gateway_port}/mcp', 'domain': f'http://127.0.0.1:{domain_port}/mcp', 'pids': {name: child.pid for name, child, _ in children}, 'model': model['model'], 'provider_started_at': server['started_at']})
        print(json.dumps({'ready': True, 'root': str(root), 'web': f'http://127.0.0.1:{app_port}'}), flush=True)
        def shutdown(*_):
            raise KeyboardInterrupt
        signal.signal(signal.SIGTERM, shutdown)
        while True:
            assert all(child.poll() is None for _, child, _ in children), 'Owned service exited'
            time.sleep(1)
    except KeyboardInterrupt:
        pass
    finally:
        for name, child, log in reversed(children):
            if child.poll() is None:
                os.killpg(child.pid, signal.SIGTERM)
            try:
                child.wait(timeout=30)
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL)
                child.wait(timeout=5)
            log.close()
        private(root / 'cleanup.json', {'owned_processes_stopped': all(child.poll() is not None for _, child, _ in children), 'vm_or_debugger_stopped': False, 'ordinary_application_modified': False, 'private_state_preserved': True})
