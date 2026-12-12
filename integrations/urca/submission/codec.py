import copy
import hashlib

from contracts import valid, wire


class Refused(ValueError):
    pass


def require(ok, code):
    if not ok:
        raise Refused(code)


def encode_value(value):
    if value is None:
        return b'n'
    if type(value) is bool:
        return b't' if value else b'f'
    if type(value) is int:
        require(-9007199254740991 <= value <= 9007199254740991, 'codec_integer_range')
        return b'i' + str(value).encode('ascii') + b';'
    if isinstance(value, str):
        try:
            raw = value.encode('utf-8', errors='strict')
        except UnicodeEncodeError as error:
            raise Refused('codec_unicode_scalar') from error
        return b's' + str(len(raw)).encode('ascii') + b':' + raw
    if isinstance(value, dict):
        require(all(isinstance(key, str) for key in value), 'codec_object_key')
        try:
            keys = sorted(value, key=lambda key: key.encode('utf-8', errors='strict'))
        except UnicodeEncodeError as error:
            raise Refused('codec_unicode_scalar') from error
        return b'o' + str(len(keys)).encode('ascii') + b':' + b''.join(encode_value(key) + encode_value(value[key]) for key in keys)
    raise Refused('codec_type')


def normalize(request, origin):
    require(valid('submission', 'Submission', request), 'submission_shape_invalid')
    require(valid('submission', 'VerifiedOrigin', origin), 'origin_invalid')
    arguments = copy.deepcopy(request.get('arguments', {}))
    if request['capability']['capability_id'] == 'urca.runtime.modules':
        arguments.setdefault('max_items', 128)
    bounds = {'operation_timeout_ms':5000, 'max_inline_bytes':16384}
    bounds.update(request.get('bounds', {}))
    return {'codec':'urca-intent-v1', 'origin':copy.deepcopy(origin), 'capability':copy.deepcopy(request['capability']), 'context':copy.deepcopy(request['context']), 'arguments':arguments, 'bounds':bounds}


def commitment(raw_request, origin):
    request = wire.load(raw_request)
    document = normalize(request, origin)
    require(valid('submission', 'NormalizedIntent', document), 'normalized_intent_invalid')
    encoded = b'URCA-INTENT\x00v1\x00' + encode_value(document)
    require(len(encoded) <= 65536, 'commitment_budget')
    return {'document':document, 'intent_bytes':encoded, 'intent_sha256':hashlib.sha256(encoded).hexdigest()}
