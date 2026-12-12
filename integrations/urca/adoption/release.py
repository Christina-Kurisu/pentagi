"""Measured, credential-free payloads for the selected Linux runtime."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import platform
import re
import shutil
import stat
import subprocess
import tarfile

if not __debug__:
    raise SystemExit('Optimized Python is refused; admission checks must remain active')

ROOT = Path(__file__).resolve().parents[3]
RUNTIME = ROOT / 'integrations/x64dbg/.local/rea-lab'


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(',', ':'), ensure_ascii=False).encode()


def read(path):
    return json.loads(path.read_bytes())


def graph():
    builtins = set(json.loads(subprocess.check_output(['node', '-p', "JSON.stringify(require('node:module').builtinModules)"], text=True)))
    script = r'''
const fs=require('node:fs'),path=require('node:path');
const input=JSON.parse(fs.readFileSync(0,'utf8')),ts=require(input.typescript);
const pending=input.entries.map(p=>path.resolve(input.runtime,p)),seen=new Set(),packages=new Set();
while(pending.length){
 const file=pending.pop();if(seen.has(file))continue;
 if(!file.startsWith(input.runtime+'/'))throw new Error('graph escaped');seen.add(file);
 const source=ts.createSourceFile(file,fs.readFileSync(file,'utf8'),ts.ScriptTarget.ESNext,true,ts.ScriptKind.JS);
 const visit=node=>{
  let value;
  if((ts.isImportDeclaration(node)||ts.isExportDeclaration(node))&&node.moduleSpecifier&&ts.isStringLiteral(node.moduleSpecifier))value=node.moduleSpecifier.text;
  if(ts.isCallExpression(node)&&(node.expression.kind===ts.SyntaxKind.ImportKeyword||(ts.isIdentifier(node.expression)&&node.expression.text==='require'))&&node.arguments.length===1&&ts.isStringLiteral(node.arguments[0]))value=node.arguments[0].text;
  if(value){if(value.startsWith('.')){const next=path.resolve(path.dirname(file),value);if(/\.(?:js|mjs|cjs)$/.test(next)&&fs.existsSync(next))pending.push(next);}else packages.add(value);}
  ts.forEachChild(node,visit);
 };visit(source);
}
process.stdout.write(JSON.stringify({files:[...seen],imports:[...packages]}));
'''
    inputs = {'runtime': str(RUNTIME), 'typescript': str(ROOT / 'frontend/node_modules/typescript'), 'entries': ['dist/main/X64dbgLabRuntime.js', 'dist/application/DebuggerObservationService.js', 'dist/providers/x64dbg/X64dbgObservationAdapter.js', 'dist/domain/jsonSerialization.js', 'scripts/rea-x64dbg-lab.mjs']}
    parsed = json.loads(subprocess.check_output(['node', '-e', script], input=canonical(inputs)))
    seen = {Path(p) for p in parsed['files']}
    packages = {'/'.join(value.split('/')[:2]) if value.startswith('@') else value.split('/')[0] for value in parsed['imports'] if not value.startswith(('node:', '#')) and value not in builtins}
    queue, roots = [(RUNTIME, name) for name in packages], set()
    while queue:
        parent, name = queue.pop()
        while not (parent / 'node_modules' / name / 'package.json').is_file():
            parent = parent.parent
            assert parent != parent.parent, 'runtime dependency unavailable: ' + name
        package = (parent / 'node_modules' / name).resolve()
        if package in roots:
            continue
        assert package.is_relative_to(RUNTIME)
        roots.add(package)
        queue.extend((package, child) for child in read(package / 'package.json').get('dependencies', {}))
        seen.update(path.resolve() for path in package.rglob('*') if path.is_file())
    seen.update(RUNTIME / name for name in ['package.json', 'package-lock.json', 'LICENSE'])
    notices = []
    for package in sorted(roots):
        item = read(package / 'package.json')
        notices.append({'name': item['name'], 'version': item['version'], 'license': item.get('license'), 'manifest': str((package / 'package.json').relative_to(RUNTIME)), 'license_files': [str(path.relative_to(RUNTIME)) for path in package.iterdir() if path.is_file() and re.match(r'(?i)^(license|copying|notice)', path.name)]})
    return sorted(seen), notices


def verify(directory, expected):
    manifest = read(directory / 'release.json')
    identity = manifest.pop('release_id')
    assert identity == expected == sha(canonical(manifest)), 'release identity mismatch'
    assert manifest['version'] == 1 and manifest['platform'] == 'linux-x86_64' and manifest['scope'] == 'local-observation-v1'
    required = {'bin/pentagi', 'bin/urcaextend', 'bin/urcactl', 'bin/agentgateway', 'bin/node', 'runtime/component-worker.mjs', 'templates/gateway.json', 'contracts/catalog-u2.json', 'host/fe/index.html'}
    assert required <= set(manifest['files']) and manifest['journal_version'] == 1 and manifest['host_libraries'], 'incomplete runtime payload'
    actual = {str(p.relative_to(directory)) for p in directory.rglob('*') if p.is_file() or p.is_symlink()}
    assert actual == set(manifest['files']) | {'release.json'}, 'release file set changed'
    for name, row in manifest['files'].items():
        path = directory / name
        assert not Path(name).is_absolute() and '..' not in Path(name).parts and path.is_relative_to(directory)
        assert path.is_file() and not path.is_symlink(), 'release symlink'
        assert sha(path.read_bytes()) == row['sha256'] and path.stat().st_size == row['bytes'], 'release file changed: ' + name
        assert stat.S_IMODE(path.stat().st_mode) == row['mode'], 'release mode changed'
    manifest['release_id'] = identity
    assert (directory / 'release.json').read_bytes() == canonical(manifest) + b'\n', 'noncanonical release manifest'
    return manifest


def build(output, binaries):
    assert platform.system() == 'Linux' and platform.machine() == 'x86_64'
    output.mkdir(parents=True, exist_ok=False)
    files = {}
    def add(source, name, executable=False):
        assert source.is_file() and not Path(name).is_absolute() and '..' not in Path(name).parts
        raw = source.read_bytes(); target = output / name
        if name in files:
            assert files[name]['sha256'] == sha(raw), 'conflicting payload path'
            return
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(raw); target.chmod(0o555 if executable else 0o444)
        files[name] = {'sha256': sha(raw), 'bytes': len(raw), 'mode': 0o555 if executable else 0o444}
    for name in ['urcaextend', 'urcactl', 'pentagi']:
        add(binaries / name, 'bin/' + name, True)
    gateway = ROOT / 'integrations/urca/.local/u032/work/target/x86_64-unknown-linux-gnu/release/agentgateway'
    node = Path(shutil.which('node')).resolve()
    add(gateway, 'bin/agentgateway', True); add(node, 'bin/node', True)
    runtime_files, notices = graph(); package_count = len(notices)
    for source in runtime_files:
        add(source, 'runtime/rea/' + str(source.relative_to(RUNTIME)))
    profile = read(ROOT / 'urca/internal/adapters/component/profile.json')
    for name, expected in profile['files'].items():
        assert files['runtime/rea/' + name]['sha256'] == expected, 'component graph drift'
    assert files['bin/node']['sha256'] == profile['node_sha256']
    add(ROOT / 'integrations/urca/extensions/component-worker.mjs', 'runtime/component-worker.mjs')
    assert files['runtime/component-worker.mjs']['sha256'] == profile['worker_sha256']
    for source in sorted((ROOT / 'integrations/urca/.local/u5/fe').rglob('*')):
        if source.is_file():
            add(source, 'host/fe/' + str(source.relative_to(ROOT / 'integrations/urca/.local/u5/fe')))
    for source in sorted((ROOT / 'urca/contracts/v0').rglob('*')):
        if source.is_file():
            add(source, 'contracts/' + str(source.relative_to(ROOT / 'urca/contracts/v0')))
    for source in sorted((ROOT / 'integrations/urca/extensions/licenses').iterdir()):
        add(source, 'licenses/rea-runtime/' + source.name)
    for name in ['LICENSE', 'NOTICE', 'EULA.md', 'urca/go.mod', 'urca/go.sum', 'backend/go.mod', 'backend/go.sum']:
        add(ROOT / name, 'licenses/project/' + name.replace('/', '_'))
    add(ROOT / 'integrations/urca/gateway/gateway.json', 'templates/gateway.json')
    add(ROOT / 'integrations/urca/adoption/Dockerfile', 'templates/Dockerfile')
    for name in ['release.py', 'private.py', 'configuration.py', 'manage.py', 'supervisor.py', 'history.py', 'image.py']:
        add(ROOT / 'integrations/urca/adoption' / name, 'tools/adoption/' + name)
    for source in sorted((binaries / 'licenses').glob('*')):
        add(source, 'licenses/go/' + source.name)
    for source in sorted((binaries / 'frontend-licenses').glob('*')):
        add(source, 'licenses/frontend/' + source.name)
    name = 'licenses/runtime-packages.json'; raw = canonical(notices) + b'\n'; (output / name).write_bytes(raw); (output / name).chmod(0o444); files[name] = {'sha256': sha(raw), 'bytes': len(raw), 'mode': 0o444}
    libraries = {}
    for executable in [binaries / 'pentagi', binaries / 'urcaextend', binaries / 'urcactl', gateway, node]:
        raw = subprocess.check_output(['ldd', str(executable)], text=True)
        for name in re.findall(r'(?:=>\s*)?(/[^\s]+)', raw):
            source = Path(name)
            if source.is_file():
                libraries[str(source)] = sha(source.read_bytes())
                add(source, 'rootfs' + str(source), True)
    ca = Path('/etc/ssl/certs/ca-certificates.crt')
    if not ca.is_file():
        ca = Path('/etc/ssl/cert.pem')
    add(ca, 'rootfs/etc/ssl/certs/ca-certificates.crt')
    entry = read(ROOT / 'integrations/urca/evidence/u7/entry-inputs.json')
    inputs = {name: expected for name, expected in entry['files'].items() if name.startswith(('urca/', 'backend/', 'frontend/src/')) and '/evidence/' not in name}
    for name, expected in inputs.items():
        assert sha((ROOT / name).read_bytes()) == expected, 'source input drift'
    manifest = {'version': 1, 'platform': 'linux-x86_64', 'scope': 'local-observation-v1', 'journal_version': 1, 'canonical_profile': 'urca-u2-first-representation-v1', 'source_inputs': inputs, 'rea_source_tree_sha256': profile['rea_source_tree_sha256'], 'runtime_packages': package_count, 'host_libraries': libraries, 'files': dict(sorted(files.items()))}
    identity = sha(canonical(manifest)); manifest['release_id'] = identity
    (output / 'release.json').write_bytes(canonical(manifest) + b'\n'); (output / 'release.json').chmod(0o444)
    for path in output.rglob('*'):
        if path.is_dir():
            path.chmod(0o555)
    output.chmod(0o555)
    verify(output, identity)
    return manifest


def archive(directory, target, expected):
    verify(directory, expected)
    with tarfile.open(target, 'x', format=tarfile.USTAR_FORMAT) as tar:
        for path in sorted(directory.rglob('*')):
            info = tarfile.TarInfo(str(path.relative_to(directory))); info.mode = stat.S_IMODE(path.stat().st_mode); info.mtime = 0; info.uid = info.gid = 0
            if path.is_dir():
                info.type = tarfile.DIRTYPE; tar.addfile(info)
            else:
                raw = path.read_bytes(); info.size = len(raw); tar.addfile(info, io.BytesIO(raw))
    return sha(target.read_bytes())


def main():
    parser = argparse.ArgumentParser(); sub = parser.add_subparsers(dest='action', required=True)
    b = sub.add_parser('build'); b.add_argument('--output', type=Path, required=True); b.add_argument('--binaries', type=Path, required=True)
    v = sub.add_parser('verify'); v.add_argument('directory', type=Path); v.add_argument('--expected-id', required=True)
    a = sub.add_parser('archive'); a.add_argument('directory', type=Path); a.add_argument('--expected-id', required=True); a.add_argument('--output', type=Path, required=True)
    args = parser.parse_args()
    if args.action == 'build':
        value = build(args.output.resolve(), args.binaries.resolve()); print(json.dumps({'release_id': value['release_id'], 'files': len(value['files']), 'runtime_packages': value['runtime_packages']}))
    elif args.action == 'verify':
        value = verify(args.directory.resolve(), args.expected_id); print(json.dumps({'verified': value['release_id'], 'files': len(value['files'])}))
    else:
        print(json.dumps({'archive_sha256': archive(args.directory.resolve(), args.output.resolve(), args.expected_id)}))


if __name__ == '__main__':
    try:
        main()
    except (AssertionError, OSError, ValueError, KeyError, subprocess.SubprocessError):
        raise SystemExit('Release refused: source, identity, platform or payload validation failed')
