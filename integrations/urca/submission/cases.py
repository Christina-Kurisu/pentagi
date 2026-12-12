import copy
import json

from contracts import BASE

DATA = json.loads((BASE / 'fixtures/intent-vectors.json').read_text())
FIXTURE = json.loads((BASE / 'fixtures/intent-registry.json').read_text())


def scene(case):
    value = copy.deepcopy(FIXTURE)
    if case['existing']:
        value['intent_rows'] = [value['existing_row']]
    for patch in case['patches']:
        parent = value
        for key in patch['path'][:-1]:
            parent = parent[int(key)] if isinstance(parent, list) else parent[key]
        key = patch['path'][-1]
        parent[int(key) if isinstance(parent, list) else key] = copy.deepcopy(patch['value'])
    if 'raw' in case:
        value['request_raw'] = case['raw'].encode()
    return value
