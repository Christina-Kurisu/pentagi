"""Model-unavailable startup preserves owned history and never sends another observation."""
import argparse
import http.cookiejar
import json
import os
from pathlib import Path
import signal
import socket
import sqlite3
import ssl
import subprocess
import time
import urllib.request
import urllib.error
ROOT=Path(__file__).resolve().parents[3]
def main():
    p=argparse.ArgumentParser();p.add_argument('--root',type=Path,required=True);p.add_argument('--browser',type=Path,required=True);p.add_argument('--output',type=Path,required=True);args=p.parse_args();root=args.root.resolve();out=args.output;out.mkdir(parents=True,exist_ok=True);model=root/'model.json';original=model.read_bytes();child=None
    def stop():
        pid=int((root/'app.pid').read_text());assert b'/integrations/urca/.local/u5/pentagi' in Path('/proc/'+str(pid)+'/cmdline').read_bytes();os.kill(pid,signal.SIGTERM);deadline=time.monotonic()+15
        while True:
            try:s=socket.create_connection(('127.0.0.1',18443),.1);s.close()
            except OSError:break
            assert time.monotonic()<deadline,'owned host shutdown';time.sleep(.1)
    def count():
        db=sqlite3.connect('file:'+str(root/'domain/state.db')+'?mode=ro',uri=True);n=db.execute("select count(*) from records where kind='operation'").fetchone()[0];db.close();return n
    before=count();conversation=json.loads(args.browser.read_text())['conversation'];opener=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()),urllib.request.HTTPSHandler(context=ssl._create_unverified_context()))
    def req(method,path,body=None):
        request=urllib.request.Request('https://127.0.0.1:18443'+path,data=None if body is None else json.dumps(body).encode(),method=method,headers={'Content-Type':'application/json'})
        try:
            with opener.open(request,timeout=10) as response:return response.status,json.load(response)
        except urllib.error.HTTPError as e:return e.code,None
    try:
        stop();selected=json.loads(original);selected['endpoint']='http://127.0.0.1:1/v1';model.write_text(json.dumps(selected));model.chmod(0o600);child=subprocess.Popen(['python3',str(ROOT/'integrations/urca/host/app.py'),str(root)],start_new_session=True);deadline=time.monotonic()+20
        while True:
            try:code,_=req('POST','/api/v1/auth/login',json.loads((root/'login.json').read_text()))
            except (OSError,urllib.error.URLError):code=0
            if code==200:break
            assert child.poll() is None and time.monotonic()<deadline,'offline host startup';time.sleep(.1)
        base='/api/v1/flows/95001/urca';code,status=req('GET',base);assert code==200 and status['data']['ready'] is False
        url=base+'/conversations/'+conversation;code,history=req('GET',url);assert code==200 and history['data']['turns'][0]['answer'];code,_=req('POST',url+'/turns',{'key':'offline-must-not-run','expected_revision':history['data']['revision'],'message':'Observe debugger status'});assert code==503
        assert count()==before
        (out/'offline.json').write_text(json.dumps({'passed':True,'model_endpoint_unavailable':True,'authenticated_history_readable':True,'new_turn_denied':code,'domain_operations_before':before,'domain_operations_after':count(),'native_stop_attempted':False,'conversation':conversation},indent=2)+'\n');print('Actual unavailable-model startup retained readable history and denied new work')
    finally:
        model.write_bytes(original);model.chmod(0o600)
        if child is not None and child.poll() is None:stop();child.wait(timeout=15)
        healthy=subprocess.Popen(['python3',str(ROOT/'integrations/urca/host/app.py'),str(root)],start_new_session=True);(root/'app.pid').write_text(str(healthy.pid));(root/'app.pid').chmod(0o600)
if __name__=='__main__':main()
