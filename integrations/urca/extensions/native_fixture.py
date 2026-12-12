import argparse
import http.server
import json
from pathlib import Path

ROOT=Path(__file__).resolve().parents[3]

def main():
    p=argparse.ArgumentParser();p.add_argument('--token-file',type=Path,required=True);p.add_argument('--ledger',type=Path,required=True);p.add_argument('--mode',default='normal');args=p.parse_args();token=args.token_file.read_text().strip();sequence=0
    def fixture(name):return json.loads((ROOT/'integrations/rea/x64dbg-overlay/tests/fixtures/x64dbg'/name).read_text())
    class Handler(http.server.BaseHTTPRequestHandler):
        protocol_version='HTTP/1.1'
        def log_message(self,*args):pass
        def do_POST(self):
            nonlocal sequence
            body=self.rfile.read(int(self.headers.get('Content-Length',0)));message=json.loads(body)
            if self.headers.get('Authorization')!='Bearer '+token:self.send_response(401);self.send_header('Content-Length','0');self.end_headers();return
            method=message.get('method');result={}
            if method=='initialize':result={'protocolVersion':'2024-11-05','serverInfo':{'name':'x64dbg-MCP Server','version':'1.9'},'capabilities':{'tools':{}}}
            elif method=='tools/list':result={'tools':[{'name':n,'inputSchema':{'type':'object','properties':{}}} for n in ['GetDebugState','ListModules','ExecuteCommand','LoadBinary']]}
            elif method=='tools/call':
                name=message['params']['name'];assert name in ['GetDebugState','ListModules'] and message['params']['arguments']=={}
                sequence+=1
                with args.ledger.open('a') as log:log.write(json.dumps({'sequence':sequence,'tool':name})+'\n')
                if args.mode=='lost-inventory' and name=='ListModules':
                    self.connection.shutdown(2);self.connection.close();return
                if name=='GetDebugState':result=fixture('status-no-target.json' if args.mode=='no-target' else 'status-running.json' if args.mode=='changed' and sequence>=3 else 'status-paused.json')
                else:
                    result=fixture('modules-partial.json' if args.mode=='partial' else 'modules-events-state.json')
                    if args.mode=='partial':result['content'][0]['text']+='invalid native row\n'
            elif method and method.startswith('notifications/'):
                self.send_response(202);self.send_header('Content-Length','0');self.end_headers();return
            else:result={}
            raw=json.dumps({'jsonrpc':'2.0','id':message.get('id'),'result':result}).encode();self.send_response(200);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(raw)));self.end_headers();self.wfile.write(raw)
    server=http.server.ThreadingHTTPServer(('127.0.0.1',0),Handler);print(json.dumps({'port':server.server_port}),flush=True);server.serve_forever()

if __name__=='__main__':main()
