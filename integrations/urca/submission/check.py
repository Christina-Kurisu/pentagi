import argparse
import copy
import hashlib
import importlib.metadata
import importlib.util
import json
from pathlib import Path
import subprocess
import sys

from cases import DATA, scene
from codec import commitment, encode_value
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
                assert owner and fragment.startswith('/$defs/'), 'unapproved submission reference'
                result[key] = '#/$defs/' + owner + '_' + fragment[7:]
            else:
                result[key] = rewrite(child, component)
        return result
    definitions = {name + '_' + key:rewrite(value, name) for name, schema in SCHEMAS.items() for key, value in schema['$defs'].items()}
    result = {'$schema':SCHEMAS['submission']['$schema'], '$id':'urn:urca:diagnostic:submission-sdk-bundle:1', '$defs':definitions, 'not':{}}
    vocabulary.lint_schema(result, wire.load((BASE / 'json-profile.json').read_bytes()))
    return result


def component(filename, inventory):
    manifest = wire.load((BASE / filename).read_bytes(), max_bytes=65536)
    assert set(manifest['artifacts']) == set(inventory), 'component inventory drift'
    for name, entry in manifest['artifacts'].items():
        path = (BASE / name).resolve()
        assert path.is_relative_to(BASE.resolve()) and path.is_file(), 'unapproved artifact path'
        assert sha(path) == entry['sha256'] and path.stat().st_size == entry['bytes'], 'artifact drift: ' + name
    return manifest


def verify_package():
    vocabulary.package(BASE)
    component('context-manifest.json', ['context.schema.json','context-and-ownership.md','fixtures/context-registry.json','fixtures/context-vectors.json'])
    component('authority-manifest.json', ['authority.schema.json','management.schema.json','authority-and-management.md','fixtures/authority-registry.json','fixtures/authority-vectors.json'])
    manifest = component('submission-manifest.json', ['submission.schema.json','intent-codec.md','fixtures/intent-registry.json','fixtures/intent-vectors.json'])
    assert manifest['status'] == 'submission_intent_frozen_full_release_pending' and manifest['full_contract_released'] is False
    assert manifest['schema_id'] == SCHEMAS['submission']['$id'] == 'urn:urca:contracts:0.1.0:submission:1'
    assert manifest['intent_codec'] == 'urca-intent-v1' and manifest['contract_release_target'] == '0.1.0'
    assert set(manifest['imports']) == {'manifest.json','common.schema.json','context-manifest.json','context.schema.json','authority-manifest.json','authority.schema.json'}, 'import inventory drift'
    for name, digest in manifest['imports'].items():
        assert sha(BASE / name) == digest, 'import drift: ' + name
    return manifest


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--output', type=Path)
    p.add_argument('--sdk-bundle', type=Path)
    p.add_argument('--check-package-only', action='store_true')
    p.add_argument('--sdk-binary', type=Path, default=ROOT / 'integrations/urca/.local/u11/vocabulary-sdk-check')
    args = p.parse_args()
    verify_package()
    bundled = bundle()
    if args.check_package_only:
        print('submission package integrity only; runtime unqualified')
        return
    assert args.output and args.sdk_bundle
    expected, request = {}, []
    for case in DATA['schema_cases']:
        assert valid('submission', case['definition'], case['value']) == case['valid'], case['id']
        name = '__root__' if case['definition'] == '__root__' else 'submission_' + case['definition']
        request.append({'id':case['id'], 'definition':name, 'value':case['value']})
        expected[case['id']] = case['valid']
    args.sdk_bundle.write_text(json.dumps(bundled, indent=2) + '\n')
    run = subprocess.run([str(args.sdk_binary.resolve()),str(args.sdk_bundle.resolve())], input=json.dumps({'cases':request}), text=True, capture_output=True, check=True, timeout=45)
    sdk = json.loads(run.stdout)
    assert sdk.pop('decisions') == expected and sdk['schema_values_preserved'] and sdk['raw_artifact_sha256'] == sha(args.sdk_bundle), 'schema engine mismatch'
    literal_digests = []
    for case in [*DATA['primitive_vectors'], *DATA['codec_vectors']]:
        if 'error' in case:
            continue
        literal = case['expected_utf8'].encode()
        assert literal == bytes.fromhex(case['expected_hex']), case['id']
        openssl = subprocess.run(['openssl','dgst','-sha256','-binary'], input=literal, capture_output=True, check=True, timeout=5).stdout.hex()
        assert openssl == case['expected_sha256'], 'independent literal digest: ' + case['id']
        if 'request' in case:
            measured = commitment(json.dumps(case['request'],ensure_ascii=False).encode(),case['origin'])
            assert measured['document'] == case['expected_document'] and measured['intent_bytes'] == literal and measured['intent_sha256'] == openssl, case['id']
        else:
            assert encode_value(case['value']) == literal, case['id']
        literal_digests.append({'id':case['id'],'bytes':len(literal),'sha256':openssl})
    results = []
    for case in DATA['semantic_cases']:
        value = scene(case)
        before = copy.deepcopy(value)
        result = evaluate(value)
        assert result == case['expected'] and before == value, case['id']
        results.append({'id':case['id'], **result})
    report = {'status':'passed_for_U1.4_contract_reference_only','schema_cases':len(request),'cross_engine_schema_decisions':len(request),'grammar_vectors':len(DATA['primitive_vectors']),'codec_vectors':len(DATA['codec_vectors']),'semantic_cases':len(results),'literal_digests':literal_digests,'semantic_results':results,'schema_sha256':sha(BASE / 'submission.schema.json'),'manifest_sha256':sha(BASE / 'submission-manifest.json'),'sdk_binary_sha256':sha(args.sdk_binary),'sdk_bundle_sha256':sha(args.sdk_bundle),'sdk_projection':sdk,'python_jsonschema':importlib.metadata.version('jsonschema'),'referencing':importlib.metadata.version('referencing'),'openssl_version':subprocess.run(['openssl','version'],text=True,capture_output=True,check=True,timeout=5).stdout.strip(),'runtime_store_or_dispatch_qualified':False,'full_contract_released':False}
    args.output.write_text(json.dumps(report,indent=2)+'\n')
    print(json.dumps({key:value for key,value in report.items() if key not in ('semantic_results','literal_digests')},indent=2))


if __name__ == '__main__':
    main()
