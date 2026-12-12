"""Fixed local deployment admission; credentials remain private references."""
from pathlib import Path
import re
import ssl
import urllib.parse

from private import directory, private_bytes, public_certificate, strict, write
from release import canonical, read, sha, verify


def endpoint(value, suffix='/'):
    parsed = urllib.parse.urlsplit(value)
    assert parsed.scheme == 'http' and parsed.hostname == '127.0.0.1' and parsed.port and parsed.path == suffix and not parsed.query and not parsed.fragment and not parsed.username and not parsed.password, 'unqualified endpoint'
    assert value == f'http://127.0.0.1:{parsed.port}{suffix}', 'noncanonical endpoint'
    return parsed.port


def load(path):
    spec = strict(path)
    assert set(spec) == {'version', 'installation', 'tier', 'release_id', 'ports', 'providers_file', 'external_profiles', 'jwks_file', 'gateway_session_key_file', 'host_file', 'app_env_file', 'host_mode', 'image_id', 'private_mounts', 'bootstrap_file'}, 'deployment fields'
    assert type(spec['version']) is int and spec['version'] == 1 and spec['tier'] in ['fixture', 'local-lab'] and spec['host_mode'] in ['native', 'docker']
    assert re.fullmatch(r'[a-zA-Z0-9][a-zA-Z0-9._:-]{0,126}', spec['installation'])
    assert re.fullmatch(r'[0-9a-f]{64}', spec['release_id'])
    ports = spec['ports']
    assert set(ports) == {'edge', 'domain', 'gateway', 'web'} and len(set(ports.values())) == 4
    assert all(type(v) is int and 1024 <= v <= 65535 for v in ports.values())
    assert not set(ports.values()) & {18443, 18740, 18741, 18742, 8443, 9094, 8080}, 'reserved existing service'
    providers = strict(spec['providers_file'])
    assert set(providers) == {'version', 'components', 'external', 'compositions'} and providers['version'] == 1
    assert 1 <= len(providers['components']) and 1 <= len(providers['external']) and len(providers['components']) + len(providers['external']) + len(providers['compositions']) <= 8
    references = set(); sensitive = {str(Path(path).resolve()): sha(private_bytes(path))}
    def pin(path, maximum=65536):
        assert Path(path).resolve() == Path(path), 'canonical private path required'
        raw = private_bytes(path, maximum); sensitive[str(Path(path).resolve())] = sha(raw); return raw
    scopes = {}; public_inputs = set()
    for row in providers['components'] + providers['external']:
        assert set(row) == {'ref', 'config'} and re.fullmatch(r'[a-zA-Z0-9][a-zA-Z0-9._:-]{0,126}', row['ref']) and row['ref'] not in references
        references.add(row['ref']); c = row['config']; internal = row in providers['components']
        native = c['endpoint'] if internal else c['native_endpoint']; endpoint(native)
        assert re.fullmatch(r'[1-9][0-9]{0,9}', c['expected_pid']) and c['address_space_ref']
        assert len(c['context']) == 7
        pin(c['credential_file'], 4096)
        scopes[row['ref']] = {'native': native, 'pid': c['expected_pid'], 'space': c['address_space_ref'], 'context': c['context']}
        if not internal:
            external_port = endpoint(c['endpoint'], '/mcp')
            lab_file = spec['external_profiles'][row['ref']]; pin(lab_file); lab = strict(lab_file)
            assert lab['endpoint'] == native and lab['expected_pid'] == c['expected_pid'] and lab['port'] == external_port
            pin(lab['credential_file'], 4096); pin(lab['owner_file']); owner = strict(lab['owner_file']); pin(owner['credential_file'], 4096)
    assert set(spec['external_profiles']) == {r['ref'] for r in providers['external']}
    for row in providers['compositions']:
        assert set(row) == {'ref', 'internal', 'external'} and row['ref'] not in references
        assert row['internal'] in {r['ref'] for r in providers['components']} and row['external'] in {r['ref'] for r in providers['external']}
        assert scopes[row['internal']] == scopes[row['external']], 'mixed configured scope'
        references.add(row['ref'])
    for path in [spec['providers_file'], spec['jwks_file'], spec['host_file'], spec['app_env_file']]:
        pin(path)
    pin(spec['bootstrap_file']); bootstrap = strict(spec['bootstrap_file'])
    assert set(bootstrap) == {'version', 'commands'} and bootstrap['version'] == 1 and 1 <= len(bootstrap['commands']) <= 64
    allowed = {'put_' + kind for kind in ['project', 'artifact', 'target', 'execution_context', 'research_session', 'coordination_policy', 'resource', 'provider_binding', 'public_key', 'principal', 'grant']}
    assert all(command['action'] in allowed and command['expected_revision'] is None for command in bootstrap['commands'])
    session = pin(spec['gateway_session_key_file'], 4096).strip()
    assert re.fullmatch(rb'[0-9a-f]{64}', session)
    host, app = strict(spec['host_file']), strict(spec['app_env_file'])
    assert host['version'] == 1 and host['role'] == 'assistant' and host['allow_model_results'] is True
    assert endpoint(host['gateway'], '/mcp') == ports['edge']
    assert host['claims']['iss'] == 'urn:urca:authority:' + spec['installation'] and host['claims']['aud'] == 'urn:urca:research-domain:' + spec['installation']
    assert host['claims']['sub'] == f"pentagi:{host['owner']['tenant']}:user:{host['owner']['user']}"
    pin(host['issuer_key_file'], 16384); pin(host['model_binding_file']); model = strict(host['model_binding_file']); pin(model['credential_file'], 4096); pin(model['qualification_file'])
    endpoint(model['endpoint'], '/v1')
    assert app.get('DEBUG', 'false') == 'false' and app.get('PPROF_ADDR', '') == ''
    assert app.get('SERVER_HOST', '127.0.0.1') == '127.0.0.1' and app.get('SERVER_USE_SSL', 'true') == 'true', 'unqualified browser listener'
    assert all(not value for key, value in app.items() if key.startswith(('OTEL_', 'LANGFUSE_', 'LANGSMITH_'))), 'unqualified telemetry'
    assert all(isinstance(key, str) and re.fullmatch(r'[A-Z][A-Z0-9_]*', key) and isinstance(value, str) for key, value in app.items())
    pin(app['SERVER_SSL_KEY']); certificate = app['SERVER_SSL_CRT']; assert Path(certificate).resolve() == Path(certificate), 'canonical certificate path required'; sensitive[certificate] = sha(public_certificate(certificate)); public_inputs.add(certificate)
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); tls.load_cert_chain(app['SERVER_SSL_CRT'], app['SERVER_SSL_KEY'])
    assert app.get('TENANT_ID') == host['owner']['tenant']
    for path in spec['private_mounts']:
        if path not in public_inputs:
            pin(path)
    required_mounts = {host['issuer_key_file'], host['model_binding_file'], model['credential_file'], model['qualification_file'], app['SERVER_SSL_KEY'], app['SERVER_SSL_CRT']}
    assert set(spec['private_mounts']) == required_mounts, 'host mount scope'
    if spec['host_mode'] == 'docker':
        assert re.fullmatch(r'sha256:[0-9a-f]{64}', spec['image_id']), 'mutable image selection'
    else:
        assert spec['image_id'] is None
    return spec, providers, host, app, sensitive, sorted(public_inputs)


