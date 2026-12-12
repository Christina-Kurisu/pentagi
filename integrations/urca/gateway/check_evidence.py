import argparse
import hashlib
import json
from pathlib import Path
import re

ROOT=Path(__file__).resolve().parents[3]


def check(directory):
    result=json.loads((directory/'result.json').read_text())
    assert result['status']=='passed_actual_gateway_domain'
    assert result['interfaces']==['lo'] and result['owned_state_removed'] is True
    assert result['durable_counts']=={'operation':3,'intent':3,'evidence':3}
    assert result['private_sinks_disabled'] is True
    cases={row['case']:row for row in result['cases']}
    assert len(cases)==len(result['cases'])==62
    assert all(row['passed'] is True for row in cases.values())
    for name in ['generic_sdk_five_tools','exact_coordinate_and_source','approved_catalog_private_identity','narrow_catalog','scope_session_swap','principal_session_swap','other_subject_record_denied','cross_project_record_denied','changed_intent_conflicts','lost_reply_same_operation','actual_gateway_reload_refuses_route','reload_known_key_no_replay','gateway_restart_known_key_no_replay','domain_restart_known_key_no_replay','domain_restart_invalidates_ingress_session','warm_target_disable_current_catalog','historical_known_key_offline','warm_grant_revision_denied','warm_key_revocation_denied','expired_ingress_session_denied','expired_session_reconnect_no_replay','only_three_loopback_listeners','no_request_log_database']:
        assert cases[name]['passed'] is True,name
    expected={'original_duplicate':400,'original_fraction':400,'original_exponent':400,'original_unsafe_integer':400,'original_surrogate':400,'original_trailing':400,'original_size_16383':200,'original_size_16384':200,'original_size_16385':413,'chunked_size_16384':200,'chunked_size_16385':413,'compressed':400,'wrong_protocol':409,'raw_provider_denied':403,'scope_session_swap':409,'principal_session_swap':409,'warm_grant_revision_denied':401,'warm_key_revocation_denied':401,'unsupported_client_roots':400}
    for name,status in expected.items():assert cases[name]['status']==status,name
    for name in ['expired','wrong_audience','wrong_issuer','forged_subject','stale_grant','forged_signature']:assert cases[name]['status']==401,name
    for name in ['huge_header','duplicate_authorization','duplicate_length']:assert cases[name]['status'] is None or cases[name]['status']>=400
    catalog=json.loads((directory/'first-catalog.json').read_text())['result']
    assert catalog['ttlMs']==0 and catalog['cacheScope']=='private' and len(catalog['tools'])==5
    contract=ROOT/'urca/contracts/v0'
    expected_catalog=json.loads((contract/'catalog-u2.json').read_text())['capabilities']
    tools={tool['name']:tool for tool in catalog['tools']}
    assert set(tools)=={entry['alias'] for entry in expected_catalog}
    for entry in expected_catalog:
        tool=tools[entry['alias']];projection=json.loads((contract/'compiled'/entry['compiled_file']).read_text());projection['type']='object'
        assert tool['inputSchema']==projection
        meta=tool['_meta']['urca']
        for key,value in entry.items():assert meta[key]==value
        assert hashlib.sha256((contract/entry['schema_file']).read_bytes()).hexdigest()==entry['schema_sha256']
        projection_bytes=json.dumps(projection,sort_keys=True,separators=(',',':'),ensure_ascii=False).encode()
        assert meta['input_projection_sha256']==hashlib.sha256(projection_bytes).hexdigest()
        assert meta['profile_id']=='urca-u2-first-representation-v1'
    sdk=json.loads((directory/'sdk-result.json').read_text())
    assert sdk['protocol']=='2025-11-25' and set(sdk['tools'])==set(tools)
    assert sdk['evidence_bytes']=='258' and sdk['evidence_sha256']=='73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6'
    assert sdk['decoded_evidence_bytes']==258 and sdk['decoded_evidence_sha256']=='73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6'
    identities=json.loads((directory/'runtime-identities.json').read_text())
    assert identities['gateway']=='b11210c085a4e7a64b7231081d32152ee320c0f1286d3b54fa36c777c2ec9e32'
    assert identities['gateway_version']['git_revision']=='51882729b20d7b99d4197551457bce75c2ba89dc'
    assert hashlib.sha256((directory/'jwks-public.json').read_bytes()).hexdigest()==identities['public_jwks']
    keys=json.loads((directory/'jwks-public.json').read_text())['keys'];assert len(keys)==1 and keys[0]['kty']=='RSA' and 'd' not in keys[0]
    assert sdk['duplicate_operation_preserved'] is True and sdk['lookup_and_cancellation_passed'] is True
    assert sdk['status']['outcomes']['execution']=='completed'
    assert sdk['modules']['result']['modules'][0]['base_address']=='0xffff800000001000'
    cleanup=json.loads((directory/'cleanup-and-sinks.json').read_text())
    assert cleanup['owned_processes_stopped'] is True and cleanup['private_state_removed_on_exit'] is True
    assert cleanup['owned_process_count']==4 and cleanup['marker_hits']==0 and cleanup['no_external_network'] is True
    assert cleanup['credential_markers']>=10 and cleanup['session_markers']>=8
    markers=['PRIVATE KEY','u3-smoke-0','u3-smoke-1','lost-reply',sdk['evidence_sha256'],json.loads((contract/'fixtures/evidence-vectors.json').read_text())['record_text']]
    for name in cleanup['operational_logs_scanned']:
        log=(directory/(name+'.log')).read_text()
        assert not any(marker in log for marker in markers),'operational body/key marker'
        assert not re.search(r'eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}',log),'bearer marker'
    config=json.loads((directory/'gateway-config.json').read_text())
    assert config['config']['adminAddr']==config['config']['statsAddr']==config['config']['readinessAddr']=='off'
    assert config['config']['logging']['database']['enabled'] is False
    assert config['frontendPolicies']=={'accessLog':{'filter':'false'}}
    assert len(config['routes'])==1 and len(config['gateways'])==1
    assert config['gateways']['urca']=={'port':18742,'bindAddress':'127.0.0.1'}
    policy=config['routes'][0]['policies']
    assert policy['retry']=={'attempts':0} and policy['backendAuth']=={'passthrough':{}}
    assert policy['jwtAuth']['mode']=='strict' and policy['jwtAuth']['preserveToken'] is True
    assert policy['jwtAuth']['issuer']=='urn:urca:authority:installation-a'
    assert policy['jwtAuth']['audiences']==['urn:urca:research-domain:installation-a']
    assert policy['timeout']=={'requestTimeout':'10s','backendRequestTimeout':'10s','responseIdleTimeout':'10s'}
    backend=config['routes'][0]['backends'][0]['mcp']
    assert backend['statefulMode']=='stateful' and backend['prefixMode']=='conditional' and backend['failureMode']=='failClosed'
    assert len(backend['targets'])==1 and 'listCache' not in backend['targets'][0]
    assert backend['targets'][0]['mcp']=={'host':'127.0.0.1','port':18741,'path':'/mcp'}
    return {'status':'passed_actual_u3_route_evidence','runtime_cases':62,'canonical_tools':5,'retained_bytes':258,'operational_marker_hits':0,'owned_processes_stopped':4}


def main():
    parser=argparse.ArgumentParser();parser.add_argument('--evidence',type=Path,required=True);args=parser.parse_args();print(json.dumps(check(args.evidence),indent=2))

if __name__=='__main__':main()
