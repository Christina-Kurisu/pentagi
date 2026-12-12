import copy
import contextlib
import io
import signal
import subprocess
import sys
import unittest
from unittest.mock import patch

import manage

from fixtures import Fixture, journal
from private import strict, write
from release import ROOT


class TestManage(unittest.TestCase):
    def setUp(self):
        self.f = Fixture()

    def tearDown(self):
        self.f.close()

    def test_stop_accepts_confirmed_cleanup_before_the_supervisor_disappears(self):
        f = self.f; f.stage(); row = {'pid': 99999, 'start_ticks': '1', 'uid': 1000}; write(f.instance / 'run.json', {'state': 'stopped', 'owned_processes_stopped': True, 'supervisor': row})
        with patch.object(sys, 'argv', ['manage', '--root', str(f.instance), 'stop']), patch('manage.owner', side_effect=[row, AssertionError('process exited during polling')]) as known, patch('manage.os.kill') as kill, contextlib.redirect_stdout(io.StringIO()):
            manage.main()
        self.assertEqual(known.call_count, 1); kill.assert_called_once_with(99999, signal.SIGTERM)

    def test_optimized_python_refuses_before_any_installation_write(self):
        f = self.f; result = subprocess.run([sys.executable, '-O', str(ROOT / 'integrations/urca/adoption/manage.py'), '--root', str(f.instance), 'status'], capture_output=True, timeout=10)
        self.assertNotEqual(result.returncode, 0); self.assertIn(b'Optimized Python is refused', result.stderr); self.assertFalse(f.instance.exists())

    def test_install_refuses_existing_unmanaged_data_without_modifying_it(self):
        f = self.f; f.instance.mkdir(mode=0o700); sentinel = f.instance / 'existing-journal'; sentinel.write_bytes(b'original user state'); sentinel.chmod(0o600)
        refused = f.command('install', '--release', f.release, '--expected-id', f.release_id, success=False)
        self.assertIn('refusing unmanaged nonempty installation', refused); self.assertEqual(sentinel.read_bytes(), b'original user state'); self.assertFalse((f.instance / 'installation.json').exists()); self.assertFalse((f.instance / 'releases').exists())

    def test_activate_and_rollback_preserve_history_and_require_exact_receipts(self):
        f = self.f; first = f.stage(); journal(f); history = f.command('history'); receipt, expected = f.receipt(first)
        refused = f.command('activate', '--generation', first, '--qualification', receipt, '--expected-qualification-sha256', '0' * 64, success=False); self.assertIn('qualification receipt changed', refused)
        f.command('activate', '--generation', first, '--qualification', receipt, '--expected-qualification-sha256', expected)
        spec = copy.deepcopy(f.spec); spec['ports']['web'] = 20444; write(f.root / 'spec-b.json', spec); second = f.stage('spec-b.json'); receipt_b, expected_b = f.receipt(second)
        f.command('activate', '--generation', second, '--qualification', receipt_b, '--expected-qualification-sha256', expected_b); self.assertEqual(f.command('history'), history)
        rollback = f.command('rollback'); self.assertEqual(rollback['generation_id'], first); self.assertTrue(rollback['rollback']); self.assertEqual(f.command('history'), history)

    def test_activate_refuses_undrained_work_and_fixture_receipt_for_real_promotion(self):
        f = self.f; first = f.stage(); receipt, expected = f.receipt(first); journal(f, phase='fenced', execution='unknown')
        refused = f.command('activate', '--generation', first, '--qualification', receipt, '--expected-qualification-sha256', expected, success=False); self.assertIn('active domain work', refused); self.assertFalse((f.instance / 'active.json').exists())
        spec = copy.deepcopy(f.spec); spec['tier'] = 'local-lab'; write(f.root / 'real.json', spec); second = f.stage('real.json'); f.spec = spec; receipt, expected = f.receipt(second)
        refused = f.command('activate', '--generation', second, '--qualification', receipt, '--expected-qualification-sha256', expected, success=False); self.assertIn('real acceptance required for adoption', refused); self.assertFalse((f.instance / 'active.json').exists())

    def test_start_without_adoption_never_dispatches(self):
        f = self.f; f.stage(); refused = f.command('start', success=False); self.assertIn('FileNotFoundError', refused); self.assertFalse((f.instance / 'run.json').exists())

    def test_compose_refuses_output_in_application_data(self):
        f = self.f; f.spec.update(host_mode='docker', image_id='sha256:' + '1' * 64); write(f.root / 'spec.json', f.spec); generation = f.stage()
        refused = f.command('compose', '--generation', generation, '--output', f.instance / 'appdata' / 'compose.json', success=False)
        self.assertIn('compose output must be a new private operator file', refused); self.assertFalse((f.instance / 'appdata/compose.json').exists())


if __name__ == '__main__':
    unittest.main()
