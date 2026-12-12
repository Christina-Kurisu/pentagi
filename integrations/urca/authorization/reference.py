import json

from contracts import valid, wire


class Refused(ValueError):
    pass


def require(ok, code):
    if not ok:
        raise Refused(code)


def authority(scene):
    header = wire.load(scene.get('header_raw', json.dumps(scene['header']).encode()))
    claims = wire.load(scene.get('claims_raw', json.dumps(scene['claims']).encode()))
    require(valid('authority', 'TokenProtectedHeader', header) and valid('authority', 'TokenClaims', claims), 'token_shape_invalid')
    require(scene['clock_healthy'] is True and type(scene['now']) is int and scene['now'] >= 0, 'clock_unavailable')
    installation = scene['installation_ref']
    issuer, audience = 'urn:urca:authority:' + installation, 'urn:urca:research-domain:' + installation
    require(claims['iss'] == issuer and claims['aud'] == audience and claims['installation_ref'] == installation, 'wrong_authority')
    proof, key = scene['verification'], scene['key']
    require(valid('authority', 'PublicKeyRecord', key), 'key_invalid')
    require(key['installation_ref'] == installation and key['iss'] == issuer and key['kid'] == key['jwk']['kid'] == header['kid'], 'key_not_trusted')
    require(key['state'] == 'active', 'key_revoked')
    require(proof['strict_compact_encoding'] is True and 0 < proof['compact_bytes'] <= 8192, 'token_encoding_invalid')
    require(proof['signature_valid'] is True and proof['verified_kid'] == header['kid'] and 2048 <= proof['rsa_bits'] <= 8192, 'signature_invalid')
    now = scene['now']
    require(claims['iat'] <= claims['nbf'] < claims['exp'] and 0 < claims['exp'] - claims['iat'] <= 300, 'token_interval_invalid')
    require(claims['iat'] <= now and claims['nbf'] <= now < claims['exp'], 'token_not_current')
    require(claims['jti'] not in scene['revoked_jtis'], 'token_revoked')
    principal, grant = scene['principal'], scene['grant']
    require(valid('authority', 'PrincipalRecord', principal) and valid('authority', 'CurrentGrant', grant), 'registry_shape_invalid')
    require(principal['installation_ref'] == grant['installation_ref'] == installation and principal['iss'] == grant['iss'] == issuer and principal['sub'] == grant['sub'] == claims['sub'], 'principal_mismatch')
    require(principal['state'] == 'active' and principal['principal_revision'] == claims['principal_revision'], 'principal_not_current')
    require(grant['state'] == 'active' and grant['grant_ref'] == claims['grant_ref'] and grant['grant_revision'] == claims['grant_revision'], 'grant_not_current')
    token_scope, current = claims['scope'], grant['scope']
    request = scene['request']
    require(request['project_ref'] == token_scope['project_ref'] == current['project_ref'], 'project_denied')
    for category in ('rights', 'effects'):
        require(all(not permitted or current[category][name] for name, permitted in token_scope[category].items()), 'scope_widened')
    require(current['record_scope'] == 'project_records' or token_scope['record_scope'] == 'subject_records', 'scope_widened')
    require(current['record_ref'] is None or token_scope['record_ref'] == current['record_ref'], 'scope_widened')
    aliases = {'runtime_status_observe': 'observe_runtime_status', 'runtime_modules_observe': 'observe_runtime_modules', 'evidence_read': 'read_retained_evidence', 'operation_get': 'read_operation_state', 'operation_cancel': 'request_operation_cancellation'}
    require(request['alias'] in aliases, 'alias_unsupported')
    require(scene['stage'] in ('catalog', 'invocation', 'queued_dispatch', 'delivery'), 'stage_unsupported')
    require(scene['stage'] != 'catalog' or token_scope['rights']['discover'] and current['rights']['discover'], 'catalog_denied')
    right = aliases[request['alias']]
    require(token_scope['rights'][right] and current['rights'][right], 'right_denied')
    observation = request['alias'] in ('runtime_status_observe', 'runtime_modules_observe')
    require(scene['stage'] != 'delivery' or not observation, 'delivery_requires_read_alias')
    require(scene['stage'] != 'queued_dispatch' or observation, 'queued_dispatch_requires_observation')
    if observation:
        require(request['live'] is not None and valid('authority', 'LiveAuthorityScope', request['live']), 'live_scope_invalid')
        require(request['live']['context']['project_ref'] == request['project_ref'] and request['live'] == token_scope['live'] == current['live'], 'live_scope_denied')
        realization = scene['realization']
        require(realization['qualified'] is True and valid('authority', 'EffectRights', realization['effects']), 'realization_unqualified')
        require(all(not needed or token_scope['effects'][name] and current['effects'][name] for name, needed in realization['effects'].items()), 'effect_denied')
    else:
        if scene['stage'] != 'catalog':
            record = scene['record']
            require(record is not None and record['record_ref'] == request['record_ref'] and record['project_ref'] == request['project_ref'], 'record_not_accessible')
            for scope in (token_scope, current):
                require(scope['record_ref'] is None or scope['record_ref'] == record['record_ref'], 'record_not_accessible')
                require(scope['record_scope'] == 'project_records' or record['origin_issuer'] == issuer and record['origin_subject'] == claims['sub'], 'record_not_accessible')
        if request['alias'] == 'evidence_read':
            require(token_scope['effects']['read_retained_evidence'] and current['effects']['read_retained_evidence'], 'effect_denied')
    sink = request['sink']
    require(valid('authority', 'OperatorSink', sink), 'sink_denied')
    require(sink['operator_sink_ref'] == token_scope['operator_sink_ref'] == current['operator_sink_ref'], 'sink_denied')
    return 'authority_eligible'


def management(scene):
    require(scene['socket_profile_valid'] is True and scene['peer_uid'] == scene['service_uid'], 'management_not_authorized')
    require(scene['method'] == 'POST' and scene['path'] == '/v1/commands' and scene['content_type'] == 'application/json', 'management_wire_invalid')
    require(0 <= scene['header_bytes'] <= 8192 and scene['chunked'] is False and scene['content_encoding'] is None, 'management_wire_invalid')
    raw = scene.get('request_raw', json.dumps(scene['request']).encode())
    require(len(raw) <= 16384, 'management_body_too_large')
    request = wire.load(raw)
    require(valid('management', 'Request', request), 'management_shape_invalid')
    command = request['command']
    action = command['action']
    if 'expected_revision' in command:
        require(command['expected_revision'] == scene['current_revision'], 'revision_conflict')
    require(scene['transition_valid'] is True, 'transition_unsupported')
    if action == 'put_public_key':
        key = command['record']
        require(key['kid'] == key['jwk']['kid'] and scene['public_key_validated'] is True, 'public_key_invalid')
    if action == 'request_reconciliation_review':
        return 'review_only_no_quarantine_release'
    return 'management_eligible'


def evaluate(kind, scene):
    try:
        require(kind in ('authority', 'management'), 'unsupported_kind')
        code = authority(scene) if kind == 'authority' else management(scene)
        return {'eligible': True, 'code': code}
    except (Refused, wire.WireError) as error:
        return {'eligible': False, 'code': str(error)}
