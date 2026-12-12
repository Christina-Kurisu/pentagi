"""Prove the R1 runner's ownership and admission tests in disposable copies."""
import json
import os
from pathlib import Path
import resource
import signal
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[3]
HERE = Path(__file__).resolve().parent
FAULTS = [
    ('existing_target', 'before.open === false && before.cleanup_pending === false', 'true'),
    ('fixture_hash', 'value.sha256 === fixtureSha256', 'true'),
    ('changed_ownership', 'identity.path === ownedTarget.path && identity.sha256 === ownedTarget.sha256', 'true'),
    ('canonical_null', "Object.hasOwn(value, 'result') ? value.result : value", 'value.result ?? value'),
    ('loopback', "url.hostname === '127.0.0.1'", 'true'),
    ('tool_error', '!result.isError', 'true'),
    ('retained_read', "await call('inspect_analysis_view', { source: { kind: 'retained-evidence', evidence_id: analysis.evidence_id }, view: { kind: 'summary' } }, 'retained-summary', 60000);", 'void analysis;'),
]


def limit():
    resource.setrlimit(resource.RLIMIT_CPU, (25, 25))


def main():
    source = (HERE / 'run.mjs').read_text(); results = []
    for name, before, after in FAULTS:
        assert source.count(before) == 1, name
        with tempfile.TemporaryDirectory(prefix='urca-r1-mutation-') as directory:
            root = Path(directory); (root / 'run.mjs').write_text(source.replace(before, after)); (root / 'run.test.mjs').write_bytes((HERE / 'run.test.mjs').read_bytes())
            env = {**os.environ, 'R1_SDK_DIR': str(ROOT / 'integrations/x64dbg/.local/rea-lab/node_modules/@modelcontextprotocol/client')}
            child = subprocess.Popen(['node', '--max-old-space-size=128', '--test', '--test-reporter=tap', str(root / 'run.test.mjs')], env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limit)
            try:
                output = child.communicate(timeout=35)[0].decode()
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL); child.wait(); raise AssertionError('mutation deadline: ' + name)
            assert child.returncode != 0 and 'ERR_ASSERTION' in output and 'not ok' in output and 'SyntaxError' not in output, (name, output[-2000:])
            results.append({'fault': name, 'assertion_failure': True})
    path = ROOT / 'integrations/urca/evidence/r1/source-mutations.json'; path.write_text(json.dumps({'passed': True, 'faults': results, 'disposable_copies_only': True, 'node_heap_limit_mib': 128, 'per_process_cpu_seconds': 25, 'per_process_wall_seconds': 35}, indent=2) + '\n')
    print('R1 source faults detected:', len(results))


if __name__ == '__main__':
    main()
