"""Fault only an owned relay while exercising the selected real VM provider."""
import argparse
import http.server
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import subprocess
import threading
import time
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[3]


def port():
    with socket.socket() as selected:
        selected.bind(('127.0.0.1', 0))
        return selected.getsockname()[1]


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', required=True, type=Path)
    parser.add_argument('--release', required=True, type=Path)
    parser.add_argument('--provider', required=True, type=Path)
    args = parser.parse_args()
    os.umask(0o077)
    root = args.root.resolve()
    root.mkdir(mode=0o700)
    config = json.loads(args.provider.read_text())
    original_endpoint = config['endpoint']
    mode = 'offline'
    counts = {}
    lock = threading.Lock()
    class Relay(http.server.BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass
        def handle_request(self):
            raw = self.rfile.read(int(self.headers.get('Content-Length', '0')))
            request = json.loads(raw) if raw else {}
            method = request.get('method')
            name = request.get('params', {}).get('name') if method == 'tools/call' else method
            with lock:
                if name:
                    counts[name] = counts.get(name, 0) + 1
                selected_mode = mode
            if selected_mode == 'offline':
                self.send_error(503)
                return
            headers = {name: value for name, value in self.headers.items() if name.lower() not in ['host', 'connection', 'content-length']}
            forwarded = urllib.request.Request(original_endpoint, data=raw if self.command == 'POST' else None, headers=headers, method=self.command)
            try:
                response = urllib.request.urlopen(forwarded, timeout=190)
            except urllib.error.HTTPError as error:
                response = error
            with response:
                body = response.read(1048577)
                assert len(body) <= 1048576
                if selected_mode == 'drop-analysis' and name == 'analyze_function':
                    self.send_error(502)
                    return
                if selected_mode == 'replacement' and name == 'binary_session':
                    def replace(item):
                        if isinstance(item, dict):
                            for key, value in item.items():
                                if key == 'started_at':
                                    item[key] = 'injected-replacement-instance'
                                elif key == 'text' and isinstance(value, str) and value.startswith('{'):
                                    try:
                                        nested = json.loads(value)
                                    except ValueError:
                                        continue
                                    replace(nested)
                                    item[key] = json.dumps(nested)
                                else:
                                    replace(value)
                        elif isinstance(item, list):
                            for value in item:
                                replace(value)
                    if body.lstrip().startswith(b'{'):
                        value = json.loads(body)
                        replace(value)
                        body = json.dumps(value).encode()
                    else:
                        lines=[]
                        for line in body.splitlines():
                            if line.startswith(b'data:'):
                                value=json.loads(line[5:].strip());replace(value);line=b'data: '+json.dumps(value).encode()
                            lines.append(line)
                        body=b'\n'.join(lines)+b'\n\n'
                self.send_response(response.status)
                for key, value in response.headers.items():
                    if key.lower() not in ['content-length', 'transfer-encoding', 'connection', 'date', 'server']:
                        self.send_header(key, value)
                self.send_header('Content-Length', str(len(body)))
                self.end_headers()
                self.wfile.write(body)
        do_POST = handle_request
        do_DELETE = handle_request
    relay = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Relay)
    thread = threading.Thread(target=relay.serve_forever, daemon=True)
    thread.start()
    config['endpoint'] = f'http://127.0.0.1:{relay.server_port}/mcp'
    config['owner_ref'] = 'r4-lifecycle-operator'
    config['context'] = {'project_ref': 'r4-lifecycle', 'artifact_ref': 'r4-fixture', 'environment_ref': 'r4-windows', 'provider_binding_ref': 'r4-selected-rea', 'binding_revision': '1'}
    (root / 'provider.json').write_text(json.dumps(config))
    (root / 'token').write_text(secrets.token_hex(32))
    endpoint_port = port()
    endpoint = f'http://127.0.0.1:{endpoint_port}/mcp'
    child = None
    receipts = []
    def start(history=False):
        command = [str(args.release.resolve() / 'bin/urcafile'), '--state', str(root / 'state'), '--token-file', str(root / 'token'), '--listen', f'127.0.0.1:{endpoint_port}']
        command += ['--history-only'] if history else ['--config', str(root / 'provider.json')]
        process = subprocess.Popen(command, stdout=(root / 'domain.log').open('ab'), stderr=subprocess.STDOUT, start_new_session=True)
        for _ in range(100):
            assert process.poll() is None, 'owned lifecycle domain exited'
            try:
                urllib.request.urlopen(endpoint, timeout=1)
            except urllib.error.HTTPError as error:
                if error.code == 405:
                    return process
            except OSError:
                pass
            time.sleep(0.05)
        raise RuntimeError('lifecycle domain readiness timeout')
    def stop(process):
        if process is not None and process.poll() is None:
            os.killpg(process.pid, signal.SIGTERM)
            process.wait(timeout=35)
            assert process.returncode == 0
    def invoke(label, key, lookup=False):
        input_file = root / (label + '-input.json')
        input_file.write_text(json.dumps({'endpoint': endpoint, 'token_file': str(root / 'token'), 'context': config['context'], 'key': key, 'lookup_only': lookup}))
        output = root / (label + '.json')
        subprocess.run(['node', str(ROOT / 'integrations/urca/filedeployment/exercise.mjs'), str(input_file), str(output)], check=True, timeout=210, stdout=subprocess.DEVNULL)
        return json.loads(output.read_text())['operation']
    def count():
        with lock:
            return counts.get('analyze_function', 0)
    try:
        child = start()
        offline = invoke('offline', 'r4-offline')
        assert offline['outcomes']['execution'] == 'not_started' and offline['error'] == 'provider_unavailable' and count() == 0
        mode = 'normal'
        duplicate = invoke('offline-duplicate', 'r4-offline')
        assert duplicate['operation_ref'] == offline['operation_ref'] and count() == 0
        success = invoke('resumed-new-intent', 'r4-resumed-explicit')
        assert success['outcomes']['semantic'] == 'succeeded' and success['outcomes']['retention'] == 'saved' and success['cleanup'] == 'confirmed' and count() == 1
        assert 'return a1 ^ 0x51A1u;' in success['result']['pseudocode']
        mode = 'replacement'
        replaced = invoke('replacement', 'r4-replacement')
        assert replaced['outcomes']['execution'] == 'not_started' and replaced['error'] == 'provider_instance_changed' and count() == 1
        mode = 'drop-analysis'
        lost = invoke('lost-response', 'r4-lost-response')
        assert lost['outcomes']['execution'] == 'unknown' and lost['quarantined'] is True and lost['cleanup'] == 'confirmed' and count() == 2
        mode = 'normal'
        duplicate = invoke('lost-duplicate', 'r4-lost-response')
        assert duplicate['operation_ref'] == lost['operation_ref'] and duplicate['outcomes']['execution'] == 'unknown' and count() == 2
        refused = invoke('quarantine', 'r4-fresh-while-quarantined')
        assert refused['error']['code'] == 'resource_quarantined' and count() == 2
        stop(child)
        child = start()
        recovered = invoke('after-restart', 'r4-lost-response', True)
        assert recovered['operation_ref'] == lost['operation_ref'] and recovered['outcomes']['execution'] == 'unknown' and recovered['quarantined'] is True and count() == 2
        stop(child)
        child = start(True)
        previous_calls = dict(counts)
        known = invoke('history-known', 'r4-resumed-explicit', True)
        unknown = invoke('history-unknown', 'r4-lost-response', True)
        refused = invoke('history-submit', 'r4-new-history-intent')
        assert known['evidence_ref'] == success['evidence_ref'] and unknown['quarantined'] is True and refused['error']['code'] == 'history_only'
        assert counts == previous_calls
        receipt = {'passed': True, 'actual_vm_file_analysis': True, 'successful_reconnect_fact': '32-bit argument XOR 0x51a1', 'pre_dispatch_failure_retained': True, 'duplicate_not_replayed': True, 'replacement_identity_refused_before_analysis': True, 'replacement_mode': 'injected metadata at owned relay; not a real REA restart', 'lost_response_execution': 'unknown', 'lost_response_cleanup': 'confirmed', 'quarantine_survives_restart': True, 'history_only_provider_calls': 0, 'actual_provider_analysis_calls': count(), 'vm_power_state_changed': False, 'fault_boundary': 'owned HTTP relay only', 'operation_refs': {'offline': offline['operation_ref'], 'success': success['operation_ref'], 'lost': lost['operation_ref']}}
        (root / 'receipt.json').write_text(json.dumps(receipt, indent=2) + '\n')
        print(json.dumps(receipt), flush=True)
    finally:
        stop(child)
        relay.shutdown()
        relay.server_close()
        thread.join(timeout=3)
