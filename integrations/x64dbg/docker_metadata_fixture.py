#!/usr/bin/env python3
"""Read-only startup metadata for the socket-free MCP GUI test; this is not a Docker daemon or proxy."""
import json
import re
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def do_HEAD(self):
        self.do_GET()

    def do_GET(self):
        route = re.sub(r'^/v[0-9.]+', '', urlsplit(self.path).path)
        if route == '/_ping':
            body = b'OK'
        elif route == '/version':
            body = json.dumps({'Version': 'metadata-fixture', 'ApiVersion': '1.54', 'MinAPIVersion': '1.24', 'Os': 'linux', 'Arch': 'amd64'}).encode()
        elif route == '/info':
            body = json.dumps({'ID': 'non-executing-mcp-fixture', 'Name': 'MCP metadata fixture', 'ServerVersion': 'metadata-fixture', 'OSType': 'linux', 'Architecture': 'amd64', 'NCPU': 2, 'MemTotal': 1073741824, 'Containers': 0, 'Images': 0}).encode()
        elif route in ('/containers/json', '/images/json'):
            body = b'[]'
        else:
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header('API-Version', '1.54')
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        if self.command != 'HEAD':
            self.wfile.write(body)

    def do_POST(self):
        self.send_error(405, 'Docker execution is unavailable in this metadata-only fixture')

    do_PUT = do_POST
    do_DELETE = do_POST
    do_PATCH = do_POST

ThreadingHTTPServer(('127.0.0.1', 19098), Handler).serve_forever()
