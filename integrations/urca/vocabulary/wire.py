import json


class WireError(ValueError):
    pass


def _pairs(pairs):
    value = {}
    for key, item in pairs:
        if key in value:
            raise WireError("duplicate_key")
        value[key] = item
    return value


def _integer(token):
    if token == "-0":
        raise WireError("negative_zero")
    if len(token) > 17:
        raise WireError("unsafe_integer")
    value = int(token)
    if not -9007199254740991 <= value <= 9007199254740991:
        raise WireError("unsafe_integer")
    return value


def _fraction(_):
    raise WireError("number_lexeme")


def _constant(_):
    raise WireError("non_json_constant")


def load(raw, *, max_bytes=16384):
    if not isinstance(raw, bytes):
        raise TypeError("raw JSON must be bytes")
    if len(raw) > max_bytes:
        raise WireError("body_budget")
    if raw.startswith(b"\xef\xbb\xbf"):
        raise WireError("bom")
    try:
        text = raw.decode("utf-8", errors="strict")
    except UnicodeDecodeError as e:
        raise WireError("utf8") from e
    try:
        value = json.loads(text, object_pairs_hook=_pairs, parse_int=_integer, parse_float=_fraction, parse_constant=_constant)
    except WireError:
        raise
    except (ValueError, RecursionError) as e:
        raise WireError("syntax") from e
    nodes = 0

    def walk(item, depth):
        nonlocal nodes
        nodes += 1
        if nodes > 4096:
            raise WireError("node_budget")
        if depth > 32:
            raise WireError("depth_budget")
        if isinstance(item, str):
            try:
                item.encode("utf-8", errors="strict")
            except UnicodeEncodeError as e:
                raise WireError("unicode_scalar") from e
        elif isinstance(item, list):
            for v in item:
                walk(v, depth + 1)
        elif isinstance(item, dict):
            for k, v in item.items():
                walk(k, depth + 1)
                walk(v, depth + 1)

    walk(value, 0)
    return value
