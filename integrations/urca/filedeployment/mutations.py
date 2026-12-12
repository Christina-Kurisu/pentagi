"""Prove R4 deployment/history assertions in bounded disposable copies."""
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[3]
HERE = Path(__file__).resolve().parent
GO = ROOT / 'integrations/x64dbg/.local/toolchains/go/bin/go'
PYTHON = [
    ('package content', 'package.py', 'and sha(path) == entry[\'sha256\']', '', 'TestPackage'),
    ('package mode', 'package.py', "path.stat().st_mode & 0o777 == entry['mode'] and ", '', 'TestPackage'),
    ('selected release', 'package.py', 'expected is None or identity == expected', 'True', 'TestPackage'),
    ('package inventory', 'package.py', "assert actual == set(manifest['files']), 'unexpected or missing package file'", 'pass', 'TestPackage'),
    ('pinned private inputs', 'deploy.py', "hashlib.sha256(private(root / name)).hexdigest() == expected", 'True', 'TestDeploy'),
    ('private permissions', 'deploy.py', 'info.st_mode & 0o077 == 0', 'True', 'TestDeploy'),
    ('fixed owner', 'deploy.py', "assert model['owner'] == {'tenant_id': owner['tenant'], 'user_id': owner['user'], 'flow_id': owner['flow'], 'provider': 'custom'}", 'assert True', 'TestDeploy'),
    ('analysis effect', 'deploy.py', "provider['allow_analysis_process'] is True", 'True', 'TestDeploy'),
    ('stopped release selection', 'deploy.py', "assert all(process_identity(item['pid']) is None for item in [active['supervisor'], *active['children'].values()]), 'stop owned services before selecting a release'", 'pass', 'TestDeploy'),
    ('stale readiness', 'deploy.py', "live = False", "live = (root / 'ready.json').exists()", 'TestDeploy'),
    ('owned process identity', 'deploy.py', 'assert current == identity', 'assert current["pid"] == identity["pid"]', 'TestDeploy'),
    ('immutable tool bytecode', 'deploy.py', 'sys.dont_write_bytecode = True', 'sys.dont_write_bytecode = False', 'TestDeploy'),
]


def limits():
    resource.setrlimit(resource.RLIMIT_AS, (4 * 1024**3, 4 * 1024**3))
    resource.setrlimit(resource.RLIMIT_CPU, (40, 40))


def execute(command, cwd, env):
    child = subprocess.Popen(command, cwd=cwd, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
    try:
        return child.communicate(timeout=50)[0].decode(), child.returncode
    except subprocess.TimeoutExpired:
        os.killpg(child.pid, signal.SIGKILL)
        child.wait()
        raise AssertionError('mutation deadline')


if __name__ == '__main__':
    rows = []
    for name, file, before, after, test in PYTHON:
        with tempfile.TemporaryDirectory(prefix='r4-source-fault-') as directory:
            case = Path(directory)
            target = case / 'integrations/urca/filedeployment'
            shutil.copytree(HERE, target, ignore=shutil.ignore_patterns('__pycache__'))
            contracts = case / 'urca/internal/fileanalysis'
            contracts.mkdir(parents=True)
            for item in ['profile.json', 'rea-tools.json']:
                shutil.copyfile(ROOT / 'urca/internal/fileanalysis' / item, contracts / item)
            path = target / file
            source = path.read_text()
            assert before in source, name
            mutated = source.replace(before, after)
            if name == 'owned process identity':
                mutated = mutated.replace("assert process_identity(identity['pid']) == identity", "assert process_identity(identity['pid'])['pid'] == identity['pid']")
            path.write_text(mutated)
            output, code = execute([sys.executable, '-m', 'unittest', 'discover', '-s', str(target), '-p', '*_test.py', '-k', test], case, {**os.environ, 'PYTHONDONTWRITEBYTECODE': '1'})
            assert code != 0 and 'FAIL:' in output and 'AssertionError' in output and 'ERROR:' not in output, (name, output[-2500:])
            rows.append({'fault': name, 'assertion_failure': True})
            print('Detected:', name, flush=True)
    for name, file, before, after in [('history submission', 'history.go', 's.readOnly = true', 's.readOnly = false'), ('history uncertainty', 'service.go', 'out["execution"] = "unknown"', 'out["execution"] = "not_started"')]:
        with tempfile.TemporaryDirectory(prefix='r4-history-fault-') as directory:
            case = Path(directory)
            shutil.copytree(ROOT / 'urca', case / 'urca', ignore=shutil.ignore_patterns('bin', '.local'))
            path = case / 'urca/internal/fileanalysis' / file
            source = path.read_text()
            assert before in source, name
            path.write_text(source.replace(before, after))
            env = {**os.environ, 'GOTOOLCHAIN': 'local', 'GOPROXY': 'off', 'GOMODCACHE': str(ROOT / 'integrations/urca/.local/go-mod'), 'GOCACHE': str(ROOT / 'integrations/urca/.local/go-cache'), 'GOMEMLIMIT': '256MiB'}
            output, code = execute([str(GO), 'test', '-count=1', '-timeout=15s', '-run', 'TestHistory_', './internal/fileanalysis'], case / 'urca', env)
            assert code != 0 and '--- FAIL: TestHistory_' in output and '[build failed]' not in output and 'panic:' not in output, (name, output[-2500:])
            rows.append({'fault': name, 'assertion_failure': True})
            print('Detected:', name, flush=True)
    (ROOT / 'integrations/urca/evidence/r4/source-mutations.json').write_text(json.dumps({'passed': True, 'faults': rows, 'disposable_copies_only': True, 'per_process_address_space_bytes': 4 * 1024**3, 'per_process_cpu_seconds': 40, 'per_process_wall_seconds': 50}, indent=2) + '\n')
