"""Build the owned Go executables twice without changing qualified predecessors."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess

from release import ROOT, sha


def main():
    parser = argparse.ArgumentParser(); parser.add_argument('--output', type=Path, required=True); args = parser.parse_args(); out = args.output.resolve(); out.mkdir(parents=True, exist_ok=False)
    go = ROOT / 'integrations/x64dbg/.local/toolchains/go/bin/go'
    common = {**os.environ, 'GOTOOLCHAIN': 'local', 'GOENV': 'off', 'GOPROXY': 'off', 'CGO_ENABLED': '1', 'GOMAXPROCS': '3', 'GOMEMLIMIT': '768MiB', 'TMPDIR': '/tmp', 'GOTMPDIR': '/tmp'}
    rows = {}
    module_records = []
    for module, cache, commands in [('urca', 'integrations/urca/.local/go-mod', ['urcaextend', 'urcactl']), ('backend', 'integrations/x64dbg/.local/go-work/pkg/mod', ['pentagi'])]:
        env = {**common, 'GOMODCACHE': str(ROOT / cache), 'GOCACHE': str(ROOT / 'integrations/urca/.local/go-cache')}
        for command in commands:
            subprocess.run([str(go), 'build', '-trimpath', '-o', str(out / command), './cmd/' + command], cwd=ROOT / module, env=env, check=True)
            rows[command] = sha((out / command).read_bytes())
            modules = subprocess.check_output([str(go), 'list', '-deps', '-json', './cmd/' + command], cwd=ROOT / module, env=env, text=True)
            decoder = json.JSONDecoder(); remaining = modules
            while remaining.strip():
                row, end = decoder.raw_decode(remaining.lstrip()); remaining = remaining.lstrip()[end:]
                if 'Module' in row and 'Dir' in row['Module']:
                    module_records.append(row['Module'])
    licenses = out / 'licenses'; licenses.mkdir()
    module_records = list({row['Path']: row for row in module_records}.values())
    for row in module_records:
        directory = Path(row['Dir'])
        for path in directory.iterdir():
            if path.is_file() and re.match(r'(?i)^(LICENSE|COPYING|NOTICE)', path.name):
                name = (row['Path'] + '@' + row.get('Version', 'local') + '-' + path.name).replace('/', '_')
                (licenses / name).write_bytes(path.read_bytes())
    report = {'go': subprocess.check_output([str(go), 'version'], text=True).strip(), 'binaries': rows, 'license_files': len(list(licenses.iterdir())), 'dependency_modules': [{'path': row['Path'], 'version': row.get('Version', 'local'), 'sum': row.get('Sum')} for row in module_records]}
    (out / 'build.json').write_text(json.dumps(report, indent=2) + '\n'); print(json.dumps({'built': rows, 'license_files': report['license_files']}))


if __name__ == '__main__':
    main()
