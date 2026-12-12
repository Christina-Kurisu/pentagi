#!/usr/bin/env python3
"""Sequential S4.6 faults in an atomically edited throwaway backend."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import tempfile
import time

root = Path(__file__).resolve().parents[2]
scratch = root / '.s46-work'
work = Path(tempfile.mkdtemp(prefix='workflow-mutants-', dir=scratch))
shutil.copytree(root / 'backend', work / 'backend', copy_function=os.link)
node = str(scratch / 'toolchains/node-v24.22.1-linux-x64/bin/node')
go = str(scratch / 'toolchains/go/bin/go')
env = dict(os.environ, GOTOOLCHAIN='local', GOENV='off', GOMAXPROCS='2', GOMEMLIMIT='192MiB', GOPATH=str(scratch / 'go-work'), GOCACHE=str(scratch / 'go-cache'), GOTMPDIR=str(scratch / 'tmp'), TMPDIR=str(scratch / 'tmp'), NODE_OPTIONS='--max-old-space-size=256', HUSKY='0', TURBO_TELEMETRY_DISABLED='1')
for key in list(env):
    if key.startswith('PENTAGI_REA_'): env.pop(key)
env['PENTAGI_REA_WORKFLOW_GO_BINARY'] = str(work / 'controller.test')
rea = scratch / 'rea'
output = scratch / 'mutation-output'
output.mkdir(exist_ok=True)
commands = {
    'script': [go, 'test', '-p', '1', '-race', '-json', '-count=1', '-timeout=40s', '-run', '^TestMCPREA_', './pkg/providers'],
    'results': [go, 'test', '-p', '1', '-race', '-json', '-count=1', '-timeout=40s', '-run', '^TestResults_StoreOperatorResult', './pkg/mcp'],
    'policy': [go, 'test', '-p', '1', '-race', '-json', '-count=1', '-timeout=40s', '-run', '^TestPolicy_', './pkg/mcp/disclosure'],
}
P = 'pkg/providers/mcp_rea.go'
mutations = [
    ('incomplete_pages_are_completed', 'script', P, 'if m.calls >= 64 {\n\t\t\treturn investigationStop(), nil', 'if m.calls >= 64 {\n\t\t\tm.failure = false; m.complete = true; return investigationStop(), nil'),
    ('open_schema_is_accepted', 'script', P, '|| *schema.Additional', ''),
    ('envelope_digest_ignored', 'script', P, '|| envelope.Digest != hex.EncodeToString(sum[:])', '|| len(sum) != 32'),
    ('envelope_generation_ignored', 'script', P, '|| envelope.Generation != meta.InstanceGeneration', ''),
    ('envelope_raw_name_ignored', 'script', P, 'meta := m.metadata[envelope.Raw]', 'meta := m.metadata[m.primary]; if m.calls > 1 { meta = m.metadata["read_debugger_evidence"] }'),
    ('native_identity_is_verified', 'script', P, 'Untrusted: true, Workspace:', 'Untrusted: true, NativeVerified: true, Workspace:'),
    ('retained_parent_not_compared', 'script', P, '|| !reflect.DeepEqual(inline, retained)', '|| reflect.TypeOf(inline) != reflect.TypeOf(retained)'),
    ('source_capture_not_compared', 'script', P, '|| e.Parameters.Capture != parent.Parameters.Capture', ''),
    ('source_phase_operation_ignored', 'script', P, 'e.Parameters.Phase != phase || e.Operation != op', 'phase == "" || op == ""'),
    ('native_subject_identity_ignored', 'script', P, '|| e.Subject.Identity.Kind != "unknown"', ''),
    ('complete_inventory_claim_allowed', 'script', P, '|| m.report.Coverage != "unknown" && m.report.Coverage != "partial"', ''),
    ('failed_success_allowed', 'script', P, '|| e.Normalized.Outcome != ""', ''),
    ('page_cursor_not_checked', 'script', P, '|| next != m.offset+len(units)', ''),
    ('page_identity_not_checked', 'script', P, '|| page.ID != m.queue[0]', ''),
    ('utf16_high_surrogate_lost', 'script', P, 'units = append(units, uint16(value))', 'if value < 0xd800 || value > 0xdbff { units = append(units, uint16(value)) }'),
    ('operator_raw_name_not_bound', 'results', 'pkg/mcp/results.go', '|| catalogModelName(record.Config.Name, envelope.RawName) != inv.ModelName', ''),
    ('rea_model_disclosure_disabled', 'policy', 'pkg/mcp/disclosure/policy.go', 'return (p.profile == "local_mock" || p.profile == "rea_mock") && p.results', 'return p.profile == "local_mock" && p.results'),
    ('rea_readiness_requires_no_reader', 'native', 'pkg/mcp/operator.go', '&& approved["observe_debugger_modules"] && approved["read_debugger_evidence"]', ''),
    ('operator_artifact_not_published', 'native', 'pkg/controller/mcp.go', 'publicationErr = r.deployment.StoreOperatorResult(publication, owner, invocationID, caller.InstanceGeneration, raw)', 'publicationErr = publication.Err()'),
]
paths = sorted({path for _, _, path, _, _ in mutations} | {'pkg/providers/mcp_rea_test.go', 'pkg/controller/mcp_live_test.go', 'pkg/mcp/results_linux_test.go', 'pkg/mcp/disclosure/policy_test.go'})
def digest(path): return hashlib.sha256(path.read_bytes()).hexdigest()
original = {p: digest(root / 'backend' / p) for p in paths}

def run(name, kind):
    log = output / (name + '.log')
    native_report = output / (name + '.json')
    if kind == 'native':
        build = [go, 'test', '-p', '1', '-race', '-tags', 'rea', '-c', '-o', str(work / 'controller.test'), './pkg/controller']
        test = [node, 'node_modules/vitest/vitest.mjs', 'run', '--project', 'mcp-boundary', '--maxWorkers', '1', 'tests/boundary/mcp/pentagiWorkflow.test.ts', '-t', 'with normal downstream', '--reporter=json', '--outputFile', str(native_report)]
        child = "import subprocess,sys; r=subprocess.run(sys.argv[1:sys.argv.index('--')]); sys.exit(r.returncode) if r.returncode else None; sys.exit(subprocess.run(sys.argv[sys.argv.index('--')+1:],cwd=" + repr(str(rea)) + ").returncode)"
        command = [sys.executable, '-c', child] + build + ['--'] + test
    else: command = commands[kind]
    started = time.monotonic(); peak = 0; exceeded = None; known = set()
    with log.open('w') as stream:
        proc = subprocess.Popen(command, cwd=work / 'backend', env=env, stdout=stream, stderr=subprocess.STDOUT, start_new_session=True)
        while proc.poll() is None:
            processes = {}
            for path in Path('/proc').iterdir():
                if not path.name.isdigit(): continue
                try:
                    value = (path / 'stat').read_text(); fields = value[value.rfind(')')+2:].split()
                    processes[int(path.name)] = (int(fields[1]), int(fields[2]), int(fields[21])*4096)
                except (FileNotFoundError, ProcessLookupError, PermissionError, ValueError): pass
            family = {proc.pid} | (known & processes.keys())
            while True:
                next_family = family | {pid for pid,(parent,group,rss) in processes.items() if parent in family or group == proc.pid}
                if next_family == family: break
                family = next_family
            known |= family
            rss = sum(values[2] for pid,values in processes.items() if pid in family); peak = max(peak,rss)
            if rss > 1073741824 or time.monotonic()-started > 60:
                exceeded = 'family_rss' if rss > 1073741824 else 'deadline'
                for pid in family:
                    try: os.kill(pid,signal.SIGKILL)
                    except ProcessLookupError: pass
                break
            time.sleep(.05)
        status = proc.wait()
    failed, passed = [], []
    if kind == 'native' and native_report.exists():
        data = json.loads(native_report.read_text())
        for suite in data['testResults']:
            for case in suite['assertionResults']:
                if case['status'] == 'failed': failed.append(case['fullName'])
                if case['status'] == 'passed': passed.append(case['fullName'])
    elif kind != 'native':
        for line in log.read_text().splitlines():
            try: event = json.loads(line)
            except ValueError: continue
            if event.get('Test') and event.get('Action') == 'fail': failed.append(event['Test'])
            if event.get('Test') and event.get('Action') == 'pass': passed.append(event['Test'])
    result = dict(name=name, kind=kind, returncode=status, seconds=round(time.monotonic()-started,3), peak_family_rss_bytes=peak, limit_exceeded=exceeded, failing_tests=failed, passing_tests=passed, output_sha256=digest(log))
    print(json.dumps({k:v for k,v in result.items() if k!='passing_tests'}),flush=True)
    return result

results = []
for kind in ['script','results','policy','native']:
    result = run('baseline_'+kind,kind); results.append(result)
    if result['returncode'] or not result['passing_tests']: raise SystemExit('baseline failed')
for name,kind,path,old,new in mutations:
    target = work / 'backend' / path; before = target.read_text()
    if before.count(old) != 1: raise SystemExit('nonunique mutation '+name)
    temporary = target.with_suffix('.mutation'); temporary.write_text(before.replace(old,new)); temporary.replace(target)
    result = run(name,kind);results.append(result)
    temporary.write_text(before); temporary.replace(target)
    if result['returncode'] == 0 or not result['failing_tests'] or result['limit_exceeded']: raise SystemExit('fault did not fail behaviorally: '+name)
for kind in ['script','results','policy','native']:
    result = run('restored_'+kind,kind);results.append(result)
    if result['returncode'] or not result['passing_tests']: raise SystemExit('restored control failed')
if original != {p:digest(root/'backend'/p) for p in paths}: raise SystemExit('working source changed')
summary = dict(scope='S4.6', mutation_limits=dict(seconds=60,family_rss_bytes=1073741824,sequential=True), source_sha256={'backend/'+p:v for p,v in original.items()}, results=results, faults=len(mutations), source_unchanged=True)
(root/'backend/docs/mcp-rea-workflow-mutations.json').write_text(json.dumps(summary,indent=2)+'\n')
with (root/'backend/docs/mcp-rea-workflow-mutation-tests.jsonl').open('w') as stream:
    for result in results:
        stream.write(json.dumps(result)+'\n')
