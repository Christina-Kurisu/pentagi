import argparse
import base64
import hashlib
import http.client
import json
import os
from pathlib import Path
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
    parser=argparse.ArgumentParser();parser.add_argument('--output',type=Path,required=True);args=parser.parse_args();args.output.mkdir(parents=True,exist_ok=False)
    binary=ROOT/'integrations/urca/.local/u2'
    with tempfile.TemporaryDirectory(prefix='urca-u2-smoke-') as temporary:
        private=Path(temporary);state=private/'state';state.mkdir(mode=0o700)
        reserve=socket.socket();reserve.bind(('127.0.0.1',0));port=reserve.getsockname()[1];reserve.close()
        daemon=subprocess.Popen([str(binary/'urcad'),'--state',str(state),'--installation','installation-a','--listen','127.0.0.1:'+str(port)],stdout=subprocess.PIPE,stderr=subprocess.PIPE,start_new_session=True)
        try:
            deadline=time.monotonic()+10
            while not (state/'management.sock').exists():
                assert daemon.poll() is None,'daemon startup failed'
                assert time.monotonic()<deadline,'management readiness timed out'
                time.sleep(0.02)
            def manage(action,record):
                request={'protocol':'urca-management-v1','request_ref':'smoke-'+action,'command':{'action':action,'expected_revision':None,'record':record}}
                connection=Unix(str(state/'management.sock'))
                try:
                    connection.request('POST','/v1/commands',json.dumps(request),{'Content-Type':'application/json'});response=connection.getresponse();value=json.loads(response.read(65537));assert response.status==200 and value['status']=='accepted',(action,value)
                finally:connection.close()
            base=ROOT/'urca/contracts/v0'
            context=json.loads((base/'fixtures/context-registry.json').read_text())['baseline']
            for table,kind in [('projects','project'),('artifacts','artifact'),('targets','target'),('executions','execution_context'),('sessions','research_session')]:
                for row in context['registry'][table].values():manage('put_'+kind,row)
            manage('put_coordination_policy',context['coordination_policy'])
            for table,kind in [('resources','resource'),('bindings','provider_binding')]:
                for row in context['registry'][table].values():manage('put_'+kind,row)
            key=private/'operator.pem';subprocess.run([str(binary/'urcactl'),'key-generate','--key',str(key)],check=True,capture_output=True,timeout=10)
            modulus=subprocess.run(['openssl','rsa','-in',str(key),'-modulus','-noout'],check=True,capture_output=True,text=True,timeout=5).stdout.strip().split('=',1)[1]
            auth=json.loads((base/'fixtures/authority-registry.json').read_text())['authority'];public=auth['key'];public['jwk']['n']=base64.urlsafe_b64encode(bytes.fromhex(modulus)).decode().rstrip('=');manage('put_public_key',public);manage('put_principal',auth['principal']);manage('put_grant',auth['grant'])
            claims=auth['claims'];now=int(time.time());claims.update(iat=now-1,nbf=now-1,exp=now+240)
            token=subprocess.run([str(binary/'urcactl'),'token-issue','--key',str(key),'--kid','key-a'],input=json.dumps(claims),text=True,check=True,capture_output=True,timeout=10).stdout.strip()
            catalog=json.loads((base/'catalog-u2.json').read_text())['capabilities'];vectors=json.loads((base/'fixtures/intent-vectors.json').read_text())['codec_vectors'];requests=[]
            for index in (0,1):
                request=vectors[index]['request'];request['capability']={k:catalog[index][k] for k in ('capability_id','alias','contract_version','schema_sha256')};request['client_operation_key']='smoke-'+str(index);request['delivery']={'wait_ms':5000};requests.append(request)
            probe=subprocess.run([str(binary/'generic-probe')],input=json.dumps({'Endpoint':'http://127.0.0.1:'+str(port)+'/mcp','Token':token,'Status':requests[0],'Modules':requests[1]}),text=True,capture_output=True,timeout=30,check=True)
            assert token not in probe.stdout and token not in probe.stderr and 'PRIVATE KEY' not in probe.stdout
            result=json.loads(probe.stdout);assert result['protocol']=='2025-11-25' and result['evidence_bytes']=='258'
            connection=sqlite3.connect('file:'+str(state/'state.db')+'?mode=ro',uri=True)
            try:
                counts={kind:connection.execute('SELECT COUNT(*) FROM records WHERE kind=?',(kind,)).fetchone()[0] for kind in ('operation','intent','evidence')}
                assert counts=={'operation':2,'intent':2,'evidence':2},counts
                sqlite_version=connection.execute('SELECT sqlite_version()').fetchone()[0]
            finally:connection.close()
            result.update(status='passed_real_daemon_generic_mcp',durable_counts=counts,sqlite_reader_version=sqlite_version,owned_private_state_removed=True)
            (args.output/'result.json').write_text(json.dumps(result,indent=2)+'\n')
        finally:
            if daemon.poll() is None:os.killpg(daemon.pid,signal.SIGTERM)
            try:stdout,stderr=daemon.communicate(timeout=8)
            except subprocess.TimeoutExpired:os.killpg(daemon.pid,signal.SIGKILL);stdout,stderr=daemon.communicate(timeout=5)
            assert b'PRIVATE KEY' not in stdout+stderr
            (args.output/'daemon.log').write_bytes(stdout+stderr)
    print('real daemon, private management, issuer client, generic MCP and durable counts passed; owned state removed')


if __name__=='__main__':main()
