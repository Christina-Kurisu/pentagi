import os
from pathlib import Path
import tempfile
import unittest

from private import Lock, directory, private_bytes, public_certificate, strict, write


class TestPrivate(unittest.TestCase):
    def test_public_certificate_allows_readable_certificates_and_refuses_keys_or_shared_writes(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / 'certificate.pem'; path.write_bytes(b'public certificate fixture'); path.chmod(0o644)
            self.assertEqual(public_certificate(path), b'public certificate fixture')
            path.chmod(0o666)
            with self.assertRaisesRegex(AssertionError, 'public certificate refused'):
                public_certificate(path)
            path.chmod(0o644); path.write_bytes(b'-----BEGIN PRIVATE KEY-----')
            with self.assertRaisesRegex(AssertionError, 'private material in public certificate'):
                public_certificate(path)
    def test_private_bytes_refuses_symlinks_links_modes_and_budgets(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); file = root / 'private'; file.write_bytes(b'private'); file.chmod(0o600)
            self.assertEqual(private_bytes(file, 7), b'private')
            with self.assertRaisesRegex(AssertionError, 'private file refused'):
                private_bytes(file, 6)
            alias = root / 'alias'; alias.symlink_to(file)
            with self.assertRaises(OSError):
                private_bytes(alias)
            alias.unlink(); os.link(file, alias)
            with self.assertRaisesRegex(AssertionError, 'private file refused'):
                private_bytes(file)
            alias.unlink(); file.chmod(0o644)
            with self.assertRaisesRegex(AssertionError, 'private file refused'):
                private_bytes(file)

    def test_strict_and_write_keep_duplicate_rejection_and_private_durability(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / 'value.json'; write(path, {'version': 1})
            self.assertEqual(strict(path), {'version': 1}); self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            path.write_bytes(b'{"version":1,"version":2}')
            with self.assertRaisesRegex(AssertionError, 'duplicate configuration field'):
                strict(path)
            with Lock(Path(temporary)):
                with self.assertRaises(BlockingIOError):
                    with Lock(Path(temporary)):
                        pass


if __name__ == '__main__':
    unittest.main()
