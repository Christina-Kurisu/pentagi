"""Verify preserved R4 acceptance using explicit archived revisions of changed sources."""
import hashlib
import importlib.util
import json
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'integrations/urca/evidence/refactor'
sys.dont_write_bytecode = True
sys.path.insert(0, str(ROOT / 'integrations/urca/filedeployment'))


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def preserved_r4():
    entry = json.loads((BASE / 'entry-inputs.json').read_text())
    for name, expected in entry['predecessor_manifest'].items():
        assert sha(ROOT / name) == expected, 'changed predecessor manifest: ' + name
    for name, expected in entry['files'].items():
        assert sha(BASE / 'predecessor-sources' / name) == expected, 'changed archived revision: ' + name
    spec = importlib.util.spec_from_file_location('qualified_r4', ROOT / 'integrations/urca/filedeployment/verify.py')
    prior = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(prior)
    original_sha = prior.sha

    def archived_sha(path):
        relative = str(path.relative_to(ROOT))
        if relative in entry['files']:
            return original_sha(BASE / 'predecessor-sources' / relative)
        return original_sha(path)

    prior.sha = archived_sha
    receipt = prior.verify()
    return {'passed': True, 'scope': 'R4 historical acceptance with explicit archived source revisions; not a new live qualification', 'archived_source_overrides': sorted(entry['files']), 'r4': receipt}


def verify():
    manifest = json.loads((ROOT / 'URCA_CODE_ORGANIZATION_VALIDATION.json').read_text())
    assert manifest['status'] == 'complete_for_file_analysis_refactor'
    for name, expected in manifest['files'].items():
        path = (ROOT / name).resolve()
        assert path.is_relative_to(ROOT) and sha(path) == expected, 'changed refactor input: ' + name
    moves = json.loads((BASE / 'moves.json').read_text())
    faults = json.loads((BASE / 'mutations.json').read_text())
    assert moves['passed'] and moves['unchanged_production_declarations'] == 10
    assert faults['passed'] and len(faults['faults']) == 9 and all(row['assertion_failure'] for row in faults['faults'])
    assert faults['comment_only_checker_control_passed'] and faults['disposable_copies_only']
    domain = (BASE / 'domain-race.log').read_text()
    host = (BASE / 'host-race.log').read_text()
    assert 'FAIL' not in domain and 'ok  \turca/internal/fileanalysis' in domain
    assert 'FAIL' not in host and 'ok  \tpentagi/pkg/urca' in host
    return {'passed': True, 'architecture_preserved': True, 'unchanged_moved_declarations': 10, 'detected_faults': 9, 'historical_acceptance': preserved_r4(), 'scope': 'refactored source, regression tests and preserved R4 evidence; no new live VM/model qualification or deployment'}


if __name__ == '__main__':
    print(json.dumps(verify(), indent=2))
