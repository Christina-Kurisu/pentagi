"""Exercise restart and compatible release rollback against retained real installation state."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import sqlite3
import secrets
import subprocess
import time

ROOT = Path(__file__).resolve().parents[3]


def snapshot(root):
    domain = sqlite3.connect('file:' + str(root / 'domain/state.db') + '?mode=ro', uri=True)
    operations = {ref: hashlib.sha256(body).hexdigest() for ref, body in domain.execute("SELECT ref,body FROM records WHERE kind='file.operation'")}
    evidence = {ref: hashlib.sha256(body).hexdigest() for ref, body in domain.execute('SELECT ref,body FROM blobs')}
    host = sqlite3.connect('file:' + str(root / 'history/turns.db') + '?mode=ro', uri=True)
    conversations = {ref: hashlib.sha256(body).hexdigest() for ref, body in host.execute('SELECT id,body FROM conversations')}
    domain.close()
    host.close()
    return {'operations': operations, 'evidence': evidence, 'conversations': conversations}


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', required=True, type=Path)
    parser.add_argument('--release-a', required=True, type=Path)
    parser.add_argument('--release-b', required=True, type=Path)
    args = parser.parse_args()
    root = args.root.resolve()
    baseline = snapshot(root)
    assert len(baseline['operations']) == len(baseline['conversations']) == 1
    tools = args.release_b.resolve() / 'tools/deploy.py'
    receipts = []
    captures=root/('repeatability-'+secrets.token_hex(6));captures.mkdir(mode=0o700)
    for label, release in [('restart', args.release_a), ('upgrade', args.release_b), ('rollback', args.release_a), ('selected-final', args.release_b)]:
        release = release.resolve()
        identity = json.loads((release / 'manifest.json').read_text())['release_id']
        subprocess.run(['python3', str(tools), 'select', '--root', str(root), '--release', str(release), '--release-id', identity], check=True, stdout=subprocess.DEVNULL)
        with (root / ('qualification-' + label + '.log')).open('ab') as log:
            child = subprocess.Popen(['python3', str(tools), 'run', '--root', str(root)], stdout=log, stderr=log, start_new_session=True)
            try:
                for _ in range(300):
                    assert child.poll() is None, 'owned installation failed startup'
                    if (root / 'ready.json').exists():
                        status = subprocess.check_output(['python3', str(tools), 'status', '--root', str(root)], text=True, timeout=10)
                        if json.loads(status)['ready']:
                            break
                    time.sleep(0.1)
                else:
                    raise RuntimeError('installation restart readiness timeout')
                subprocess.run(['node', str(ROOT / 'integrations/urca/fileassistant/retain.mjs'), '--root', str(root), '--output', str(captures / ('retained-' + label))], check=True, stdout=subprocess.DEVNULL, timeout=30)
                assert snapshot(root) == baseline, 'restart/rollback changed retained research history'
                receipts.append({'case': label, 'release_id': identity, 'retained_operation_evidence_and_conversations_unchanged': True, 'new_analysis_submitted': False})
            finally:
                subprocess.run(['python3', str(tools), 'stop', '--root', str(root)], check=True, stdout=subprocess.DEVNULL, timeout=45)
                child.wait(timeout=5)
                assert child.returncode == 0
    receipt = {'passed': True, 'cases': receipts, 'retained_state': baseline, 'owned_services_stopped': True, 'vm_or_provider_stopped': False, 'rollback_scope': 'two selected releases sharing the same canonical storage schema; arbitrary downgrade not qualified'}
    (root / 'repeatability.json').write_text(json.dumps(receipt, indent=2) + '\n')
    print(json.dumps({'passed': True, 'restart_upgrade_rollback_cases': len(receipts), 'operations': len(baseline['operations']), 'owned_services_stopped': True}))
