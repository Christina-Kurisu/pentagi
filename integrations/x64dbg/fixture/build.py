#!/usr/bin/env python3
"""Build the owned observation fixture without executing the generated PE."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('output', type=Path, help='new absolute output directory')
args = parser.parse_args()
output = args.output
if not output.is_absolute() or output.exists():
    parser.error('select a new absolute output directory')
source = Path(__file__).resolve().parent
clang = shutil.which('clang')
link = shutil.which('lld-link')
if clang is None or link is None:
    parser.error('clang and lld-link are required')
def digest(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()
environment = dict(os.environ, SOURCE_DATE_EPOCH='0')
with tempfile.TemporaryDirectory(prefix='pentagi-x64-fixture-') as temporary:
    work = Path(temporary)
    commands = [
        [clang, '--target=x86_64-pc-windows-msvc', '-O1', '-ffreestanding', '-fno-stack-protector', '-fno-ident', '-c', str(source/'observe.c'), '-o', str(work/'observe.obj')],
        [link, '/lib', '/machine:x64', '/def:'+str(source/'kernel32.def'), '/out:'+str(work/'kernel32.lib')],
        [link, '/machine:x64', '/subsystem:console', '/entry:FixtureEntry', '/nodefaultlib', '/dynamicbase', '/nxcompat', '/timestamp:0', '/out:'+str(work/'pentagi-rea-observe-x64.exe'), str(work/'observe.obj'), str(work/'kernel32.lib')],
    ]
    for command in commands:
        subprocess.run(command, check=True, env=environment, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=30)
    expected = json.loads((source/'build.json').read_text())
    binary = work/'pentagi-rea-observe-x64.exe'
    if digest(binary) != expected['sha256'] or binary.stat().st_size != expected['bytes']:
        raise SystemExit('Fixture differs from its reviewed baseline; do not deploy it.')
    for name, expected_digest in expected['source_sha256'].items():
        if digest(source/name) != expected_digest:
            raise SystemExit('Fixture source differs from its reviewed baseline.')
    output.mkdir(mode=0o700)
    binary = work/'pentagi-rea-observe-x64.exe'
    shutil.copyfile(binary, output/binary.name)
    receipt = {'artifact':binary.name, 'bytes':binary.stat().st_size, 'sha256':digest(binary), 'source_sha256':{p.name:digest(p) for p in [source/'observe.c', source/'kernel32.def']}, 'toolchains':{'clang':{'version':subprocess.check_output([clang,'--version'],text=True).splitlines()[0], 'sha256':digest(clang)}, 'lld_link':{'version':subprocess.check_output([link,'--version'],text=True).strip(), 'sha256':digest(link)}}, 'execution':'not_run', 'purpose':'owned benign Windows x64 observation fixture', 'behavior':'Sets an in-process marker, sleeps 30 seconds, exits its own process. No file or network operations.'}
    (output/'build.json').write_text(json.dumps(receipt,indent=2)+'\n')
print(json.dumps(receipt))
