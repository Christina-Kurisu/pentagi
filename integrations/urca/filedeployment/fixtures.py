"""Small explicit deployment inputs for local unit checks."""
import json
import os
from pathlib import Path
import shutil

from package import build


def fixture(directory):
    directory = Path(directory)
    runtime = directory / 'runtime'
    runtime.mkdir()
    for name in ['pentagi', 'urcafile', 'localmodelqual', 'agentgateway']:
        shutil.copyfile('/bin/true', runtime / name)
        (runtime / name).chmod(0o755)
    (runtime / 'fe').mkdir()
    (runtime / 'fe/index.html').write_text('<html>fixture</html>')
    for name in ['notices', 'go-licenses', 'project-licenses']:
        (directory / name).mkdir()
        (directory / name / 'LICENSE').write_text('test fixture license')
    release = directory / 'release'
    identity = build(runtime, release, 'synthetic fixture only', directory / 'notices', directory / 'go-licenses', directory / 'project-licenses')
    private = directory / 'private'
    private.mkdir(mode=0o700)
    def save(name, value):
        path = private / name
        path.write_text(json.dumps(value))
        path.chmod(0o600)
        return path
    credential = private / 'model-token'
    credential.write_text('model-credential-fixture')
    credential.chmod(0o600)
    proof = save('proof.json', {'status': 'qualified', 'final_answer_verified': True, 'mcp_dispatched': False})
    owner = {'tenant': 'r4test', 'user': 1, 'flow': 41}
    model = save('model.json', {'owner': {'tenant_id': 'r4test', 'user_id': 1, 'flow_id': 41, 'provider': 'custom'}, 'credential_file': str(credential), 'qualification_file': str(proof), 'model': 'fixture-model'})
    app = save('application.json', {'TENANT_ID': 'r4test', 'DATABASE_URL': 'fixture-only'})
    provider = {'owner_ref': 'fixed-owner', 'context': {'project_ref': 'p', 'artifact_ref': 'a', 'environment_ref': 'vm', 'provider_binding_ref': 'b', 'binding_revision': '1'}, 'endpoint': 'http://127.0.0.1:8765/mcp', 'path': 'C:\\fixture.exe', 'sha256': 'a' * 64, 'server_started_at': 'instance-a', 'server_path': 'C:\\rea.mjs', 'registration_digest': 'b' * 64, 'allow_analysis_process': True, 'allow_analysis_workspace': True}
    inputs = save('inputs.json', {'owner': owner, 'provider': provider, 'model_binding_file': str(model), 'application_env_file': str(app), 'expected_returned_model': 'fixture-model', 'procedure': 'FixtureProbe', 'artifact_label': 'fixture.exe', 'provider_label': 'REA IDA', 'ports': {'domain': 18751, 'gateway': 18752, 'web': 18453}})
    return release, identity, inputs, directory / 'installation'
