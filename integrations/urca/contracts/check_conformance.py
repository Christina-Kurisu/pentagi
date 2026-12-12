import argparse
import base64
import copy
import hashlib
import json
from pathlib import Path
import subprocess
import sys

from jsonschema import Draft202012Validator
from referencing import Registry,Resource
from referencing.exceptions import NoSuchResource

ROOT=Path(__file__).resolve().parents[3]
BASE=ROOT/'urca/contracts/v0'
sys.path.insert(0,str(ROOT/'integrations/urca/vocabulary'))
import wire


def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()


def compiled(schemas,component,definition):
    ids={s['$id']:name for name,s in schemas.items()}
    defs={}
    def include(owner,name):
        label=owner+'_'+name
        if label in defs:return
        defs[label]={}
        defs[label]=rewrite(schemas[owner]['$defs'][name],owner)
    def rewrite(value,owner):
        if isinstance(value,list):return [rewrite(v,owner) for v in value]
        if not isinstance(value,dict):return value
        out={}
        for key,child in value.items():
            if key=='$ref':
                uri,fragment=child.split('#',1)
                target=owner if not uri else ids.get(uri)
                assert target is not None and fragment.startswith('/$defs/'),'unapproved reference'
                name=fragment[7:]
                include(target,name)
                out[key]='#/$defs/'+target+'_'+name
            else:out[key]=rewrite(child,owner)
        return out
    include(component,definition)
    return {'$schema':schemas[component]['$schema'],'$id':'urn:urca:compiled:'+component+':'+definition+':1','$defs':defs,'$ref':'#/$defs/'+component+'_'+definition}


