"""Run the selected R2 canonical domain, then verify retained results after restart."""
import argparse
import json
import os
from pathlib import Path
import signal
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[3]

if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', required=True, type=Path)
    args = parser.parse_args()
    root = args.root.resolve()
    assert root.is_dir() and (root / 'provider.json').is_file() and (root / 'token').is_file()
    assert not (root / 'state').exists(), 'Use a fresh prepared private root; preserve existing operation state instead of replaying'
    os.umask(0o077)
    with socket.socket() as selected:
        selected.bind(('127.0.0.1', 0))
        port = selected.getsockname()[1]
    endpoint = f'http://127.0.0.1:{port}/mcp'
    command = [str(root / 'urcafile'), '--state', str(root / 'state'), '--config', str(root / 'provider.json'), '--token-file', str(root / 'token'), '--listen', f'127.0.0.1:{port}']
    receipts = []
    for name, retained in [('initial', False), ('restarted', True)]:
        with (root / f'{name}-server.log').open('wb') as log:
            process = subprocess.Popen(command, stdout=log, stderr=log, start_new_session=True)
            stopped = False
            try:
                for attempt in range(100):
                    assert process.poll() is None, 'Domain startup failed; inspect private server log'
                    try:
                        with urllib.request.urlopen(endpoint, timeout=1):
                            pass
                    except urllib.error.HTTPError as error:
                        if error.code == 405:
                            break
                    except OSError:
                        pass
                    time.sleep(0.05)
                else:
                    raise RuntimeError('domain readiness timeout')
                probe = urllib.request.Request(endpoint, data=b'{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"no-credential","version":"1"}}}', headers={'Content-Type': 'application/json', 'Accept': 'application/json, text/event-stream'})
                try:
                    urllib.request.urlopen(probe, timeout=2)
                    raise AssertionError('Unauthenticated MCP request was accepted')
                except urllib.error.HTTPError as error:
                    assert error.code == 401
                qualifier = ['node', str(ROOT / 'integrations/urca/fileanalysis/qualify.mjs'), '--endpoint', endpoint, '--config', str(root / 'provider.json'), '--token-file', str(root / 'token'), '--output', str(root / name)]
                if retained:
                    qualifier.append('--retained')
                subprocess.run(qualifier, check=True, timeout=230)
                receipt = json.loads((root / name / 'acceptance.json').read_text())
                receipts.append(receipt)
            finally:
                if process.poll() is None:
                    os.killpg(process.pid, signal.SIGTERM)
                try:
                    process.wait(timeout=35)
                    stopped = process.returncode == 0
                except subprocess.TimeoutExpired:
                    os.killpg(process.pid, signal.SIGKILL)
                    process.wait(timeout=5)
                if not stopped:
                    raise RuntimeError('Owned domain did not exit cleanly; preserve private state for inspection')
    assert receipts[0]['operation_ref'] == receipts[1]['operation_ref'] and receipts[0]['evidence_ref'] == receipts[1]['evidence_ref']
    (root / 'lab.json').write_text(json.dumps({'passed': True, 'actual_vm_file_analysis': True, 'generic_mcp_client': True, 'authenticated_domain_endpoint': True, 'unauthenticated_requests_refused': True, 'retained_after_process_restart': True, 'same_operation_and_evidence': True, 'owned_domain_stopped_cleanly': True, 'target_execution_requested': False, 'source_vm_stopped': False, 'acceptance': receipts}, indent=2) + '\n')
    print(json.dumps({'passed': True, 'root': str(root), 'retained_after_restart': True}))
