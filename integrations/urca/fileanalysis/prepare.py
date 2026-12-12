"""Prepare a private, operator-selected R2 fixture profile from R1's binding."""
import argparse
import json
import os
from pathlib import Path
import secrets

ROOT = Path(__file__).resolve().parents[3]

if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--output', required=True, type=Path)
    args = parser.parse_args()
    os.umask(0o077)
    args.output.mkdir(mode=0o700)
    binding = json.loads((ROOT / 'integrations/urca/evidence/r1/provider-binding.json').read_text())
    opened = json.loads((ROOT / 'integrations/urca/evidence/r1/actual/opened.json').read_text())['structuredContent']['result']
    registration = opened['analysis_provider_binding']['analysis_profile']['parameters']['registration_digest']
    config = {'owner_ref': 'r2-local-operator', 'context': {'project_ref': 'r2-owned-fixture', 'artifact_ref': 'r2-observe-x64', 'environment_ref': 'r2-windows-vm', 'provider_binding_ref': 'r2-rea-ida', 'binding_revision': '1'}, 'endpoint': binding['endpoint'], 'path': binding['artifact']['path'], 'sha256': binding['artifact']['sha256'], 'server_started_at': binding['environment']['server_identity']['server']['started_at'], 'server_path': binding['environment']['server_identity']['server']['command_path'], 'registration_digest': registration, 'allow_analysis_process': True, 'allow_analysis_workspace': True}
    (args.output / 'provider.json').write_text(json.dumps(config, indent=2) + '\n')
    (args.output / 'token').write_text(secrets.token_hex(32) + '\n')
    print(json.dumps({'prepared': True, 'output': str(args.output), 'profile': 'urca-file-analysis-v1', 'provider_instance': 'pinned to the R1 observed server; replacement requires operator review'}))
