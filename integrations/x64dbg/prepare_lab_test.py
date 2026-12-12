import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

HERE = Path(__file__).resolve().parent


class PrepareLabTest(unittest.TestCase):
    def test_main_prepares_only_explicit_fresh_fixed_owner_lab(self):
        with tempfile.TemporaryDirectory(prefix='rea-lab-prepare-') as temporary:
            root = Path(temporary)/'private'
            command = [sys.executable, str(HERE/'prepare_lab.py'), '--root', str(root), '--tenant', 'lab', '--user', '7', '--flow', '41', '--expected-pid', '6084', '--credential-file', str(Path(temporary)/'not-read.token'), '--allow-direct-qemu-lab']
            result = subprocess.run(command, capture_output=True, text=True, timeout=20)
            self.assertEqual(result.returncode, 0, result.stderr)
            deployment = json.loads((root/'deployment.json').read_text())
            self.assertEqual(deployment['servers'][0]['url'], 'http://127.0.0.1:19094/mcp')
            workspace = deployment['workspaces'][0]
            self.assertEqual((workspace['disclosure'], workspace['roles'], workspace['user_id'], workspace['flow_id']), ('rea_lab', ['pentester'], 7, 41))
            self.assertEqual({item['raw_name'] for item in workspace['approvals']}, {'observe_debugger_status', 'observe_debugger_modules', 'read_debugger_evidence'})
            lab = json.loads((root/'lab.json').read_text())
            self.assertEqual((lab['endpoint'], lab['expected_pid'], lab['acknowledge_plaintext_lab']), ('http://127.0.0.1:9094/', '6084', True))
            self.assertEqual(os.stat(root).st_mode & 0o777, 0o700)
            for name in ['northbound.token', 'owner.json', 'deployment.json', 'lab.json', 'pentagi-lab.env', 'preparation.json', 'state/bindings.json']:
                self.assertEqual(os.stat(root/name).st_mode & 0o777, 0o600, name)
            before = (root/'northbound.token').read_bytes()
            self.assertEqual(len(before.strip()), 64)
            self.assertNotIn(before.strip().decode(), result.stdout+result.stderr)
            repeated = subprocess.run(command, capture_output=True, text=True, timeout=20)
            self.assertEqual(repeated.returncode, 2)
            self.assertEqual((root/'northbound.token').read_bytes(), before)
            for flag, replacement in [('--allow-direct-qemu-lab', None), ('--expected-pid', '0'), ('--user', '9223372036854775808')]:
                invalid = command.copy()
                invalid[invalid.index('--root')+1] = str(Path(temporary)/'invalid')
                position = invalid.index(flag)
                if replacement is None:
                    invalid.pop(position)
                else:
                    invalid[position+1] = replacement
                refused = subprocess.run(invalid, capture_output=True, text=True, timeout=20)
                self.assertEqual(refused.returncode, 2)
                self.assertFalse((Path(temporary)/'invalid').exists())


if __name__ == '__main__':
    unittest.main()
