import copy
import json
import os
from pathlib import Path
import signal
import subprocess
import tempfile
import unittest

from deploy import checked, initialize, process_identity, select, signal_owned, status
from fixtures import fixture


class TestDeploy(unittest.TestCase):
    def test_initialize_pins_private_inputs_owner_effects_and_stable_configuration(self):
        with tempfile.TemporaryDirectory(prefix='r4-install-test-') as directory:
            release, identity, inputs, root = fixture(directory)
            record = initialize(root, release, identity, inputs)
            self.assertEqual(record['ports'], {'domain': 18751, 'gateway': 18752, 'web': 18453})
            self.assertEqual(checked(root)['release_id'], identity)
            (root / 'ready.json').write_text('{"ready":true}')
            (root / 'ready.json').chmod(0o600)
            self.assertFalse(status(root)['ready'])
            installed = subprocess.run(['python3',str(release/'tools/deploy.py'),'status','--root',str(root)],capture_output=True,text=True,timeout=5)
            self.assertEqual(installed.returncode,0,installed.stderr)
            self.assertFalse(json.loads(installed.stdout)['ready'])
            host = json.loads((root / 'assistant.json').read_text())
            self.assertEqual(host['file_analysis']['context']['environment_ref'], 'vm')
            self.assertEqual(host['owner'], {'tenant': 'r4test', 'user': 1, 'flow': 41})
            for path in root.glob('*.json'):
                self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            original = (root / 'provider.json').read_bytes()
            (root / 'provider.json').write_text('{}')
            with self.assertRaises(AssertionError):
                checked(root)
            (root / 'provider.json').write_bytes(original)
            self.assertEqual(checked(root)['release_id'], identity)
            (root / 'domain-token').chmod(0o644)
            with self.assertRaises(AssertionError):
                checked(root)

    def test_initialize_refuses_unselected_owner_effects_and_public_or_linked_inputs(self):
        with tempfile.TemporaryDirectory(prefix='r4-input-test-') as directory:
            release, identity, inputs, _ = fixture(directory)
            original = json.loads(inputs.read_text())
            for mode in ['owner', 'effects', 'ports', 'public', 'symlink']:
                with self.subTest(mode=mode):
                    selected = copy.deepcopy(original)
                    if mode == 'owner':
                        selected['owner']['user'] = 2
                    elif mode == 'effects':
                        selected['provider']['allow_analysis_process'] = False
                    elif mode == 'ports':
                        selected['ports']['domain'] = 80
                    inputs.write_text(json.dumps(selected))
                    inputs.chmod(0o644 if mode == 'public' else 0o600)
                    path = inputs
                    if mode == 'symlink':
                        path = inputs.with_name('linked-inputs.json')
                        path.symlink_to(inputs)
                    with self.assertRaises(AssertionError):
                        initialize(Path(directory) / ('install-' + mode), release, identity, path)

    def test_select_preserves_state_and_requires_matching_stopped_release(self):
        with tempfile.TemporaryDirectory(prefix='r4-select-test-') as directory:
            release, identity, inputs, root = fixture(directory)
            initialize(root, release, identity, inputs)
            sentinel = root / 'domain/retained-fixture'
            sentinel.write_text('original retained history')
            with self.assertRaises(AssertionError):
                select(root, release, 'a' * 64)
            selected = select(root, release, identity)
            self.assertEqual(selected['previous'], [{'release': str(release), 'release_id': identity}])
            self.assertEqual(sentinel.read_text(), 'original retained history')
            (root / 'active.json').write_text(json.dumps({'supervisor': process_identity(os.getpid()), 'children': {}}))
            (root / 'active.json').chmod(0o600)
            with self.assertRaises(AssertionError):
                select(root, release, identity)

    def test_signal_owned_refuses_reused_identity_and_only_stops_its_child(self):
        child = subprocess.Popen(['/bin/sleep', '60'])
        try:
            identity = process_identity(child.pid)
            wrong = {**identity, 'start_ticks': '0'}
            with self.assertRaises(AssertionError):
                signal_owned(wrong, signal.SIGTERM)
            self.assertIsNone(child.poll())
            self.assertTrue(signal_owned(identity, signal.SIGTERM))
            child.wait(timeout=3)
            self.assertIsNone(process_identity(child.pid))
            self.assertFalse(signal_owned(identity, signal.SIGTERM))
        finally:
            if child.poll() is None:
                child.terminate()
                child.wait(timeout=3)
