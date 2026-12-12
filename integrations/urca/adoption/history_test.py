import json
import sqlite3
import unittest

from fixtures import Fixture, journal
from history import inspect
from private import directory




class TestHistory(unittest.TestCase):
    def setUp(self):
        self.f = Fixture()

    def tearDown(self):
        self.f.close()

    def test_inspect_refuses_active_unknown_and_quarantined_work_without_changing_bytes(self):
        f = self.f
        for phase, execution, quarantine in [('pending', 'not_started', False), ('fenced', 'unknown', False), ('terminal', 'unknown', False), ('terminal', 'completed', True)]:
            with self.subTest(phase=phase, execution=execution, quarantine=quarantine):
                journal(f, phase, execution, quarantine); before = (f.instance / 'domain/state.db').read_bytes()
                with self.assertRaises(AssertionError):
                    inspect(f.instance)
                self.assertEqual((f.instance / 'domain/state.db').read_bytes(), before)
        journal(f); first = inspect(f.instance); self.assertEqual(first['counts'], {'operation': 1, 'blob': 1}); self.assertEqual(first, inspect(f.instance))
        db = sqlite3.connect(f.instance / 'domain/state.db'); db.execute('UPDATE blobs SET body=?', (b'changed original evidence',)); db.commit(); db.close()
        self.assertNotEqual(inspect(f.instance)['sha256'], first['sha256'])

    def test_inspect_refuses_unresolved_host_turns(self):
        f = self.f; path = directory(f.instance / 'hoststate'); (path / 'writer.lock').write_bytes(b''); (path / 'writer.lock').chmod(0o600)
        db = sqlite3.connect(path / 'turns.db'); db.execute('CREATE TABLE conversations(id TEXT,body BLOB)'); db.execute('INSERT INTO conversations VALUES(?,?)', ('conversation-a', json.dumps({'turns': [{'state': 'interrupted', 'steps': []}]}).encode())); db.commit(); db.close(); (path / 'turns.db').chmod(0o600)
        with self.assertRaisesRegex(AssertionError, 'host work unresolved'):
            inspect(f.instance)


if __name__ == '__main__':
    unittest.main()
