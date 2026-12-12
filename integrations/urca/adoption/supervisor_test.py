import subprocess
import socket
import sys
import tempfile
from pathlib import Path
import unittest
from unittest.mock import patch

from supervisor import free, identity, matches, owner
from private import write
from release import sha


class TestSupervisor(unittest.TestCase):
    def test_owner_handles_exit_between_identity_and_command_reads(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); row = {'root': str(root), 'process': {'pid': 99999, 'start_ticks': '1', 'uid': 1000}, 'command_sha256': '1' * 64}; write(root / 'runtime-pid.json', row)
            with patch('supervisor.matches', side_effect=[True, False]), patch('supervisor.Path.read_bytes', return_value=b''):
                self.assertIsNone(owner(root))
    def test_free_refuses_active_listener_and_accepts_closed_reusable_port(self):
        with socket.socket() as server:
            server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); server.settimeout(2); server.bind(('127.0.0.1', 0)); port = server.getsockname()[1]; server.listen()
            with self.assertRaises(OSError):
                free(port)
            with socket.create_connection(('127.0.0.1', port), 2) as client:
                peer, _ = server.accept(); peer.close(); client.recv(1)
        try:
            free(port)
        except OSError as error:
            self.fail('closed reusable port refused: ' + type(error).__name__)
    def test_owner_refuses_another_installation_and_changed_command(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); child = subprocess.Popen([sys.executable, '-c', 'import time;time.sleep(10)'])
            try:
                row = {'root': str(root), 'process': identity(child.pid), 'command_sha256': sha((Path('/proc') / str(child.pid) / 'cmdline').read_bytes())}; write(root / 'runtime-pid.json', row)
                self.assertEqual(owner(root), row['process'])
                row['command_sha256'] = '0' * 64; write(root / 'runtime-pid.json', row)
                with self.assertRaisesRegex(AssertionError, 'supervisor command identity changed'):
                    owner(root)
                row['root'] = str(root / 'other'); write(root / 'runtime-pid.json', row)
                with self.assertRaisesRegex(AssertionError, 'supervisor belongs to another installation'):
                    owner(root)
                self.assertIsNone(child.poll())
            finally:
                child.terminate(); child.wait(timeout=5)
    def test_matches_refuses_reused_pid_identity_and_only_accepts_owned_live_process(self):
        child = subprocess.Popen([sys.executable, '-c', 'import time;time.sleep(10)'])
        try:
            row = identity(child.pid); self.assertTrue(matches(row)); row['start_ticks'] = '0'; self.assertFalse(matches(row))
        finally:
            child.terminate(); child.wait(timeout=5)
        self.assertFalse(matches(row))


if __name__ == '__main__':
    unittest.main()
