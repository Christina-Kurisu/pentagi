import copy
import json

from contracts import BASE

DATA = json.loads((BASE / 'fixtures/authority-vectors.json').read_text())
FIXTURE = json.loads((BASE / 'fixtures/authority-registry.json').read_text())


def scene(case):
    value = copy.deepcopy(FIXTURE[case['kind']])
    for patch in case['patches']:
        parent = value
        for key in patch['path'][:-1]:
            parent = parent[key]
        parent[patch['path'][-1]] = copy.deepcopy(patch['value'])
    if 'raw' in case:
        value[case['raw']['field']] = case['raw']['text'].encode()
    return value
