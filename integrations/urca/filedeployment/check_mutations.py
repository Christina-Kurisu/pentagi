"""Prove saved R4 lifecycle assertions in bounded disposable copies."""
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
FAULTS = [('uncertain execution', "assert lost['outcomes']['execution'] == 'unknown', 'lost execution must remain unknown'"), ('history refusal', "assert operation('history-submit')['error']['code'] == 'history_only', 'history mode accepted submission'")]


def limits():
    resource.setrlimit(resource.RLIMIT_AS, (512 * 1024**2, 512 * 1024**2))
    resource.setrlimit(resource.RLIMIT_CPU, (15, 15))


if __name__ == '__main__':
    rows = []
    for name, before in FAULTS:
        with tempfile.TemporaryDirectory(prefix='r4-checker-fault-') as directory:
            case = Path(directory)
            target = case / 'integrations/urca/filedeployment'
            target.mkdir(parents=True)
            source = (HERE / 'verify.py').read_text()
            assert source.count(before) == 1
            source = source.replace(before, 'pass')
            (target / 'verify.py').write_text(source)
            shutil.copyfile(HERE / 'package.py', target / 'package.py')
            shutil.copyfile(HERE / 'verify_test.py', target / 'verify_test.py')
            copied = case / 'integrations/urca/evidence/r4'
            copied.mkdir(parents=True)
            for item in ['lifecycle.json', 'offline-history.json']:
                shutil.copyfile(ROOT / 'integrations/urca/evidence/r4' / item, copied / item)
            shutil.copytree(ROOT / 'integrations/urca/evidence/r4/lifecycle', copied / 'lifecycle')
            process = subprocess.Popen([sys.executable, '-m', 'unittest', 'discover', '-s', str(target), '-p', 'verify_test.py', '-k', 'false_execution'], env={**os.environ, 'PYTHONDONTWRITEBYTECODE': '1'}, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
            try:
                output = process.communicate(timeout=20)[0].decode()
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                process.wait()
                raise AssertionError('checker mutation deadline: ' + name)
            assert process.returncode != 0 and 'FAIL:' in output and 'AssertionError' in output and 'ERROR:' not in output, (name, output[-2000:])
            rows.append({'fault': name, 'assertion_failure': True})
    (ROOT / 'integrations/urca/evidence/r4/check-mutations.json').write_text(json.dumps({'passed': True, 'faults': rows, 'disposable_copies_only': True, 'per_process_address_space_bytes': 512 * 1024**2, 'per_process_cpu_seconds': 15, 'per_process_wall_seconds': 20}, indent=2) + '\n')
    print('R4 saved-checker faults detected:', len(rows))
