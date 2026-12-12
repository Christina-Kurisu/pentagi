"""Create and verify a content-addressed Linux control-host bundle without private inputs."""
import argparse
import hashlib
import json
import os
import re
from pathlib import Path
import shutil
import subprocess

ROOT = Path(__file__).resolve().parents[3]


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(',', ':')).encode()


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def verify(directory, expected=None):
    directory = Path(directory).resolve()
    manifest = json.loads((directory / 'manifest.json').read_text())
    identity = manifest.pop('release_id')
    assert hashlib.sha256(canonical(manifest)).hexdigest() == identity, 'release manifest changed'
    assert expected is None or identity == expected, 'unselected release'
    assert manifest['format'] == 'urca-file-deployment-v1' and manifest['schema_profile'] == 'urca-file-analysis-v1'
    assert not any(p.is_symlink() for p in directory.rglob('*')), 'package symlink refused'
    actual = {str(p.relative_to(directory)) for p in directory.rglob('*') if p.is_file() and p != directory / 'manifest.json'}
    assert actual == set(manifest['files']), 'unexpected or missing package file'
    for name, entry in manifest['files'].items():
        path = directory / name
        assert not path.is_symlink() and path.resolve().is_relative_to(directory) and path.is_file(), 'invalid package path'
        assert path.stat().st_mode & 0o777 == entry['mode'] and sha(path) == entry['sha256'] and path.stat().st_size == entry['bytes'], 'changed package file: ' + name
    manifest['release_id'] = identity
    return manifest


def build(runtime, output, label, notices, go_licenses, project_licenses):
    runtime, output = Path(runtime).resolve(), Path(output).resolve()
    output.mkdir(parents=True, exist_ok=False)
    for name in ['bin', 'payload', 'lib', 'tools', 'contracts', 'licenses']:
        (output / name).mkdir()
    libraries = {}
    for name in ['pentagi', 'urcafile', 'localmodelqual', 'agentgateway']:
        source = runtime / name
        assert source.is_file() and not source.is_symlink()
        shutil.copyfile(source, output / 'payload' / name)
        (output / 'payload' / name).chmod(0o755)
        linked = subprocess.check_output(['ldd', str(source)], text=True)
        for line in linked.splitlines():
            fields = line.split()
            selected = next((value for value in fields if value.startswith('/')), None)
            if selected:
                path = Path(selected).resolve()
                assert str(path).startswith(('/usr/lib/', '/lib/')) and path.is_file()
                assert path.name not in libraries or sha(path) == sha(libraries[path.name]), 'library basename collision'
                libraries[path.name] = path
    for name, source in libraries.items():
        shutil.copyfile(source, output / 'lib' / name)
        (output / 'lib' / name).chmod(0o755)
    loaders = [name for name in libraries if name.startswith('ld-linux-')]
    assert len(loaders) == 1
    for name in ['pentagi', 'urcafile', 'localmodelqual', 'agentgateway']:
        wrapper = '#!/bin/sh\nset -eu\nroot=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)\nexec "$root/lib/' + loaders[0] + '" --library-path "$root/lib" "$root/payload/' + name + '" "$@"\n'
        (output / 'bin' / name).write_text(wrapper)
        (output / 'bin' / name).chmod(0o755)
    shutil.copytree(runtime / 'fe', output / 'frontend')
    for name in ['deploy.py', 'package.py']:
        shutil.copyfile(Path(__file__).parent / name, output / 'tools' / name)
    readme=(Path(__file__).parent/'README.md').read_text()
    (output/'README.md').write_text(re.sub(r'\[([^\]]+)\]\(\.\./[^)]+\)',r'\1 (source-checkout reference)',readme))
    for name in ['profile.json', 'rea-tools.json']:
        shutil.copyfile(ROOT / 'urca/internal/fileanalysis' / name, output / 'contracts' / name)
    shutil.copytree(notices, output / 'licenses/frontend')
    shutil.copytree(go_licenses, output / 'licenses/go')
    shutil.copytree(project_licenses, output / 'licenses/project')
    for directory in [output, *[p for p in output.rglob('*') if p.is_dir()]]:
        directory.chmod(0o755)
    for path in output.rglob('*'):
        assert not path.is_symlink(), 'package symlink refused'
        if path.is_file() and path.parent.name not in ['bin', 'payload', 'lib']:
            path.chmod(0o644)
    help_result = subprocess.run([str(output / 'bin/urcafile'), '--help'], capture_output=True, timeout=10)
    history_supported = b'history-only' in help_result.stdout + help_result.stderr
    manifest = {'history_only_supported': history_supported, 'format': 'urca-file-deployment-v1', 'schema_profile': 'urca-file-analysis-v1', 'label': label, 'host': 'linux-amd64-glibc', 'provider_runtime_included': False, 'files': {str(p.relative_to(output)): {'sha256': sha(p), 'bytes': p.stat().st_size, 'mode': p.stat().st_mode & 0o777} for p in sorted(output.rglob('*')) if p.is_file()}}
    identity = hashlib.sha256(canonical(manifest)).hexdigest()
    manifest['release_id'] = identity
    (output / 'manifest.json').write_bytes(canonical(manifest) + b'\n')
    verify(output, identity)
    return identity


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest='command', required=True)
    b = sub.add_parser('build')
    for name in ['runtime', 'output', 'notices', 'go-licenses', 'project-licenses']:
        b.add_argument('--' + name, required=True, type=Path)
    b.add_argument('--label', required=True)
    v = sub.add_parser('verify')
    v.add_argument('directory', type=Path)
    v.add_argument('--release-id')
    args = parser.parse_args()
    if args.command == 'build':
        identity = build(args.runtime, args.output, args.label, args.notices, args.go_licenses, args.project_licenses)
        print(json.dumps({'built': True, 'release_id': identity, 'output': str(args.output)}))
    else:
        manifest = verify(args.directory, args.release_id)
        print(json.dumps({'verified': True, 'release_id': manifest['release_id'], 'files': len(manifest['files'])}))
