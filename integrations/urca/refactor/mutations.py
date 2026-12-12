"""Check refactor assertions with bounded faults in disposable copies."""
import importlib.util
import json
import os
from pathlib import Path
import shutil
import tempfile

ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'integrations/urca/evidence/refactor'
GO = ROOT / 'integrations/x64dbg/.local/toolchains/go/bin/go'
spec = importlib.util.spec_from_file_location('bounded_runner', ROOT / 'integrations/urca/filedeployment/mutations.py')
runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runner)
ENV = {**os.environ, 'GOTOOLCHAIN': 'local', 'GOPROXY': 'off', 'GOMODCACHE': str(ROOT / 'integrations/urca/.local/go-mod'), 'GOCACHE': str(ROOT / 'integrations/urca/.local/go-cache'), 'GOMEMLIMIT': '256MiB', 'PYTHONDONTWRITEBYTECODE': '1'}
FAULTS = [
    ('request validation', 'contract.go', 'if contracts[alias].resolved.Validate(numbers) != nil {', 'if false {', 'TestQuery_Get_'),
    ('schema selection', 'contract.go', 'contracts[alias].resolved.Validate(numbers)', 'contracts["artifact_inspect"].resolved.Validate(numbers)', 'TestQuery_Get_'),
    ('schema ownership', 'contract.go', 'return document(contracts[alias].raw)', 'return sharedSchemas[alias].(map[string]any)', 'TestContract_Schema_'),
    ('capability identity', 'contract.go', 'domain.Digest(contracts["artifact_inspect"].raw)', 'domain.Digest(profileBytes)', 'TestContract_Schema_'),
    ('intent conflict', 'submission.go', 'if !bytes.Equal(previous, commit) {', 'if bytes.Equal(previous, commit) && false {', 'TestSubmission_Submit_RetainsImmutable'),
    ('dispatch fence', 'execution.go', 'op["phase"] = "fenced"', 'op["phase"] = "pending"', 'TestSubmission_Submit_Fences'),
    ('retention outcome', 'execution.go', 'out["retention"] = "failed"', 'out["retention"] = "saved"', 'TestSubmission_Submit_RetainsKnown'),
    ('intent identity', 'intent.go', 'if !domain.Equal(parsed["capability"], Identity()) {', 'if domain.Equal(parsed["capability"], Identity()) && false {', 'TestIntent_Normalize_'),
]


def check():
    rows = []
    for name, filename, before, after, test in FAULTS:
        with tempfile.TemporaryDirectory(prefix='urca-refactor-fault-') as directory:
            case = Path(directory)
            shutil.copytree(ROOT / 'urca', case / 'urca', ignore=shutil.ignore_patterns('bin', '.local'))
            fixture = 'integrations/urca/evidence/r1/actual/analysis.json'
            destination = case / fixture
            destination.parent.mkdir(parents=True)
            shutil.copyfile(ROOT / fixture, destination)
            target = case / 'urca/internal/fileanalysis' / filename
            source = target.read_text()
            assert before in source, name
            source = source.replace(before, after)
            if name == 'schema ownership':
                source = source.replace('var contracts =', 'var sharedSchemas = domain.Map(document(profileBytes), "tool_schemas")\nvar contracts =')
            target.write_text(source)
            output, code = runner.execute([str(GO), 'test', '-count=1', '-timeout=20s', '-run', test, './internal/fileanalysis'], case / 'urca', ENV)
            assert code != 0 and '--- FAIL: '+test in output and '[build failed]' not in output and 'panic:' not in output, (name, output[-3000:])
            rows.append({'fault': name, 'assertion_failure': True})
            print('Detected:', name, flush=True)
    # Prove both sides of the declaration checker before trusting its positive result.
    with tempfile.TemporaryDirectory(prefix='urca-refactor-moves-') as directory:
        case = Path(directory)
        for name in ['service.go', 'intent.go', 'submission.go', 'execution.go', 'query.go']:
            destination = case / 'urca/internal/fileanalysis' / name
            destination.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(ROOT / 'urca/internal/fileanalysis' / name, destination)
        old = 'integrations/urca/evidence/refactor/predecessor-sources/urca/internal/fileanalysis/service.go'
        destination = case / old
        destination.parent.mkdir(parents=True)
        shutil.copyfile(ROOT / old, destination)
        target = case / 'urca/internal/fileanalysis/query.go'
        original = target.read_text()
        target.write_text(original + '\n// Checker control comment.\n')
        command = [str(GO), 'run', str(ROOT / 'integrations/urca/refactor/moves.go'), str(case)]
        output, code = runner.execute(command, ROOT, ENV)
        assert code == 0 and '"passed":true' in output, output
        target.write_text(original.replace('"not_found"', '"changed"', 1))
        output, code = runner.execute(command, ROOT, ENV)
        assert code != 0 and 'changed moved declaration: Get' in output, output
        rows.append({'fault': 'moved declaration changed', 'assertion_failure': True})
    return {'passed': True, 'faults': rows, 'comment_only_checker_control_passed': True, 'disposable_copies_only': True, 'per_process_address_space_bytes': 4*1024**3, 'per_process_cpu_seconds': 40, 'per_process_wall_seconds': 50}


if __name__ == '__main__':
    (BASE / 'mutations.json').write_text(json.dumps(check(), indent=2)+'\n')
