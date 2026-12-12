import argparse
import hashlib
import json
import os
from pathlib import Path
import secrets
import selectors
import signal
import subprocess
import tempfile
import time

ROOT=Path(__file__).resolve().parents[3]

def ready(process):
    selector=selectors.DefaultSelector();selector.register(process.stdout,selectors.EVENT_READ);deadline=time.monotonic()+20;pending=b''
    try:
        while time.monotonic()<deadline:
            assert process.poll() is None,'owned server exited before readiness'
            for key,_ in selector.select(.1):
                pending+=os.read(key.fd,4096)
                if b'\n' in pending:return json.loads(pending.split(b'\n')[0])
        raise AssertionError('owned server readiness timeout')
    finally:selector.close()

def main():
    parser=argparse.ArgumentParser();parser.add_argument('--output',type=Path,required=True);args=parser.parse_args();args.output.mkdir(parents=True,exist_ok=False);children=[]
    with tempfile.TemporaryDirectory(prefix='urca-u4-rea-') as temporary:
        root=Path(temporary);os.chmod(root,0o700);token=root/'native.token';token.write_text(secrets.token_urlsafe(48));os.chmod(token,0o600)
        def start(name,command):
            log=(root/(name+'.log')).open('wb');p=subprocess.Popen(command,stdout=subprocess.PIPE,stderr=log,start_new_session=True);children.append((name,p,log));return p
        try:
            native=start('native',['python3',str(ROOT/'integrations/urca/rea/native_fixture.py'),'--token-file',str(token),'--ledger',str(root/'native-ledger.jsonl')]);native_ready=ready(native)
            lab=root/'lab';subprocess.run(['python3',str(ROOT/'integrations/x64dbg/prepare_lab.py'),'--root',str(lab),'--user','7','--flow','41','--expected-pid','4242','--credential-file',str(token),'--port','19094','--allow-direct-qemu-lab'],capture_output=True,text=True,check=True,timeout=30)
            config=json.loads((lab/'lab.json').read_text());config['port']=0;config['endpoint']='http://127.0.0.1:'+str(native_ready['port'])+'/';(lab/'lab.json').write_text(json.dumps(config))
            rea=start('rea',['node',str(ROOT/'integrations/x64dbg/.local/rea-lab/scripts/rea-x64dbg-lab.mjs'),'--config',str(lab/'lab.json')]);rea_ready=ready(rea)
            owner=json.loads((lab/'owner.json').read_text());headers={'X-Pentagi-Tenant':owner['owner']['tenant_id'],'X-Pentagi-User':owner['owner']['user_id'],'X-Pentagi-Flow':owner['owner']['flow_id'],'X-Pentagi-Workspace':owner['workspace']['workspace_id'],'X-Pentagi-Instance':owner['workspace']['instance_id'],'X-Pentagi-Generation':owner['workspace']['generation']}
            p=subprocess.run([str(ROOT/'integrations/urca/.local/u4-rea-profile')],input=json.dumps({'Endpoint':rea_ready['endpoint'],'Token':Path(owner['credential_file']).read_text().strip(),'Headers':headers}),capture_output=True,text=True,timeout=25);assert p.returncode==0,p.stderr
            (args.output/'catalog.json').write_text(p.stdout)
            profile=json.loads(p.stdout);assert len(profile['list']['tools'])==3
            # Run the independent domain composition with fixed provider context; no host/model code participates.
            base=ROOT/'urca/contracts/v0';registry=json.loads((base/'fixtures/context-registry.json').read_text())['baseline'];authority=json.loads((base/'fixtures/authority-registry.json').read_text())['authority']
            context=authority['claims']['scope']['live']['context']
            rea_config={'endpoint':rea_ready['endpoint'],'credential_file':owner['credential_file'],'headers':headers,'context':context,'native_endpoint':config['endpoint'],'expected_pid':'4242','address_space_ref':'space-a'};selected=root/'rea-provider.json';selected.write_text(json.dumps(rea_config));os.chmod(selected,0o600)
            composed=start('domain',[str(ROOT/'integrations/urca/.local/u4-urcaread'),'--state',str(root/'domain-state'),'--installation','installation-a','--rea-config',str(selected)])
            deadline=time.monotonic()+10
            while not (root/'domain-state/management.sock').exists():
                assert composed.poll() is None,'domain composition exited';assert time.monotonic()<deadline,'domain readiness';time.sleep(.02)
            import socket,http.client,base64
            class Unix(http.client.HTTPConnection):
                def connect(self):self.sock=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM);self.sock.settimeout(5);self.sock.connect(str(root/'domain-state/management.sock'))
            def manage(action,record):
                connection=Unix('unix',timeout=5);connection.request('POST','/v1/commands',json.dumps({'protocol':'urca-management-v1','request_ref':'u4-provision','command':{'action':action,'expected_revision':None,'record':record}}),{'Content-Type':'application/json'});response=connection.getresponse();value=json.loads(response.read());connection.close();assert value['status']=='accepted',(action,value)
            for table,kind in [('projects','project'),('artifacts','artifact'),('targets','target'),('executions','execution_context'),('sessions','research_session')]:
                for row in registry['registry'][table].values():manage('put_'+kind,row)
            manage('put_coordination_policy',registry['coordination_policy'])
            for row in registry['registry']['resources'].values():manage('put_resource',row)
            binding=registry['registry']['bindings']['binding-a'];binding.update(realization_ref='rea-lab-v1',qualification_ref='qualification-rea-lab-v1');manage('put_provider_binding',binding)
            issuer=root/'issuer.pem';ctl=ROOT/'integrations/urca/.local/u2/urcactl';subprocess.run([str(ctl),'key-generate','--key',str(issuer)],capture_output=True,check=True,timeout=10)
            modulus=subprocess.check_output(['openssl','rsa','-in',str(issuer),'-modulus','-noout'],text=True,timeout=5).strip().split('=',1)[1];authority['key']['jwk']['n']=base64.urlsafe_b64encode(bytes.fromhex(modulus)).decode().rstrip('=');manage('put_public_key',authority['key']);manage('put_principal',authority['principal']);manage('put_grant',authority['grant'])
            now=int(time.time());claims=authority['claims'];claims.update(iat=now-1,nbf=now-1,exp=now+240);signed=subprocess.run([str(ctl),'token-issue','--key',str(issuer),'--kid','key-a'],input=json.dumps(claims),text=True,capture_output=True,check=True,timeout=10).stdout.strip()
            def rpc(method,params,session=None):
                h={'Authorization':'Bearer '+signed,'Content-Type':'application/json','Accept':'application/json, text/event-stream'}
                if session:h.update({'Mcp-Session-Id':session,'Mcp-Protocol-Version':'2025-11-25'})
                c=http.client.HTTPConnection('127.0.0.1',18741,timeout=10);c.request('POST','/mcp',json.dumps({'jsonrpc':'2.0','id':1,'method':method,'params':params}),h);r=c.getresponse();b=r.read();rh=dict(r.getheaders());c.close();assert r.status==200,(r.status,b);return json.loads(b),rh
            initial,response_headers=rpc('initialize',{'protocolVersion':'2025-11-25','capabilities':{},'clientInfo':{'name':'u4-probe','version':'1'}});session=next(v for k,v in response_headers.items() if k.lower()=='mcp-session-id')
            catalog=json.loads((base/'catalog-u2.json').read_text())['capabilities'];vectors=json.loads((base/'fixtures/intent-vectors.json').read_text())['codec_vectors'];results=[]
            for i in (0,1):
                request=vectors[i]['request'];request['capability']={k:catalog[i][k] for k in ['capability_id','alias','contract_version','schema_sha256']};request['client_operation_key']='rea-real-'+str(i);request['delivery']={'wait_ms':5000}
                response,_=rpc('tools/call',{'name':catalog[i]['alias'],'arguments':request},session);(args.output/('operation-'+str(i)+'.json')).write_text(json.dumps(response,indent=2)+'\n');results.append(response)
            print('actual REA/domain operations retained')
        finally:
            for name,p,log in reversed(children):
                if p.poll() is None:os.killpg(p.pid,signal.SIGTERM)
                try:p.wait(timeout=30)
                except subprocess.TimeoutExpired:os.killpg(p.pid,signal.SIGKILL);p.wait(timeout=5)
                log.close();(args.output/(name+'.log')).write_bytes((root/(name+'.log')).read_bytes())
            if (root/'native-ledger.jsonl').exists():(args.output/'native-ledger.jsonl').write_bytes((root/'native-ledger.jsonl').read_bytes())
            if (root/'lab/checkpoint.json').exists():(args.output/'checkpoint.json').write_bytes((root/'lab/checkpoint.json').read_bytes())

if __name__=='__main__':main()
