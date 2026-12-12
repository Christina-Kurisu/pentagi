"""Disposable public payload and private configuration for adoption tests."""
import json
import os
import sqlite3
from pathlib import Path
import subprocess
import tempfile

from private import directory, write
from release import ROOT, canonical, sha


class Fixture:
    def __init__(self):
        self.temporary = tempfile.TemporaryDirectory(prefix='urca-u7-unit-')
        self.root = Path(self.temporary.name); self.instance = self.root / 'instance'; self.release = self.root / 'payload'; self.release.mkdir()
        library = self.root / 'lib.fixture'; library.write_bytes(b'qualified ABI fixture')
        names = ['bin/pentagi', 'bin/urcaextend', 'bin/urcactl', 'bin/agentgateway', 'bin/node', 'runtime/component-worker.mjs', 'templates/gateway.json', 'contracts/catalog-u2.json', 'host/fe/index.html']
        files = {}
        for name in names:
            path = self.release / name; path.parent.mkdir(parents=True, exist_ok=True)
            raw = (ROOT / 'integrations/urca/gateway/gateway.json').read_bytes() if name == 'templates/gateway.json' else name.encode()
            path.write_bytes(raw); path.chmod(0o555 if name.startswith('bin/') else 0o444); files[name] = {'sha256': sha(raw), 'bytes': len(raw), 'mode': 0o555 if name.startswith('bin/') else 0o444}
        sources = {name: '1' * 64 for name in ['urca/internal/adapters/sqlite/store.go', 'backend/pkg/urca/store.go', 'urca/contracts/v0/catalog-u2.json']}
        manifest = {'version': 1, 'platform': 'linux-x86_64', 'scope': 'local-observation-v1', 'journal_version': 1, 'files': files, 'host_libraries': {str(library): sha(library.read_bytes())}, 'source_inputs': sources}; self.release_id = sha(canonical(manifest)); manifest['release_id'] = self.release_id; (self.release / 'release.json').write_bytes(canonical(manifest) + b'\n'); (self.release / 'release.json').chmod(0o444)
        self.library = library
        self.context = {'project_ref': 'project-a', 'target_ref': 'target-a', 'execution_context_ref': 'execution-a', 'research_session_ref': 'session-a', 'provider_binding_ref': 'binding-a', 'context_revision': '3', 'binding_revision': '2'}
        for name in ['native.token', 'north.token', 'model.token', 'session.key']:
            (self.root / name).write_text('a' * 64); (self.root / name).chmod(0o600)
        cert, key = self.root / 'server.crt', self.root / 'server.key'
        subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-keyout', str(key), '-out', str(cert), '-days', '1', '-subj', '/CN=127.0.0.1', '-addext', 'subjectAltName=IP:127.0.0.1'], capture_output=True, check=True); cert.chmod(0o600); key.chmod(0o600)
        write(self.root / 'model-proof.json', {'fixture': True})
        write(self.root / 'model.json', {'endpoint': 'http://127.0.0.1:8080/v1', 'credential_file': str(self.root / 'model.token'), 'qualification_file': str(self.root / 'model-proof.json')})
        write(self.root / 'owner.json', {'credential_file': str(self.root / 'north.token')})
        write(self.root / 'lab.json', {'endpoint': 'http://127.0.0.1:12345/', 'expected_pid': '4242', 'port': 20994, 'credential_file': str(self.root / 'native.token'), 'owner_file': str(self.root / 'owner.json')})
        inside = {'endpoint': 'http://127.0.0.1:12345/', 'expected_pid': '4242', 'address_space_ref': 'space-a', 'context': self.context, 'credential_file': str(self.root / 'native.token')}
        outside = {'endpoint': 'http://127.0.0.1:20994/mcp', 'native_endpoint': 'http://127.0.0.1:12345/', 'expected_pid': '4242', 'address_space_ref': 'space-a', 'context': self.context, 'credential_file': str(self.root / 'north.token')}
        self.providers = {'version': 1, 'components': [{'ref': 'component-a', 'config': inside}], 'external': [{'ref': 'rea-a', 'config': outside}], 'compositions': [{'ref': 'mixed-a', 'internal': 'component-a', 'external': 'rea-a'}]}; write(self.root / 'providers.json', self.providers)
        self.host = {'version': 1, 'role': 'assistant', 'owner': {'tenant': 'fixture', 'user': 1, 'flow': 7}, 'allow_model_results': True, 'gateway': 'http://127.0.0.1:20740/mcp', 'claims': {'iss': 'urn:urca:authority:installation-a', 'aud': 'urn:urca:research-domain:installation-a', 'sub': 'pentagi:fixture:user:1'}, 'issuer_key_file': str(key), 'model_binding_file': str(self.root / 'model.json')}; write(self.root / 'host.json', self.host)
        self.app = {'TENANT_ID': 'fixture', 'DEBUG': 'false', 'SERVER_SSL_KEY': str(key), 'SERVER_SSL_CRT': str(cert)}; write(self.root / 'app.json', self.app)
        write(self.root / 'jwks.json', {'keys': []}); write(self.root / 'bootstrap.json', {'version': 1, 'commands': [{'action': 'put_project', 'record': {}, 'expected_revision': None}]})
        self.spec = {'version': 1, 'installation': 'installation-a', 'tier': 'fixture', 'release_id': self.release_id, 'ports': {'edge': 20740, 'domain': 20741, 'gateway': 20742, 'web': 20443}, 'providers_file': str(self.root / 'providers.json'), 'external_profiles': {'rea-a': str(self.root / 'lab.json')}, 'jwks_file': str(self.root / 'jwks.json'), 'gateway_session_key_file': str(self.root / 'session.key'), 'host_file': str(self.root / 'host.json'), 'app_env_file': str(self.root / 'app.json'), 'host_mode': 'native', 'image_id': None, 'private_mounts': sorted({str(key), str(cert), str(self.root / 'model.json'), str(self.root / 'model.token'), str(self.root / 'model-proof.json')}), 'bootstrap_file': str(self.root / 'bootstrap.json')}; write(self.root / 'spec.json', self.spec)

    def command(self, *arguments, success=True):
        result = subprocess.run(['python3', str(ROOT / 'integrations/urca/adoption/manage.py'), '--root', str(self.instance), *map(str, arguments)], capture_output=True, timeout=15)
        assert (result.returncode == 0) == success, result.stderr.decode()
        return json.loads(result.stdout) if success else result.stderr.decode()

    def stage(self, name='spec.json'):
        self.command('install', '--release', self.release, '--expected-id', self.release_id)
        return self.command('stage', '--release-id', self.release_id, '--config', self.root / name)['generation_id']

    def receipt(self, generation):
        path = self.root / ('receipt-' + generation + '.json')
        record = json.loads((self.instance / 'generations' / generation / 'generation.json').read_text())
        write(path, {'version': 1, 'release_id': self.release_id, 'generation_id': generation, 'generation_sha256': sha(canonical(record) + b'\n'), 'passed': True, 'tier': self.spec['tier'], 'actual_native': False, 'u6_final_artifact_gate': False, 'checks': {name: True for name in ['catalog', 'source_closure', 'shared_resource', 'continuity', 'host_model', 'ordinary_docker', 'sink_audit']}})
        return path, sha(path.read_bytes())

    def close(self):
        for path in self.root.rglob('*'):
            if path.is_file() and not path.is_symlink():
                path.chmod(0o600)
        self.temporary.cleanup()


def journal(f, phase='terminal', execution='completed', quarantine=False):
    path = directory(f.instance / 'domain'); (path / 'writer.lock').write_bytes(b''); (path / 'writer.lock').chmod(0o600)
    db = sqlite3.connect(path / 'state.db'); db.execute('PRAGMA user_version=1'); db.execute('CREATE TABLE IF NOT EXISTS records(kind TEXT,ref TEXT,body BLOB)'); db.execute('CREATE TABLE IF NOT EXISTS blobs(ref TEXT,body BLOB)'); db.execute('DELETE FROM records'); db.execute('DELETE FROM blobs'); db.execute('INSERT INTO records VALUES(?,?,?)', ('operation', 'known-operation', json.dumps({'phase': phase, 'quarantined': quarantine, 'outcomes': {'execution': execution}}).encode())); db.execute('INSERT INTO blobs VALUES(?,?)', ('known-evidence', b'exact opaque original bytes')); db.commit(); db.close(); (path / 'state.db').chmod(0o600)

