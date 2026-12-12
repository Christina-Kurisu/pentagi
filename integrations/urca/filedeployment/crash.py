"""Qualify only the owned supervisor crash, orphan stop and retained restart path."""
import argparse
import json
from pathlib import Path
import signal
import secrets
import subprocess
import sys
import time

from qualify import ROOT, snapshot


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', required=True, type=Path)
    parser.add_argument('--release', required=True, type=Path)
    args = parser.parse_args()
    root, release = args.root.resolve(), args.release.resolve()
    baseline = snapshot(root)
    identity = json.loads((release / 'manifest.json').read_text())['release_id']
    tools = release / 'tools/deploy.py'
    subprocess.run([sys.executable, str(tools), 'select', '--root', str(root), '--release', str(release), '--release-id', identity], check=True, stdout=subprocess.DEVNULL)
    def start(label):
        process = subprocess.Popen([sys.executable, str(tools), 'run', '--root', str(root)], stdout=(root / ('crash-' + label + '.log')).open('ab'), stderr=subprocess.STDOUT, start_new_session=True)
        for _ in range(300):
            assert process.poll() is None
            value = json.loads(subprocess.check_output([sys.executable, str(tools), 'status', '--root', str(root)], text=True, timeout=10))
            if value['ready']:
                return process
            time.sleep(0.1)
        raise RuntimeError('owned crash-check startup timeout')
    first = start('initial')
    first.kill()
    first.wait(timeout=5)
    stale = json.loads(subprocess.check_output([sys.executable, str(tools), 'status', '--root', str(root)], text=True, timeout=10))
    assert stale['ready'] is False
    rejected = subprocess.run([sys.executable, str(tools), 'run', '--root', str(root)], capture_output=True, text=True, timeout=10)
    assert rejected.returncode != 0 and 'recorded processes still exist' in rejected.stderr
    subprocess.run([sys.executable, str(tools), 'stop', '--root', str(root)], check=True, stdout=subprocess.DEVNULL, timeout=45)
    assert not (root / 'ready.json').exists()
    second = start('recovered')
    try:
        subprocess.run(['node', str(ROOT / 'integrations/urca/fileassistant/retain.mjs'), '--root', str(root), '--output', str(root / ('retained-after-supervisor-crash-'+secrets.token_hex(6)))], check=True, stdout=subprocess.DEVNULL, timeout=30)
        assert snapshot(root) == baseline
    finally:
        subprocess.run([sys.executable, str(tools), 'stop', '--root', str(root)], check=True, stdout=subprocess.DEVNULL, timeout=45)
        second.wait(timeout=5)
    (root / 'supervisor-crash.json').write_text(json.dumps({'passed': True, 'release_id': identity, 'stale_readiness_refused': True, 'restart_with_orphans_refused': True, 'recorded_orphans_stopped': True, 'state_unchanged': True, 'new_analysis_submitted': False, 'owned_services_stopped': True, 'vm_or_provider_stopped': False}, indent=2) + '\n')
    print(json.dumps({'passed': True, 'supervisor_crash_recovery': True, 'state_preserved': True, 'owned_services_stopped': True}))
