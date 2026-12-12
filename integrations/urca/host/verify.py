"""Verify recorded U5 qualification without contacting a model or native provider."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import sys

ROOT=Path(__file__).resolve().parents[3]
def verify(manifest):
    report=json.loads(manifest.read_text());assert report['status']=='complete_for_selected_local_host_model_profile','incomplete stage';assert report['milestones']==['U5.'+str(i) for i in range(1,9)],'milestone closure'
    for path,expected in report['files'].items():
        file=(ROOT/path).resolve();assert file.is_relative_to(ROOT),'out of tree commitment';assert file.is_file() and hashlib.sha256(file.read_bytes()).hexdigest()==expected,'changed U5 source/evidence: '+path
    entry=json.loads((ROOT/'integrations/urca/evidence/u5/entry-inputs.json').read_text());assert len(entry['files'])==1152
    for path,expected in entry['files'].items():assert hashlib.sha256((ROOT/path).read_bytes()).hexdigest()==expected,'changed predecessor: '+path
    assert hashlib.sha256((ROOT/'integrations/urca/evidence/u5/plan-at-entry.md').read_bytes()).hexdigest()==entry['plan_sha256'],'plan did not precede implementation'
    snapshots=json.loads((ROOT/'integrations/urca/evidence/u5/host-entry-inputs.json').read_text())['files']
    for path,expected in snapshots.items():assert hashlib.sha256((ROOT/'integrations/urca/evidence/u5/host-entry'/path).read_bytes()).hexdigest()==expected,'changed entry snapshot'
    base=ROOT/'integrations/urca/evidence/u5'
    def read(path):return json.loads((base/path).read_text())
    browser=read('final-browser/browser.json');assert browser['passed'] and browser['web_model_gateway_urca_rea_native_model_answer'] and browser['retained_follow_up_without_reobserve'] and browser['refreshed_during_running_turn'] and browser['browser_errors']==[]
    assert browser['actual_native_pid']=='8480' and browser['originating_role']=='assistant' and browser['native_identity']=='unverified'
    assert [browser[k] for k in ['revision_denial','cross_flow_denial','caller_endpoint_denial']]==[409,403,400]
    first=read('final-browser/first-turn.json')['turns'][0];assert first['state']=='completed' and first['messages'] is None and len(first['steps'])==2
    assert {s['tool'] for s in first['steps']}=={'runtime_status_observe','runtime_modules_observe'}
    for s in first['steps']:
        op=s['operation'];assert s['state']=='known' and op['origin']['subject']=='pentagi:u5lab:user:1' and op['result']['native_identity']['verification']=='unverified'
        assert op['outcomes']['execution']=='completed' and op['outcomes']['retention']=='retained'
        assert s['delivery']['untrusted'] and op['operation_ref'] in first['answer'] and op['evidence_ref'] in first['answer']
    assert all(word in first['answer'] for word in ['8480','paused','pentagi-rea-observe-x64.exe','unverified'])
    follow=read('final-browser/follow-up.json')['turns'][1];assert follow['state']=='completed' and follow['steps']==[] and 'unverified' in follow['answer']
    faults=read('final-faults/faults.json');assert faults['passed'] and len(faults['cases'])==9 and all(c['passed'] for c in faults['cases']) and faults['domain_operations_before']==faults['domain_operations_after']==4
    offline=read('final-offline/offline.json');assert offline['passed'] and offline['authenticated_history_readable'] and offline['new_turn_denied']==503 and offline['domain_operations_before']==offline['domain_operations_after']==4
    docker=read('final-docker/docker.json');assert docker['passed'] and docker['real_docker'] and docker['actual_local_model'] and docker['created_through_existing_assistant_ui']
    assert docker['terminal'] and docker['answer'] and all('PENTAGI_U5_DOCKER_QUALIFIED_20261211' in r['text'] for r in docker['terminal'])
    assert read('final-docker/cleanup.json')['stop']=='success'
    for file,count in [('mutations.json',16),('frontend-mutations.json',4)]:
        rows=read(file)['faults'];assert len(rows)==count and all(row['assertion_failure'] for row in rows),'fault did not reach an assertion'
    controls=read('controls.json')['cases'];assert len(controls)==5 and all(c['rejected'] for c in controls)
    privacy=read('privacy.json');assert privacy['passed'] and privacy['private_marker_hits']==0 and privacy['compact_jwt_hits']==0
    assert all(v['native_result_marker_hits']==0 and v['credential_marker_hits']==0 for v in privacy['logs'].values())
    cleanup=read('cleanup.json');assert cleanup['passed'] and cleanup['owned_app_and_route_stopped'] and len(cleanup['owned_sandboxes_stopped'])==3 and cleanup['ordinary_container_count']==7 and cleanup['private_state_preserved_in_original_directory'] and not cleanup['secret_archive_created'] and not cleanup['native_control_attempted']
    composition=read('composition.json');assert composition['durable_counts']['operation']==composition['durable_counts']['intent']==composition['durable_counts']['evidence']==4 and composition['native_control_calls']==0
    race=(base/'backend-race-final.log').read_text();assert 'FAIL' not in race
    for pkg in ['urca','providers/localmodel','providers/custom','server/services','controller']:assert 'pentagi/pkg/'+pkg+'\t' in race
    assert '38 passed' in (base/'frontend-tests.log').read_text()
    assert (base/'backend-vet-final.log').read_text()=='' and (base/'frontend-types.log').read_text()==''
    return report

def main():
    p=argparse.ArgumentParser();p.add_argument('--manifest',type=Path,default=ROOT/'URCA_U5_COMPLETION_VALIDATION.json');p.add_argument('--skip-predecessor',action='store_true');args=p.parse_args();report=verify(args.manifest)
    if not args.skip_predecessor:subprocess.run([sys.executable,str(ROOT/'integrations/urca/rea/verify.py')],cwd=ROOT,check=True,stdout=subprocess.DEVNULL)
    print(json.dumps({'status':report['status'],'milestones':8,'source_and_evidence_commitments':len(report['files']),'inherited_commitments':1152,'protected_files':43,'backend_source_faults':16,'ui_source_faults':4,'live_host_faults':9,'real_native_model_answer':True,'real_docker_assistant':True,'scope':'recorded selected local qualification; verifier performs no observations'},indent=2))
if __name__=='__main__':main()
