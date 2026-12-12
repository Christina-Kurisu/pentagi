"""Prove R3 artifact and evidence UI checks in bounded disposable copies."""
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[3]
FRONTEND = ROOT / 'frontend'
FAULTS = [('selected artifact', "(conversation?.profile_id ?? status.profile_id) === 'urca-file-analysis-v1'", 'false'), ('retained artifact label', 'conversation?.artifact ?? status.artifact', 'status.artifact'), ('owned cleanup display', '<p>Analysis cleanup: {step.delivery.cleanup}</p>', '<p>Analysis cleanup unavailable</p>')]


def limits():
    resource.setrlimit(resource.RLIMIT_CPU, (30, 30))


if __name__ == '__main__':
    rows = []
    source = FRONTEND / 'src/features/flows/urca/flow-urca-assistant.tsx'
    original = source.read_text()
    for name, before, after in FAULTS:
        assert before in original, name
        with tempfile.TemporaryDirectory(prefix='pentagi-r3-ui-fault-') as directory:
            tree = Path(directory) / 'frontend'
            tree.mkdir()
            for path in FRONTEND.iterdir():
                if path.name in ['node_modules', 'dist', 'e2e', '.git', 'ssl']:
                    continue
                if path.is_dir():
                    shutil.copytree(path, tree / path.name, symlinks=True)
                else:
                    shutil.copy2(path, tree / path.name)
            (tree / 'e2e').mkdir()
            shutil.copy2(FRONTEND / 'e2e/tsconfig.json', tree / 'e2e/tsconfig.json')
            (tree / 'node_modules').symlink_to(FRONTEND / 'node_modules', target_is_directory=True)
            target = tree / source.relative_to(FRONTEND)
            target.write_text(original.replace(before, after))
            child = subprocess.Popen(['node', '--max-old-space-size=512', str(FRONTEND / 'node_modules/vitest/vitest.mjs'), 'run', 'src/features/flows/urca/flow-urca-assistant.test.tsx'], cwd=tree, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
            try:
                output = child.communicate(timeout=40)[0].decode()
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL)
                child.wait()
                raise AssertionError('frontend mutation deadline: ' + name)
            assert child.returncode != 0 and ('AssertionError' in output or 'TestingLibraryElementError' in output or 'Error: expect(' in output) and 'failed' in output, (name, output[-2000:])
            rows.append({'fault': name, 'assertion_failure': True})
    (ROOT / 'integrations/urca/evidence/r3/frontend-mutations.json').write_text(json.dumps({'passed': True, 'faults': rows, 'disposable_copies_only': True, 'node_heap_limit_mib': 512, 'per_process_cpu_seconds': 30, 'per_process_wall_seconds': 40}, indent=2) + '\n')
    print('R3 UI source faults detected:', len(rows))
