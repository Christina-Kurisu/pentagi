from pathlib import Path
import shutil
import tempfile
import unittest

from fixtures import fixture
from package import verify


class TestPackage(unittest.TestCase):
    def test_verified_bundle_refuses_content_mode_identity_extra_file_and_symlink_changes(self):
        with tempfile.TemporaryDirectory(prefix='r4-package-test-') as directory:
            release, identity, _, _ = fixture(directory)
            self.assertEqual(verify(release, identity)['schema_profile'], 'urca-file-analysis-v1')
            self.assertNotRegex((release/'README.md').read_text(),r'\]\(\.\./')
            for mode in ['content', 'mode', 'identity', 'extra', 'symlink']:
                with self.subTest(mode=mode):
                    target = Path(directory) / ('changed-' + mode)
                    shutil.copytree(release, target)
                    expected = identity
                    if mode == 'content':
                        path=target/'frontend/index.html'
                        path.write_text('X'*path.stat().st_size)
                    elif mode == 'mode':
                        (target / 'bin/urcafile').chmod(0o644)
                    elif mode == 'identity':
                        expected = 'f' * 64
                    elif mode == 'extra':
                        (target / 'unexpected').write_text('extra')
                    else:
                        (target / 'frontend/index.html').unlink()
                        (target / 'frontend/index.html').symlink_to(release / 'frontend/index.html')
                    with self.assertRaises(AssertionError):
                        verify(target, expected)
