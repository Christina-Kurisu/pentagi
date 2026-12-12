import base64
import hashlib
import json

from codec import Refused, commitment, require
from contracts import valid, wire


def evaluate(scene):
    lookups = []
    try:
        raw = scene.get('request_raw', json.dumps(scene['request'], ensure_ascii=False).encode())
        request = wire.load(raw)
        origin = scene['origin']
        require(valid('submission', 'VerifiedOrigin', origin), 'origin_invalid')
        require(isinstance(request, dict) and isinstance(request.get('context'), dict), 'key_scope_invalid')
        key_scope = {**origin, 'project_ref':request['context'].get('project_ref'), 'client_operation_key':request.get('client_operation_key')}
        require(valid('submission', 'KeyScope', key_scope), 'key_scope_invalid')
        require(scene['project_access'] is True, 'project_not_accessible')
        lookups.append('issuer_subject_project_key')
        rows = [row for row in scene['intent_rows'] if row['key_scope'] == key_scope]
        require(len(rows) <= 1, 'intent_store_inconsistent')
        if rows:
            row = rows[0]
            require(scene['can_read_existing'] is True, 'record_not_accessible')
            require(row['intent_codec'] == 'urca-intent-v1', 'existing_codec_unavailable')
            require(row['capability']['contract_version'] == '0.1.0', 'existing_contract_unavailable')
            require(row['intent_bytes_base64'] is not None, 'existing_intent_unavailable')
            try:
                stored = base64.b64decode(row['intent_bytes_base64'], validate=True)
            except (ValueError, TypeError) as error:
                raise Refused('existing_intent_corrupt') from error
            require(hashlib.sha256(stored).hexdigest() == row['intent_sha256'], 'existing_intent_corrupt')
            require(request.get('intent_codec') == row['intent_codec'], 'intent_codec_conflict')
            require(isinstance(request.get('capability'), dict), 'submission_shape_invalid')
            require(request['capability'].get('contract_version') == row['capability']['contract_version'], 'intent_conflict')
            result = commitment(raw, origin)
            require(result['intent_bytes'] == stored and result['intent_sha256'] == row['intent_sha256'], 'intent_conflict')
            return {'decision':'existing_operation', 'operation_ref':row['operation_ref'], 'intent_slots_delta':0, 'provider_calls':0, 'lookups':lookups}
        result = commitment(raw, origin)
        require(scene['approved_capabilities'].get(request['capability']['capability_id']) == request['capability'], 'capability_not_approved')
        require(scene['new_admission_eligible'] is True, 'new_admission_denied')
        require(len(scene['intent_rows']) < scene['intent_capacity'], 'intent_capacity_exhausted')
        return {'decision':'new_intent_candidate', 'intent_sha256':result['intent_sha256'], 'intent_slots_delta':1, 'provider_calls':0, 'lookups':lookups}
    except (Refused, wire.WireError) as error:
        return {'decision':str(error), 'intent_slots_delta':0, 'provider_calls':0, 'lookups':lookups}
