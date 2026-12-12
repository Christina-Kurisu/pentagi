"""Prove saved R1 evidence checks reject semantic changes, not only stale hashes."""
import json
import os
from pathlib import Path
import resource
import signal
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def limit():
    resource.setrlimit(resource.RLIMIT_AS, (536870912, 536870912))
    resource.setrlimit(resource.RLIMIT_CPU, (25, 25))


def main():
    source = (HERE / 'check.py').read_text(); results = []
    needles = ['assert opened ==', 'fixture XOR pseudocode fact', "analysis['relationship_coverage']['status']", "summary['normalized_result']['parent_evidence_id'] ==", "value(directory, 'close') is None", "cleanup['owned_target_released'] is True", 'captured response changed', "parameters']['engine_version'] is None"]
    for index, needle in enumerate(needles):
        lines = [line for line in source.splitlines() if needle in line]; assert len(lines) == 1, needle
        with tempfile.TemporaryDirectory(prefix='r1-check-mutation-') as directory:
            target = Path(directory); (target / 'check.py').write_text(source.replace(lines[0], '    pass')); (target / 'check_test.py').write_bytes((HERE / 'check_test.py').read_bytes())
            env = {**os.environ, 'PYTHONDONTWRITEBYTECODE': '1', 'R1_CAPTURE_DIR': str(ROOT / 'integrations/urca/evidence/r1/actual')}
            child = subprocess.Popen([sys.executable, '-m', 'unittest', 'discover', '-s', str(target), '-p', 'check_test.py', '-v'], env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limit)
            try:
                output = child.communicate(timeout=35)[0].decode()
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL); child.wait(); raise AssertionError('checker mutation deadline')
            assert child.returncode != 0 and 'FAIL:' in output and 'AssertionError' in output and 'SyntaxError' not in output, (needle, output[-1600:])
            results.append({'fault': index + 1, 'removed_check': needle, 'assertion_failure': True})
    (ROOT / 'integrations/urca/evidence/r1/check-mutations.json').write_text(json.dumps({'passed': True, 'faults': results, 'semantic_controls_recompute_response_hashes': True, 'disposable_copies_only': True, 'per_process_memory_bytes': 536870912, 'per_process_cpu_seconds': 25, 'per_process_wall_seconds': 35}, indent=2) + '\n'); print('R1 checker faults detected:', len(results))


if __name__ == '__main__':
    main()
