"""Retain shipped production frontend notices without fetching dependencies."""
import argparse
import json
from pathlib import Path
import re

from release import ROOT, canonical, read, sha


def main():
    parser = argparse.ArgumentParser(); parser.add_argument('--output', type=Path, required=True); args = parser.parse_args(); out = args.output.resolve(); out.mkdir(parents=True, exist_ok=False)
    frontend = ROOT / 'frontend'; queue = [(frontend, name, False) for name in read(frontend / 'package.json')['dependencies']]; seen, rows = set(), []
    while queue:
        parent, name, optional = queue.pop(); directory = parent
        while not (directory / 'node_modules' / name / 'package.json').is_file():
            if directory == directory.parent:
                assert optional, 'production dependency missing: ' + name
                break
            directory = directory.parent
        else:
            package = (directory / 'node_modules' / name).resolve()
            if package in seen:
                continue
            seen.add(package); manifest = read(package / 'package.json'); assert package.is_relative_to(frontend / 'node_modules')
            queue.extend((package, dependency, False) for dependency in manifest.get('dependencies', {})); queue.extend((package, dependency, True) for dependency in manifest.get('optionalDependencies', {}))
            retained = []
            for path in sorted(package.iterdir()):
                if path.is_file() and re.match(r'(?i)^(license|copying|notice)', path.name):
                    target = (manifest['name'] + '@' + manifest['version'] + '-' + path.name).replace('/', '_'); (out / target).write_bytes(path.read_bytes()); retained.append({'file': target, 'sha256': sha(path.read_bytes())})
            rows.append({'name': manifest['name'], 'version': manifest['version'], 'declared_license': manifest.get('license'), 'manifest_sha256': sha((package / 'package.json').read_bytes()), 'texts': retained})
    rows.sort(key=lambda row: (row['name'], row['version'])); (out / 'packages.json').write_bytes(canonical({'packages': rows, 'lockfile_sha256': sha((frontend / 'pnpm-lock.yaml').read_bytes())}) + b'\n'); print(json.dumps({'production_packages': len(rows), 'retained_files': len(list(out.iterdir()))}))


if __name__ == '__main__':
    main()
