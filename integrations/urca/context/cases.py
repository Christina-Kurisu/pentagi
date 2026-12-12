import base64
import copy
import json

from contracts import BASE

DATA = json.loads((BASE / "fixtures/context-vectors.json").read_text())
BASELINE = json.loads((BASE / "fixtures/context-registry.json").read_text())["baseline"]


def scene(vector):
    value = copy.deepcopy(BASELINE)
    for patch in vector["patches"]:
        parent = value
        for key in patch["path"][:-1]:
            parent = parent[key]
        parent[patch["path"][-1]] = copy.deepcopy(patch["value"])
    if "raw_request_base64" in vector:
        value["request_raw"] = base64.b64decode(vector["raw_request_base64"], validate=True)
    return value
