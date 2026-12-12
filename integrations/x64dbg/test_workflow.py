#!/usr/bin/env python3
"""Exercise the real lab through PentAGI controller/performer/executor and host REA; the database is a test double."""
import argparse
import json
import os
from pathlib import Path
import selectors
import signal
import subprocess
import sys
import time

HERE = Path(__file__).resolve().parent


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', type=Path, required=True, help='new absolute private output directory')
    parser.add_argument('--expected-pid', required=True)
    parser.add_argument('--credential-file', type=Path, required=True)
    parser.add_argument('--allow-direct-qemu-lab', action='store_true', required=True)
    args = parser.parse_args()
    binary = HERE/'.local/bin/controller-real-lab.test'
    if not binary.is_file():
        parser.error('build the rea-tagged controller test binary first')
    setup = subprocess.run([sys.executable, str(HERE/'prepare_lab.py'), '--root', str(args.output), '--tenant', 'lab', '--user', '7', '--flow', '41', '--expected-pid', args.expected_pid, '--credential-file', str(args.credential_file), '--port', '19096', '--allow-direct-qemu-lab'], capture_output=True, text=True, timeout=30)
    if setup.returncode:
        sys.stderr.write('Private lab preparation failed; select a new absolute output directory and valid explicit identifiers.\n')
        return 2
    root = args.output
    owner = json.loads((root/'owner.json').read_text())
    config_path = root/'lab.json'
    config = json.loads(config_path.read_text())
    config['port'] = 0
    config_path.write_text(json.dumps(config, indent=2)+'\n')
    log_fd = os.open(root/'workflow.log', os.O_CREAT|os.O_EXCL|os.O_WRONLY, 0o600)
    host = None
    test = None
    result = 1
    with os.fdopen(log_fd, 'w') as log:
        try:
            host = subprocess.Popen(['node', str(HERE/'.local/rea-lab/scripts/rea-x64dbg-lab.mjs'), '--config', str(config_path)], stdout=subprocess.PIPE, stderr=log, start_new_session=True)
            selector = selectors.DefaultSelector()
            selector.register(host.stdout, selectors.EVENT_READ)
            buffer = b''
            deadline = time.monotonic()+20
            endpoint = None
            while time.monotonic() < deadline and host.poll() is None and len(buffer) < 16384:
                for key, _ in selector.select(timeout=1):
                    data = os.read(key.fd, 4096)
                    if not data:
                        break
                    buffer += data
                    for line in buffer.splitlines():
                        try:
                            ready = json.loads(line)
                        except ValueError:
                            continue
                        if ready.get('profile') == 'rea_lab' and ready.get('endpoint'):
                            endpoint = ready['endpoint']
                            break
                if endpoint:
                    break
            selector.close()
            if endpoint is None:
                raise RuntimeError('Host REA did not start; review workflow.log')
            env = dict(os.environ, PENTAGI_REA_WORKFLOW_ENDPOINT=endpoint, PENTAGI_REA_WORKFLOW_TOKEN_FILE=owner['credential_file'], PENTAGI_REA_WORKFLOW_SCENARIO='normal', PENTAGI_REA_WORKFLOW_WORKSPACE=owner['workspace']['workspace_id'], PENTAGI_REA_WORKFLOW_INSTANCE=owner['workspace']['instance_id'], PENTAGI_REA_WORKFLOW_GO_REPORT=str(root/'workflow-report.json'))
            test = subprocess.Popen([str(binary), '-test.run=^TestMCP_Investigate_QualifiesRealLabWithUnverifiedIdentity$', '-test.v', '-test.timeout=40s'], env=env, stdout=log, stderr=log, start_new_session=True)
            if test.wait(timeout=45) != 0:
                raise RuntimeError('Controlled workflow failed; review workflow.log; no automatic retry was attempted')
            report = json.loads((root/'workflow-report.json').read_text())
            workflow = report['artifact']['workflow_report']
            parent = workflow['original_records'][0]
            modules = parent['normalized_result']['observation']['data']['inventory']['data']['modules']
            present = any(row['path'].replace('\\', '/').split('/')[-1].lower() == 'pentagi-rea-observe-x64.exe' for row in modules)
            if workflow['scope'] != 'rea_lab' or workflow['native_verified'] or not workflow['retained_source_closure'] or not present:
                raise RuntimeError('Expected unverified fixture observation was not retained')
            print(json.dumps({'status': workflow['status'], 'native_identity': 'unverified', 'fixture_filename_present': present, 'records': len(workflow['original_records']), 'database': 'test_double', 'report': str(root/'workflow-report.json')}))
            result = 0
        except (OSError, ValueError, KeyError, RuntimeError, subprocess.TimeoutExpired) as failure:
            sys.stderr.write(str(failure)+'\n')
        finally:
            for process in [test, host]:
                if process is not None and process.poll() is None:
                    os.killpg(process.pid, signal.SIGTERM)
                    try:
                        process.wait(timeout=30)
                    except subprocess.TimeoutExpired:
                        os.killpg(process.pid, signal.SIGKILL)
                        process.wait()
                        result = 1
            if host is not None and host.returncode != 0:
                result = 1
    return result


if __name__ == '__main__':
    raise SystemExit(main())
