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
spec=importlib.util.spec_from_file_location('rea_probe',Path(__file__).with_name('probe_rea.py'));helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(helper)


def main():
    p=argparse.ArgumentParser();p.add_argument('--output',type=Path,required=True);p.add_argument('--mode',choices=['normal','partial','changed','no-target','wrong-pid','real'],default='normal');p.add_argument('--expected-pid',default='4242');p.add_argument('--credential-file',type=Path);p.add_argument('--acknowledge-local-qemu',action='store_true');args=p.parse_args()
    if args.mode=='wrong-pid':args.expected_pid='4243'
    if args.mode=='real':assert args.credential_file and args.acknowledge_local_qemu and args.expected_pid!='4242'
    args.output.mkdir(parents=True,exist_ok=False);out=args.output;children=[];private_values=[];cases=[];captures=[]
    def check(name,condition,**facts):assert condition,(name,facts);cases.append({'case':name,'passed':True,**facts})
    with tempfile.TemporaryDirectory(prefix='urca-u4-run-') as temporary:
        root=Path(temporary);os.chmod(root,0o700)
        def start(name,command,env=None,pipe=False):
            log=(root/(name+'.log')).open('wb');child=subprocess.Popen(command,stdout=subprocess.PIPE if pipe else log,stderr=log,start_new_session=True,env=env);children.append((name,child,log));return child
        def stop(child):
            if child.poll() is None:os.killpg(child.pid,signal.SIGTERM)
            try:child.wait(timeout=30)
            except subprocess.TimeoutExpired:os.killpg(child.pid,signal.SIGKILL);child.wait(timeout=5);raise AssertionError('owned cleanup timed out')
        try:
            endpoint='http://127.0.0.1:9094/';credential=args.credential_file
            if args.mode=='real':private_values.append(credential.read_text().strip())
            if args.mode!='real':
                credential=root/'native.token';credential.write_text(secrets.token_urlsafe(48));os.chmod(credential,0o600);private_values.append(credential.read_text())
                native=start('native',['python3',str(ROOT/'integrations/urca/rea/native_fixture.py'),'--token-file',str(credential),'--ledger',str(root/'native-ledger.jsonl'),'--mode',args.mode],pipe=True);native_ready=helper.ready(native);endpoint='http://127.0.0.1:'+str(native_ready['port'])+'/'
            lab=root/'lab';subprocess.run(['python3',str(ROOT/'integrations/x64dbg/prepare_lab.py'),'--root',str(lab),'--user','7','--flow','41','--expected-pid',args.expected_pid,'--credential-file',str(credential),'--port','19094','--allow-direct-qemu-lab'],capture_output=True,check=True,timeout=30)
            config=json.loads((lab/'lab.json').read_text());config.update(port=0,endpoint=endpoint);(lab/'lab.json').write_text(json.dumps(config));rea=start('rea',['node',str(ROOT/'integrations/x64dbg/.local/rea-lab/scripts/rea-x64dbg-lab.mjs'),'--config',str(lab/'lab.json')],pipe=True);ready=helper.ready(rea)
            owner=json.loads((lab/'owner.json').read_text());north=Path(owner['credential_file']).read_text().strip();private_values.append(north)
            headers={'X-Pentagi-Tenant':owner['owner']['tenant_id'],'X-Pentagi-User':owner['owner']['user_id'],'X-Pentagi-Flow':owner['owner']['flow_id'],'X-Pentagi-Workspace':owner['workspace']['workspace_id'],'X-Pentagi-Instance':owner['workspace']['instance_id'],'X-Pentagi-Generation':owner['workspace']['generation']}
            base=ROOT/'urca/contracts/v0';registry=json.loads((base/'fixtures/context-registry.json').read_text())['baseline'];authority=json.loads((base/'fixtures/authority-registry.json').read_text())['authority'];context=authority['claims']['scope']['live']['context']
            selected=root/'provider.json';selected.write_text(json.dumps({'endpoint':ready['endpoint'],'credential_file':owner['credential_file'],'headers':headers,'context':context,'native_endpoint':endpoint,'expected_pid':args.expected_pid,'address_space_ref':'space-a'}));os.chmod(selected,0o600)
            domain=start('domain',[str(ROOT/'integrations/urca/.local/u4-urcaread'),'--state',str(root/'state'),'--installation','installation-a','--rea-config',str(selected)]);deadline=time.monotonic()+10
            while not (root/'state/management.sock').exists():assert domain.poll() is None,'domain startup';assert time.monotonic()<deadline,'domain readiness';time.sleep(.02)
            class Unix(http.client.HTTPConnection):
                def connect(self):self.sock=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM);self.sock.settimeout(5);self.sock.connect(str(root/'state/management.sock'))
            def manage(action,record):
                c=Unix('unix',timeout=5);c.request('POST','/v1/commands',json.dumps({'protocol':'urca-management-v1','request_ref':'u4-provision','command':{'action':action,'expected_revision':None,'record':record}}),{'Content-Type':'application/json'});r=c.getresponse();v=json.loads(r.read());c.close();assert v['status']=='accepted',(action,v)
            for table,kind in [('projects','project'),('artifacts','artifact'),('targets','target'),('executions','execution_context'),('sessions','research_session')]:
                for row in registry['registry'][table].values():manage('put_'+kind,row)
            manage('put_coordination_policy',registry['coordination_policy'])
            for row in registry['registry']['resources'].values():manage('put_resource',row)
            binding=registry['registry']['bindings']['binding-a'];binding.update(realization_ref='rea-lab-v1',qualification_ref='qualification-rea-lab-v1');manage('put_provider_binding',binding)
            ctl=ROOT/'integrations/urca/.local/u2/urcactl';issuer=root/'issuer.pem';subprocess.run([str(ctl),'key-generate','--key',str(issuer)],capture_output=True,check=True,timeout=10);modulus=subprocess.check_output(['openssl','rsa','-in',str(issuer),'-modulus','-noout'],text=True,timeout=5).strip().split('=',1)[1];authority['key']['jwk']['n']=base64.urlsafe_b64encode(bytes.fromhex(modulus)).decode().rstrip('=');manage('put_public_key',authority['key']);manage('put_principal',authority['principal']);manage('put_grant',authority['grant'])
            jwks=root/'jwks.json';jwks.write_text(json.dumps({'keys':[authority['key']['jwk']]}));cfg=json.loads((ROOT/'integrations/urca/gateway/gateway.json').read_text());cfg['routes'][0]['policies']['jwtAuth']['jwks']['file']=str(jwks);cfgpath=root/'gateway.json';cfgpath.write_text(json.dumps(cfg));gateway=ROOT/'integrations/urca/.local/u032/work/target/x86_64-unknown-linux-gnu/release/agentgateway';env={'PATH':os.environ['PATH'],'HOME':str(root),'SESSION_KEY':secrets.token_hex(32)};private_values.append(env['SESSION_KEY']);gw=start('gateway',[str(gateway),'-f',str(cfgpath)],env=env);deadline=time.monotonic()+10
            while True:
                try:c=socket.create_connection(('127.0.0.1',18742),.1);c.close();break
                except OSError:assert gw.poll() is None and time.monotonic()<deadline,'gateway readiness';time.sleep(.02)
            claims=authority['claims'];now=int(time.time());claims.update(iat=now-1,nbf=now-1,exp=now+240);signed=subprocess.run([str(ctl),'token-issue','--key',str(issuer),'--kid','key-a'],input=json.dumps(claims),text=True,capture_output=True,check=True,timeout=10).stdout.strip();private_values.append(signed)
            def rpc(method,params,session=None,token=signed):
                h={'Authorization':'Bearer '+token,'Content-Type':'application/json','Accept':'application/json, text/event-stream'}
                if session:h.update({'Mcp-Session-Id':session,'Mcp-Protocol-Version':'2025-11-25'})
                c=http.client.HTTPConnection('127.0.0.1',18740,timeout=15);c.request('POST','/mcp',json.dumps({'jsonrpc':'2.0','id':1,'method':method,'params':params}),h);r=c.getresponse();body=r.read(65537);rh=dict(r.getheaders());c.close();return r.status,json.loads(body),rh
            status,initial,rh=rpc('initialize',{'protocolVersion':'2025-11-25','capabilities':{},'clientInfo':{'name':'u4-independent','version':'1'}});assert status==200;session=next(v for k,v in rh.items() if k.lower()=='mcp-session-id');private_values.append(session)
            def call(name,arguments,token=signed):
                code,value,_=rpc('tools/call',{'name':name,'arguments':arguments},session,token);assert code==200,(code,value);result=value['result'];return json.loads(result['content'][0]['text']),result.get('isError',False)
            code,catalog,_=rpc('tools/list',{} ,session);check('canonical_five_tools',code==200 and len(catalog['result']['tools'])==5);(out/'catalog.json').write_text(json.dumps(catalog,indent=2)+'\n')
            vectors=json.loads((base/'fixtures/intent-vectors.json').read_text())['codec_vectors'];capabilities=json.loads((base/'catalog-u2.json').read_text())['capabilities'];operations=[]
            def downstream_count():
                if args.mode=='real':return None
                p=root/'native-ledger.jsonl';return len(p.read_text().splitlines()) if p.exists() else 0
            for i in (0,1):
                request=copy.deepcopy(vectors[i]['request']);request['capability']={k:capabilities[i][k] for k in ['capability_id','alias','contract_version','schema_sha256']};request.update(client_operation_key='u4-'+str(i),delivery={'wait_ms':5000})
                before=downstream_count();op,error=call(capabilities[i]['alias'],request);check('completed_'+str(i),not error and op['outcomes']['execution']=='completed' and op['outcomes']['retention']=='retained',outcomes=op.get('outcomes'));operations.append(op);(out/('operation-'+str(i)+'.json')).write_text(json.dumps(op,indent=2)+'\n')
                after=downstream_count();duplicate,error=call(capabilities[i]['alias'],request);check('same_key_no_replay_'+str(i),not error and duplicate['operation_ref']==op['operation_ref'] and downstream_count()==after,reads_before=before,reads_after=after)
                representation=b'';offset='0';rep=None;digest=None
                while True:
                    read={'context':{'project_ref':'project-a'},'evidence_ref':op['evidence_ref'],'offset_bytes':offset,'limit_bytes':4096}
                    if rep:read.update(representation_ref=rep,expected_sha256=digest)
                    page,error=call('evidence_read',read);assert not error;representation+=base64.b64decode(page['data_base64']);rep=page['representation_ref'];digest=page['content_sha256'];offset=page['next_offset_bytes']
                    if offset is None:break
                check('exact_representation_'+str(i),hashlib.sha256(representation).hexdigest()==digest and downstream_count()==after,bytes=len(representation),sha256=digest)
                capsule=json.loads(representation);check('complete_source_closure_'+str(i),capsule['source_closure']=='complete' and len(capsule['records'])==(1 if i==0 else (2 if args.mode in ['no-target','wrong-pid'] else 4)),records=len(capsule['records']))
                for record in capsule['records']:
                    raw=base64.b64decode(record['utf8_base64']);assert hashlib.sha256(raw).hexdigest()==record['sha256'] and len(raw)==record['bytes'];assert all(value.encode() not in raw for value in private_values),'credential in retained record'
                for receipt in capsule['wire_receipts']:
                    raw=base64.b64decode(receipt['body_base64']);assert hashlib.sha256(raw).hexdigest()==receipt['sha256'];assert all(value.encode() not in raw for value in private_values),'credential in provider wire capture'
                (out/('representation-'+str(i)+'.json')).write_bytes(representation)
            check('unverified_native_identity',all(op['result']['native_identity']['verification']=='unverified' and op['result']['native_identity']['process_generation'] is None for op in operations))
            check('module_completeness_not_promoted',operations[1]['result']['coverage']['completeness'] in ['unknown','partial'] and operations[1]['outcomes']['completeness']=='partial')
            before=downstream_count();code,denied,_=rpc('tools/call',{'name':'GetDebugState','arguments':{}},session);check('native_tool_not_exposed',code==403 and downstream_count()==before)
            code,denied,_=rpc('tools/list',{},session,token='synthetic-invalid');check('invalid_authority_no_dispatch',code==401 and downstream_count()==before)
            db=sqlite3.connect('file:'+str(root/'state/state.db')+'?mode=ro',uri=True);counts={kind:db.execute('select count(*) from records where kind=?',(kind,)).fetchone()[0] for kind in ['operation','intent','evidence']};db.close();check('two_domain_operations',counts=={'operation':2,'intent':2,'evidence':2},counts=counts)
            (out/'result.json').write_text(json.dumps({'status':'passed_actual_rea_canonical_route','mode':args.mode,'expected_pid':args.expected_pid,'native_identity':'unverified','cases':cases,'native_reads':downstream_count(),'native_control_calls':0,'durable_counts':counts,'gateway_sha256':hashlib.sha256(gateway.read_bytes()).hexdigest(),'rea_source_tree_sha256':'7ac6f886301f91a77bcd7861afb65f85e7b44ece7456894b67f1990739839557','composition_sha256':hashlib.sha256((ROOT/'integrations/urca/.local/u4-urcaread').read_bytes()).hexdigest()},indent=2)+'\n')
        finally:
            for name,child,log in reversed(children):stop(child);log.close()
            for name,child,_ in children:
                data=(root/(name+'.log')).read_bytes();assert all(value.encode() not in data for value in private_values),'private operational marker';(out/(name+'.log')).write_bytes(data)
            if (root/'native-ledger.jsonl').exists():(out/'native-ledger.jsonl').write_bytes((root/'native-ledger.jsonl').read_bytes())
            if (lab/'checkpoint.json').exists():(out/'rea-checkpoint.json').write_bytes((lab/'checkpoint.json').read_bytes())
            (out/'cleanup.json').write_text(json.dumps({'owned_processes_stopped':all(p.poll() is not None for _,p,_ in children),'process_count':len(children),'rea_exit_code':rea.returncode,'checkpoint_published':(lab/'checkpoint.json').is_file(),'native_debuggee_ownership':'operator','native_stop':'not_attempted','marker_hits':0,'private_state_removed_on_exit':True,'owned_endpoint':ready['endpoint'],'native_endpoint':endpoint},indent=2)+'\n')
    print('actual REA canonical route passed:',args.mode)

if __name__=='__main__':main()
