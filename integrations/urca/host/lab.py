"""Owned U5 web acceptance deployment; preserves normal application and native target."""
import argparse
import base64
import copy
import http.client
import importlib.util
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import subprocess
import time
import urllib.parse

ROOT=Path(__file__).resolve().parents[3]
spec=importlib.util.spec_from_file_location('rea_probe',ROOT/'integrations/urca/rea/probe_rea.py');helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(helper)

def read_env(path):
    result={}
    for line in path.read_text().splitlines():
        if line and not line.startswith('#') and '=' in line:
            key,value=line.split('=',1);result[key]=value.strip('"\'')
    return result

def main():
    parser=argparse.ArgumentParser();parser.add_argument('--root',type=Path,required=True);parser.add_argument('--route-only',action='store_true');parser.add_argument('--expected-pid',required=True);args=parser.parse_args();root=args.root.resolve();root.mkdir(mode=0o700,parents=True,exist_ok=False);children=[]
    def start(name,command,env=None,pipe=False):
        log=(root/(name+'.log')).open('ab');child=subprocess.Popen(command,cwd=ROOT,stdout=subprocess.PIPE if pipe else log,stderr=log,start_new_session=True,env=env);children.append((name,child,log));return child
    def private(path,value):path.write_text(json.dumps(value,indent=2));path.chmod(0o600)
    try:
        native_token=Path.home()/'.config/x64dbg-mcp/token';lab=root/'rea';subprocess.run(['python3',str(ROOT/'integrations/x64dbg/prepare_lab.py'),'--root',str(lab),'--tenant','u5lab','--user','1','--flow','95001','--expected-pid',args.expected_pid,'--credential-file',str(native_token),'--port','19094','--allow-direct-qemu-lab'],capture_output=True,check=True,timeout=30)
        cfg=json.loads((lab/'lab.json').read_text());cfg['port']=0;private(lab/'lab.json',cfg);rea=start('rea',['node',str(ROOT/'integrations/x64dbg/.local/rea-lab/scripts/rea-x64dbg-lab.mjs'),'--config',str(lab/'lab.json')],pipe=True);ready=helper.ready(rea);owner=json.loads((lab/'owner.json').read_text());headers={'X-Pentagi-Tenant':'u5lab','X-Pentagi-User':'1','X-Pentagi-Flow':'95001','X-Pentagi-Workspace':owner['workspace']['workspace_id'],'X-Pentagi-Instance':owner['workspace']['instance_id'],'X-Pentagi-Generation':'1'}
        base=ROOT/'urca/contracts/v0';registry=json.loads((base/'fixtures/context-registry.json').read_text())['baseline'];authority=json.loads((base/'fixtures/authority-registry.json').read_text())['authority'];subject='pentagi:u5lab:user:1';authority['claims']['sub']=subject;authority['principal']['sub']=subject;authority['grant']['sub']=subject;context=authority['claims']['scope']['live']['context'];private(root/'provider.json',{'endpoint':ready['endpoint'],'credential_file':owner['credential_file'],'headers':headers,'context':context,'native_endpoint':'http://127.0.0.1:9094/','expected_pid':args.expected_pid,'address_space_ref':'space-a'})
        domain=start('domain',[str(ROOT/'integrations/urca/.local/u4-urcaread'),'--state',str(root/'domain'),'--installation','installation-a','--rea-config',str(root/'provider.json')]);deadline=time.monotonic()+15
        while not (root/'domain/management.sock').exists():assert domain.poll() is None and time.monotonic()<deadline,'domain readiness';time.sleep(.05)
        class Unix(http.client.HTTPConnection):
            def connect(self):self.sock=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM);self.sock.settimeout(5);self.sock.connect(str(root/'domain/management.sock'))
        def manage(action,record):
            c=Unix('unix',timeout=5);c.request('POST','/v1/commands',json.dumps({'protocol':'urca-management-v1','request_ref':'u5-owned-provision','command':{'action':action,'expected_revision':None,'record':record}}),{'Content-Type':'application/json'});r=c.getresponse();v=json.loads(r.read());c.close();assert v['status']=='accepted',(action,v)
        for table,kind in [('projects','project'),('artifacts','artifact'),('targets','target'),('executions','execution_context'),('sessions','research_session')]:
            for row in registry['registry'][table].values():manage('put_'+kind,row)
        manage('put_coordination_policy',registry['coordination_policy'])
        for row in registry['registry']['resources'].values():manage('put_resource',row)
        binding=registry['registry']['bindings']['binding-a'];binding.update(realization_ref='rea-lab-v1',qualification_ref='qualification-rea-lab-v1');manage('put_provider_binding',binding)
        issuer=root/'issuer.pem';subprocess.run([str(ROOT/'integrations/urca/.local/u2/urcactl'),'key-generate','--key',str(issuer)],capture_output=True,check=True,timeout=10);modulus=subprocess.check_output(['openssl','rsa','-in',str(issuer),'-modulus','-noout'],text=True,stderr=subprocess.DEVNULL,timeout=5).strip().split('=',1)[1];authority['key']['jwk']['n']=base64.urlsafe_b64encode(bytes.fromhex(modulus)).decode().rstrip('=');manage('put_public_key',authority['key']);manage('put_principal',authority['principal']);manage('put_grant',authority['grant']);private(root/'authority.json',authority)
        private(root/'jwks.json',{'keys':[authority['key']['jwk']]});gateway_config=json.loads((ROOT/'integrations/urca/gateway/gateway.json').read_text());gateway_config['routes'][0]['policies']['jwtAuth']['jwks']['file']=str(root/'jwks.json');private(root/'gateway.json',gateway_config);gateway=start('gateway',[str(ROOT/'integrations/urca/.local/u032/work/target/x86_64-unknown-linux-gnu/release/agentgateway'),'-f',str(root/'gateway.json')],env={**os.environ,'SESSION_KEY':secrets.token_hex(32)});deadline=time.monotonic()+15
        while True:
            try:s=socket.create_connection(('127.0.0.1',18740),.2);s.close();break
            except OSError:assert gateway.poll() is None and time.monotonic()<deadline,'gateway readiness';time.sleep(.05)
        model=json.loads((ROOT/'integrations/x64dbg/.local/a13/model.json').read_text());model['owner']={'tenant_id':'u5lab','user_id':1,'flow_id':95001,'provider':'custom'};private(root/'model.json',model)
        (root/'hoststate').mkdir(mode=0o700);(root/'appdata').mkdir();private(root/'host.json',{'version':1,'role':'assistant','owner':{'tenant':'u5lab','user':1,'flow':95001},'state_directory':str(root/'hoststate'),'model_binding_file':str(root/'model.json'),'allow_model_results':True,'gateway':'http://127.0.0.1:18740/mcp','issuer_key_file':str(issuer),'kid':'key-a','claims':authority['claims'],'expected_returned_model':'qwen-reasoning'})
        env=read_env(ROOT/'integrations/x64dbg/.local/a13/app-final.env');database_info=json.loads(subprocess.check_output(['docker','inspect','pgvector'],timeout=10))[0];database_env=dict(item.split('=',1) for item in database_info['Config']['Env'] if '=' in item);env['DATABASE_URL']='postgres://'+urllib.parse.quote(database_env.get('POSTGRES_USER','pentagiuser'),safe='')+':'+urllib.parse.quote(database_env['POSTGRES_PASSWORD'],safe='')+'@127.0.0.1:5432/'+database_env.get('POSTGRES_DB','pentagidb')+'?sslmode=disable';env.update(TENANT_ID='u5lab',DATA_DIR=str(root/'appdata'),STATIC_DIR=str(ROOT/'integrations/urca/.local/u5/fe'),URCA_ASSISTANT_CONFIG=str(root/'host.json'),MCP_ENABLED='false',MCP_CONFIG_PATH='',MCP_LOCAL_MODEL_CONFIG_PATH='',DOCKER_HOST='unix:///var/run/docker.sock',DOCKER_SOCKET='/var/run/docker.sock',DOCKER_WORK_DIR=str(root/'work'),DOCKER_PORTS_BASE='34000',SERVER_SSL_KEY=str(root/'server.key'),SERVER_SSL_CRT=str(root/'server.crt'),PUBLIC_URL='https://127.0.0.1:18443',COOKIE_SIGNING_SALT=secrets.token_hex(32));private(root/'app-env.json',env)
        subprocess.run(['openssl','req','-x509','-newkey','rsa:2048','-nodes','-keyout',str(root/'server.key'),'-out',str(root/'server.crt'),'-days','2','-subj','/CN=127.0.0.1','-addext','subjectAltName=IP:127.0.0.1'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,check=True,timeout=10);(root/'server.key').chmod(0o600)
        app=None if args.route_only else start('app',[str(ROOT/'integrations/urca/.local/u5/pentagi')],env={**os.environ,**env});private(root/'processes.json',{name:p.pid for name,p,_ in children});print(json.dumps({'ready':True,'pid':os.getpid(),'app_pid':None if app is None else app.pid,'tenant':'u5lab','web':'https://127.0.0.1:18443'}),flush=True)
        def shutdown(*_):raise KeyboardInterrupt
        signal.signal(signal.SIGTERM,shutdown)
        while True:
            for name,child,_ in children:assert child.poll() is None,name+' exited'
            time.sleep(1)
    except KeyboardInterrupt:pass
    finally:
        for name,child,log in reversed(children):
            if child.poll() is None:os.killpg(child.pid,signal.SIGTERM)
            try:child.wait(timeout=15)
            except subprocess.TimeoutExpired:os.killpg(child.pid,signal.SIGKILL);child.wait(timeout=5)
            log.close()
        private(root/'cleanup.json',{'processes_stopped':all(c.poll() is not None for _,c,_ in children),'native_stop_attempted':False,'normal_application_untouched':True})
if __name__=='__main__':main()
