"""Prove saved-evidence assertions in temporary copies without network access."""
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
FAULTS = [('execution', "assert op['outcomes']['execution'] == 'completed', 'execution classification'", 'pass'), ('retention', "assert op['outcomes']['semantic'] == 'succeeded' and op['outcomes']['retention'] == 'saved', 'semantic and retention outcome'", 'pass'), ('cleanup', "assert op['cleanup'] == 'confirmed' and op['quarantined'] is False, 'owned cleanup classification'", 'pass'), ('known result', "'known_fact': '32-bit argument XOR 0x51a1'", "'known_fact': 'incorrect result'")]


def limits():
    resource.setrlimit(resource.RLIMIT_AS, (512 * 1024**2, 512 * 1024**2))
    resource.setrlimit(resource.RLIMIT_CPU, (15, 15))


if __name__ == '__main__':
    source = (HERE / 'verify.py').read_text()
    rows = []
    for name, before, after in FAULTS:
        assert source.count(before) == 1, name
        with tempfile.TemporaryDirectory(prefix='urca-r2-check-mutation-') as directory:
            case = Path(directory)
            target = case / 'integrations/urca/fileanalysis'
            target.mkdir(parents=True)
            (target / 'verify.py').write_text(source.replace(before, after))
            shutil.copyfile(HERE / 'verify_test.py', target / 'verify_test.py')
            shutil.copytree(ROOT / 'integrations/urca/evidence/r2', case / 'integrations/urca/evidence/r2')
            child = subprocess.Popen([sys.executable, '-m', 'unittest', 'discover', '-s', str(target), '-p', '*_test.py'], env={**os.environ, 'PYTHONDONTWRITEBYTECODE': '1'}, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
            try:
                output = child.communicate(timeout=20)[0].decode()
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL)
                child.wait()
                raise AssertionError('checker mutation deadline: ' + name)
            assert child.returncode != 0 and 'FAIL:' in output and 'AssertionError' in output and 'ERROR:' not in output, (name, output[-2000:])
            rows.append({'fault': name, 'assertion_failure': True})
    (ROOT / 'integrations/urca/evidence/r2/check-mutations.json').write_text(json.dumps({'passed': True, 'faults': rows, 'disposable_copies_only': True, 'semantic_controls_recompute_response_hashes': True, 'per_process_address_space_bytes': 512 * 1024**2, 'per_process_cpu_seconds': 15, 'per_process_wall_seconds': 20}, indent=2) + '\n')
    print('R2 checker faults detected:', len(rows))
