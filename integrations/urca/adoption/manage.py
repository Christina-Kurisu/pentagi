"""Private release installation, measured generations and explicit adoption."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import sys
import time

sys.dont_write_bytecode = True

from configuration import check, prepare
from history import inspect
from private import Lock, directory, private_bytes, strict, write
from release import canonical, sha, verify
from supervisor import owner, serve


def stopped(root):
    path = root / 'runtime-pid.json'
    assert not path.exists() or owner(root) is None, 'stop owned services before changing generation'


def qualification(path, expected, generation):
    assert sha(private_bytes(path)) == expected, 'qualification receipt changed'
    report = strict(path)
    assert report['version'] == 1 and report['release_id'] == generation['release_id'] and report['generation_id'] == generation['generation_id']
    assert report['generation_sha256'] == sha(canonical(generation) + b'\n'), 'qualified generation changed'
    assert report['tier'] == generation['spec']['tier'] and report['passed'] is True
    assert set(report['checks']) == {'catalog', 'source_closure', 'shared_resource', 'continuity', 'host_model', 'ordinary_docker', 'sink_audit'} and all(v is True for v in report['checks'].values())
    if report['tier'] == 'local-lab':
        assert report['actual_native'] is True and report['u6_final_artifact_gate'] is True, 'real acceptance required for adoption'
    return report


def activate(root, generation_id, receipt, expected, rollback=False):
    stopped(root); generation = check(root, generation_id); qualification(receipt, expected, generation)
    before = inspect(root)
    current = strict(root / 'active.json') if (root / 'active.json').exists() else None
    if current:
        old = check(root, current['generation_id'])
        left = verify(Path(old['release_directory']), old['release_id']); right = verify(Path(generation['release_directory']), generation['release_id'])
        assert left['journal_version'] == right['journal_version'] == 1
        for name in ['urca/internal/adapters/sqlite/store.go', 'backend/pkg/urca/store.go', 'urca/contracts/v0/catalog-u2.json']:
            assert left['source_inputs'][name] == right['source_inputs'][name], 'unqualified journal/contract migration'
        write(root / 'previous.json', current)
    active = {'version': 1, 'generation_id': generation_id, 'release_id': generation['release_id'], 'qualification_file': str(Path(receipt).resolve()), 'qualification_sha256': expected, 'history': before, 'rollback': rollback}
    transition = {'before': current, 'after': active, 'history': before}
    directory(root / 'transitions'); write(root / 'transitions' / (sha(canonical(transition)) + '.json'), transition)
    write(root / 'active.json', active)
    assert inspect(root) == before, 'adoption changed history'
    return active


def launch(root, generation_id, qualification_only):
    stopped(root); check(root, generation_id)
    log = os.open(root / 'supervisor.log', os.O_CREAT | os.O_WRONLY | os.O_APPEND | os.O_NOFOLLOW, 0o600)
    child = subprocess.Popen([sys.executable, str(Path(__file__).resolve()), '--root', str(root), 'supervise', '--generation', generation_id] + (['--qualification-only'] if qualification_only else []), stdin=subprocess.DEVNULL, stdout=log, stderr=log, start_new_session=True, env={'PATH': '/usr/bin:/bin', 'HOME': str(root), 'LC_ALL': 'C.UTF-8'})
    os.close(log); deadline = time.monotonic() + 70
    while time.monotonic() < deadline:
        assert child.poll() is None, 'owned deployment startup failed; inspect private log'
        path = root / 'run.json'
        if path.exists():
            status = strict(path)
            if status.get('generation_id') == generation_id and status['state'] == 'ready' and status['supervisor']['pid'] == child.pid:
                return {'ready': True, 'generation_id': generation_id, 'qualification_only': qualification_only}
        time.sleep(.1)
    os.killpg(child.pid, signal.SIGTERM); child.wait(timeout=45)
    raise AssertionError('deployment startup deadline')


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(); parser.add_argument('--root', required=True, type=Path); sub = parser.add_subparsers(dest='action', required=True)
    install = sub.add_parser('install'); install.add_argument('--release', type=Path, required=True); install.add_argument('--expected-id', required=True)
    stage = sub.add_parser('stage'); stage.add_argument('--release-id', required=True); stage.add_argument('--config', type=Path, required=True)
    adopt = sub.add_parser('activate'); adopt.add_argument('--generation', required=True); adopt.add_argument('--qualification', type=Path, required=True); adopt.add_argument('--expected-qualification-sha256', required=True)
    candidate = sub.add_parser('qualify'); candidate.add_argument('--generation', required=True)
    compose = sub.add_parser('compose'); compose.add_argument('--generation', required=True); compose.add_argument('--output', type=Path, required=True)
    daemon = sub.add_parser('supervise'); daemon.add_argument('--generation', required=True); daemon.add_argument('--qualification-only', action='store_true')
    for action in ['start', 'stop', 'status', 'history', 'rollback']:
        sub.add_parser(action)
    args = parser.parse_args(); root = directory(args.root.resolve())
    marker = root / 'installation.json'
    if not marker.exists():
        assert args.action == 'install' and not any(root.iterdir()), 'refusing unmanaged nonempty installation'
        write(marker, {'format': 'urca-adoption-v1', 'root': str(root), 'owner_uid': os.getuid()})
    else:
        assert strict(marker) == {'format': 'urca-adoption-v1', 'root': str(root), 'owner_uid': os.getuid()}, 'installation identity mismatch'
    if getattr(args, 'generation', None):
        assert re.fullmatch(r'[0-9a-f]{64}', args.generation)
    if args.action == 'supervise':
        if not args.qualification_only:
            current = strict(root / 'active.json'); assert current['generation_id'] == args.generation
            qualification(current['qualification_file'], current['qualification_sha256'], check(root, args.generation))
        serve(root, args.generation, args.qualification_only); return
    with Lock(root):
        if args.action == 'install':
            stopped(root); verify(args.release.resolve(), args.expected_id); directory(root / 'releases'); target = root / 'releases' / args.expected_id
            if not target.exists():
                temporary = target.with_name(target.name + '.new'); shutil.copytree(args.release.resolve(), temporary); verify(temporary, args.expected_id); os.rename(temporary, target)
            verify(target, args.expected_id); value = {'installed': args.expected_id}
        elif args.action == 'stage':
            stopped(root); value = prepare(root, root / 'releases' / args.release_id, args.config.resolve(), args.release_id); value = {'generation_id': value['generation_id'], 'release_id': value['release_id']}
        elif args.action == 'activate':
            value = activate(root, args.generation, args.qualification, args.expected_qualification_sha256)
        elif args.action == 'rollback':
            previous = strict(root / 'previous.json'); value = activate(root, previous['generation_id'], previous['qualification_file'], previous['qualification_sha256'], True)
        elif args.action == 'qualify':
            value = launch(root, args.generation, True)
        elif args.action == 'compose':
            generation = check(root, args.generation); spec = generation['spec']; assert spec['host_mode'] == 'docker'
            assert args.output.resolve().is_relative_to(root / 'operator') and not args.output.exists(), 'compose output must be a new private operator file'
            selected = root / 'generations' / args.generation; release = Path(generation['release_directory'])
            mounts = [{'type': 'bind', 'source': str(release), 'target': str(release), 'read_only': True}, {'type': 'bind', 'source': '/var/run/docker.sock', 'target': '/var/run/docker.sock'}]
            for name in ['hoststate', 'appdata', 'work']:
                path = str(root / name); mounts.append({'type': 'bind', 'source': path, 'target': path})
            for path in sorted(set(spec['private_mounts']) | {str(selected / 'host.json')}):
                mounts.append({'type': 'bind', 'source': path, 'target': path, 'read_only': True})
            definition = {'services': {'pentagi-urca': {'image': spec['image_id'], 'network_mode': 'host', 'restart': 'no', 'read_only': True, 'cap_drop': ['ALL'], 'security_opt': ['no-new-privileges'], 'user': str(os.getuid()) + ':' + str(os.getgid()), 'group_add': [str(Path('/var/run/docker.sock').stat().st_gid)], 'tmpfs': ['/tmp:rw,nosuid,nodev,size=64m'], 'mem_limit': '1536m', 'pids_limit': 256, 'logging': {'driver': 'none'}, 'environment': strict(selected / 'app-env.json'), 'volumes': mounts, 'labels': {'org.pentagi.urca.release': generation['release_id']}}}}
            write(args.output.resolve(), definition); value = {'private_compose_file': str(args.output.resolve()), 'generation_id': args.generation, 'starts_services': False}
        elif args.action == 'start':
            current = strict(root / 'active.json'); qualification(current['qualification_file'], current['qualification_sha256'], check(root, current['generation_id'])); value = launch(root, current['generation_id'], False)
        elif args.action == 'stop':
            row = owner(root)
            if row:
                os.kill(row['pid'], signal.SIGTERM)
                deadline = time.monotonic() + 90
                while time.monotonic() < deadline:
                    status = strict(root / 'run.json')
                    if status['supervisor'] == row and status['state'] in ['stopped', 'failed'] and status.get('owned_processes_stopped'):
                        break
                    if owner(root) is None:
                        break
                    time.sleep(.1)
                else:
                    assert owner(root) is None, 'owned shutdown not confirmed'
            value = strict(root / 'run.json'); assert value.get('owned_processes_stopped'), 'owned shutdown not confirmed'
        elif args.action == 'history':
            stopped(root); value = inspect(root, False)
        else:
            value = strict(root / 'run.json') if (root / 'run.json').exists() else {'state': 'not_started'}
            value['supervisor_alive'] = (root / 'runtime-pid.json').exists() and owner(root) is not None
        print(json.dumps(value, indent=2))


if __name__ == '__main__':
    try:
        main()
    except (AssertionError, OSError, ValueError, KeyError, subprocess.SubprocessError) as error:
        print('Adoption refused: ' + (str(error) if isinstance(error, AssertionError) else type(error).__name__), file=sys.stderr)
        raise SystemExit(1)
