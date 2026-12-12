from pathlib import Path
import unittest

from fixtures import Fixture
from release import archive, verify


class TestRelease(unittest.TestCase):
    def setUp(self):
        self.f = Fixture()

    def tearDown(self):
        self.f.close()

    def test_verify_and_archive_reject_drift_and_preserve_deterministic_bytes(self):
        f = self.f; verify(f.release, f.release_id)
        first, second = f.root / 'first.tar', f.root / 'second.tar'
        self.assertEqual(archive(f.release, first, f.release_id), archive(f.release, second, f.release_id))
        path = f.release / 'bin/pentagi'; path.chmod(0o755)
        with self.assertRaisesRegex(AssertionError, 'release mode changed'):
            verify(f.release, f.release_id)
        path.chmod(0o555); path.chmod(0o755); original = path.read_bytes(); path.write_bytes(b'X' + original[1:]); path.chmod(0o555)
        with self.assertRaisesRegex(AssertionError, 'release file changed'):
            verify(f.release, f.release_id)

    def test_verify_refuses_unapproved_identity_and_extra_files(self):
        f = self.f
        with self.assertRaisesRegex(AssertionError, 'release identity mismatch'):
            verify(f.release, '0' * 64)
        (f.release / 'credential.token').write_bytes(b'unexpected')
        with self.assertRaisesRegex(AssertionError, 'release file set changed'):
            verify(f.release, f.release_id)

    def test_verify_refuses_manifest_representation_drift(self):
        f = self.f; path = f.release / 'release.json'; path.chmod(0o644); path.write_bytes(path.read_bytes() + b' '); path.chmod(0o444)
        with self.assertRaisesRegex(AssertionError, 'noncanonical release manifest'):
            verify(f.release, f.release_id)


if __name__ == '__main__':
    unittest.main()
