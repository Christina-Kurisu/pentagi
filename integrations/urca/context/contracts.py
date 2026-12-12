import importlib.util
import os
from pathlib import Path

from jsonschema import Draft202012Validator
from referencing import Registry, Resource
from referencing.exceptions import NoSuchResource

ROOT = Path(__file__).resolve().parents[3]
BASE = Path(os.environ["URCA_U12_CONTRACT_DIR"]) if "URCA_U12_CONTRACT_DIR" in os.environ else ROOT / "urca/contracts/v0"
spec = importlib.util.spec_from_file_location("urca_u11_wire", ROOT / "integrations/urca/vocabulary/wire.py")
wire = importlib.util.module_from_spec(spec)
spec.loader.exec_module(wire)
COMMON = wire.load((BASE / "common.schema.json").read_bytes(), max_bytes=65536)
SCHEMA = wire.load((BASE / "context.schema.json").read_bytes(), max_bytes=65536)


def blocked(uri):
    raise NoSuchResource(ref=uri)


REGISTRY = Registry(retrieve=blocked).with_resources([(s["$id"], Resource.from_contents(s)) for s in (COMMON, SCHEMA)])


def validator(definition):
    if definition == "__root__":
        return Draft202012Validator(SCHEMA, registry=REGISTRY)
    return Draft202012Validator({"$schema": SCHEMA["$schema"], "$ref": SCHEMA["$id"] + "#/$defs/" + definition}, registry=REGISTRY)


VALIDATORS = {name: validator(name) for name in [*SCHEMA["$defs"], "__root__"]}