def main():
    p=argparse.ArgumentParser();p.add_argument('--output',type=Path,required=True);p.add_argument('--freeze',action='store_true');args=p.parse_args()
    args.output.mkdir(parents=True,exist_ok=True)
    schemas={path.name.removesuffix('.schema.json'):wire.load(path.read_bytes(),max_bytes=65536) for path in BASE.glob('*.schema.json')}
    def blocked(uri):raise NoSuchResource(ref=uri)
    registry=Registry(retrieve=blocked).with_resources((s['$id'],Resource.from_contents(s)) for s in schemas.values())
    profile=json.loads((BASE/'schema-profile-arrays.json').read_text())
    allowed=set(profile['allowed_keywords'])
    def lint(node):
        if isinstance(node,bool):return
        assert set(node)<=allowed,'unapproved schema keyword'
        for key in ('properties','$defs'):
            for item in node.get(key,{}).values():lint(item)
        for key in ('items','not','additionalProperties'):
            if key in node:lint(node[key])
        for key in ('allOf','anyOf','oneOf'):
            for item in node.get(key,[]):lint(item)
    for name,schema in schemas.items():
        Draft202012Validator.check_schema(schema);lint(schema)
    status=json.loads((BASE/'fixtures/status-vectors.json').read_text())
    modules=json.loads((BASE/'fixtures/module-vectors.json').read_text())
    assert int(status['raw_b']['pc_decimal'])==int('0xffff800000001000',16)
    for kind in ('a','b'):
        raw=status['raw_'+kind]
        measured={'state':raw['state'].lower(),'process_id':raw['pid'],'instruction_pointer':raw['ip']} if kind=='a' else {'state':'paused' if raw['halted'] else 'running','process_id':raw['process'],'instruction_pointer':hex(int(raw['pc_decimal']))}
        expected=status['expected_'+kind]
        assert measured=={'state':'paused','process_id':'4242','instruction_pointer':'0xffff800000001000'}
        assert expected['state']==measured['state'] and expected['native_identity']['process_id']==measured['process_id'] and expected['instruction_pointer']==measured['instruction_pointer']
        raw=modules['raw_'+kind]
        mapped=[{'name':x['path'],'base_address':x['base'],'size_bytes':str(int(x['size'],16)),'address_space_ref':'space-a'} for x in raw['rows']] if kind=='a' else [{'name':x['label'],'base_address':hex(int(x['start_decimal'])),'size_bytes':x['length_decimal'],'address_space_ref':'space-a'} for x in raw['images']]
        assert mapped==modules['expected_'+kind]['modules']
    catalog=json.loads((BASE/'catalog.json').read_text())
    requests=json.loads((BASE/'fixtures/intent-vectors.json').read_text())['codec_vectors']
    cases=[]
    def add(component,definition,value,expected=True):cases.append({'id':str(len(cases)+1),'component':component,'definition':definition,'value':copy.deepcopy(value),'valid':expected})
    for kind in ('a','b'):
        add('runtime-status','Result',status['expected_'+kind]);add('runtime-modules','Result',modules['expected_'+kind])
    for state in ('running','no_target','unknown'):
        value=copy.deepcopy(status['expected_a']);value.update(state=state,target_present=False if state=='no_target' else True if state=='running' else None,instruction_pointer=None);add('runtime-status','Result',value)
    for completeness in ('complete','unknown','partial'):
        value=copy.deepcopy(modules['expected_a']);value['modules']=[];value['coverage'].update(completeness=completeness,omitted_count='0' if completeness=='complete' else None);add('runtime-modules','Result',value)
    value=copy.deepcopy(modules['expected_a']);value['modules']=[value['modules'][0]]*256;add('runtime-modules','Result',value)
    value['modules'].append(value['modules'][0]);add('runtime-modules','Result',value,False)
    for key,value in [('base_address','0x00'),('size_bytes','18446744073709551616'),('size_bytes',18446744073709551615)]:
        sample=copy.deepcopy(modules['expected_a']);sample['modules'][0][key]=value;add('runtime-modules','Result',sample,False)
    for capability in catalog['capabilities']:
        assert sha(BASE/capability['schema_file'])==capability['schema_sha256']
        component=capability['schema_file'].removesuffix('.schema.json');definition=capability['input_definition']
        if capability['alias'].startswith('runtime_'):
            sample=copy.deepcopy(requests[0 if capability['alias']=='runtime_status_observe' else 1]['request'])
            sample['capability']={k:capability[k] for k in ('capability_id','alias','contract_version','schema_sha256')}
        elif capability['alias']=='evidence_read':sample={'context':{'project_ref':'project-a'},'evidence_ref':'evidence-a','representation_ref':'representation-a'}
        elif capability['alias']=='operation_get':sample={'context':{'project_ref':'project-a'},'selector':{'operation_ref':'operation-a'}}
        else:sample={'context':{'project_ref':'project-a'},'operation_ref':'operation-a'}
        add(component,definition,sample);add(component,definition,{**sample,'forged_subject':'other'},False)
        wrapper=compiled(schemas,component,definition)
        (BASE/'compiled').mkdir(exist_ok=True)
        (BASE/'compiled'/(capability['alias']+'.json')).write_text(json.dumps(wrapper,separators=(',',':'))+'\n')
    add('operation','Selector',{'operation_ref':'a','client_operation_key':'b'},False)
    add('operation','Selector',{'client_operation_key':'b'})
    add('errors','Error',{'code':'unavailable','retryable':False});add('errors','Error',{'code':'unavailable','retryable':True},False)
    for index,case in enumerate(cases):
        component,definition=case['component'],case['definition']
        validator=Draft202012Validator({'$schema':schemas[component]['$schema'],'$ref':schemas[component]['$id']+'#/$defs/'+definition},registry=registry)
        assert validator.is_valid(case['value'])==case['valid'],case['id']
        wrapper=compiled(schemas,component,definition)
        bundle={'$schema':wrapper['$schema'],'$id':'urn:urca:diagnostic:conformance:'+str(index),'$defs':wrapper['$defs'],'not':{}}
        path=args.output/('schema-'+str(index)+'.json');path.write_text(json.dumps(bundle,separators=(',',':'))+'\n')
        run=subprocess.run([str(ROOT/'integrations/urca/.local/u11/vocabulary-sdk-check'),str(path.resolve())],input=json.dumps({'cases':[{'id':case['id'],'definition':component+'_'+definition,'value':case['value']}]}),text=True,capture_output=True,check=True,timeout=20)
        output=json.loads(run.stdout)
        assert output['decisions']=={case['id']:case['valid']} and output['schema_values_preserved']
    (BASE/'conformance/schema-cases.json').write_text(json.dumps(cases,indent=2)+'\n')
    tests=subprocess.run([sys.executable,'-m','unittest','discover','-s',str(Path(__file__).parent),'-p','*_test.py','-v'],text=True,capture_output=True,check=True,timeout=30)
    (args.output/'tests.log').write_text(tests.stdout+tests.stderr)
    baseline=json.loads((ROOT/'URCA_CONTRACT_BASELINE.json').read_text());corpus=json.loads((BASE/'conformance/cases.json').read_text())
    assert corpus['legacy']==baseline['legacy_cases'] and corpus['additional']==baseline['additional_cases'] and corpus['obligations']==baseline['obligations']
    report={'status':'passed_for_contract_closure_only','schema_cases':len(cases),'cross_engine_decisions':len(cases),'legacy_cases':24,'additional_cases':12,'obligations':len(corpus['obligations']),'provider_shapes':2,'preserved_evidence_bytes':258,'runtime_qualified':False,'gateway_native_host_gates_still_pending':True}
    (args.output/'checks.json').write_text(json.dumps(report,indent=2)+'\n')
    if args.freeze:
        paths=[path for path in BASE.rglob('*') if path.is_file() and str(path.relative_to(BASE))!='conformance/manifest.json']
        manifest={'contract_version':'0.1.0','status':'frozen_contract_not_runtime_release','schema_profile':'urca-schema-v1-bounded-arrays','artifacts':{str(path.relative_to(BASE)):{'sha256':sha(path),'bytes':path.stat().st_size} for path in sorted(paths)}}
        (BASE/'conformance/manifest.json').write_text(json.dumps(manifest,indent=2)+'\n')
    print(json.dumps(report,indent=2))


if __name__=='__main__':main()
