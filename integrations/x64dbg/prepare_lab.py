#!/usr/bin/env python3
"""Prepare private fixed-owner files for an operator-triggered x64dbg lab."""
import argparse
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import secrets
import shlex
import subprocess

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[1]


def integer(value, maximum):
    if not re.fullmatch(r'[1-9][0-9]*', value) or int(value) > maximum:
        raise argparse.ArgumentTypeError('select a canonical positive identifier')
    return value


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', type=Path, required=True, help='new absolute private output directory')
    parser.add_argument('--user', type=lambda v: integer(v, 9223372036854775807), required=True)
    parser.add_argument('--flow', type=lambda v: integer(v, 9223372036854775807), required=True)
    parser.add_argument('--tenant', default='')
    parser.add_argument('--expected-pid', type=lambda v: integer(v, 4294967295), required=True)
    parser.add_argument('--credential-file', type=Path, required=True)
    parser.add_argument('--port', type=int, default=19094)
    parser.add_argument('--allow-direct-qemu-lab', action='store_true', required=True)
    args = parser.parse_args()
    if not args.root.is_absolute() or str(args.root) != os.path.normpath(args.root) or args.root.exists():
        parser.error('select a new clean absolute private output directory')
    if args.tenant and not re.fullmatch(r'[a-z][a-z0-9_]{0,31}', args.tenant):
        parser.error('invalid tenant identifier')
    if not args.credential_file.is_absolute() or not 1024 <= args.port <= 65535:
        parser.error('select an absolute credential reference and an unprivileged port')
    runtime = HERE/'.local/rea-lab'
    initializer = HERE/'.local/bin/mcpstate'
    if not (runtime/'dist/main/X64dbgLabRuntime.js').is_file() or not initializer.is_file():
        parser.error('build the debugger-lab runtime and mcpstate utility first')
    approval = json.loads((HERE/'catalog-approvals.json').read_text())
    profile = json.loads((REPO/'backend/internal/reaqual/testdata/lab-profile.json').read_text())
    spec = importlib.util.spec_from_file_location('rea_profile', REPO/'integrations/rea/apply.py')
    verifier = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(verifier)
    try:
        verifier.verify(runtime, profile)
    except (OSError, ValueError):
        parser.error('runtime source differs from its reviewed profile; rebuild it first')
    if approval['source_tree_sha256'] != profile['source_tree']['sha256']:
        parser.error('reviewed catalog pins do not match the selected source profile')
    grants = approval['approvals']
    names = [row['raw_name'] for row in grants]
    if len(grants) != 3 or set(names) != {'observe_debugger_status', 'observe_debugger_modules', 'read_debugger_evidence'} or any(not re.fullmatch(r'[0-9a-f]{64}', row['contract_sha256']) for row in grants):
        parser.error('reviewed catalog approvals unavailable')
    root = args.root
    root.mkdir(mode=0o700)

    def private(name, data, mode=0o600):
        path = root/name
        fd = os.open(path, os.O_WRONLY|os.O_CREAT|os.O_EXCL, mode)
        with os.fdopen(fd, 'w') as stream:
            stream.write(data)
        return str(path)

    token = private('northbound.token', secrets.token_urlsafe(48)+'\n')
    instance = 'lab-'+secrets.token_hex(12)
    workspace = 'flow-'+args.flow
    owner = {'version': 1, 'credential_file': token, 'owner': {'tenant_id': args.tenant, 'user_id': args.user, 'flow_id': args.flow}, 'workspace': {'workspace_id': workspace, 'instance_id': instance, 'generation': '1'}}
    owner_path = private('owner.json', json.dumps(owner, indent=2)+'\n')
    config = {'version': 1, 'profile': 'rea_lab', 'transport': 'direct_qemu_tcp', 'acknowledge_plaintext_lab': True, 'endpoint': 'http://127.0.0.1:9094/', 'credential_file': str(args.credential_file), 'owner_file': owner_path, 'expected_pid': args.expected_pid, 'port': args.port, 'checkpoint': str(root/'checkpoint.json')}
    lab = private('lab.json', json.dumps(config, indent=2)+'\n')
    deployment = {'version': 1, 'profile': 'fixed-owner-v1', 'servers': [{'name': 'rea', 'url': f'http://127.0.0.1:{args.port}/mcp', 'token_file': token, 'max_result_bytes': 16777216, 'call_timeout_seconds': 5}], 'workspaces': [{'server': 'rea', 'tenant_id': args.tenant, 'user_id': int(args.user), 'flow_id': int(args.flow), 'workspace_id': workspace, 'instance_id': instance, 'generation': 1, 'roles': ['pentester'], 'disclosure': 'rea_lab', 'approvals': grants}]}
    document = private('deployment.json', json.dumps(deployment, indent=2)+'\n')
    subprocess.run([str(initializer), '-dir', str(root/'state')], check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=10)
    private('run-host-rea.sh', '#!/bin/sh\nset -eu\nexec node '+shlex.quote(str(runtime/'scripts/rea-x64dbg-lab.mjs'))+' --config '+shlex.quote(lab)+'\n', 0o700)
    private('pentagi-lab.env', 'MCP_ENABLED=true\nMCP_CONFIG_PATH='+shlex.quote(document)+'\nMCP_STATE_DIR='+shlex.quote(str(root/'state'))+'\n')
    receipt = {'profile': 'rea_lab', 'scope': 'operator-scripted local QEMU lab only', 'expected_pid': args.expected_pid, 'native_identity': 'unverified', 'source_tree_sha256': profile['source_tree']['sha256'], 'reviewed_approvals_sha256': hashlib.sha256((HERE/'catalog-approvals.json').read_bytes()).hexdigest(), 'credential_contents_read': False, 'network_operations': 0, 'owner_file': owner_path, 'deployment_file': document, 'state_directory': str(root/'state')}
    private('preparation.json', json.dumps(receipt, indent=2)+'\n')
    print(json.dumps({'prepared': True, 'root': str(root), 'next': 'Start run-host-rea.sh, then load pentagi-lab.env into the matching host-native PentAGI process. Keep normal application/database settings.'}))


if __name__ == '__main__':
    main()
