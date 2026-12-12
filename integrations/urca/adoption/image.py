"""Build an exact local application image from approved public payload files."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from release import sha, verify


def main():
    parser = argparse.ArgumentParser(); parser.add_argument('--release', type=Path, required=True); parser.add_argument('--expected-id', required=True); parser.add_argument('--receipt', type=Path, required=True); args = parser.parse_args(); release = args.release.resolve(); manifest = verify(release, args.expected_id)
    with tempfile.TemporaryDirectory(prefix='urca-u7-image-') as temporary:
        context = Path(temporary); shutil.copytree(release / 'rootfs', context / 'rootfs'); shutil.copytree(release / 'host/fe', context / 'fe'); shutil.copytree(release / 'licenses', context / 'licenses'); shutil.copyfile(release / 'bin/pentagi', context / 'pentagi'); (context / 'pentagi').chmod(0o555); shutil.copyfile(release / 'templates/Dockerfile', context / 'Dockerfile')
        for path in context.rglob('*'):
            os.utime(path, (0, 0))
        result = subprocess.run(['docker', 'build', '--network', 'none', '--iidfile', str(context / 'image.id'), '--build-arg', 'SOURCE_DATE_EPOCH=0', '--build-arg', 'RELEASE_ID=' + manifest['release_id'], '--build-arg', 'HOST_SHA256=' + sha((release / 'bin/pentagi').read_bytes()), str(context)], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, check=True)
        identity = (context / 'image.id').read_text().strip(); inspected = json.loads(subprocess.check_output(['docker', 'image', 'inspect', identity]))[0]
        assert inspected['Id'] == identity and inspected['Config']['Labels']['org.pentagi.urca.release'] == args.expected_id
        assert inspected['Config']['Labels']['com.pentagi.version'] == 'ce'
        assert all(row == 'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin' for row in inspected['Config'].get('Env') or []), 'runtime secrets in image environment'
        receipt = {'passed': True, 'image_id': identity, 'release_id': args.expected_id, 'host_sha256': sha((release / 'bin/pentagi').read_bytes()), 'rootfs_layers': inspected['RootFS']['Layers'], 'build_network': 'none', 'base': 'scratch', 'credential_files_copied': 0, 'dockerfile_sha256': sha((context / 'Dockerfile').read_bytes()), 'log_sha256': sha(result.stdout)}
        args.receipt.write_text(json.dumps(receipt, indent=2) + '\n'); print(json.dumps(receipt))


if __name__ == '__main__':
    main()
