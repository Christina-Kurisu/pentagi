#!/usr/bin/env python3
"""Prepare qualification tests after verifying the frozen lifecycle runtime."""
import hashlib
from pathlib import Path
import sys

if len(sys.argv) != 2:
    raise SystemExit('usage: prepare.py /absolute/disposable/rea')
root = Path(sys.argv[1])
if not root.is_absolute() or (root / '.git').exists():
    raise SystemExit('a disposable absolute source archive is required')
setup = root / 'tests/boundary/cli/setupProviderReadiness.test.ts'
original = setup.read_bytes()
needle = b'// The recording java shadows any host JVM in the system directories.\n      PATH: `${bin}:/usr/bin:/bin`,'
replacement = b'// Keep installed Ghidra launchers outside this unconfigured fixture.\n      PATH: bin,'
if hashlib.sha256(original).hexdigest() == 'e660acc39c4e7f822b8050d5d5f8aa27f69cc7a452cf7f3a9a8834947c02df04':
    if original.count(needle) != 1:
        raise SystemExit('nonunique setup fixture anchor')
    updated = original.replace(needle, replacement)
    temporary = setup.with_suffix('.qualification')
    temporary.write_bytes(updated)
    temporary.replace(setup)
else:
    restored = original.replace(replacement, needle)
    if original.count(replacement) != 1 or hashlib.sha256(restored).hexdigest() != 'e660acc39c4e7f822b8050d5d5f8aa27f69cc7a452cf7f3a9a8834947c02df04':
        raise SystemExit('setup fixture source drift')
workflow = root / 'tests/boundary/mcp/pentagiWorkflow.test.ts'
workflow.write_bytes((Path(__file__).resolve().parent / 'pentagiWorkflow.test.ts').read_bytes())
print('Prepared isolated workflow/setup tests; production runtime source is unchanged.')
