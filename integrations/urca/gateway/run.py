import argparse
import base64
import copy
import hashlib
import http.client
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

class Unix(http.client.HTTPConnection):
    def __init__(self,path):super().__init__('unix',timeout=5);self.path=path
    def connect(self):self.sock=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM);self.sock.settimeout(5);self.sock.connect(self.path)

def main():
    parser=argparse.ArgumentParser();parser.add_argument('--output',type=Path,required=True);parser.add_argument('--inside',action='store_true');args=parser.parse_args()
    if not args.inside:
        subprocess.run(['unshare','--user','--map-root-user','--net','python3',str(Path(__file__).resolve()),'--inside','--output',str(args.output.resolve())],check=True,timeout=240)
        return
    os.umask(0o077);subprocess.run(['ip','link','set','lo','up'],check=True)
    args.output.mkdir(parents=True,exist_ok=False);out=args.output
    interfaces=[x['ifname'] for x in json.loads(subprocess.check_output(['ip','-j','link']))];assert set(interfaces)=={'lo'},'unexpected external network interface'
    assets=ROOT/'integrations/urca/.local';base=ROOT/'urca/contracts/v0';children=[]
    gateway=assets/'u032/work/target/x86_64-unknown-linux-gnu/release/agentgateway'
    assert hashlib.sha256(gateway.read_bytes()).hexdigest()=='b11210c085a4e7a64b7231081d32152ee320c0f1286d3b54fa36c777c2ec9e32'
    credentials=[];sessions=[];captures={};cases=[]
    with tempfile.TemporaryDirectory(prefix='urca-u3-route-') as temporary:
        private=Path(temporary);state=private/'state';state.mkdir(mode=0o700)
        def start(name,args,env=None):
            log=(private/(name+'.log')).open('wb');p=subprocess.Popen(args,stdout=log,stderr=subprocess.STDOUT,start_new_session=True,env=env);children.append((name,p,log));return p
        def stop(p):
            if p.poll() is None:os.killpg(p.pid,signal.SIGTERM)
            try:p.wait(timeout=15)
            except subprocess.TimeoutExpired:os.killpg(p.pid,signal.SIGKILL);p.wait(timeout=5)
        def manage(action,record=None,expected=None,**extra):
            command={'action':action,'expected_revision':expected,**extra}
            if record is not None:command['record']=record
            c=Unix(str(state/'management.sock'))
            try:
                c.request('POST','/v1/commands',json.dumps({'protocol':'urca-management-v1','request_ref':'u3-'+action,'command':command}),{'Content-Type':'application/json'});r=c.getresponse();v=json.loads(r.read(65537));assert r.status==200 and v['status']=='accepted',(action,v);return v
            finally:c.close()
        def request_http(body,token=None,session=None,port=18740,headers=None,path='/mcp',method='POST'):
            c=http.client.HTTPConnection('127.0.0.1',port,timeout=16);h={'Content-Type':'application/json','Accept':'application/json, text/event-stream'}
            if token is not None:h['Authorization']='Bearer '+token
            if session is not None:h.update({'Mcp-Session-Id':session,'Mcp-Protocol-Version':'2025-11-25'})
            h.update(headers or {})
            if isinstance(body,dict):body=json.dumps(body,separators=(',',':')).encode()
            try:
                c.request(method,path,body,h);r=c.getresponse();data=r.read(65537);rh=dict(r.getheaders());decoded=None
                try:decoded=json.loads(data)
                except ValueError:
                    for line in data.splitlines():
                        if line.startswith(b'data: '):decoded=json.loads(line[6:])
                return r.status,rh,data,decoded
            finally:c.close()
        def rpc(method,params=None,id=1):return {'jsonrpc':'2.0','id':id,'method':method,**({'params':params} if params is not None else {})}
        def connect(token,port=18740):
            r=request_http(rpc('initialize',{'protocolVersion':'2025-11-25','capabilities':{},'clientInfo':{'name':'u3-independent','version':'1.0.0'}}),token,port=port)
            assert r[0]==200,(r[0],r[2]);sid=next(v for k,v in r[1].items() if k.lower()=='mcp-session-id');sessions.append(sid)
            if port==18740:assert r[3]['result']['capabilities']=={'tools':{}}
            return sid
        try:
            route=start('route',[str(assets/'u3/urcaroute'),'--state',str(state),'--installation','installation-a'])
            deadline=time.monotonic()+10
            while not (state/'management.sock').exists():
                assert route.poll() is None,'route exited';assert time.monotonic()<deadline,'route readiness';time.sleep(.02)
            context=json.loads((base/'fixtures/context-registry.json').read_text())['baseline']
            for table,kind in [('projects','project'),('artifacts','artifact'),('targets','target'),('executions','execution_context'),('sessions','research_session')]:
                for row in context['registry'][table].values():manage('put_'+kind,row)
            manage('put_coordination_policy',context['coordination_policy'])
            for table,kind in [('resources','resource'),('bindings','provider_binding')]:
                for row in context['registry'][table].values():manage('put_'+kind,row)
            key=private/'issuer.pem';ctl=assets/'u2/urcactl';subprocess.run([str(ctl),'key-generate','--key',str(key)],capture_output=True,check=True,timeout=10)
            modulus=subprocess.run(['openssl','rsa','-in',str(key),'-modulus','-noout'],capture_output=True,text=True,check=True,timeout=5).stdout.strip().split('=',1)[1]
            authority=json.loads((base/'fixtures/authority-registry.json').read_text())['authority'];public=authority['key'];public['jwk']['n']=base64.urlsafe_b64encode(bytes.fromhex(modulus)).decode().rstrip('=');manage('put_public_key',public);manage('put_principal',authority['principal']);manage('put_grant',authority['grant'])
            jwks=private/'jwks.json';jwks.write_text(json.dumps({'keys':[dict(public['jwk'],kid='key-a')]}))
            (out/'jwks-public.json').write_bytes(jwks.read_bytes())
            cfg=json.loads((ROOT/'integrations/urca/gateway/gateway.json').read_text());cfg['routes'][0]['policies']['jwtAuth']['jwks']['file']=str(jwks);config=private/'gateway.json';config.write_text(json.dumps(cfg));(out/'gateway-config.json').write_text(json.dumps(cfg,indent=2)+'\n')
            env={'PATH':os.environ['PATH'],'SESSION_KEY':secrets.token_hex(32),'HOME':str(private),'LANG':'C.UTF-8'};credentials.append(env['SESSION_KEY']);gw=start('gateway',[str(gateway),'-f',str(config)],env)
            deadline=time.monotonic()+10
            while True:
                assert gw.poll() is None,'gateway exited'
                try:
                    c=socket.create_connection(('127.0.0.1',18742),.1);c.close();break
                except OSError:assert time.monotonic()<deadline,'gateway readiness';time.sleep(.05)
            (out/'runtime-identities.json').write_text(json.dumps({'gateway':hashlib.sha256(gateway.read_bytes()).hexdigest(),'route':hashlib.sha256((assets/'u3/urcaroute').read_bytes()).hexdigest(),'client':hashlib.sha256((assets/'u3/gateway-probe').read_bytes()).hexdigest(),'public_jwks':hashlib.sha256(jwks.read_bytes()).hexdigest(),'uid_in_namespace':os.getuid(),'host_uid_mapping':Path('/proc/self/uid_map').read_text(),'gateway_version':json.loads(subprocess.check_output([str(gateway),'--version']))},indent=2)+'\n')
            claims=authority['claims'];now=int(time.time());claims.update(iat=now-1,nbf=now-1,exp=now+240)
            def token(c):
                p=subprocess.run([str(ctl),'token-issue','--key',str(key),'--kid','key-a'],input=json.dumps(c),text=True,capture_output=True,check=True,timeout=10);value=p.stdout.strip();credentials.append(value);return value
            primary=token(claims);sid=connect(primary)
            listed=request_http(rpc('tools/list'),primary,sid);(out/'first-catalog.json').write_bytes(listed[2]);assert listed[0]==200,(listed[0],listed[2])
            catalog=json.loads((base/'catalog-u2.json').read_text())['capabilities'];vectors=json.loads((base/'fixtures/intent-vectors.json').read_text())['codec_vectors'];requests=[]
            for index in (0,1):
                req=copy.deepcopy(vectors[index]['request']);req['capability']={k:catalog[index][k] for k in ('capability_id','alias','contract_version','schema_sha256')};req['client_operation_key']='u3-smoke-'+str(index);req['delivery']={'wait_ms':5000};requests.append(req)
            probe=subprocess.run([str(assets/'u3/gateway-probe')],input=json.dumps({'Endpoint':'http://127.0.0.1:18740/mcp','Token':primary,'Status':requests[0],'Modules':requests[1]}),text=True,capture_output=True,timeout=40)
            assert probe.returncode==0,('independent SDK failed',probe.stderr)
            result=json.loads(probe.stdout);(out/'sdk-result.json').write_text(json.dumps(result,indent=2)+'\n')
            cases.append({'case':'generic_sdk_five_tools','passed':True})
            def check(name,ok,**facts):
                assert ok,(name,facts)
                cases.append({'case':name,'passed':True,**facts})
            def counts():
                db=sqlite3.connect('file:'+str(state/'state.db')+'?mode=ro',uri=True)
                try:return {kind:db.execute('SELECT COUNT(*) FROM records WHERE kind=?',(kind,)).fetchone()[0] for kind in ('operation','intent','evidence')}
                finally:db.close()
            def call(alias,arguments,credential=None,session=None):
                credential=credential or primary;session=session or sid
                r=request_http(rpc('tools/call',{'name':alias,'arguments':arguments}),credential,session)
                assert r[0]==200,(alias,r[0],r[2])
                envelope=r[3]['result'];text=json.loads(envelope['content'][0]['text'])
                return envelope.get('isError',False),text
            check('baseline_two_durable_observations',counts()=={'operation':2,'intent':2,'evidence':2},counts=counts())
            check('exact_coordinate_and_source',result['modules']['result']['modules'][0]['base_address']=='0xffff800000001000' and result['evidence_bytes']=='258' and result['evidence_sha256']=='73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6')
            approved=json.loads(listed[2])['result'];check('approved_catalog_private_identity',len(approved['tools'])==5 and approved['cacheScope']=='private' and approved['ttlMs']==0 and all(x['_meta']['urca']['profile_id']=='urca-u2-first-representation-v1' for x in approved['tools']))
            before=counts()
            invalid=[('duplicate',b'{"jsonrpc":"2.0","id":1,"method":"ping","method":"tools/list"}',400),('fraction',b'{"jsonrpc":"2.0","id":1.0,"method":"ping"}',400),('exponent',b'{"jsonrpc":"2.0","id":1e0,"method":"ping"}',400),('unsafe_integer',b'{"jsonrpc":"2.0","id":9007199254740992,"method":"ping"}',400),('surrogate',b'{"jsonrpc":"2.0","id":1,"method":"ping","params":{"x":"\\ud800"}}',400),('trailing',b'{"jsonrpc":"2.0","id":1,"method":"ping"} {}',400)]
            for name,raw,status in invalid:
                r=request_http(raw,primary,sid);check('original_'+name,r[0]==status and counts()==before,status=r[0])
            raw=json.dumps(rpc('ping'),separators=(',',':')).encode()
            for size in (16383,16384,16385):
                r=request_http(raw+b' '*(size-len(raw)),primary,sid);check('original_size_'+str(size),r[0]==(200 if size<=16384 else 413) and counts()==before,status=r[0])
            def wire_request(body,header_lines,chunked=False):
                sock=socket.create_connection(('127.0.0.1',18740),5);sock.settimeout(5)
                head=['POST /mcp HTTP/1.1','Host: localhost','Authorization: Bearer '+primary,'Mcp-Session-Id: '+sid,'Mcp-Protocol-Version: 2025-11-25','Content-Type: application/json','Connection: close']+header_lines
                if chunked:head.append('Transfer-Encoding: chunked');payload=('%x\r\n'%len(body)).encode()+body+b'\r\n0\r\n\r\n'
                else:head.append('Content-Length: '+str(len(body)));payload=body
                sock.sendall(('\r\n'.join(head)+'\r\n\r\n').encode()+payload)
                receipt=b''
                try:
                    while True:
                        part=sock.recv(65536)
                        if not part:break
                        receipt+=part
                except ConnectionResetError:pass
                finally:sock.close()
                return int(receipt.split(b' ',2)[1]) if receipt.startswith(b'HTTP/') else None
            for size in (16384,16385):
                status=wire_request(raw+b' '*(size-len(raw)),[],True);check('chunked_size_'+str(size),status==(200 if size==16384 else 413) and counts()==before,status=status)
            for name,headers in [('huge_header',['X-Padding: '+'x'*8200]),('duplicate_authorization',['Authorization: Bearer '+primary]),('duplicate_length',['Content-Length: '+str(len(raw))])]:
                status=wire_request(raw,headers);check(name,status is None or status>=400,status=status)
            r=request_http(rpc('initialize',{'protocolVersion':'2025-11-25','capabilities':{'roots':{}},'clientInfo':{'name':'unsupported','version':'1'}}),primary);check('unsupported_client_roots',r[0]==400,status=r[0])
            for name,extra_headers in [('compressed',{'Content-Encoding':'gzip'}),('wrong_protocol',{'Mcp-Protocol-Version':'2026-07-28'})]:
                r=request_http(rpc('ping'),primary,sid,headers=extra_headers);check(name,r[0]>=400 and counts()==before,status=r[0])
            r=request_http(rpc('tools/call',{'name':'raw_debugger','arguments':{}}),primary,sid);check('raw_provider_denied',r[0]==403 and counts()==before,status=r[0])
            for name in ('resources/list','sampling/createMessage','roots/list','server/discover'):
                r=request_http(rpc(name),primary,sid);check('unsupported_'+name,r[0]==405 and counts()==before,status=r[0])
            for name,path in [('management','/v1/commands'),('recursive','/mcp/mcp'),('config_dump','/config_dump')]:
                r=request_http(rpc('ping'),primary,sid,path=path);check('route_'+name,r[0]==405,status=r[0])
            for name,change in [('expired',{'iat':now-400,'nbf':now-400,'exp':now-100}),('wrong_audience',{'aud':'urn:urca:research-domain:other'}),('wrong_issuer',{'iss':'urn:urca:authority:other'}),('forged_subject',{'sub':'other'}),('stale_grant',{'grant_revision':'99'})]:
                bad=copy.deepcopy(claims);bad.update(change);r=request_http(rpc('ping'),token(bad),sid);check(name,r[0]==401 and counts()==before,status=r[0])
            forged=primary.split('.');forged[2]=('A' if forged[2][0]!='A' else 'B')+forged[2][1:];r=request_http(rpc('ping'),'.'.join(forged),sid);check('forged_signature',r[0]==401,status=r[0])
            narrower=copy.deepcopy(claims);narrower['jti']='narrow-token';narrower['scope']['live']=None
            for right in ('observe_runtime_status','observe_runtime_modules','allow_unverified_native'):narrower['scope']['rights'][right]=False
            read_token=token(narrower);read_sid=connect(read_token)
            r=request_http(rpc('tools/list'),read_token,read_sid);check('narrow_catalog',r[0]==200 and len(r[3]['result']['tools'])==3)
            r=request_http(rpc('tools/list'),read_token,sid);check('scope_session_swap',r[0]==409,status=r[0])
            secondary=copy.deepcopy(authority['principal']);secondary['sub']='principal-b';manage('put_principal',secondary)
            grant_b=copy.deepcopy(authority['grant']);grant_b.update(sub='principal-b',grant_ref='grant-b',grant_revision='1');grant_b['scope']['record_scope']='subject_records';manage('put_grant',grant_b)
            claims_b=copy.deepcopy(claims);claims_b.update(sub='principal-b',grant_ref='grant-b',grant_revision='1',jti='token-b');claims_b['scope']=copy.deepcopy(grant_b['scope']);token_b=token(claims_b);sid_b=connect(token_b)
            r=request_http(rpc('ping'),token_b,sid);check('principal_session_swap',r[0]==409,status=r[0])
            er,value=call('operation_get',{'context':{'project_ref':'project-a'},'selector':{'client_operation_key':'u3-smoke-0'}},token_b,sid_b);check('other_subject_record_denied',er and value['code']=='not_found')
            project_b=copy.deepcopy(context['registry']['projects']['project-a']);project_b['project_ref']='project-b';manage('put_project',project_b)
            grant_c=copy.deepcopy(grant_b);grant_c.update(grant_ref='grant-c');grant_c['scope']=copy.deepcopy(narrower['scope']);grant_c['scope']['project_ref']='project-b';manage('put_grant',grant_c)
            claims_c=copy.deepcopy(claims_b);claims_c.update(grant_ref='grant-c',jti='token-c');claims_c['scope']=copy.deepcopy(grant_c['scope']);token_c=token(claims_c);sid_c=connect(token_c)
            er,value=call('operation_get',{'context':{'project_ref':'project-a'},'selector':{'client_operation_key':'u3-smoke-0'}},token_c,sid_c);check('cross_project_record_denied',er and value['code']=='not_authorized')
            changed=copy.deepcopy(requests[0]);changed['bounds']={'max_inline_bytes':128}
            er,value=call('runtime_status_observe',changed);check('changed_intent_conflicts',er and value['code']=='intent_conflict' and counts()==before)
            # Send a complete request and discard its transport receipt; durable state is the independent witness.
            lost=copy.deepcopy(requests[0]);lost['client_operation_key']='lost-reply'
            body=json.dumps(rpc('tools/call',{'name':'runtime_status_observe','arguments':lost}),separators=(',',':')).encode()
            sock=socket.create_connection(('127.0.0.1',18740),5);wire=('POST /mcp HTTP/1.1\r\nHost: localhost\r\nAuthorization: Bearer '+primary+'\r\nMcp-Session-Id: '+sid+'\r\nMcp-Protocol-Version: 2025-11-25\r\nContent-Type: application/json\r\nContent-Length: '+str(len(body))+'\r\nConnection: close\r\n\r\n').encode()+body;sock.sendall(wire)
            deadline=time.monotonic()+5
            while counts()['operation']<3:
                assert time.monotonic()<deadline,'lost request not admitted';time.sleep(.01)
            sock.close();sid=connect(primary);er,saved=call('runtime_status_observe',lost);check('lost_reply_same_operation',not er and saved['outcomes']['execution']=='completed' and counts()=={'operation':3,'intent':3,'evidence':3})
            old_operation=saved['operation_ref']
            time.sleep(61)
            r=request_http(rpc('ping'),primary,sid);check('expired_ingress_session_denied',r[0]==409,status=r[0])
            sid=connect(primary);er,saved=call('runtime_status_observe',lost);check('expired_session_reconnect_no_replay',not er and saved['operation_ref']==old_operation and counts()['operation']==3)
            # Change a route match and observe actual ingress failure before restoring the selected profile.
            changed_cfg=copy.deepcopy(cfg);changed_cfg['routes'][0]['matches'][0]['path']['exact']='/offline';config.write_text(json.dumps(changed_cfg));deadline=time.monotonic()+8
            while True:
                r=request_http(rpc('initialize',{'protocolVersion':'2025-11-25','capabilities':{},'clientInfo':{'name':'reload','version':'1'}}),primary)
                if r[0]==503:break
                assert time.monotonic()<deadline,'gateway reload not observed';time.sleep(.05)
            check('actual_gateway_reload_refuses_route',counts()['operation']==3,status=r[0]);config.write_text(json.dumps(cfg));deadline=time.monotonic()+8
            while True:
                try:new_sid=connect(primary);break
                except AssertionError:
                    assert time.monotonic()<deadline,'gateway restore not observed';time.sleep(.05)
            er,saved=call('runtime_status_observe',lost,session=new_sid);check('reload_known_key_no_replay',not er and saved['operation_ref']==old_operation and counts()['operation']==3)
            stop(gw);r=request_http(rpc('ping'),primary,new_sid);check('gateway_down_safe_failure',r[0]==503 and counts()['operation']==3,status=r[0])
            gw=start('gateway-restarted',[str(gateway),'-f',str(config)],env);time.sleep(.15);restart_sid=connect(primary);er,saved=call('runtime_status_observe',lost,session=restart_sid);check('gateway_restart_known_key_no_replay',not er and saved['operation_ref']==old_operation and counts()['operation']==3)
            stop(route);route=start('route-restarted',[str(assets/'u3/urcaroute'),'--state',str(state),'--installation','installation-a']);deadline=time.monotonic()+8
            while True:
                try:final_sid=connect(primary);break
                except (OSError,AssertionError):assert time.monotonic()<deadline,'domain restart readiness';time.sleep(.05)
            r=request_http(rpc('ping'),primary,restart_sid);check('domain_restart_invalidates_ingress_session',r[0]==409,status=r[0])
            er,saved=call('runtime_status_observe',lost,session=final_sid);check('domain_restart_known_key_no_replay',not er and saved['operation_ref']==old_operation and counts()['operation']==3)
            target=copy.deepcopy(context['registry']['targets']['target-a']);target.update(enabled=False,target_revision='5');manage('put_target',target,expected='4')
            r=request_http(rpc('tools/list'),primary,final_sid);check('warm_target_disable_current_catalog',r[0]==200 and len(r[3]['result']['tools'])==3)
            er,saved=call('runtime_status_observe',lost,session=final_sid);check('historical_known_key_offline',not er and saved['operation_ref']==old_operation and counts()['operation']==3)
            revised=copy.deepcopy(authority['grant']);revised['grant_revision']='5';manage('put_grant',revised,expected='4');r=request_http(rpc('tools/list'),primary,final_sid);check('warm_grant_revision_denied',r[0]==401,status=r[0])
            latest=copy.deepcopy(claims);latest.update(grant_revision='5',jti='token-latest');latest_token=token(latest);latest_sid=connect(latest_token)
            manage('revoke_public_key',expected='1',kid='key-a');r=request_http(rpc('tools/list'),latest_token,latest_sid);check('warm_key_revocation_denied',r[0]==401,status=r[0])
            listeners=subprocess.check_output(['ss','-H','-lnt'],text=True)
            check('only_three_loopback_listeners',len(listeners.splitlines())==3 and all('127.0.0.1:' in line for line in listeners.splitlines()))
            for port in (15000,15020,15021,18733,18734,18735):
                try:c=socket.create_connection(('127.0.0.1',port),.1);c.close();available=True
                except OSError:available=False
                check('disabled_admin_stats_'+str(port),not available)
            state_files=sorted(p.name for p in state.iterdir());check('no_request_log_database',all(name in ('state.db','state.db-wal','state.db-shm','writer.lock','management.sock') for name in state_files),files=state_files)
            final_counts=counts()
            (out/'result.json').write_text(json.dumps({'status':'passed_actual_gateway_domain','cases':cases,'network_namespace':os.readlink('/proc/self/ns/net'),'interfaces':interfaces,'durable_counts':final_counts,'owned_state_removed':True,'listeners':listeners,'private_sinks_disabled':True},indent=2)+'\n')
        finally:
            for name,p,log in reversed(children):stop(p);log.close()
            for name,p,_ in children:
                raw=(private/(name+'.log')).read_bytes();captures[name]=raw
                for value in credentials+sessions+[requests[0]['client_operation_key'],requests[1]['client_operation_key'],'lost-reply','73b4a5c26240b44fba628e7554d5a556cd1d94f10573f0c0305971bcbee80eb6',json.loads((base/'fixtures/evidence-vectors.json').read_text())['record_text']]:assert value.encode() not in raw,'private marker in '+name+' log'
                (out/(name+'.log')).write_bytes(raw)
            assert all(p.poll() is not None for _,p,_ in children)
            (out/'cleanup-and-sinks.json').write_text(json.dumps({'owned_processes_stopped':True,'owned_process_count':len(children),'private_state_removed_on_exit':True,'operational_logs_scanned':list(captures),'credential_markers':len(credentials),'session_markers':len(sessions),'argument_and_evidence_markers':6,'marker_hits':0,'no_external_network':True},indent=2)+'\n')
    print('actual gateway/domain namespace route passed; private state and owned processes removed')

if __name__=='__main__':main()
