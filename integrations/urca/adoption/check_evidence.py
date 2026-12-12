"""Check recorded adoption evidence without starting a provider or model."""
import argparse
import importlib.util
import json
from pathlib import Path

from release import ROOT, canonical, read, sha, verify

CASES = {'fresh_install_and_private_generation', 'unqualified_promotion_refused', 'packaged_native_host_model_composition', 'canonical_catalog_and_exact_contributor_bytes', 'refresh_history_without_observation', 'owned_host_exit_stops_stack_without_restart', 'interruption_restart_reads_history_without_replay', 'candidate_drained', 'adopted_history_without_replay', 'opt_in_compose_resolves_without_secret_output', 'docker_image_preserves_exact_history', 'cutover_preserves_canonical_records', 'docker_adoption_without_observation', 'rollback_preserves_exact_history_without_replay', 'changed_certificate_requires_new_qualification', 'rotated_certificate_trusted_by_new_ca', 'old_certificate_trust_rejected', 'certificate_rotation_preserves_history_without_replay', 'in_place_gateway_change_stops_stack_without_replay', 'changed_gateway_cannot_reuse_qualification', 'unqualified_gateway_key_denies_before_dispatch', 'configuration_rollback_restores_original_profile_without_replay'}


def check(directory, release_id, image_id, actual_native):
    report = read(directory / 'result.json')
    assert report['passed'] and report['release_id'] == release_id and report['image_id'] == image_id
    assert report['actual_native'] is actual_native and report['native_source'] == ('actual_x64dbg' if actual_native else 'counted_fixture')
    assert report['actual_local_model'] and report['actual_docker_host'] and report['actual_ordinary_docker_assistant']
    assert report['native_identity'] == 'unverified' and report['native_control_calls'] == 0
    cases = {row['case']: row for row in report['cases']}
    assert len(report['cases']) == len(CASES) == len(cases) and set(cases) == CASES and all(row['passed'] is True for row in cases.values())
    assert cases['unqualified_gateway_key_denies_before_dispatch']['status'] == 503 and cases['unqualified_gateway_key_denies_before_dispatch']['gateway_status'] == 401
    assert cases['rotated_certificate_trusted_by_new_ca']['tls'] in ['TLSv1.2', 'TLSv1.3']
    assert report['history']['counts']['operation'] == 2 and report['history']['counts']['evidence'] == 2 and report['history']['counts']['conversation'] == 1
    if actual_native:
        assert report['native_reads'] is None
    else:
        ledger = [json.loads(line) for line in (directory / 'native-ledger.jsonl').read_text().splitlines()]
        assert len(ledger) == report['native_reads'] == 6
        assert [row['tool'] for row in ledger].count('ListModules') == 1
        assert all(row['tool'] in ['GetDebugState', 'ListModules'] for row in ledger)
    browser = read(directory / 'candidate/browser.json')
    assert browser['passed'] and browser['browser_errors'] == [] and browser['native_source'] == report['native_source']
    assert browser['web_model_gateway_urca_provider_model_answer'] and browser['retained_follow_up_without_reobserve'] and browser['refreshed_during_running_turn']
    assert browser['revision_denial'] == 409 and browser['cross_flow_denial'] == 403 and browser['caller_endpoint_denial'] == 400
    first = read(directory / 'candidate/first-turn.json')['turns'][0]
    assert first['state'] == 'completed' and len(first['steps']) == 2 and {s['tool'] for s in first['steps']} == {'runtime_status_observe', 'runtime_modules_observe'}
    assert all(word in first['answer'].lower() for word in [browser['actual_native_pid'], 'paused', 'unverified'])
    spec = importlib.util.spec_from_file_location('u6_checker', ROOT / 'integrations/urca/extensions/check_evidence.py'); checker = importlib.util.module_from_spec(spec); spec.loader.exec_module(checker)
    probe = read(directory / 'canonical/probe.json')
    assert probe['passed'] and probe['canonical_tools'] == 5 and probe['new_observations'] == 0 and probe['exact_source_closure']
    tools = read(directory / 'canonical/catalog.json')['result']['tools']; catalog = read(ROOT / 'urca/contracts/v0/catalog-u2.json')['capabilities']
    assert len(tools) == 5 and {tool['name'] for tool in tools} == {identity['alias'] for identity in catalog}
    for identity in catalog:
        tool = next(row for row in tools if row['name'] == identity['alias']); expected = read(ROOT / 'urca/contracts/v0/compiled' / identity['compiled_file']); expected['type'] = 'object'
        assert tool['inputSchema'] == expected and tool['_meta']['urca']['input_projection_sha256'] == sha(canonical(expected))
        assert all(tool['_meta']['urca'][key] == value for key, value in identity.items())
    for i, row in enumerate(probe['operations']):
        operation = read(directory / f'canonical/operation-{i}.json'); raw = (directory / f'canonical/representation-{i}.json').read_bytes()
        assert sha(raw) == row['sha256'] and len(raw) == row['bytes']
        assert operation['operation_ref'] == row['operation_ref'] and operation['evidence_ref'] == row['evidence_ref']
        assert row['operation_ref'] in first['answer'] and row['evidence_ref'] in first['answer']
        assert operation['origin']['subject'] == 'pentagi:u5lab:user:1'
        assert operation['outcomes']['execution'] == 'completed' and operation['outcomes']['retention'] == 'retained' and not operation['quarantined']
        facts = operation['result']; assert facts['context'] == operation['context'] and facts['native_identity']['process_id'] == browser['actual_native_pid'] and facts['native_identity']['verification'] == 'unverified'
        assert all(facts['native_identity'][key] is None for key in ['artifact_sha256', 'debugger_generation', 'process_generation', 'verification_basis_ref'])
        if operation['capability']['alias'] == 'runtime_modules_observe':
            assert facts['coverage']['completeness'] in ['unknown', 'partial'] and facts['coverage']['omitted_count'] is None
            assert any(('pentagi-rea-observe-x64.exe' if actual_native else 'synthetic.exe') in module['name'] for module in facts['modules'])
        else:
            assert facts['state'] == 'paused' and facts['target_present'] is True
        checker.capsule(json.loads(raw), operation['context'], operation['capability']['alias'], 'mixed-a', operation['result'])
    history = read(directory / 'candidate-history/history.json')
    for name in ['interruption-history', 'adopted-history', 'docker-history', 'docker-adopted-history', 'rollback-history', 'certificate-history', 'wrong-key-history', 'configuration-rollback-history']:
        assert read(directory / name / 'history.json') == history, 'historical conversation changed: ' + name
    for name in ['ordinary-native-host', 'ordinary-docker-host']:
        docker = read(directory / name / 'docker.json')
        assert docker['passed'] and docker['actual_local_model'] and docker['real_docker'] and docker['created_through_existing_assistant_ui']
        assert docker['marker'] == 'PENTAGI_U7_DOCKER_QUALIFIED_20261211'
        assert docker['terminal'] and docker['answer'] and all(docker['marker'] in row['text'] for row in docker['terminal'])
        assert read(directory / name / 'cleanup.json')['stop'] == 'success'
    cleanup = read(directory / 'cleanup.json')
    assert cleanup['owned_children_stopped'] and cleanup['owned_stack']['owned_processes_stopped'] and cleanup['owned_stack']['state'] == 'stopped'
    assert cleanup['user_u5_untouched'] and not cleanup['native_control_attempted'] and not cleanup['private_state_archived']
    return {'passed': True, 'cases': len(cases), 'actual_native': actual_native, 'actual_docker': True, 'actual_model': True, 'native_reads': report['native_reads']}


if __name__ == '__main__':
    parser = argparse.ArgumentParser(); parser.add_argument('directory', type=Path); parser.add_argument('--release-id', required=True); parser.add_argument('--image-id', required=True); parser.add_argument('--actual-native', action='store_true'); args = parser.parse_args(); print(json.dumps(check(args.directory, args.release_id, args.image_id, args.actual_native), indent=2))
