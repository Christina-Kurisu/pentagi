"""Authenticated owner/model/context/restart/cancel checks against the owned U5 web host."""
import argparse
import http.cookiejar
import json
import os
from pathlib import Path
import signal
import socket
import ssl
import sqlite3
import subprocess
import time
import urllib.request
import urllib.error

ROOT=Path(__file__).resolve().parents[3]
def main():
    parser=argparse.ArgumentParser();parser.add_argument('--root',type=Path,required=True);parser.add_argument('--browser',type=Path,required=True);parser.add_argument('--output',type=Path,required=True);args=parser.parse_args();root=args.root.resolve();out=args.output;out.mkdir(parents=True,exist_ok=True);login=json.loads((root/'login.json').read_text());env=json.loads((root/'app-env.json').read_text());cases=[]
    opener=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()),urllib.request.HTTPSHandler(context=ssl._create_unverified_context()))
    def request(method,url,body=None):
        raw=None if body is None else json.dumps(body).encode();req=urllib.request.Request('https://127.0.0.1:18443'+url,data=raw,method=method,headers={'Content-Type':'application/json'})
        try:
            with opener.open(req,timeout=15) as response:return response.status,json.load(response)
        except urllib.error.HTTPError as e:
            raw=e.read();return e.code,json.loads(raw) if raw else None
    # Browser login uses the same public endpoint; no injected session cookie or identity header.
    code,value=request('POST','/api/v1/auth/login',login);assert code==200,('login',code)
    conversation=json.loads(args.browser.read_text())['conversation'];base='/api/v1/flows/95001/urca';url=base+'/conversations/'+conversation
    def get():code,value=request('GET',url);assert code==200,code;return value['data']
    def submit(key,message):c=get();return request('POST',url+'/turns',{'key':key,'message':message,'expected_revision':c['revision']})
    def domain_count():
        db=sqlite3.connect('file:'+str(root/'domain/state.db')+'?mode=ro',uri=True);n=db.execute("select count(*) from records where kind='operation'").fetchone()[0];db.close();return n
    initial=domain_count();assert initial>=2
    original=get();assert original['turns'][0]['state']=='completed'
    def sql(statement):
        info=json.loads(subprocess.check_output(['docker','inspect','pgvector']))[0];db_env=dict(v.split('=',1) for v in info['Config']['Env'] if '=' in v);result=subprocess.run(['docker','exec','-i','pgvector','psql','-U',db_env.get('POSTGRES_USER','pentagiuser'),'-d',db_env.get('POSTGRES_DB','pentagidb'),'-v','ON_ERROR_STOP=1'],input=('SET search_path TO u5lab,public; '+statement).encode(),capture_output=True,timeout=15);assert result.returncode==0,'owned tenant update failed'
    def check(name,condition):assert condition,name;cases.append({'case':name,'passed':True})
    sql("UPDATE flows SET model_provider_name='unapproved-destination' WHERE id=95001;")
    try:
        code,status=request('GET',base);check('changed_provider_disables_continuation',code==200 and not status['data']['ready']);code,_=submit('u5-model-change','Observe debugger status');check('changed_provider_denies_turn',code==403);check('changed_provider_retains_history',get()['turns'][0]['answer']==original['turns'][0]['answer'])
    finally:sql("UPDATE flows SET model_provider_name='custom' WHERE id=95001;")
    cfg=(root/'host.json').read_bytes();selected=json.loads(cfg);selected['claims']['scope']['live']['context']['context_revision']='4';(root/'host.json').write_text(json.dumps(selected));(root/'host.json').chmod(0o600)
    try:code,_=submit('u5-context-change','Observe debugger status');check('changed_context_denies_turn',code==403)
    finally:(root/'host.json').write_bytes(cfg)
    sql("UPDATE users SET status='blocked' WHERE id=1;")
    try:code,_=request('GET',url);check('revoked_owner_cannot_read',code in [401,403])
    finally:sql("UPDATE users SET status='active' WHERE id=1;")
    # The unchanged private snapshots permit continuation again only for their original model/context.
    deadline=time.monotonic()+15
    while True:
        code,_=request('POST','/api/v1/auth/login',login)
        if code==200:break
        assert time.monotonic()<deadline,'owner login recovery';time.sleep(.1)
    code,started=submit('u5-cancel-retained','Using only our retained observations, explain the identity limitations in detail. Do not call tools.');assert code==202;turn=started['data']['turns'][-1];code,_=request('POST',url+'/turns/'+turn['id']+'/cancel',{});assert code==202;deadline=time.monotonic()+20
    while True:
        cancelled=get()['turns'][-1]
        if cancelled['finished_at']:break
        assert time.monotonic()<deadline,'cancel completion';time.sleep(.1)
    check('cancel_retains_known_results_without_native_stop',cancelled['state']=='cancelled' and 'stop was not attempted' in cancelled['error'] and domain_count()==initial)
    code,started=submit('u5-restart-retained','Use only the retained results and explain all reported uncertainty. Do not call tools.');assert code==202
    app_pid=int((root/'app.pid').read_text());command=Path('/proc/'+str(app_pid)+'/cmdline').read_bytes();assert b'/integrations/urca/.local/u5/pentagi' in command
    os.kill(app_pid,signal.SIGKILL);deadline=time.monotonic()+10
    while True:
        try:s=socket.create_connection(('127.0.0.1',18443),.1);s.close()
        except OSError:break
        assert time.monotonic()<deadline,'owned app did not exit';time.sleep(.05)
    child=subprocess.Popen(['python3',str(ROOT/'integrations/urca/host/app.py'),str(root)],start_new_session=True);deadline=time.monotonic()+20
    while True:
        try:code,_=request('GET',base)
        except (OSError,urllib.error.URLError):code=0
        if code in [200,401]:break
        assert child.poll() is None and time.monotonic()<deadline,'web restart';time.sleep(.1)
    request('POST','/api/v1/auth/login',login);restored=get();last=restored['turns'][-1];check('restart_marks_interrupted_without_replay',last['state']=='interrupted' and domain_count()==initial);check('restart_retains_answer_and_references',restored['turns'][0]['answer']==original['turns'][0]['answer'] and restored['turns'][0]['steps']==original['turns'][0]['steps']);check('private_reasoning_not_in_api',all(t['messages'] is None for t in restored['turns']))
    (out/'faults.json').write_text(json.dumps({'passed':True,'cases':cases,'domain_operations_before':initial,'domain_operations_after':domain_count(),'native_stop_attempted':False,'restarted_app_pid':child.pid},indent=2)+'\n');print('Actual U5 owner/model/context/cancel/restart checks:',len(cases))
if __name__=='__main__':main()
