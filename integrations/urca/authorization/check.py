import argparse
import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import sys

from cases import DATA, scene
from contracts import BASE, ROOT, SCHEMAS, valid, wire
from reference import evaluate

spec = importlib.util.spec_from_file_location('urca_u11_check', ROOT / 'integrations/urca/vocabulary/check.py')
vocabulary = importlib.util.module_from_spec(spec)
sys.path.insert(0, str(ROOT / 'integrations/urca/vocabulary'))
spec.loader.exec_module(vocabulary)
sys.path.pop(0)


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def bundle():
    ids = {schema['$id']: name for name, schema in SCHEMAS.items()}
    assert len(ids) == 4, 'schema identity collision'
    def rewrite(value, component):
        if isinstance(value, list):
            return [rewrite(v, component) for v in value]
        if not isinstance(value, dict):
            return value
        result = {}
        for key, child in value.items():
            if key == '$ref':
                uri, fragment = child.split('#', 1)
                owner = component if not uri else ids.get(uri)
                assert owner and fragment.startswith('/$defs/'), 'unapproved authority reference'
                result[key] = '#/$defs/' + owner + '_' + fragment[7:]
            else:
                result[key] = rewrite(child, component)
        return result
    defs = {name + '_' + k: rewrite(v, name) for name, schema in SCHEMAS.items() for k, v in schema['$defs'].items()}
    result = {'$schema': SCHEMAS['authority']['$schema'], '$id': 'urn:urca:diagnostic:authority-management-sdk-bundle:1', '$defs': defs, 'not': {}}
    vocabulary.lint_schema(result, wire.load((BASE / 'json-profile.json').read_bytes()))
    return result


def verify_component(filename, expected):
    manifest = wire.load((BASE / filename).read_bytes(), max_bytes=65536)
    assert set(manifest['artifacts']) == set(expected), 'component inventory drift'
    for name, entry in manifest['artifacts'].items():
        path = (BASE / name).resolve()
        assert path.is_relative_to(BASE.resolve()) and path.is_file(), 'unapproved artifact path'
        assert sha(path) == entry['sha256'] and path.stat().st_size == entry['bytes'], 'artifact drift: ' + name
    return manifest


def verify_package():
    vocabulary.package(BASE)
    manifest = verify_component('authority-manifest.json', ['authority.schema.json', 'management.schema.json', 'authority-and-management.md', 'fixtures/authority-registry.json', 'fixtures/authority-vectors.json'])
    assert manifest['status'] == 'authority_management_frozen_full_release_pending' and manifest['full_contract_released'] is False
    assert manifest['contract_release_target'] == '0.1.0' and manifest['json_profile'] == 'urca-json-v1'
    assert manifest['schema_ids'] == ['urn:urca:contracts:0.1.0:authority:1', 'urn:urca:contracts:0.1.0:management:1']
    assert set(manifest['imports']) == {'manifest.json', 'common.schema.json', 'context-manifest.json', 'context.schema.json'}, 'import inventory drift'
    for name, digest in manifest['imports'].items():
        assert sha(BASE / name) == digest, 'import drift: ' + name
    verify_component('context-manifest.json', ['context.schema.json', 'context-and-ownership.md', 'fixtures/context-registry.json', 'fixtures/context-vectors.json'])
    assert SCHEMAS['authority']['$id'] == 'urn:urca:contracts:0.1.0:authority:1'
    assert SCHEMAS['management']['$id'] == 'urn:urca:contracts:0.1.0:management:1'
    return manifest


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--check-package-only', action='store_true')
    p.add_argument('--output', type=Path)
    p.add_argument('--sdk-bundle', type=Path)
    p.add_argument('--sdk-binary', type=Path, default=ROOT / 'integrations/urca/.local/u11/vocabulary-sdk-check')
    args = p.parse_args()
    verify_package()
    bundled = bundle()
    if args.check_package_only:
        print('authority/management package integrity passed; runtime unqualified')
        return
    assert args.output and args.sdk_bundle
    args.sdk_bundle.write_text(json.dumps(bundled, indent=2) + '\n')
    request, expected = [], {}
    for case in DATA['schema_cases']:
        assert valid(case['component'], case['definition'], case['value']) == case['valid'], case['id']
        definition = case['component'] + '_' + case['definition']
        if case['definition'] == '__root__':
            bundled['$defs'][definition] = {'not': {}}
        request.append({'id': case['id'], 'definition': definition, 'value': case['value']})
        expected[case['id']] = case['valid']
    args.sdk_bundle.write_text(json.dumps(bundled, indent=2) + '\n')
    semantic = []
    for case in DATA['semantic_cases']:
        value = scene(case)
        before = copy.deepcopy(value)
        result = evaluate(case['kind'], value)
        assert result == case['expected'] and value == before, case['id']
        semantic.append({'id': case['id'], **result})
    run = subprocess.run([str(args.sdk_binary.resolve()), str(args.sdk_bundle.resolve())], input=json.dumps({'cases': request}), text=True, capture_output=True, check=True, timeout=45)
    sdk = json.loads(run.stdout)
    assert sdk.pop('decisions') == expected and sdk['schema_values_preserved'] and sdk['raw_artifact_sha256'] == sha(args.sdk_bundle), 'schema engine mismatch'
    report = {'status': 'passed_for_U1.3_contract_reference_only', 'schema_cases': len(request), 'semantic_cases': len(semantic), 'cross_engine_schema_decisions': len(request), 'authority_schema_sha256': sha(BASE / 'authority.schema.json'), 'management_schema_sha256': sha(BASE / 'management.schema.json'), 'manifest_sha256': sha(BASE / 'authority-manifest.json'), 'sdk_binary_sha256': sha(args.sdk_binary), 'sdk_bundle_sha256': sha(args.sdk_bundle), 'sdk_projection': sdk, 'semantic_results': semantic, 'cryptography_socket_or_revocation_races_qualified': False, 'full_contract_released': False}
    args.output.write_text(json.dumps(report, indent=2) + '\n')
    print(json.dumps({k: v for k, v in report.items() if k != 'semantic_results'}, indent=2))


if __name__ == '__main__':
    main()
