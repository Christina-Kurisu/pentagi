"""Assertion-reaching adoption source faults in disposable bounded processes."""
import ast
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import sys
import tempfile

from release import ROOT

CASES = [
    ('owner_exit_race', 'supervisor.py', "if not matches(row['process']):\n        return None\n    assert sha(command)", "if False:\n        return None\n    assert sha(command)", 'supervisor_test.TestSupervisor.test_owner_handles_exit_between_identity_and_command_reads'),
    ('confirmed_stop_race', 'manage.py', "status['supervisor'] == row and status['state'] in ['stopped', 'failed'] and status.get('owned_processes_stopped')", 'False', 'manage_test.TestManage.test_stop_accepts_confirmed_cleanup_before_the_supervisor_disappears'),
    ('runtime_validation_mode', 'release.py', 'if not __debug__:', 'if False:', 'manage_test.TestManage.test_optimized_python_refuses_before_any_installation_write'),
    ('private_storage_boundary', 'configuration.py', "not any(Path(name).is_relative_to(served) for served in [root / 'appdata', root / 'work', release / 'host/fe'])", 'True', 'configuration_test.TestConfiguration.test_stage_refuses_private_environment_inside_served_or_tool_roots'),
    ('compose_storage_boundary', 'manage.py', "args.output.resolve().is_relative_to(root / 'operator') and not args.output.exists()", 'True', 'manage_test.TestManage.test_compose_refuses_output_in_application_data'),
    ('unmanaged_data', 'manage.py', "args.action == 'install' and not any(root.iterdir())", "args.action == 'install'", 'manage_test.TestManage.test_install_refuses_existing_unmanaged_data_without_modifying_it'),
    ('reusable_listener', 'supervisor.py', 'probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)', 'pass', 'supervisor_test.TestSupervisor.test_free_refuses_active_listener_and_accepts_closed_reusable_port'),
    ('private_mode', 'private.py', 'info.st_mode & 0o077 == 0', 'True', 'private_test.TestPrivate.test_private_bytes_refuses_symlinks_links_modes_and_budgets'),
    ('private_links', 'private.py', 'info.st_nlink == 1', 'True', 'private_test.TestPrivate.test_private_bytes_refuses_symlinks_links_modes_and_budgets'),
    ('duplicate_fields', 'private.py', 'assert name not in result', 'assert True', 'private_test.TestPrivate.test_strict_and_write_keep_duplicate_rejection_and_private_durability'),
    ('exclusive_installation', 'private.py', 'fcntl.flock(self.fd, fcntl.LOCK_EX | fcntl.LOCK_NB)', 'pass', 'private_test.TestPrivate.test_strict_and_write_keep_duplicate_rejection_and_private_durability'),
    ('certificate_key_separation', 'private.py', "b'PRIVATE KEY' not in raw", 'True', 'private_test.TestPrivate.test_public_certificate_allows_readable_certificates_and_refuses_keys_or_shared_writes'),
    ('release_identity', 'release.py', 'identity == expected == sha(canonical(manifest))', 'identity == sha(canonical(manifest))', 'release_test.TestRelease.test_verify_refuses_unapproved_identity_and_extra_files'),
    ('release_contents', 'release.py', "sha(path.read_bytes()) == row['sha256']", 'True', 'release_test.TestRelease.test_verify_and_archive_reject_drift_and_preserve_deterministic_bytes'),
    ('release_modes', 'release.py', "stat.S_IMODE(path.stat().st_mode) == row['mode']", 'True', 'release_test.TestRelease.test_verify_and_archive_reject_drift_and_preserve_deterministic_bytes'),
    ('release_files', 'release.py', "actual == set(manifest['files']) | {'release.json'}", 'True', 'release_test.TestRelease.test_verify_refuses_unapproved_identity_and_extra_files'),
    ('manifest_representation', 'release.py', "(directory / 'release.json').read_bytes() == canonical(manifest) + b'\\n'", 'True', 'release_test.TestRelease.test_verify_refuses_manifest_representation_drift'),
    ('configured_scope', 'configuration.py', "scopes[row['internal']] == scopes[row['external']]", 'True', 'configuration_test.TestConfiguration.test_load_refuses_scope_ports_telemetry_images_and_credential_exposure'),
    ('host_mount_scope', 'configuration.py', "set(spec['private_mounts']) == required_mounts", 'True', 'configuration_test.TestConfiguration.test_load_refuses_scope_ports_telemetry_images_and_credential_exposure'),
    ('local_listener', 'configuration.py', "SERVER_HOST='127.0.0.1'", "SERVER_HOST='0.0.0.0'", 'configuration_test.TestConfiguration.test_stage_and_check_refuse_generated_metadata_and_source_drift'),
    ('generated_configuration', 'configuration.py', "sha(private_bytes(path / name)) == expected", 'True', 'configuration_test.TestConfiguration.test_stage_and_check_refuse_generated_metadata_and_source_drift'),
    ('credential_selection', 'configuration.py', "sha(public_certificate(name) if name in generation['public_inputs'] else private_bytes(name)) == expected", 'True', 'configuration_test.TestConfiguration.test_check_refuses_credential_and_host_abi_changes'),
    ('host_abi', 'configuration.py', 'sha(Path(name).read_bytes()) == expected,', 'True,', 'configuration_test.TestConfiguration.test_check_refuses_credential_and_host_abi_changes'),
    ('active_work', 'history.py', "value['phase'] == 'terminal'", 'True', 'history_test.TestHistory.test_inspect_refuses_active_unknown_and_quarantined_work_without_changing_bytes'),
    ('unknown_execution', 'history.py', "not value['quarantined'] and value['outcomes']['execution'] != 'unknown'", "not value['quarantined']", 'history_test.TestHistory.test_inspect_refuses_active_unknown_and_quarantined_work_without_changing_bytes'),
    ('quarantine', 'history.py', "not value['quarantined'] and value['outcomes']['execution'] != 'unknown'", "value['outcomes']['execution'] != 'unknown'", 'history_test.TestHistory.test_inspect_refuses_active_unknown_and_quarantined_work_without_changing_bytes'),
    ('history_bytes', 'history.py', 'sha(canonical(rows))', "sha(b'constant')", 'history_test.TestHistory.test_inspect_refuses_active_unknown_and_quarantined_work_without_changing_bytes'),
    ('qualified_receipt', 'manage.py', 'sha(private_bytes(path)) == expected', 'True', 'manage_test.TestManage.test_activate_and_rollback_preserve_history_and_require_exact_receipts'),
    ('drain_before_cutover', 'manage.py', 'before = inspect(root)', 'before = inspect(root, False)', 'manage_test.TestManage.test_activate_refuses_undrained_work_and_fixture_receipt_for_real_promotion'),
    ('real_promotion', 'manage.py', "report['actual_native'] is True and report['u6_final_artifact_gate'] is True", 'True', 'manage_test.TestManage.test_activate_refuses_undrained_work_and_fixture_receipt_for_real_promotion'),
    ('pid_identity', 'supervisor.py', "identity(row['pid']) == row", 'True', 'supervisor_test.TestSupervisor.test_matches_refuses_reused_pid_identity_and_only_accepts_owned_live_process'),
    ('supervisor_installation', 'supervisor.py', "row['root'] == str(root)", 'True', 'supervisor_test.TestSupervisor.test_owner_refuses_another_installation_and_changed_command'),
    ('supervisor_command', 'supervisor.py', "sha(command) == row['command_sha256']", 'True', 'supervisor_test.TestSupervisor.test_owner_refuses_another_installation_and_changed_command'),
]


