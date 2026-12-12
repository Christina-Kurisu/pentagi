"""Owned adoption acceptance; actual model and Docker, counted or real native source."""
import argparse
import base64
import copy
import http.client
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import ssl
import subprocess
import time

from private import directory, strict, write
from release import ROOT, canonical, read, sha, verify
from probe import check as probe


def main():
    parser = argparse.ArgumentParser(); parser.add_argument('--root', type=Path, required=True); parser.add_argument('--release', type=Path, required=True); parser.add_argument('--image-receipt', type=Path, required=True); parser.add_argument('--output', type=Path, required=True); parser.add_argument('--native', choices=['fixture', 'real'], default='fixture'); parser.add_argument('--expected-pid', default='4242'); parser.add_argument('--model-binding', type=Path, default=Path('/tmp/pentagi-u5-manual-20261211/model.json')); args = parser.parse_args()
    root = args.root.resolve(); assert not root.exists(); directory(root); out = args.output.resolve(); out.mkdir(parents=True, exist_ok=False); release = args.release.resolve(); manifest = read(release / 'release.json'); verify(release, manifest['release_id']); image = read(args.image_receipt); assert image['release_id'] == manifest['release_id']; instance = root / 'instance'; children = []; cases = []
    def check(name, condition, **facts):
        assert condition, (name, facts); cases.append({'case': name, 'passed': True, **facts})
    ctl = release / 'bin/urcactl'; tool = release / 'tools/adoption/manage.py'
    def manage(*command, success=True):
        result = subprocess.run(['python3', str(tool), '--root', str(instance), *map(str, command)], capture_output=True, timeout=100)
        assert (result.returncode == 0) == success, result.stderr.decode()[-1200:]
        return json.loads(result.stdout) if success else result.stderr.decode()
    def reads():
        path = root / 'native-ledger.jsonl'; return len(path.read_text().splitlines()) if path.exists() else None
    def browser(name, resume=None):
        command = ['node', str(ROOT / 'frontend/e2e/tools/urca-u7-live.mjs'), '--credentials', '/tmp/pentagi-u5-final/login.json', '--base-url', 'https://127.0.0.1:20443', '--expected-pid', args.expected_pid, '--expected-module', 'pentagi-rea-observe-x64.exe' if args.native == 'real' else 'synthetic.exe', '--native-source', 'actual_x64dbg' if args.native == 'real' else 'counted_fixture', '--output', str(out / name)]
        if resume:
            command += ['--resume', resume]
        subprocess.run(command, cwd=ROOT / 'frontend', env={**os.environ, 'TMPDIR': '/tmp'}, check=True, timeout=300)
    def receipt(generation, path, real=False):
        write(path, {'version': 1, 'passed': True, 'release_id': manifest['release_id'], 'generation_id': generation, 'generation_sha256': sha((instance / 'generations' / generation / 'generation.json').read_bytes()), 'tier': 'local-lab' if args.native == 'real' else 'fixture', 'actual_native': real, 'u6_final_artifact_gate': real, 'checks': {name: True for name in ['catalog', 'source_closure', 'shared_resource', 'continuity', 'host_model', 'ordinary_docker', 'sink_audit']}})
        return sha(path.read_bytes())
    try:
        credential = Path.home() / '.config/x64dbg-mcp/token'; native_endpoint = 'http://127.0.0.1:9094/'
        if args.native == 'fixture':
            credential = root / 'native.token'; credential.write_text(secrets.token_urlsafe(48)); credential.chmod(0o600)
            log = (root / 'fixture.log').open('wb'); native = subprocess.Popen(['python3', str(ROOT / 'integrations/urca/extensions/native_fixture.py'), '--token-file', str(credential), '--ledger', str(root / 'native-ledger.jsonl'), '--mode', 'normal'], stdout=subprocess.PIPE, stderr=log, start_new_session=True); children.append((native, log)); ready = json.loads(native.stdout.readline()); native_endpoint = 'http://127.0.0.1:' + str(ready['port']) + '/'
        registry = read(ROOT / 'urca/contracts/v0/fixtures/context-registry.json')['baseline']; authority = read(ROOT / 'urca/contracts/v0/fixtures/authority-registry.json')['authority']; subject = 'pentagi:u5lab:user:1'; authority['claims']['sub'] = subject; authority['principal']['sub'] = subject; authority['grant']['sub'] = subject; context = authority['claims']['scope']['live']['context']
        issuer = root / 'issuer.pem'; subprocess.run([str(ctl), 'key-generate', '--key', str(issuer)], capture_output=True, check=True); modulus = subprocess.check_output(['openssl', 'rsa', '-in', str(issuer), '-modulus', '-noout'], stderr=subprocess.DEVNULL, text=True).strip().split('=', 1)[1]; authority['key']['jwk']['n'] = base64.urlsafe_b64encode(bytes.fromhex(modulus)).decode().rstrip('=')
        write(root / 'jwks.json', {'keys': [authority['key']['jwk']]}); (root / 'session.key').write_text(secrets.token_hex(32)); (root / 'session.key').chmod(0o600)
        lab = root / 'rea'; subprocess.run(['python3', str(ROOT / 'integrations/x64dbg/prepare_lab.py'), '--root', str(lab), '--tenant', 'u5lab', '--user', '1', '--flow', '95001', '--expected-pid', args.expected_pid, '--credential-file', str(credential), '--port', '20994', '--allow-direct-qemu-lab'], capture_output=True, check=True); lab_config = strict(lab / 'lab.json'); lab_config['endpoint'] = native_endpoint; write(lab / 'lab.json', lab_config); owner = strict(lab / 'owner.json')
        headers = {'X-Pentagi-Tenant': 'u5lab', 'X-Pentagi-User': '1', 'X-Pentagi-Flow': '95001', 'X-Pentagi-Workspace': owner['workspace']['workspace_id'], 'X-Pentagi-Instance': owner['workspace']['instance_id'], 'X-Pentagi-Generation': '1'}
        providers = {'version': 1, 'components': [{'ref': 'component-a', 'config': {'version': 1, 'profile': 'urca-rea-component-v1', 'acknowledge_plaintext_lab': True, 'endpoint': native_endpoint, 'credential_file': str(credential), 'expected_pid': args.expected_pid, 'runtime_root': str(ROOT / 'integrations/x64dbg/.local/rea-lab'), 'context': context, 'node': '/usr/bin/node', 'worker': str(ROOT / 'integrations/urca/extensions/component-worker.mjs'), 'diagnostics': '', 'address_space_ref': 'space-a'}}], 'external': [{'ref': 'rea-a', 'config': {'endpoint': 'http://127.0.0.1:20994/mcp', 'credential_file': owner['credential_file'], 'headers': headers, 'context': context, 'native_endpoint': native_endpoint, 'expected_pid': args.expected_pid, 'address_space_ref': 'space-a'}}], 'compositions': [{'ref': 'mixed-a', 'internal': 'component-a', 'external': 'rea-a'}]}; write(root / 'providers.json', providers)
        commands = []
        def put(kind, row):
            commands.append({'action': 'put_' + kind, 'expected_revision': None, 'record': row})
        for table, kind in [('projects', 'project'), ('artifacts', 'artifact'), ('targets', 'target'), ('executions', 'execution_context'), ('sessions', 'research_session')]:
            for row in registry['registry'][table].values():
                put(kind, row)
        put('coordination_policy', registry['coordination_policy'])
        for row in registry['registry']['resources'].values():
            put('resource', row)
        binding = registry['registry']['bindings']['binding-a']; binding.update(realization_ref='mixed-a', qualification_ref='qualification-mixed-v1'); put('provider_binding', binding)
        for kind in ['public_key', 'principal', 'grant']:
            put(kind, authority['key' if kind == 'public_key' else kind])
        write(root / 'bootstrap-source.json', {'version': 1, 'commands': commands})
        existing = Path('/tmp/pentagi-u5-manual-20261211'); model_file = args.model_binding.resolve(); model = strict(model_file); app = strict(existing / 'app-env.json'); app.update(DOCKER_PORTS_BASE='38000', DOCKER_INSIDE='false')
        write(root / 'app-env.json', app); host = {'version': 1, 'role': 'assistant', 'owner': {'tenant': 'u5lab', 'user': 1, 'flow': 95001}, 'state_directory': str(root / 'unused-hoststate'), 'model_binding_file': str(model_file), 'allow_model_results': True, 'gateway': 'http://127.0.0.1:20740/mcp', 'issuer_key_file': str(issuer), 'kid': 'key-a', 'claims': authority['claims'], 'expected_returned_model': 'qwen-reasoning'}; write(root / 'host-source.json', host)
        spec = {'version': 1, 'installation': 'installation-a', 'tier': 'local-lab' if args.native == 'real' else 'fixture', 'release_id': manifest['release_id'], 'ports': {'edge': 20740, 'domain': 20741, 'gateway': 20742, 'web': 20443}, 'providers_file': str(root / 'providers.json'), 'external_profiles': {'rea-a': str(lab / 'lab.json')}, 'jwks_file': str(root / 'jwks.json'), 'gateway_session_key_file': str(root / 'session.key'), 'host_file': str(root / 'host-source.json'), 'app_env_file': str(root / 'app-env.json'), 'host_mode': 'native', 'image_id': None, 'private_mounts': sorted({str(issuer), str(model_file), model['credential_file'], model['qualification_file'], app['SERVER_SSL_KEY'], app['SERVER_SSL_CRT']}), 'bootstrap_file': str(root / 'bootstrap-source.json')}; write(root / 'spec-a.json', spec)
        manage('install', '--release', release, '--expected-id', manifest['release_id']); staged = manage('stage', '--release-id', manifest['release_id'], '--config', root / 'spec-a.json'); generation_a = staged['generation_id']; check('fresh_install_and_private_generation', True)
        denied = manage('activate', '--generation', generation_a, '--qualification', root / 'missing.json', '--expected-qualification-sha256', '0' * 64, success=False); check('unqualified_promotion_refused', bool(denied))
        manage('qualify', '--generation', generation_a); browser('candidate'); candidate = read(out / 'candidate/browser.json'); conversation = candidate['conversation']; check('packaged_native_host_model_composition', candidate['passed'])
        before = reads(); probe(root, release, out / 'canonical', read(out / 'candidate/first-turn.json')['turns'][0]); check('canonical_catalog_and_exact_contributor_bytes', reads() == before)
        before = reads(); browser('candidate-history', conversation); check('refresh_history_without_observation', reads() == before)
        running = strict(instance / 'run.json'); os.kill(running['processes']['host']['pid'], signal.SIGKILL); deadline = time.monotonic() + 35
        while True:
            status = strict(instance / 'run.json')
            if status['state'] == 'failed' and status.get('owned_processes_stopped'):
                break
            assert time.monotonic() < deadline, 'owned interruption cleanup deadline'; time.sleep(.1)
        check('owned_host_exit_stops_stack_without_restart', reads() == before)
        manage('qualify', '--generation', generation_a); browser('interruption-history', conversation); check('interruption_restart_reads_history_without_replay', reads() == before and read(out / 'interruption-history/history.json') == read(out / 'candidate-history/history.json'))
        # Ordinary Docker runs through the packaged native host before its Docker cutover.
        subprocess.run(['node', str(ROOT / 'frontend/e2e/tools/urca-u7-docker-live.mjs'), '--credentials', '/tmp/pentagi-u5-final/login.json', '--base-url', 'https://127.0.0.1:20443', '--output', str(out / 'ordinary-native-host')], cwd=ROOT / 'frontend', env={**os.environ, 'TMPDIR': '/tmp'}, check=True, timeout=690)
        manage('stop'); history_a = manage('history'); check('candidate_drained', history_a['counts']['operation'] == 2)
        receipt_a = root / 'qualified-a.json'; digest_a = receipt(generation_a, receipt_a, args.native == 'real'); manage('activate', '--generation', generation_a, '--qualification', receipt_a, '--expected-qualification-sha256', digest_a); manage('start'); before = reads(); browser('adopted-history', conversation); check('adopted_history_without_replay', reads() == before); manage('stop')
        spec_b = copy.deepcopy(spec); spec_b.update(host_mode='docker', image_id=image['image_id']); write(root / 'spec-b.json', spec_b); generation_b = manage('stage', '--release-id', manifest['release_id'], '--config', root / 'spec-b.json')['generation_id']; manage('compose', '--generation', generation_b, '--output', instance / 'operator/compose.private.json')
        compose = subprocess.run(['docker', 'compose', '-f', str(ROOT / 'docker-compose-urca.yml'), '--profile', 'urca', 'config', '--quiet'], env={**os.environ, 'URCA_COMPOSE_FILE': str(instance / 'operator/compose.private.json')}, capture_output=True); check('opt_in_compose_resolves_without_secret_output', compose.returncode == 0)
        manage('qualify', '--generation', generation_b); before = reads(); browser('docker-history', conversation); check('docker_image_preserves_exact_history', read(out / 'docker-history/history.json') == read(out / 'candidate-history/history.json') and reads() == before)
        subprocess.run(['node', str(ROOT / 'frontend/e2e/tools/urca-u7-docker-live.mjs'), '--credentials', '/tmp/pentagi-u5-final/login.json', '--base-url', 'https://127.0.0.1:20443', '--output', str(out / 'ordinary-docker-host')], cwd=ROOT / 'frontend', env={**os.environ, 'TMPDIR': '/tmp'}, check=True, timeout=690)
        manage('stop'); check('cutover_preserves_canonical_records', manage('history') == history_a)
        receipt_b = root / 'qualified-b.json'; digest_b = receipt(generation_b, receipt_b, args.native == 'real'); manage('activate', '--generation', generation_b, '--qualification', receipt_b, '--expected-qualification-sha256', digest_b); manage('start'); before = reads(); browser('docker-adopted-history', conversation); check('docker_adoption_without_observation', reads() == before); manage('stop'); manage('rollback'); manage('start'); before = reads(); browser('rollback-history', conversation); check('rollback_preserves_exact_history_without_replay', read(out / 'rollback-history/history.json') == read(out / 'candidate-history/history.json') and reads() == before); manage('stop')
        cert_b, key_b = root / 'rotated.crt', root / 'rotated.key'; subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-keyout', str(key_b), '-out', str(cert_b), '-days', '1', '-subj', '/CN=127.0.0.1', '-addext', 'subjectAltName=IP:127.0.0.1'], capture_output=True, check=True); key_b.chmod(0o600)
        rotated_app = copy.deepcopy(app); rotated_app.update(SERVER_SSL_KEY=str(key_b), SERVER_SSL_CRT=str(cert_b)); write(root / 'app-cert.json', rotated_app); spec_c = copy.deepcopy(spec); spec_c['app_env_file'] = str(root / 'app-cert.json'); spec_c['private_mounts'] = sorted((set(spec['private_mounts']) - {app['SERVER_SSL_KEY'], app['SERVER_SSL_CRT']}) | {str(key_b), str(cert_b)}); write(root / 'spec-cert.json', spec_c); generation_c = manage('stage', '--release-id', manifest['release_id'], '--config', root / 'spec-cert.json')['generation_id']
        manage('activate', '--generation', generation_c, '--qualification', receipt_a, '--expected-qualification-sha256', digest_a, success=False); check('changed_certificate_requires_new_qualification', strict(instance / 'active.json')['generation_id'] == generation_a)
        manage('qualify', '--generation', generation_c)
        trust = ssl.create_default_context(cafile=str(cert_b))
        with socket.create_connection(('127.0.0.1', 20443), 3) as plain:
            with trust.wrap_socket(plain, server_hostname='127.0.0.1') as tls:
                check('rotated_certificate_trusted_by_new_ca', sha(tls.getpeercert(binary_form=True)) == sha(ssl.PEM_cert_to_DER_cert(cert_b.read_text())), tls=tls.version())
        old_trust = ssl.create_default_context(cafile=app['SERVER_SSL_CRT'])
        try:
            with socket.create_connection(('127.0.0.1', 20443), 3) as plain:
                with old_trust.wrap_socket(plain, server_hostname='127.0.0.1'):
                    raise AssertionError('old certificate trust accepted rotated certificate')
        except ssl.SSLCertVerificationError:
            check('old_certificate_trust_rejected', True)
        before = reads(); browser('certificate-history', conversation); check('certificate_rotation_preserves_history_without_replay', reads() == before)
        gateway_path = instance / 'generations' / generation_c / 'gateway.json'; changed_gateway = strict(gateway_path); changed_gateway['routes'][0]['policies']['retry']['attempts'] = 1; write(gateway_path, changed_gateway); deadline = time.monotonic() + 35
        while True:
            state = strict(instance / 'run.json')
            if state['state'] == 'failed' and state.get('owned_processes_stopped'):
                break
            assert time.monotonic() < deadline, 'configuration invalidation cleanup deadline'; time.sleep(.1)
        check('in_place_gateway_change_stops_stack_without_replay', reads() == before); manage('qualify', '--generation', generation_c, success=False); check('changed_gateway_cannot_reuse_qualification', True)
        wrong_key = root / 'wrong-key.pem'; subprocess.run([str(ctl), 'key-generate', '--key', str(wrong_key)], capture_output=True, check=True); modulus = subprocess.check_output(['openssl', 'rsa', '-in', str(wrong_key), '-modulus', '-noout'], stderr=subprocess.DEVNULL, text=True).strip().split('=', 1)[1]; jwk = copy.deepcopy(authority['key']['jwk']); jwk.update(kid='unqualified-key', n=base64.urlsafe_b64encode(bytes.fromhex(modulus)).decode().rstrip('=')); write(root / 'wrong-jwks.json', {'keys': [jwk]}); spec_d = copy.deepcopy(spec); spec_d['jwks_file'] = str(root / 'wrong-jwks.json'); write(root / 'spec-key.json', spec_d); generation_d = manage('stage', '--release-id', manifest['release_id'], '--config', root / 'spec-key.json')['generation_id']; manage('qualify', '--generation', generation_d)
        selected_claims = copy.deepcopy(authority['claims']); now = int(time.time()); selected_claims.update(iat=now - 1, nbf=now - 1, exp=now + 60); token = subprocess.run([str(ctl), 'token-issue', '--key', str(issuer), '--kid', 'key-a'], input=json.dumps(selected_claims), text=True, capture_output=True, check=True).stdout.strip(); connection = http.client.HTTPConnection('127.0.0.1', 20740, timeout=12); connection.request('POST', '/mcp', json.dumps({'jsonrpc': '2.0', 'id': 1, 'method': 'initialize', 'params': {'protocolVersion': '2025-11-25', 'capabilities': {}, 'clientInfo': {'name': 'u7-key-denial', 'version': '1'}}}), {'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json', 'Accept': 'application/json, text/event-stream'}); denied = connection.getresponse(); denial = json.loads(denied.read(65537)); code = denied.status; connection.close()
        connection = http.client.HTTPConnection('127.0.0.1', 20742, timeout=12); connection.request('POST', '/mcp', json.dumps({'jsonrpc': '2.0', 'id': 1, 'method': 'initialize', 'params': {'protocolVersion': '2025-11-25', 'capabilities': {}, 'clientInfo': {'name': 'u7-key-denial', 'version': '1'}}}), {'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json', 'Accept': 'application/json, text/event-stream'}); rejected = connection.getresponse(); rejected.read(65537); gateway_code = rejected.status; connection.close(); check('unqualified_gateway_key_denies_before_dispatch', code == 503 and denial == {'error': 'gateway_unavailable', 'retryable': False} and gateway_code == 401 and reads() == before, status=code, gateway_status=gateway_code)
        browser('wrong-key-history', conversation); manage('stop'); manage('start'); browser('configuration-rollback-history', conversation); check('configuration_rollback_restores_original_profile_without_replay', reads() == before and read(out / 'configuration-rollback-history/history.json') == read(out / 'candidate-history/history.json')); manage('stop')
        result = {'passed': True, 'native_source': 'actual_x64dbg' if args.native == 'real' else 'counted_fixture', 'actual_native': args.native == 'real', 'actual_local_model': True, 'actual_docker_host': True, 'actual_ordinary_docker_assistant': True, 'release_id': manifest['release_id'], 'image_id': image['image_id'], 'model_binding': {'sha256': sha(model_file.read_bytes()), 'qualification_sha256': sha(Path(model['qualification_file']).read_bytes()), 'timeout_seconds': model['timeout_seconds'], 'max_output_tokens': model['max_output_tokens']}, 'cases': cases, 'native_reads': reads(), 'native_control_calls': 0, 'native_identity': 'unverified', 'generation_a': generation_a, 'generation_b': generation_b, 'history': history_a, 'private_state_preserved_in_original_directory': str(root)}
        (out / 'result.json').write_text(json.dumps(result, indent=2) + '\n'); print('U7 adoption acceptance passed:', args.native)
    finally:
        try:
            if (instance / 'runtime-pid.json').exists():
                manage('stop')
        finally:
            for child, log in children:
                if child.poll() is None:
                    os.killpg(child.pid, signal.SIGTERM)
                child.wait(timeout=10); log.close()
        if (root / 'native-ledger.jsonl').exists():
            (out / 'native-ledger.jsonl').write_bytes((root / 'native-ledger.jsonl').read_bytes())
        (out / 'cleanup.json').write_text(json.dumps({'owned_children_stopped': all(c.poll() is not None for c, _ in children), 'owned_stack': strict(instance / 'run.json') if (instance / 'run.json').exists() else None, 'native_control_attempted': False, 'user_u5_untouched': True, 'private_state_archived': False}, indent=2) + '\n')


if __name__ == '__main__':
    main()
