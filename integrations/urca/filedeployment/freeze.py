"""Freeze only a verified public release and create a deterministic portable archive."""
import argparse
import gzip
import hashlib
import io
import json
from pathlib import Path
import shutil
import tarfile
import tempfile

from package import verify

ROOT = Path(__file__).resolve().parents[3]


def archive(release, path):
    manifest = verify(release)
    with path.open('wb') as destination, gzip.GzipFile(filename='', fileobj=destination, mode='wb', mtime=0) as compressed, tarfile.open(fileobj=compressed, mode='w', format=tarfile.PAX_FORMAT) as bundle:
        for selected in sorted(release.rglob('*')):
            if not selected.is_file():
                continue
            raw = selected.read_bytes()
            entry = tarfile.TarInfo('release/' + str(selected.relative_to(release)))
            entry.size = len(raw)
            entry.mode = selected.stat().st_mode & 0o777
            entry.mtime = 0
            bundle.addfile(entry, io.BytesIO(raw))
    return hashlib.sha256(path.read_bytes()).hexdigest(), manifest['release_id']


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--release', required=True, type=Path)
    parser.add_argument('--output', required=True, type=Path)
    args = parser.parse_args()
    selected = args.release.resolve()
    destination = args.output.resolve()
    verify(selected)
    shutil.copytree(selected, destination)
    archive_path = destination.with_suffix('.tar.gz')
    assert not archive_path.exists()
    first, identity = archive(destination, archive_path)
    with tempfile.TemporaryDirectory(prefix='urca-r4-archive-') as temporary:
        temporary = Path(temporary)
        repeated, _ = archive(destination, temporary / 'repeat.tar.gz')
        assert repeated == first
        with tarfile.open(archive_path, 'r:gz') as bundle:
            bundle.extractall(temporary / 'extract', filter='data')
        verify(temporary / 'extract/release', identity)
    receipt = {'passed': True, 'release_directory': str(destination.relative_to(ROOT)), 'archive': str(archive_path.relative_to(ROOT)), 'release_id': identity, 'archive_sha256': first, 'archive_bytes': archive_path.stat().st_size, 'deterministic_archive': True, 'extracted_release_verified': True, 'private_installation_inputs_included': False, 'signature_or_universal_ABI_claimed': False}
    (ROOT / 'integrations/urca/evidence/r4/release.json').write_text(json.dumps(receipt, indent=2) + '\n')
    print(json.dumps(receipt))
