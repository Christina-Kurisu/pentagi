import argparse
import base64
import hashlib
import json
from pathlib import Path
import re


def check(directory):
    result=json.loads((directory/'result.json').read_text());mode=result['mode']
    assert mode in ['normal','partial','changed','no-target','wrong-pid','real']
    assert result['status']=='passed_actual_rea_canonical_route' and result['native_identity']=='unverified'
    assert result['gateway_sha256']=='b11210c085a4e7a64b7231081d32152ee320c0f1286d3b54fa36c777c2ec9e32'
    assert result['rea_source_tree_sha256']=='7ac6f886301f91a77bcd7861afb65f85e7b44ece7456894b67f1990739839557'
    assert result['native_control_calls']==0 and result['durable_counts']=={'operation':2,'intent':2,'evidence':2}
    assert len(result['cases'])==14 and len({row['case'] for row in result['cases']})==14 and all(row['passed'] is True for row in result['cases'])
    catalog=json.loads((directory/'catalog.json').read_text())['result'];assert {tool['name'] for tool in catalog['tools']}=={'runtime_status_observe','runtime_modules_observe','evidence_read','operation_get','operation_cancel'}
    assert catalog['cacheScope']=='private' and catalog['ttlMs']==0
    evidence_ids=[];facts=[];all_records=[]
    for index in (0,1):
        operation=json.loads((directory/('operation-'+str(index)+'.json')).read_text());facts.append(operation['result'])
        assert operation['phase']=='terminal' and operation['outcomes']['execution']=='completed' and operation['outcomes']['retention']=='retained' and operation['evidence_ref']
        assert operation['known_effects']=='occurred' and operation['declared_effects']['read_retained_evidence'] is True
        identity=operation['result']['native_identity'];assert identity['verification']=='unverified' and identity['process_generation'] is None and identity['debugger_generation'] is None and identity['artifact_sha256'] is None and identity['address_space_ref']=='space-a'
        source=operation['result']['source'];assert source['realization_ref']=='rea-lab-v1' and source['provider_version']=='7.0.0' and source['capture_kind']=='provider_wire'
        data=(directory/('representation-'+str(index)+'.json')).read_bytes();capture=json.loads(data)
        row=next(row for row in result['cases'] if row['case']=='exact_representation_'+str(index));assert row['sha256']==hashlib.sha256(data).hexdigest() and row['bytes']==len(data)<=1048576
        assert capture['format']=='urca-rea-source-closure-v1' and capture['source_closure']=='complete' and capture['native_identity']=='unverified' and capture['native_stop']=='not_verified' and capture['resource_ownership']=='operator'
        records=[]
        for record in capture['records']:
            raw=base64.b64decode(record['utf8_base64'],validate=True);assert len(raw)==record['bytes'] and hashlib.sha256(raw).hexdigest()==record['sha256'];value=json.loads(raw);assert value['evidence_id']==record['evidence_id'] and value['evidence_format']==2 and value['authority']=='external-service' and value['subject']['identity']['kind']=='unknown';records.append(value);evidence_ids.append(value['evidence_id'])
        all_records.extend(records);parent=records[0];assert parent['evidence_id']==capture['parent_evidence_id']
        assert parent['operation']==('observe_debugger_status' if index==0 else 'observe_debugger_modules')
        normalized=parent['normalized_result'];assert normalized['identity']=='unverified' and normalized['expectedPid']==result['expected_pid'] and normalized['processGeneration'] is None and normalized['debuggerGeneration'] is None
        assert parent['raw_result']==normalized['observation']['rawResult']
        if index==0:assert len(records)==1 and parent['evidence_links']==[]
        else:
            expected=2 if mode in ['no-target','wrong-pid'] else 4;assert len(records)==expected
            assert [r['evidence_id'] for r in records[1:]]==parent['evidence_links']
            phases=['before'] if expected==2 else ['before','inventory','after']
            for phase,child in zip(phases,records[1:]):
                assert child['parameters']['capture']==parent['parameters']['capture'] and child['parameters']['phase']==phase and child['evidence_links']==[]
                assert child['normalized_result']['observation']==normalized['observation']['data'][phase]
                assert child['normalized_result']['connection']==normalized['connection']
        assert capture['wire_receipts'] and len(capture['wire_receipts'])<=64
        for receipt in capture['wire_receipts']:
            raw=base64.b64decode(receipt['body_base64'],validate=True);assert hashlib.sha256(raw).hexdigest()==receipt['sha256'] and len(raw)<=1048576
    assert facts[1]['coverage']['completeness'] in ['partial','unknown']
    assert all(re.fullmatch(r'0x(?:0|[1-9a-f][0-9a-f]{0,15})',row['base_address']) and row['size_bytes'].isdecimal() for row in facts[1]['modules'])
    if mode=='real':
        assert result['expected_pid']=='8480' and result['native_reads'] is None
        assert facts[0]['state']=='paused' and facts[0]['native_identity']['process_id']=='8480'
        assert any(row['name'].replace('\\','/').split('/')[-1].lower()=='pentagi-rea-observe-x64.exe' for row in facts[1]['modules'])
        assert facts[1]['context_validity']=='unchanged' and len(facts[1]['modules'])==4
    else:
        ledger=[json.loads(line) for line in (directory/'native-ledger.jsonl').read_text().splitlines()]
        expected=['GetDebugState','GetDebugState'] if mode in ['no-target','wrong-pid'] else ['GetDebugState','GetDebugState','ListModules','GetDebugState']
        assert [row['tool'] for row in ledger]==expected and result['native_reads']==len(expected)
        if mode=='partial':assert facts[1]['coverage']['completeness']=='partial'
        if mode=='changed':assert facts[1]['context_validity']=='changed'
        if mode in ['no-target','wrong-pid']:assert facts[1]['modules']==[] and facts[1]['coverage']['completeness']=='unknown'
        if mode=='no-target':assert facts[0]['state']=='no_target' and facts[0]['target_present'] is False and facts[0]['instruction_pointer'] is None
    cleanup=json.loads((directory/'cleanup.json').read_text());assert cleanup['owned_processes_stopped'] is True and cleanup['rea_exit_code']==0 and cleanup['checkpoint_published'] is True and cleanup['private_state_removed_on_exit'] is True and cleanup['marker_hits']==0 and cleanup['native_debuggee_ownership']=='operator' and cleanup['native_stop']=='not_attempted'
    assert cleanup['process_count']==(3 if mode=='real' else 4) and (directory/'rea-checkpoint.json').is_file()
    checkpoint=(directory/'rea-checkpoint.json').read_text()
    for record in all_records:assert record['evidence_id'] in checkpoint
    for log in directory.glob('*.log'):
        text=log.read_text();assert not any(marker in text for marker in ['PRIVATE KEY','u4-0','u4-1']+evidence_ids)
        assert not re.search(r'eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}',text)
    return {'status':'passed_u4_route_evidence','mode':mode,'cases':14,'original_records':len(all_records),'native_identity':'unverified','fixture_native_reads':result['native_reads'],'native_control_calls':0}

def main():
    p=argparse.ArgumentParser();p.add_argument('--evidence',type=Path,required=True);args=p.parse_args();print(json.dumps(check(args.evidence),indent=2))

if __name__=='__main__':main()
