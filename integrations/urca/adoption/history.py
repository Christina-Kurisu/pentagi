"""Read-only drain and history checks while the owned writers are stopped."""
import fcntl
import json
import os
from pathlib import Path
import sqlite3

from private import private_bytes
from release import canonical, sha


def inspect(root, require_drained=True):
    locks, rows, counts = [], [], {}
    try:
        for relative, table in [('domain/state.db', 'records'), ('hoststate/turns.db', 'conversations')]:
            path = root / relative
            if not path.exists():
                continue
            lock = path.parent / 'writer.lock'
            private_bytes(lock, 4096)
            fd = os.open(lock, os.O_RDWR | os.O_NOFOLLOW)
            locks.append(fd); fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            private_bytes(path, 134217728)
            db = sqlite3.connect(path.as_uri() + '?mode=ro', uri=True, timeout=2)
            try:
                assert db.execute('PRAGMA integrity_check').fetchone()[0] == 'ok', 'journal integrity'
                if table == 'records':
                    assert db.execute('PRAGMA user_version').fetchone()[0] == 1, 'journal format'
                    for kind, ref, raw in db.execute('SELECT kind,ref,body FROM records ORDER BY kind,ref'):
                        rows.append([relative, kind, ref, sha(raw)])
                        counts[kind] = counts.get(kind, 0) + 1
                        value = json.loads(raw)
                        if require_drained and kind == 'operation':
                            assert value['phase'] == 'terminal', 'active domain work'
                            assert not value['quarantined'] and value['outcomes']['execution'] != 'unknown', 'unresolved domain uncertainty'
                    for ref, raw in db.execute('SELECT ref,body FROM blobs ORDER BY ref'):
                        rows.append([relative, 'blob', ref, sha(raw)]); counts['blob'] = counts.get('blob', 0) + 1
                else:
                    for ref, raw in db.execute('SELECT id,body FROM conversations ORDER BY id'):
                        rows.append([relative, 'conversation', ref, sha(raw)]); counts['conversation'] = counts.get('conversation', 0) + 1
                        if require_drained:
                            for turn in json.loads(raw)['turns']:
                                assert turn['state'] not in ['queued', 'running', 'interrupted', 'uncertain'], 'host work unresolved'
                                assert all(step['state'] not in ['dispatching', 'uncertain'] for step in turn.get('steps') or []), 'host dispatch unresolved'
            finally:
                db.close()
        return {'sha256': sha(canonical(rows)), 'counts': counts, 'drained': require_drained}
    finally:
        for fd in locks:
            os.close(fd)
