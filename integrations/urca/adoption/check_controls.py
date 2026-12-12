"""Prove saved-adoption checks reject altered public receipts and source bytes."""
import argparse
import copy
import json
from pathlib import Path
import shutil
import tempfile

from check_evidence import check
from release import ROOT, read


def main():
    parser = argparse.ArgumentParser(); parser.add_argument('--run', type=Path, required=True); args = parser.parse_args(); source = args.run.resolve(); report = read(source / 'result.json'); release_id, image_id = report['release_id'], report['image_id']; check(source, release_id, image_id, False); cases = []
    for name in ['real_source_upgrade', 'native_count', 'catalog_schema', 'raw_source_bytes', 'native_identity', 'coverage', 'historical_replay', 'gateway_key_status', 'owned_cleanup', 'image_identity']:
        with tempfile.TemporaryDirectory(prefix='urca-u7-receipt-control-') as temporary:
            target = Path(temporary) / 'run'; shutil.copytree(source, target)
            if name in ['real_source_upgrade', 'native_count', 'gateway_key_status', 'image_identity']:
                path = target / 'result.json'; value = read(path)
                if name == 'real_source_upgrade':
                    value.update(actual_native=True, native_source='actual_x64dbg')
                elif name == 'native_count':
                    value['native_reads'] = 0
                elif name == 'image_identity':
                    value['image_id'] = 'sha256:' + '0' * 64
                else:
                    next(row for row in value['cases'] if row['case'] == 'unqualified_gateway_key_denies_before_dispatch')['gateway_status'] = 200
            elif name == 'catalog_schema':
                path = target / 'canonical/catalog.json'; value = read(path); value['result']['tools'][0]['inputSchema'] = {'type': 'object'}
            elif name == 'raw_source_bytes':
                path = target / 'canonical/representation-0.json'; value = read(path); value['original_capsule_base64'] = 'e30='
            elif name in ['native_identity', 'coverage']:
                path = next(path for path in (target / 'canonical').glob('operation-*.json') if read(path)['capability']['alias'] == 'runtime_modules_observe'); value = read(path)
                if name == 'native_identity':
                    value['result']['native_identity']['verification'] = 'verified'
                else:
                    value['result']['coverage']['completeness'] = 'complete'
            elif name == 'historical_replay':
                path = target / 'rollback-history/history.json'; value = read(path); value['turns'][0]['steps'] = []
            else:
                path = target / 'cleanup.json'; value = read(path); value['owned_stack']['owned_processes_stopped'] = False
            path.write_text(json.dumps(value))
            try:
                check(target, release_id, image_id, False)
            except AssertionError:
                cases.append({'case': name, 'rejected': True})
            else:
                raise AssertionError('altered receipt accepted: ' + name)
    check(source, release_id, image_id, False); (ROOT / 'integrations/urca/evidence/u7/controls.json').write_text(json.dumps({'passed': True, 'positive_before_and_after': True, 'cases': cases}, indent=2) + '\n'); print('U7 saved receipt controls rejected:', len(cases))


if __name__ == '__main__':
    main()
