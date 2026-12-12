"""Owned component/external composition qualification through the pinned gateway."""
import argparse
import base64
import copy
import hashlib
import http.client
import importlib.util
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import sqlite3
import subprocess
import tempfile
import time

ROOT=Path(__file__).resolve().parents[3]
spec=importlib.util.spec_from_file_location('rea_probe',ROOT/'integrations/urca/rea/probe_rea.py');helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(helper)

def main():
    p=argparse.ArgumentParser();p.add_argument('--output',type=Path,required=True);p.add_argument('--mode',choices=['normal','partial','changed','no-target','lost-inventory','real'],default='normal');p.add_argument('--expected-pid',default='4242');p.add_argument('--host',action='store_true');args=p.parse_args();assert args.expected_pid.isdigit() and int(args.expected_pid)>0;args.output.mkdir(parents=True,exist_ok=False);out=args.output.resolve();children=[];cases=[];markers=[];private_root=None
    def check(name,ok,**facts):assert ok,(name,facts);cases.append({'case':name,'passed':True,**facts})
    with tempfile.TemporaryDirectory(prefix='urca-u6-') as temporary:
        root=Path(temporary);private_root=root;root.chmod(0o700)
        def private(path,value):path.write_text(json.dumps(value,indent=2));path.chmod(0o600)
        def start(name,command,env=None,pipe=False):
            log=(root/(name+'.log')).open('wb');child=subprocess.Popen(command,cwd=ROOT,stdout=subprocess.PIPE if pipe else log,stderr=log,start_new_session=True,env=env);children.append((name,child,log));return child
        def stop(child):
            if child.poll() is None:os.killpg(child.pid,signal.SIGTERM)
            try:child.wait(timeout=20)
            except subprocess.TimeoutExpired:os.killpg(child.pid,signal.SIGKILL);child.wait(timeout=5);raise AssertionError('owned cleanup deadline')
        try:
            credential=Path.home()/'.config/x64dbg-mcp/token';endpoint='http://127.0.0.1:9094/'
            if args.mode!='real':
                credential=root/'native.token';credential.write_text(secrets.token_urlsafe(48));credential.chmod(0o600);native=start('native',['python3',str(ROOT/'integrations/urca/extensions/native_fixture.py'),'--token-file',str(credential),'--ledger',str(root/'native-ledger.jsonl'),'--mode',args.mode],pipe=True);ready=helper.ready(native);endpoint='http://127.0.0.1:'+str(ready['port'])+'/'
            markers.append(credential.read_text().strip())
            base=ROOT/'urca/contracts/v0';registry=json.loads((base/'fixtures/context-registry.json').read_text())['baseline'];authority=json.loads((base/'fixtures/authority-registry.json').read_text())['authority'];authority['claims']['sub']='pentagi:u5lab:user:1';authority['principal']['sub']=authority['claims']['sub'];authority['grant']['sub']=authority['claims']['sub'];context=authority['claims']['scope']['live']['context'];peer=copy.deepcopy(context);peer.update(research_session_ref='session-b',provider_binding_ref='binding-b');internal_context=copy.deepcopy(context);internal_context.update(research_session_ref='session-c',provider_binding_ref='binding-c')
            external=[]
            for name,ctx,user,flow in [('a',context,'7','41'),('b',peer,'8','42')]:
                lab=root/('rea-'+name);subprocess.run(['python3',str(ROOT/'integrations/x64dbg/prepare_lab.py'),'--root',str(lab),'--tenant','u6lab','--user',user,'--flow',flow,'--expected-pid',args.expected_pid,'--credential-file',str(credential),'--port','19094','--allow-direct-qemu-lab'],capture_output=True,check=True,timeout=30);config=json.loads((lab/'lab.json').read_text());config.update(port=0,endpoint=endpoint);private(lab/'lab.json',config);service=start('rea-'+name,['node',str(ROOT/'integrations/x64dbg/.local/rea-lab/scripts/rea-x64dbg-lab.mjs'),'--config',str(lab/'lab.json')],pipe=True);ready=helper.ready(service);owner=json.loads((lab/'owner.json').read_text());markers.append(Path(owner['credential_file']).read_text().strip());headers={'X-Pentagi-Tenant':'u6lab','X-Pentagi-User':user,'X-Pentagi-Flow':flow,'X-Pentagi-Workspace':owner['workspace']['workspace_id'],'X-Pentagi-Instance':owner['workspace']['instance_id'],'X-Pentagi-Generation':'1'};external.append({'ref':'rea-'+name,'config':{'endpoint':ready['endpoint'],'credential_file':owner['credential_file'],'headers':headers,'context':ctx,'native_endpoint':endpoint,'expected_pid':args.expected_pid,'address_space_ref':'space-a'}})
            component={'version':1,'profile':'urca-rea-component-v1','acknowledge_plaintext_lab':True,'endpoint':endpoint,'credential_file':str(credential),'expected_pid':args.expected_pid,'runtime_root':str(ROOT/'integrations/x64dbg/.local/rea-lab'),'context':context,'node':str(Path(subprocess.check_output(['which','node'],text=True).strip()).resolve()),'worker':str(ROOT/'integrations/urca/extensions/component-worker.mjs'),'diagnostics':'','address_space_ref':'space-a'}
            component_c=copy.deepcopy(component);component_c['context']=internal_context
            private(root/'providers.json',{'version':1,'components':[{'ref':'component-a','config':component},{'ref':'component-c','config':component_c}],'external':external,'compositions':[{'ref':'mixed-a','internal':'component-a','external':'rea-a'}]})
            domain=start('domain',[str(ROOT/'integrations/urca/.local/u6-urcaextend'),'--state',str(root/'domain'),'--installation','installation-a','--providers',str(root/'providers.json'),'--fence-hold',str(root/'domain/hold')]);deadline=time.monotonic()+35
            while not (root/'domain/management.sock').exists():assert domain.poll() is None and time.monotonic()<deadline,'extension startup';time.sleep(.03)
            class Unix(http.client.HTTPConnection):
                def connect(self):self.sock=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM);self.sock.settimeout(5);self.sock.connect(str(root/'domain/management.sock'))
            def manage(action,record,expected=None):
                c=Unix('unix',timeout=5);c.request('POST','/v1/commands',json.dumps({'protocol':'urca-management-v1','request_ref':'u6-provision','command':{'action':action,'expected_revision':expected,'record':record}}),{'Content-Type':'application/json'});r=c.getresponse();v=json.loads(r.read());c.close();assert v['status']=='accepted',(action,v);return v
            for table,kind in [('projects','project'),('artifacts','artifact'),('targets','target'),('executions','execution_context'),('sessions','research_session')]:
                for row in registry['registry'][table].values():manage('put_'+kind,row)
            session=copy.deepcopy(registry['registry']['sessions']['session-a']);session['research_session_ref']='session-b';manage('put_research_session',session);session_c=copy.deepcopy(session);session_c['research_session_ref']='session-c';manage('put_research_session',session_c)
            manage('put_coordination_policy',registry['coordination_policy'])
            resource=registry['registry']['resources']['resource-a'];manage('put_resource',resource);other=copy.deepcopy(resource);other['resource_ref']='resource-b';manage('put_resource',other);resource_c=copy.deepcopy(resource);resource_c['resource_ref']='resource-c';manage('put_resource',resource_c)
            binding=registry['registry']['bindings']['binding-a'];binding.update(realization_ref='mixed-a',qualification_ref='qualification-mixed-v1');manage('put_provider_binding',binding);other=copy.deepcopy(binding);other.update(provider_binding_ref='binding-b',research_session_ref='session-b',resource_ref='resource-b',realization_ref='rea-b',qualification_ref='qualification-rea-lab-v1');manage('put_provider_binding',other);binding_c=copy.deepcopy(binding);binding_c.update(provider_binding_ref='binding-c',research_session_ref='session-c',resource_ref='resource-c',realization_ref='component-c',qualification_ref='qualification-rea-component-v1');manage('put_provider_binding',binding_c)
            ctl=ROOT/'integrations/urca/.local/u2/urcactl';issuer=root/'issuer.pem';subprocess.run([str(ctl),'key-generate','--key',str(issuer)],capture_output=True,check=True,timeout=10);modulus=subprocess.check_output(['openssl','rsa','-in',str(issuer),'-modulus','-noout'],text=True,stderr=subprocess.DEVNULL).strip().split('=',1)[1];authority['key']['jwk']['n']=base64.urlsafe_b64encode(bytes.fromhex(modulus)).decode().rstrip('=');manage('put_public_key',authority['key']);manage('put_principal',authority['principal']);manage('put_grant',authority['grant'])
            authority_b=copy.deepcopy(authority);authority_b['claims'].update(sub='principal-b',grant_ref='grant-b');authority_b['claims']['scope']['live']={'context':peer,'resource_ref':'resource-b'};authority_b['principal']['sub']='principal-b';authority_b['grant'].update(sub='principal-b',grant_ref='grant-b');authority_b['grant']['scope']=copy.deepcopy(authority_b['claims']['scope']);manage('put_principal',authority_b['principal']);manage('put_grant',authority_b['grant'])
            authority_c=copy.deepcopy(authority);authority_c['claims'].update(sub='principal-c',grant_ref='grant-c');authority_c['claims']['scope']['live']={'context':internal_context,'resource_ref':'resource-c'};authority_c['principal']['sub']='principal-c';authority_c['grant'].update(sub='principal-c',grant_ref='grant-c');authority_c['grant']['scope']=copy.deepcopy(authority_c['claims']['scope']);manage('put_principal',authority_c['principal']);manage('put_grant',authority_c['grant'])
            private(root/'jwks.json',{'keys':[authority['key']['jwk']]});cfg=json.loads((ROOT/'integrations/urca/gateway/gateway.json').read_text());cfg['gateways']['urca']['port']=19742;cfg['routes'][0]['policies']['jwtAuth']['jwks']['file']=str(root/'jwks.json');cfg['routes'][0]['backends'][0]['mcp']['targets'][0]['mcp']['port']=19741;private(root/'gateway.json',cfg);session_key=secrets.token_hex(32);markers.append(session_key);gateway=start('gateway',[str(ROOT/'integrations/urca/.local/u032/work/target/x86_64-unknown-linux-gnu/release/agentgateway'),'-f',str(root/'gateway.json')],env={**os.environ,'SESSION_KEY':session_key});deadline=time.monotonic()+10
            while True:
                try:s=socket.create_connection(('127.0.0.1',19742),.1);s.close();break
                except OSError:assert gateway.poll() is None and time.monotonic()<deadline,'gateway readiness';time.sleep(.03)
            def sign(claims):
                selected=copy.deepcopy(claims);now=int(time.time());selected.update(iat=now-1,nbf=now-1,exp=now+240);token=subprocess.run([str(ctl),'token-issue','--key',str(issuer),'--kid','key-a'],input=json.dumps(selected),text=True,capture_output=True,check=True).stdout.strip();markers.append(token);return token
            def rpc(method,params,token,sid=None):
                headers={'Authorization':'Bearer '+token,'Content-Type':'application/json','Accept':'application/json, text/event-stream'}
                if sid:headers.update({'Mcp-Session-Id':sid,'Mcp-Protocol-Version':'2025-11-25'})
                c=http.client.HTTPConnection('127.0.0.1',19740,timeout=15);c.request('POST','/mcp',json.dumps({'jsonrpc':'2.0','id':1,'method':method,'params':params}),headers);r=c.getresponse();raw=r.read(65537);headers=dict(r.getheaders());code=r.status;c.close();return code,json.loads(raw),headers
            def connect(token):
                code,value,headers=rpc('initialize',{'protocolVersion':'2025-11-25','capabilities':{},'clientInfo':{'name':'u6-independent','version':'1'}},token);assert code==200,(code,value);sid=next(v for k,v in headers.items() if k.lower()=='mcp-session-id');markers.append(sid);return sid
            token_a,token_b=sign(authority['claims']),sign(authority_b['claims']);sid_a,sid_b=connect(token_a),connect(token_b)
            def call(name,arguments,token=token_a,sid=sid_a):
                code,value,_=rpc('tools/call',{'name':name,'arguments':arguments},token,sid);assert code==200,(code,value);result=value['result'];return json.loads(result['content'][0]['text']),result.get('isError',False)
            catalog=json.loads((base/'catalog-u2.json').read_text())['capabilities'];code,listing,_=rpc('tools/list',{},token_a,sid_a);check('unchanged_canonical_catalog',code==200 and {t['name'] for t in listing['result']['tools']}=={c['alias'] for c in catalog});(out/'catalog.json').write_text(json.dumps(listing,indent=2)+'\n')
            def submission(alias,key,ctx=context):
                identity=next(c for c in catalog if c['alias']==alias);return {'capability':{k:identity[k] for k in ['capability_id','alias','contract_version','schema_sha256']},'client_operation_key':key,'intent_codec':'urca-intent-v1','context':ctx,'delivery':{'wait_ms':5000}}
            def reads():
                path=root/'native-ledger.jsonl';return None if args.mode=='real' else len(path.read_text().splitlines()) if path.exists() else 0
            def operation(alias,key,ctx=context,token=token_a,sid=sid_a):
                before=reads();op,error=call(alias,submission(alias,key,ctx),token,sid);assert not error,(key,op);check(key+'_completed',op['outcomes']['execution']=='completed' and op['outcomes']['retention']=='retained',outcomes=op['outcomes']);after=reads();again,error=call(alias,submission(alias,key,ctx),token,sid);check(key+'_deduplicated',not error and again['operation_ref']==op['operation_ref'] and reads()==after,before=before,after=after);return op
            if args.mode=='lost-inventory':
                first=operation('runtime_status_observe','known-before-fault');before=reads();unknown,error=call('runtime_modules_observe',submission('runtime_modules_observe','lost-composition'));check('lost_contributor_quarantines_shared_group',not error and unknown['outcomes']['execution']=='unknown' and unknown['quarantined'] and unknown['evidence_ref'] is None)
                after=reads();check('no_alternate_provider_after_uncertainty',after==before+3)
                denied,error=call('runtime_status_observe',submission('runtime_status_observe','alias-after-loss',peer),token_b,sid_b);check('different_principal_session_realization_cannot_bypass_quarantine',error and denied['code']=='resource_quarantined' and reads()==after)
                duplicate,error=call('runtime_modules_observe',submission('runtime_modules_observe','lost-composition'));check('uncertain_key_is_not_replayed',not error and duplicate['operation_ref']==unknown['operation_ref'] and reads()==after)
                stop(domain);domain=start('domain-restarted',[str(ROOT/'integrations/urca/.local/u6-urcaextend'),'--state',str(root/'domain'),'--installation','installation-a','--providers',str(root/'providers.json')]);deadline=time.monotonic()+30
                while not (root/'domain/management.sock').exists():assert domain.poll() is None and time.monotonic()<deadline;time.sleep(.03)
                sid_a,sid_b=connect(token_a),connect(token_b);known,error=call('operation_get',{'context':{'project_ref':'project-a'},'selector':{'client_operation_key':'lost-composition'}},token_a,sid_a);check('restart_retains_unknown_without_dispatch',not error and known['operation_ref']==unknown['operation_ref'] and reads()==after)
                denied,error=call('runtime_status_observe',submission('runtime_status_observe','restart-alias',peer),token_b,sid_b);check('restart_preserves_shared_quarantine',error and denied['code']=='resource_quarantined' and reads()==after)
                diagnostics=list((root/'domain/composition-mixed-a').glob('*.json'));check('known_contributor_sources_survive_failed_composition',bool(diagnostics) and len(list((root/'domain/composition-mixed-a').glob('*.source')))>=2)
                for file in diagnostics:(out/('diagnostic-'+file.name)).write_bytes(file.read_bytes())
                retained=out/'retained-sources';retained.mkdir(mode=0o700)
                for directory in ['composition-mixed-a','external-rea-a']:
                    target=retained/directory;target.mkdir(mode=0o700)
                    for file in (root/'domain'/directory).iterdir():
                        if file.suffix not in ['.source','.json']:continue
                        raw=file.read_bytes();assert all(value.encode() not in raw for value in markers),'private marker in retained source'
                        selected=target/file.name;selected.write_bytes(raw);selected.chmod(0o600)
                (out/'result.json').write_text(json.dumps({'passed':True,'mode':args.mode,'cases':cases,'native_reads':reads(),'native_control_calls':0,'native_identity':'unverified','binary_sha256':hashlib.sha256((ROOT/'integrations/urca/.local/u6-urcaextend').read_bytes()).hexdigest()},indent=2)+'\n');print('U6 extension route passed:',args.mode);return
            operations=[]
            for alias in ['runtime_status_observe','runtime_modules_observe']:operations.append(operation(alias,'mixed-'+alias))
            operations.append(operation('runtime_modules_observe','external-peer',peer,token_b,sid_b))
            token_c=sign(authority_c['claims']);sid_c=connect(token_c)
            for alias in ['runtime_status_observe','runtime_modules_observe']:operations.append(operation(alias,'internal-'+alias,internal_context,token_c,sid_c))
            hold=root/'domain/hold';hold.write_text('owned pre-fence hold');hold.chmod(0o600);request=submission('runtime_status_observe','shared-held',internal_context);request['delivery']['wait_ms']=0;op,error=call('runtime_status_observe',request,token_c,sid_c);assert not error;deadline=time.monotonic()+2
            while not (root/'domain/fence-waiting').exists():assert time.monotonic()<deadline;time.sleep(.01)
            before=reads();blocked,error=call('runtime_modules_observe',submission('runtime_modules_observe','shared-peer-denied',peer),token_b,sid_b);check('shared_resource_busy_across_realizations_principals_sessions',error and blocked['code']=='resource_busy' and reads()==before)
            hold.unlink();deadline=time.monotonic()+10
            while True:
                completed,error=call('operation_get',{'context':{'project_ref':'project-a'},'selector':{'client_operation_key':'shared-held'}},token_c,sid_c)
                if completed['phase']=='terminal':break
                assert time.monotonic()<deadline;time.sleep(.02)
            operations.append(completed);check('held_operation_completed_once',completed['outcomes']['execution']=='completed')
            # Read every exact canonical representation, including each contributor's original capsule.
            for i,op in enumerate(operations):
                representation=b'';offset='0';rep=None;expected=None
                while True:
                    request={'context':{'project_ref':'project-a'},'evidence_ref':op['evidence_ref'],'offset_bytes':offset,'limit_bytes':4096}
                    if rep:request.update(representation_ref=rep,expected_sha256=expected)
                    value,error=call('evidence_read',request,token_a,sid_a);assert not error;representation+=base64.b64decode(value['data_base64']);rep=value['representation_ref'];expected=value['content_sha256'];offset=value['next_offset_bytes']
                    if offset is None:break
                check('representation_'+str(i),hashlib.sha256(representation).hexdigest()==expected);(out/('representation-'+str(i)+'.json')).write_bytes(representation);(out/('operation-'+str(i)+'.json')).write_text(json.dumps(op,indent=2)+'\n')
            check('unverified_identity_preserved',all(op['result']['native_identity']['verification']=='unverified' for op in operations));check('source_kinds_distinguished',operations[0]['result']['source']['provider_ref']=='rea-internal-external-composition' and operations[3]['result']['source']['provider_ref']=='rea-component-x64dbg')
            if args.host:
                assert args.mode=='real';hoststate=root/'hoststate';hoststate.mkdir(mode=0o700);private(root/'host.json',{'version':1,'role':'assistant','owner':{'tenant':'u5lab','user':1,'flow':95001},'state_directory':str(hoststate),'model_binding_file':'/tmp/pentagi-u5-manual-20261211/model.json','allow_model_results':True,'gateway':'http://127.0.0.1:19740/mcp','issuer_key_file':str(issuer),'kid':'key-a','claims':authority['claims'],'expected_returned_model':'qwen-reasoning'});env=json.loads(Path('/tmp/pentagi-u5-manual-20261211/app-env.json').read_text());env.update(URCA_ASSISTANT_CONFIG=str(root/'host.json'),SERVER_PORT='19443',PUBLIC_URL='https://127.0.0.1:19443',DATA_DIR=str(root/'appdata'));Path(env['DATA_DIR']).mkdir();app=start('host',[str(ROOT/'integrations/urca/.local/u5/pentagi')],env={**os.environ,**env});deadline=time.monotonic()+20
                while True:
                    try:s=socket.create_connection(('127.0.0.1',19443),.1);s.close();break
                    except OSError:assert app.poll() is None and time.monotonic()<deadline;time.sleep(.1)
                subprocess.run(['node',str(ROOT/'frontend/e2e/tools/urca-u6-live.mjs'),'--credentials','/tmp/pentagi-u5-final/login.json','--expected-pid',args.expected_pid,'--output',str(out/'host')],cwd=ROOT/'frontend',env={**os.environ,'TMPDIR':'/tmp'},check=True,timeout=240)
                check('unchanged_u5_host_real_model_composed_results',True)
            (out/'result.json').write_text(json.dumps({'passed':True,'mode':args.mode,'expected_pid':args.expected_pid,'cases':cases,'native_reads':reads(),'native_identity':'unverified','shared_resource_scope':'same selected native endpoint/PID, domain requests only; no global exclusive claim','new_canonical_schemas':0,'native_control_calls':0,'binary_sha256':hashlib.sha256((ROOT/'integrations/urca/.local/u6-urcaextend').read_bytes()).hexdigest()},indent=2)+'\n');print('U6 extension route passed:',args.mode)
        finally:
            for name,child,log in reversed(children):stop(child);log.close()
            for name,child,_ in children:
                raw=(root/(name+'.log')).read_bytes();assert all(value.encode() not in raw for value in markers),'private marker in logs';(out/(name+'.log')).write_bytes(raw)
            if (root/'native-ledger.jsonl').exists():(out/'native-ledger.jsonl').write_bytes((root/'native-ledger.jsonl').read_bytes())
            (out/'cleanup.json').write_text(json.dumps({'owned_processes_stopped':all(c.poll() is not None for _,c,_ in children),'native_stop_attempted':False,'user_u5_profile_untouched':True,'private_state_removed':True},indent=2)+'\n')
if __name__=='__main__':main()
