"""Record the selected compiled component graph, installed runtime dependencies and license."""
import hashlib
import json
from pathlib import Path
import re
import shutil
ROOT=Path(__file__).resolve().parents[3]
runtime=ROOT/'integrations/x64dbg/.local/rea-lab'
pending=[runtime/'dist/application/DebuggerObservationService.js',runtime/'dist/providers/x64dbg/X64dbgObservationAdapter.js',runtime/'dist/domain/jsonSerialization.js'];seen=set();packages=set()
while pending:
    path=pending.pop().resolve()
    if path in seen:continue
    assert path.is_relative_to(runtime);seen.add(path)
    for value in re.findall(r'(?:from\s*|import\s*\(?)\s*["\']([^"\']+)["\']',path.read_text()):
        if value.startswith('.'):
            selected=(path.parent/value).resolve()
            if selected.suffix in ['.js','.mjs','.cjs'] and selected.is_file():pending.append(selected)
        elif not value.startswith('node:') and re.fullmatch(r'(?:@[\w.-]+/)?[\w.-]+(?:/[\w./-]+)?',value):packages.add('/'.join(value.split('/')[:2]) if value.startswith('@') else value.split('/')[0])
queue=[(runtime,name) for name in packages];package_roots=set()
while queue:
    parent,name=queue.pop();selected=parent
    while not (selected/'node_modules'/name/'package.json').is_file():
        selected=selected.parent
        assert selected!=selected.parent,'dependency unavailable: '+name
    package=(selected/'node_modules'/name).resolve()
    if package in package_roots:continue
    assert package.is_relative_to(runtime);package_roots.add(package);manifest=json.loads((package/'package.json').read_text())
    queue.extend((package,child) for child in manifest.get('dependencies',{}))
    for path in package.rglob('*'):
        if path.is_file():seen.add(path.resolve())
for name in ['package.json','package-lock.json','LICENSE']:seen.add(runtime/name)
files={str(path.relative_to(runtime)):hashlib.sha256(path.read_bytes()).hexdigest() for path in sorted(seen)}
node=Path(shutil.which('node')).resolve();worker=ROOT/'integrations/urca/extensions/component-worker.mjs'
profile={'id':'urca-rea-component-v1','rea_source_tree_sha256':'7ac6f886301f91a77bcd7861afb65f85e7b44ece7456894b67f1990739839557','component_js_modules':len([p for p in seen if p.is_relative_to(runtime/'dist')]),'runtime_packages':len(package_roots),'node_sha256':hashlib.sha256(node.read_bytes()).hexdigest(),'worker_sha256':hashlib.sha256(worker.read_bytes()).hexdigest(),'files':files}
(ROOT/'urca/internal/adapters/component/profile.json').write_text(json.dumps(profile,indent=2)+'\n');print('Pinned component JS modules:',profile['component_js_modules'],'runtime packages:',len(package_roots),'files:',len(files))