def limits():
    resource.setrlimit(resource.RLIMIT_AS, (768 << 20, 768 << 20)); resource.setrlimit(resource.RLIMIT_CPU, (25, 25))


def main():
    out = ROOT / 'integrations/urca/evidence/u7/mutations'; out.mkdir(exist_ok=True); reports = []
    with tempfile.TemporaryDirectory(prefix='urca-u7-faults-') as temporary:
        tree = Path(temporary) / 'pentagi'; source = tree / 'integrations/urca/adoption'; shutil.copytree(ROOT / 'integrations/urca/adoption', source, ignore=shutil.ignore_patterns('__pycache__')); (tree / 'integrations/urca/gateway').mkdir(parents=True); shutil.copyfile(ROOT / 'integrations/urca/gateway/gateway.json', tree / 'integrations/urca/gateway/gateway.json')
        env = {**os.environ, 'PYTHONDONTWRITEBYTECODE': '1'}
        baseline = subprocess.run([sys.executable, '-m', 'unittest', 'discover', '-p', '*_test.py'], cwd=source, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=40); (out / 'baseline.log').write_bytes(baseline.stdout); assert baseline.returncode == 0
        for name, file, before, after, test in CASES:
            path = source / file; original = path.read_text(); assert before in original, name; changed = original.replace(before, after, 1); ast.parse(changed); path.write_text(changed)
            child = subprocess.Popen([sys.executable, '-m', 'unittest', test, '-v'], cwd=source, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
            try:
                raw = child.communicate(timeout=35)[0]
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL); child.communicate(); raise AssertionError('source fault deadline: ' + name)
            finally:
                try:
                    os.killpg(child.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                path.write_text(original)
            (out / (name + '.log')).write_bytes(raw); rejected = child.returncode != 0 and b'FAIL:' in raw and b'AssertionError' in raw and b'SyntaxError' not in raw; assert rejected, (name, raw.decode()[-1500:]); reports.append({'case': name, 'assertion_failure': True, 'exit_code': child.returncode}); print(name, 'detected', flush=True)
    (out / 'results.json').write_text(json.dumps({'passed': True, 'faults': reports}, indent=2) + '\n')


if __name__ == '__main__':
    main()