def prepare(root, release, config, expected):
    root = directory(root); manifest = verify(release, expected)
    spec, providers, host, app, inputs, public_inputs = load(config)
    assert spec['release_id'] == expected
    for name in inputs:
        if name not in public_inputs:
            assert not any(Path(name).is_relative_to(served) for served in [root / 'appdata', root / 'work', release / 'host/fe']), 'private input inside served or tool root'
    for name, expected_sha in manifest['host_libraries'].items():
        assert sha(Path(name).read_bytes()) == expected_sha, 'host ABI drift'
    identifier = sha(canonical({'release': expected, 'inputs': inputs, 'configuration': spec}))
    generation = directory(root / 'generations' / identifier)
    if (generation / 'generation.json').exists():
        known = strict(generation / 'generation.json'); assert known['generation_id'] == identifier; return known
    for row in providers['components']:
        row['config'].update(node=str(release / 'bin/node'), worker=str(release / 'runtime/component-worker.mjs'), runtime_root=str(release / 'runtime/rea'), diagnostics='')
    write(generation / 'providers.json', providers)
    gateway = read(release / 'templates/gateway.json')
    gateway['gateways']['urca']['port'] = spec['ports']['gateway']
    policy = gateway['routes'][0]['policies']['jwtAuth']; policy['issuer'] = 'urn:urca:authority:' + spec['installation']; policy['audiences'] = ['urn:urca:research-domain:' + spec['installation']]; policy['jwks']['file'] = spec['jwks_file']
    gateway['routes'][0]['backends'][0]['mcp']['targets'][0]['mcp']['port'] = spec['ports']['domain']
    write(generation / 'gateway.json', gateway)
    host['state_directory'] = str(directory(root / 'hoststate')); write(generation / 'host.json', host)
    app.update(URCA_ASSISTANT_CONFIG=str(generation / 'host.json'), SERVER_HOST='127.0.0.1', SERVER_USE_SSL='true', SERVER_PORT=str(spec['ports']['web']), PUBLIC_URL='https://127.0.0.1:' + str(spec['ports']['web']), STATIC_DIR=str(release / 'host/fe'), DATA_DIR=str(directory(root / 'appdata')), DOCKER_WORK_DIR=str(directory(root / 'work')), MCP_ENABLED='false')
    write(generation / 'app-env.json', app)
    record = {'version': 1, 'generation_id': identifier, 'release_id': manifest['release_id'], 'release_directory': str(release), 'configuration_file': str(Path(config).resolve()), 'inputs': inputs, 'public_inputs': public_inputs, 'spec': spec, 'generated_files': {name: sha(private_bytes(generation / name)) for name in ['providers.json', 'gateway.json', 'host.json', 'app-env.json']}}
    write(generation / 'generation.json', record)
    write(root / 'generation-seals' / (identifier + '.json'), {'sha256': sha(private_bytes(generation / 'generation.json'))})
    return record


