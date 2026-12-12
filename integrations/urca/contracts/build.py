import base64
import copy
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
BASE = ROOT / 'urca/contracts/v0'
ID = lambda name: 'urn:urca:contracts:0.1.0:' + name + ':1'
def ref(name, component='common'): return {'$ref':ID(component)+'#/$defs/'+name}
def local(name): return {'$ref':'#/$defs/'+name}
def obj(properties, required=None): return {'type':'object','properties':properties,'required':list(properties) if required is None else required,'additionalProperties':False}
def enum(*values): return {'enum':list(values)}
def nullable(value): return {'anyOf':[value,{'type':'null'}]}
def array(value, maximum): return {'type':'array','items':value,'maxItems':maximum}
def schema(name, definitions): return {'$schema':'https://json-schema.org/draft/2020-12/schema','$id':ID(name),'$defs':definitions,'not':{}}
def write(name,value):
    path=BASE/name
    path.parent.mkdir(parents=True,exist_ok=True)
    path.write_text(json.dumps(value,indent=2,ensure_ascii=False)+'\n')


def main():
    profile=json.loads((BASE/'json-profile.json').read_text())
    write('schema-profile-arrays.json',{'profile_id':'urca-schema-v1-bounded-arrays','wire_json_profile':'urca-json-v1','base_profile_sha256':hashlib.sha256((BASE/'json-profile.json').read_bytes()).hexdigest(),'additional_schema_keywords':['items','minItems','maxItems','uniqueItems'],'meaning':'Explicit schema-only extension for bounded homogeneous arrays; frozen original JSON decoding and common schemas are unchanged','allowed_keywords':profile['allowed_keywords']+['items','minItems','maxItems','uniqueItems']})
    provenance=obj({'realization_ref':ref('DomainRef'),'provider_ref':ref('DomainRef'),'provider_version':ref('SemanticVersion'),'capture_kind':enum('supplied_fixture','provider_wire','normalized_json'),'adapter_version':ref('SemanticVersion')})
    write('provenance.schema.json',schema('provenance',{'Source':provenance}))
    status=obj({'context':ref('LiveContext','context'),'native_identity':ref('NativeIdentity','context'),'state':enum('paused','running','no_target','unknown'),'target_present':nullable({'type':'boolean'}),'instruction_pointer':nullable(ref('HexU64')),'context_validity':enum('unchanged','changed','unknown'),'source':ref('Source','provenance')})
    status['oneOf']=[{'properties':{'state':{'const':state},'target_present':{'const':present},**({'instruction_pointer':{'type':'null'}} if state=='no_target' else {})}} for state,present in [('paused',True),('running',True),('no_target',False)]]+[{'properties':{'state':{'const':'unknown'}}}]
    write('runtime-status.schema.json',schema('runtime-status',{'Request':ref('StatusSubmission','submission'),'Result':status}))
    module=obj({'name':{'type':'string','maxLength':512},'base_address':ref('HexU64'),'size_bytes':ref('DecimalU64'),'address_space_ref':ref('DomainRef')})
    modules=obj({'context':ref('LiveContext','context'),'native_identity':ref('NativeIdentity','context'),'modules':array(local('Module'),256),'coverage':obj({'scope':{'const':'selected_process'},'completeness':enum('complete','partial','unknown'),'omitted_count':nullable(ref('DecimalU64'))}),'context_validity':enum('unchanged','changed','unknown'),'source':ref('Source','provenance')})
    write('runtime-modules.schema.json',schema('runtime-modules',{'Request':ref('ModulesSubmission','submission'),'Module':module,'Result':modules}))
    errors=['invalid_request','not_authorized','not_found','stale_context','intent_conflict','unavailable','unsupported','resource_quarantined','resource_busy','capacity_exhausted','cancelled','timeout','provider_failed','retention_failed','continuity_failed','digest_mismatch','range_invalid']
    write('errors.schema.json',schema('errors',{'Error':obj({'code':enum(*errors),'retryable':{'const':False}})}))
    selector={'oneOf':[obj({'operation_ref':ref('DomainRef')}),obj({'client_operation_key':ref('ClientOperationKey')})]}
    outcomes=obj({'execution':enum('not_started','unknown','completed'),'semantic':enum('unavailable','failed','available'),'completeness':enum('unknown','partial','complete'),'retention':enum('not_applicable','pending','retained','failed'),'delivery':{'const':'not_confirmed'}})
    operation=obj({'operation_ref':ref('DomainRef'),'attempt_ref':ref('DomainRef'),'project_ref':ref('DomainRef'),'origin':ref('VerifiedOrigin','submission'),'client_operation_key':ref('ClientOperationKey'),'capability':ref('CapabilityIdentity'),'context':ref('LiveContext','context'),'resource_ref':ref('DomainRef'),'coordination_domain_ref':ref('DomainRef'),'phase':enum('pending','fenced','terminal'),'outcomes':local('Outcomes'),'cancel_requested':{'type':'boolean'},'quarantined':{'type':'boolean'},'declared_effects':ref('EffectRights','authority'),'known_effects':enum('none','unknown','occurred'),'result':{'anyOf':[ref('Result','runtime-status'),ref('Result','runtime-modules'),{'type':'null'}]},'evidence_ref':nullable(ref('DomainRef')),'error':nullable(ref('Error','errors'))})
    write('operation.schema.json',schema('operation',{'Selector':selector,'GetRequest':obj({'context':ref('HistoricalAccessContext','context'),'selector':local('Selector')}),'CancelRequest':obj({'context':ref('HistoricalAccessContext','context'),'operation_ref':ref('DomainRef')}),'Outcomes':outcomes,'OperationRecord':operation,'ReconcileDisposition':obj({'resource_ref':ref('DomainRef'),'expected_revision':ref('Revision'),'basis_ref':ref('DomainRef'),'known_operation_ref':ref('DomainRef'),'native_idle_verified':{'const':True},'cleanup_obligations_satisfied':{'const':True}})}))
    evidence=obj({'evidence_ref':ref('DomainRef'),'representation_ref':ref('DomainRef'),'project_ref':ref('DomainRef'),'operation_ref':ref('DomainRef'),'attempt_ref':ref('DomainRef'),'captured_context':ref('LiveContext','context'),'source':ref('Source','provenance'),'availability':enum('retained','unavailable','external_reference'),'content_sha256':ref('DigestSha256'),'byte_length':ref('DecimalU64')})
    write('evidence.schema.json',schema('evidence',{'Representation':evidence}))
    request=obj({'context':ref('HistoricalAccessContext','context'),'evidence_ref':ref('DomainRef'),'representation_ref':ref('DomainRef'),'expected_sha256':ref('DigestSha256'),'offset_bytes':ref('DecimalU64'),'limit_bytes':{'type':'integer','minimum':1,'maximum':16384}},['context','evidence_ref','representation_ref'])
    page=obj({'evidence_ref':ref('DomainRef'),'representation_ref':ref('DomainRef'),'content_sha256':ref('DigestSha256'),'offset_bytes':ref('DecimalU64'),'next_offset_bytes':nullable(ref('DecimalU64')),'total_bytes':ref('DecimalU64'),'data_base64':{'type':'string','maxLength':21848},'eof':{'type':'boolean'}})
    write('evidence-read.schema.json',schema('evidence-read',{'Request':request,'Page':page}))
    old=json.loads((ROOT/'URCA_INITIAL_CONTRACT_EXAMPLES.json').read_text())
    context=json.loads((BASE/'fixtures/context-registry.json').read_text())['baseline']['request']
    identity={'verification':'unverified','process_id':'4242','process_generation':None,'debugger_generation':None,'artifact_sha256':None,'address_space_ref':'space-a','verification_basis_ref':None}
    source={'realization_ref':'fixture-a','provider_ref':'provider-a','provider_version':'1.0.0','capture_kind':'supplied_fixture','adapter_version':'1.0.0'}
    literal_status={'context':context,'native_identity':identity,'state':'paused','target_present':True,'instruction_pointer':'0xffff800000001000','context_validity':'unchanged','source':source}
    literal_modules={'context':context,'native_identity':identity,'modules':[{'name':'fixture.exe','base_address':'0xffff800000001000','size_bytes':'4096','address_space_ref':'space-a'},{'name':'helper.dll','base_address':'0xffff800000003000','size_bytes':'8192','address_space_ref':'space-a'}],'coverage':{'scope':'selected_process','completeness':'unknown','omitted_count':None},'context_validity':'unchanged','source':source}
    write('fixtures/status-vectors.json',{'raw_a':{'state':'PAUSED','pid':'4242','ip':'0xffff800000001000'},'raw_b':{'halted':True,'process':'4242','pc_decimal':'18446603336221200384'},'expected_a':literal_status,'expected_b':{**literal_status,'source':{**source,'realization_ref':'fixture-b','provider_ref':'provider-b'}}})
    write('fixtures/module-vectors.json',{'raw_a':{'rows':[{'path':'fixture.exe','base':'0xffff800000001000','size':'0x1000'},{'path':'helper.dll','base':'0xffff800000003000','size':'0x2000'}]},'raw_b':{'images':[{'label':'fixture.exe','start_decimal':'18446603336221200384','length_decimal':'4096'},{'label':'helper.dll','start_decimal':'18446603336221208576','length_decimal':'8192'}]},'expected_a':literal_modules,'expected_b':{**literal_modules,'source':{**source,'realization_ref':'fixture-b','provider_ref':'provider-b'}}})
    write('fixtures/evidence-vectors.json',old['evidence_fixture'])
    write('gateway-profile.json',{'profile_id':'urca-private-single-host-v1','mcp_protocol':'2025-11-25','canonical_target_count':1,'stateful':True,'conditional_prefixing':True,'original_token_passthrough':True,'automatic_retries':0,'fallback_list_cache':False,'server_cache_ttl_seconds':0,'listeners':'namespace_loopback_only','management':'private_unix_only','body_logging':False,'request_log_database':False,'otlp':False,'admin_listeners':False,'raw_provider_catalog':False,'callbacks_sampling_roots':False,'gateway_runtime_qualified':False})
    write('fixtures/boundary-cases.json',{'control_bytes':16384,'original_oversize_reject':16385,'page_default_bytes':8192,'page_max_bytes':16384,'reply_event_bytes':65536,'representation_bytes':1048576,'logical_blob_bytes':67108864,'intent_capacity':64,'operation_max_ms':5000,'gateway_timeout_ms':10000,'client_timeout_ms':15000,'original_ingress_cases':['padded','chunked','duplicate_decoded_keys','malformed_unicode','fractional_numbers','overload'],'sink_markers':['bearer','session','arguments','result','native_body'],'runtime_gateway_qualified':False})
    baseline=json.loads((ROOT/'URCA_CONTRACT_BASELINE.json').read_text())
    write('conformance/cases.json',{'legacy':baseline['legacy_cases'],'additional':baseline['additional_cases'],'obligations':baseline['obligations'],'scope':'Contract requirements with executable case bindings in check_conformance.py; runtime gates remain distinct'})
    catalog=[]
    for semantic,alias,name,definition in [('urca.runtime.status','runtime_status_observe','runtime-status','Request'),('urca.runtime.modules','runtime_modules_observe','runtime-modules','Request'),('urca.evidence.read','evidence_read','evidence-read','Request'),('urca.operation.get','operation_get','operation','GetRequest'),('urca.operation.cancel','operation_cancel','operation','CancelRequest')]:
        catalog.append({'capability_id':semantic,'alias':alias,'contract_version':'0.1.0','schema_file':name+'.schema.json','schema_sha256':hashlib.sha256((BASE/(name+'.schema.json')).read_bytes()).hexdigest(),'input_definition':definition})
    write('catalog.json',{'contract_version':'0.1.0','schema_profile':'urca-schema-v1-bounded-arrays','capabilities':catalog})


if __name__=='__main__':main()
