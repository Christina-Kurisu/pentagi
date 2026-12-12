"""Verify module organization, compatibility evidence and preserved predecessor qualification."""
import hashlib
import importlib.util
import json
from pathlib import Path
import sys

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'integrations/urca/evidence/organization'
sys.path.insert(0, str(ROOT / 'integrations/urca/filedeployment'))


def read(path):
    return json.loads(path.read_text())


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def predecessors():
    entry = read(BASE / 'entry-inputs.json')
    for name, expected in entry['predecessor_manifests'].items():
        assert sha(ROOT / name) == expected, 'changed predecessor manifest: ' + name
    for name, expected in entry['files'].items():
        assert sha(BASE / 'predecessor-sources' / name) == expected, 'changed preserved source: ' + name
    previous_base = ROOT / 'integrations/urca/evidence/refactor'
    previous_entry = read(previous_base / 'entry-inputs.json')
    previous = load('previous_organization', ROOT / 'integrations/urca/refactor/check.py')

    def previous_sha(path):
        name = str(path.relative_to(ROOT))
        return sha(BASE / 'predecessor-sources' / name) if name in entry['files'] else sha(path)

    def preserved_r4():
        for name, expected in previous_entry['files'].items():
            assert sha(previous_base / 'predecessor-sources' / name) == expected
        r4 = load('preserved_r4_organization', ROOT / 'integrations/urca/filedeployment/verify.py')

        def original_sha(path):
            name = str(path.relative_to(ROOT))
            if name in previous_entry['files']:
                return sha(previous_base / 'predecessor-sources' / name)
            return previous_sha(path)

        r4.sha = original_sha
        return {'passed': True, 'scope': 'archived source revisions for R4 historical acceptance', 'r4': r4.verify()}

    previous.sha = previous_sha
    previous.preserved_r4 = preserved_r4
    return previous.verify()


def boundaries():
    raw = (BASE / 'module-boundaries.jsonl').read_text()
    decoder = json.JSONDecoder()
    packages = {}
    while raw.strip():
        value, end = decoder.raw_decode(raw.lstrip())
        packages[value['ImportPath']] = value.get('Imports', [])
        raw = raw.lstrip()[end:]
    forbidden = ['urca/internal/providers', 'urca/internal/fileanalysis', 'urca/internal/adapters', 'github.com/modelcontextprotocol']
    assert all(not any(item.startswith(prefix) for prefix in forbidden + ['urca/internal/capabilities']) for item in packages['urca/internal/core'])
    for name in ['urca/internal/capabilities/functionanalysis', 'urca/internal/capabilities/runtimeobservation']:
        assert all(not any(item.startswith(prefix) for prefix in forbidden) for item in packages[name])
    profile = ROOT / 'urca/internal/capabilities/functionanalysis/profile.json'
    assert profile.read_bytes() == (ROOT / 'urca/internal/fileanalysis/profile.json').read_bytes() == (ROOT / 'backend/pkg/urca/contracts/file-profile.json').read_bytes()
    assert (ROOT / 'urca/internal/providers/rea/tools.json').read_bytes() == (ROOT / 'urca/internal/fileanalysis/rea-tools.json').read_bytes()
    return {'passed': True, 'packages': sorted(packages), 'canonical_schema_projections_identical': True, 'core_and_capabilities_import_no_native_provider_or_mcp_transport': True}


def verify():
    manifest = read(ROOT / 'URCA_PROVIDER_ORGANIZATION_VALIDATION.json')
    assert manifest['status'] == 'complete_for_existing_profiles_and_manual_provider_registration'
    assert manifest['milestones'] == ['O1', 'O2', 'O3', 'O4', 'O5']
    assert sha(ROOT / 'URCA_REMOTE_PROVIDER_ARCHITECTURE.md') == read(BASE / 'entry-inputs.json')['architecture_sha256']
    for name, expected in manifest['files'].items():
        path = (ROOT / name).resolve()
        assert path.is_relative_to(ROOT) and sha(path) == expected, 'changed organization input: ' + name
    domain = (BASE / 'domain-race-final.log').read_text()
    for package in ['urca/internal/fileanalysis', 'urca/internal/core', 'urca/internal/capabilities/functionanalysis', 'urca/internal/providers', 'urca/internal/providers/rea', 'urca/internal/adapters/mcp', 'urca/internal/application']:
        assert 'ok  \t' + package + '\t' in domain
    assert 'FAIL' not in domain and 'FAIL' not in (BASE / 'file-race-final.log').read_text()
    prior_binary = (BASE / 'prior-binary-compatibility.log').read_text()
    assert '--- PASS: TestDeployment_Open_RetainsReleasedBinaryJournalWithoutReplay' in prior_binary and 'FAIL' not in prior_binary
    host = (BASE / 'host-race.log').read_text()
    assert 'FAIL' not in host and 'ok  \tpentagi/pkg/urca' in host
    deployment = (BASE / 'deployment-tests.log').read_text()
    assert 'Ran 5 tests' in deployment and deployment.rstrip().endswith('OK')
    faults = read(BASE / 'mutations.json')
    assert faults['passed'] and len(faults['faults']) == 20 and all(row['assertion_failure'] for row in faults['faults']) and faults['disposable_copies_only']
    build = read(BASE / 'build.json')
    assert build['passed'] and sorted(build['binaries']) == ['urcad', 'urcaextend', 'urcafile']
    return {'passed': True, 'milestones': 5, 'architecture_preserved': True, 'boundaries': boundaries(), 'source_faults_detected': 20, 'predecessor_acceptance': predecessors(), 'scope': 'current source and fixture/regression evidence; original real VM/model acceptance remains historical; no new deployment or live-provider claim'}


if __name__ == '__main__':
    print(json.dumps(verify(), indent=2))