def check(root, identifier):
    path = root / 'generations' / identifier; generation = strict(path / 'generation.json')
    assert generation['generation_id'] == identifier
    assert sha(private_bytes(path / 'generation.json')) == strict(root / 'generation-seals' / (identifier + '.json'))['sha256'], 'generation record changed'
    assert identifier == sha(canonical({'release': generation['release_id'], 'inputs': generation['inputs'], 'configuration': generation['spec']})), 'generation identity mismatch'
    manifest = verify(Path(generation['release_directory']), generation['release_id'])
    for name, expected in manifest['host_libraries'].items():
        assert sha(Path(name).read_bytes()) == expected, 'host ABI drift'
    for name, expected in generation['inputs'].items():
        assert sha(public_certificate(name) if name in generation['public_inputs'] else private_bytes(name)) == expected, 'private selection changed'
    for name, expected in generation['generated_files'].items():
        assert sha(private_bytes(path / name)) == expected, 'generated configuration changed'
    return generation


def check_inputs(root, generation):
    for name, expected in generation['inputs'].items():
        assert sha(public_certificate(name) if name in generation['public_inputs'] else private_bytes(name)) == expected, 'private selection changed'
    for name, expected in generation['generated_files'].items():
        assert sha(private_bytes(root / 'generations' / generation['generation_id'] / name)) == expected, 'generated configuration changed'
