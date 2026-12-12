"""Prove the receipt checker rejects independently altered saved evidence."""
import base64
import json
from pathlib import Path
import shutil
import tempfile

from check_evidence import ROOT, digest, read, verify


def save(path, value):
    path.write_text(json.dumps(value))


def wrap(row, original):
    raw = json.dumps(original, separators=(',', ':')).encode()
    row.update(original_capsule_base64=base64.b64encode(raw).decode(), original_capsule_bytes=len(raw), original_capsule_sha256=digest(raw))


def main():
    source = ROOT / 'integrations/urca/evidence/u6/release-normal'
    verify(source)
    cases = []
    for case in ['canonical_schema', 'native_count', 'context', 'registered_identity', 'original_producer', 'record_bytes', 'source_links', 'capture_boundary', 'coverage', 'cleanup']:
        with tempfile.TemporaryDirectory(prefix='urca-u6-receipt-control-') as temporary:
            target = Path(temporary) / 'receipt'
            shutil.copytree(source, target)
            if case == 'canonical_schema':
                path = target / 'catalog.json'; value = read(path); value['result']['tools'][0]['inputSchema'] = {'type': 'object'}
            elif case == 'native_count':
                path = target / 'result.json'; value = read(path); value['native_reads'] = 0
            elif case == 'coverage':
                path = target / 'operation-4.json'; value = read(path); value['result']['coverage']['completeness'] = 'complete'
            elif case == 'cleanup':
                path = target / 'cleanup.json'; value = read(path); value['native_stop_attempted'] = True
            else:
                path = target / 'representation-3.json'; value = read(path)
                if case == 'context':
                    value['captured_context']['provider_binding_ref'] = 'binding-a'
                elif case == 'registered_identity':
                    value['realization_ref'] = 'component-a'
                elif case == 'original_producer':
                    value['original_source']['provider_ref'] = 'rea-x64dbg'
                elif case == 'capture_boundary':
                    value['original_source']['capture_kind'] = 'provider_wire'
                    operation_path = target / 'operation-3.json'; operation = read(operation_path); operation['result']['source']['capture_kind'] = 'provider_wire'; save(operation_path, operation)
                else:
                    original = json.loads(base64.b64decode(value['original_capsule_base64']))
                    row = original['records'][0]
                    record = json.loads(base64.b64decode(row['utf8_base64']))
                    if case == 'record_bytes':
                        record['raw_result'] = {'content': []}
                    else:
                        record['evidence_links'] = ['ev_missing']
                    raw = json.dumps(record).encode(); row['utf8_base64'] = base64.b64encode(raw).decode()
                    if case == 'source_links':
                        row.update(bytes=len(raw), sha256=digest(raw))
                    wrap(value, original)
            save(path, value)
            try:
                verify(target)
            except AssertionError as error:
                cases.append({'case': case, 'rejected': True, 'reason': str(error)})
            else:
                raise AssertionError('receipt control accepted: ' + case)
    verify(source)
    result = {'passed': True, 'baseline_before_and_after': True, 'cases': cases}
    (ROOT / 'integrations/urca/evidence/u6/controls.json').write_text(json.dumps(result, indent=2) + '\n')
    print('U6 receipt controls rejected:', len(cases))


if __name__ == '__main__':
    main()
