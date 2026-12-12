import argparse
import hashlib
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def limits():
    resource.setrlimit(resource.RLIMIT_AS, (536870912, 536870912))
    resource.setrlimit(resource.RLIMIT_CPU, (20, 20))


def run(command, root, env):
    child = subprocess.Popen(command, cwd=root, env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
    try:
        output, _ = child.communicate(timeout=30)
    except subprocess.TimeoutExpired:
        os.killpg(child.pid, signal.SIGKILL)
        child.communicate()
        raise AssertionError('owned proof process timed out')
    return child.returncode, output


def mutation_cases():
    checks = [
        ('token_shape', "require(valid('authority', 'TokenProtectedHeader', header) and valid('authority', 'TokenClaims', claims), 'token_shape_invalid')"),
        ('clock', "require(scene['clock_healthy'] is True and type(scene['now']) is int and scene['now'] >= 0, 'clock_unavailable')"),
        ('issuer_audience', "require(claims['iss'] == issuer and claims['aud'] == audience and claims['installation_ref'] == installation, 'wrong_authority')"),
        ('key_shape', "require(valid('authority', 'PublicKeyRecord', key), 'key_invalid')"),
        ('key_scope', "require(key['installation_ref'] == installation and key['iss'] == issuer and key['kid'] == key['jwk']['kid'] == header['kid'], 'key_not_trusted')"),
        ('key_revocation', "require(key['state'] == 'active', 'key_revoked')"),
        ('compact_encoding', "require(proof['strict_compact_encoding'] is True and 0 < proof['compact_bytes'] <= 8192, 'token_encoding_invalid')"),
        ('signature', "require(proof['signature_valid'] is True and proof['verified_kid'] == header['kid'] and 2048 <= proof['rsa_bits'] <= 8192, 'signature_invalid')"),
        ('lifetime', "require(claims['iat'] <= claims['nbf'] < claims['exp'] and 0 < claims['exp'] - claims['iat'] <= 300, 'token_interval_invalid')"),
        ('token_currentness', "require(claims['iat'] <= now and claims['nbf'] <= now < claims['exp'], 'token_not_current')"),
        ('jti_revocation', "require(claims['jti'] not in scene['revoked_jtis'], 'token_revoked')"),
        ('registry_shape', "require(valid('authority', 'PrincipalRecord', principal) and valid('authority', 'CurrentGrant', grant), 'registry_shape_invalid')"),
        ('principal_scope', "require(principal['installation_ref'] == grant['installation_ref'] == installation and principal['iss'] == grant['iss'] == issuer and principal['sub'] == grant['sub'] == claims['sub'], 'principal_mismatch')"),
        ('principal_currentness', "require(principal['state'] == 'active' and principal['principal_revision'] == claims['principal_revision'], 'principal_not_current')"),
        ('grant_currentness', "require(grant['state'] == 'active' and grant['grant_ref'] == claims['grant_ref'] and grant['grant_revision'] == claims['grant_revision'], 'grant_not_current')"),
        ('project', "require(request['project_ref'] == token_scope['project_ref'] == current['project_ref'], 'project_denied')"),
        ('attenuation', "require(all(not permitted or current[category][name] for name, permitted in token_scope[category].items()), 'scope_widened')"),
        ('record_scope_attenuation', "require(current['record_scope'] == 'project_records' or token_scope['record_scope'] == 'subject_records', 'scope_widened')"),
        ('record_pin_attenuation', "require(current['record_ref'] is None or token_scope['record_ref'] == current['record_ref'], 'scope_widened')"),
        ('catalog', "require(scene['stage'] != 'catalog' or token_scope['rights']['discover'] and current['rights']['discover'], 'catalog_denied')"),
        ('tool_right', "require(token_scope['rights'][right] and current['rights'][right], 'right_denied')"),
        ('live_scope', "require(request['live']['context']['project_ref'] == request['project_ref'] and request['live'] == token_scope['live'] == current['live'], 'live_scope_denied')"),
        ('qualification', "require(realization['qualified'] is True and valid('authority', 'EffectRights', realization['effects']), 'realization_unqualified')"),
        ('actual_effects', "require(all(not needed or token_scope['effects'][name] and current['effects'][name] for name, needed in realization['effects'].items()), 'effect_denied')"),
        ('record_project', "require(record is not None and record['record_ref'] == request['record_ref'] and record['project_ref'] == request['project_ref'], 'record_not_accessible')"),
        ('record_pin', "require(scope['record_ref'] is None or scope['record_ref'] == record['record_ref'], 'record_not_accessible')"),
        ('record_owner', "require(scope['record_scope'] == 'project_records' or record['origin_issuer'] == issuer and record['origin_subject'] == claims['sub'], 'record_not_accessible')"),
        ('retained_effect', "require(token_scope['effects']['read_retained_evidence'] and current['effects']['read_retained_evidence'], 'effect_denied')"),
        ('sink_shape', "require(valid('authority', 'OperatorSink', sink), 'sink_denied')"),
        ('sink_scope', "require(sink['operator_sink_ref'] == token_scope['operator_sink_ref'] == current['operator_sink_ref'], 'sink_denied')"),
        ('unix_peer', "require(scene['socket_profile_valid'] is True and scene['peer_uid'] == scene['service_uid'], 'management_not_authorized')"),
        ('management_route', "require(scene['method'] == 'POST' and scene['path'] == '/v1/commands' and scene['content_type'] == 'application/json', 'management_wire_invalid')"),
        ('management_headers', "require(0 <= scene['header_bytes'] <= 8192 and scene['chunked'] is False and scene['content_encoding'] is None, 'management_wire_invalid')"),
        ('management_bytes', "require(len(raw) <= 16384, 'management_body_too_large')"),
        ('management_shape', "require(valid('management', 'Request', request), 'management_shape_invalid')"),
        ('management_cas', "require(command['expected_revision'] == scene['current_revision'], 'revision_conflict')"),
        ('management_transition', "require(scene['transition_valid'] is True, 'transition_unsupported')"),
        ('key_material_validation', "require(key['kid'] == key['jwk']['kid'] and scene['public_key_validated'] is True, 'public_key_invalid')"),
    ]
    cases = [('baseline', None, None)] + [(name, line, 'pass') for name, line in checks]
    cases += [('state_preservation', "return 'authority_eligible'", "grant['state'] = 'revoked'\n    return 'authority_eligible'"), ('reconciliation_is_review_only', "return 'review_only_no_quarantine_release'", "return 'management_eligible'")]
    for name in ('unknown_claim', 'unknown_key_url', 'private_jwk', 'cancel_right_required', 'management_unknown_control', 'library_root'):
        cases.append((name, 'schema', name))
    return cases


def mutate_schema(contract, name):
    component = 'management' if name == 'management_unknown_control' else 'authority'
    path = contract / (component + '.schema.json')
    schema = json.loads(path.read_text())
    if name == 'library_root': schema['not'] = False
    elif name == 'cancel_right_required': schema['$defs']['ControlRights']['required'].remove('request_operation_cancellation')
    else:
        definition = {'unknown_claim':'TokenClaims','unknown_key_url':'TokenProtectedHeader','private_jwk':'RsaPublicJwk','management_unknown_control':'PutGrant'}[name]
        schema['$defs'][definition]['additionalProperties'] = True
    path.write_text(json.dumps(schema))


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--output', type=Path, required=True)
    p.add_argument('--packages', action='store_true')
    args = p.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=False)
    package_cases = [('authority_whitespace','artifact drift: authority.schema.json'),('management_whitespace','artifact drift: management.schema.json'),('common_import','raw artifact digest: common.schema.json'),('context_import','import drift: context.schema.json'),('context_payload','artifact drift: context-and-ownership.md'),('remote_reference','unapproved authority reference'),('reference_cycle','cyclic common reference'),('duplicate_identity','duplicate_key')]
    results = []
    for entry in package_cases if args.packages else mutation_cases():
        name = entry[0]
        with tempfile.TemporaryDirectory(prefix='urca-u13-proof-') as tmp:
            root = Path(tmp)
            source = root / 'integrations/urca/authorization'
            shutil.copytree(HERE, source, ignore=shutil.ignore_patterns('__pycache__'))
            vocabulary = root / 'integrations/urca/vocabulary'
            vocabulary.mkdir()
            for filename in ('wire.py','check.py'):
                shutil.copyfile(ROOT / 'integrations/urca/vocabulary' / filename, vocabulary / filename)
            contract = root / 'urca/contracts/v0'
            shutil.copytree(ROOT / 'urca/contracts/v0', contract)
            if args.packages:
                if name in ('authority_whitespace','management_whitespace','common_import','context_import','context_payload'):
                    filename = {'authority_whitespace':'authority.schema.json','management_whitespace':'management.schema.json','common_import':'common.schema.json','context_import':'context.schema.json','context_payload':'context-and-ownership.md'}[name]
                    path = contract / filename
                    path.write_bytes(path.read_bytes() + b'\n')
                else:
                    path = contract / 'authority.schema.json'
                    schema = json.loads(path.read_text())
                    if name == 'remote_reference': schema['$defs']['TokenClaims']['properties']['sub'] = {'$ref':'https://urca.invalid/key#/$defs/Subject'}
                    elif name == 'reference_cycle': schema['$defs']['TokenClaims']['properties']['sub'] = {'$ref':'#/$defs/TokenClaims'}
                    path.write_text(json.dumps(schema))
                    if name == 'duplicate_identity': path.write_text(path.read_text().replace('"$id":','"$id":"urn:discarded", "$id":',1))
                    manifest_path = contract / 'authority-manifest.json'
                    manifest = json.loads(manifest_path.read_text())
                    manifest['artifacts']['authority.schema.json'] = {'bytes':path.stat().st_size,'sha256':hashlib.sha256(path.read_bytes()).hexdigest()}
                    manifest_path.write_text(json.dumps(manifest))
                command = [sys.executable, str(source / 'check.py'), '--check-package-only']
            else:
                _, old, new = entry
                if old == 'schema': mutate_schema(contract, new)
                elif old:
                    path = source / 'reference.py'
                    text = path.read_text()
                    assert text.count(old) == 1, name
                    path.write_text(text.replace(old, new))
                command = [sys.executable, '-m', 'unittest', 'discover', '-s', str(source), '-p', '*_test.py']
            env = os.environ.copy()
            env['URCA_U13_CONTRACT_DIR'] = str(contract)
            code, output = run(command, root, env)
            if args.packages:
                assert code != 0 and entry[1] in output, name + '\n' + output[-2500:]
            else:
                assert code == 0 if name == 'baseline' else code != 0 and 'FAIL:' in output, name + '\n' + output[-2500:]
            (out / (name + '.log')).write_text(output)
            results.append({'case':name,'exit_code':code,'baseline_passed' if name == 'baseline' else 'expected_failure_observed':True})
            (out / 'results.json').write_text(json.dumps(results,indent=2)+'\n')
            print(name,'passed',flush=True)


if __name__ == '__main__':
    main()
