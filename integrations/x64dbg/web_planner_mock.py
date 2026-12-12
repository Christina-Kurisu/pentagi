#!/usr/bin/env python3
"""Deterministic OpenAI-shaped planner for the isolated MCP web test; no live model is called."""
import json,hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

class Handler(BaseHTTPRequestHandler):
    def log_message(self,*args): pass
    def do_GET(self):
        self.send_json({'object':'list','data':[{'id':'mcp-web-test','object':'model','owned_by':'local-test'}]})
    def send_json(self,data):
        body=json.dumps(data).encode();self.send_response(200);self.send_header('Content-Type','application/json');self.send_header('Content-Length',str(len(body)));self.end_headers();self.wfile.write(body)
    def do_POST(self):
        data=json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        if self.path.endswith('/embeddings'):
            self.send_json({'data':[{'object':'embedding','index':0,'embedding':[0.0]*1536}],'model':'mcp-web-test','usage':{'prompt_tokens':1,'total_tokens':1}});return
        tools=data.get('tools',[])
        selected=next((x['function']['name'] for x in tools if x['function']['name'].endswith(hashlib.sha256(json.dumps(['pentagi-mcp-name-v1','rea','observe_debugger_status'],separators=(',',':')).encode()).hexdigest()[:32])),None)
        message={'role':'assistant','content':'No approved status tool was offered.'}
        if selected: message={'role':'assistant','content':None,'tool_calls':[{'id':'local_planned_status','type':'function','function':{'name':selected,'arguments':'{}'}}]}
        self.send_json({'id':'local-planner','object':'chat.completion','created':1796810000,'model':'mcp-web-test','choices':[{'index':0,'message':message,'finish_reason':'tool_calls' if selected else 'stop'}],'usage':{'prompt_tokens':10,'completion_tokens':5,'total_tokens':15}})

ThreadingHTTPServer(('127.0.0.1',18098),Handler).serve_forever()
