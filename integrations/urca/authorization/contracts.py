import importlib.util
import os
from pathlib import Path

from jsonschema import Draft202012Validator
from referencing import Registry, Resource
from referencing.exceptions import NoSuchResource

ROOT = Path(__file__).resolve().parents[3]
BASE = Path(os.environ.get('URCA_U13_CONTRACT_DIR', ROOT / 'urca/contracts/v0'))
spec = importlib.util.spec_from_file_location('urca_u11_wire', ROOT / 'integrations/urca/vocabulary/wire.py')
wire = importlib.util.module_from_spec(spec)
spec.loader.exec_module(wire)
SCHEMAS = {name: wire.load((BASE / (name + '.schema.json')).read_bytes(), max_bytes=65536) for name in ('common', 'context', 'authority', 'management')}


def blocked(uri):
    raise NoSuchResource(ref=uri)


REGISTRY = Registry(retrieve=blocked).with_resources((s['$id'], Resource.from_contents(s)) for s in SCHEMAS.values())


def valid(component, definition, value):
    schema = SCHEMAS[component]
    wrapper = schema if definition == '__root__' else {'$schema': schema['$schema'], '$ref': schema['$id'] + '#/$defs/' + definition}
    return Draft202012Validator(wrapper, registry=REGISTRY).is_valid(value)
