import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import time

root = Path(__file__).resolve().parents[2]
out = root / 'integrations/x64dbg/.local/a13/faults'
out.mkdir(parents=True, exist_ok=True)
tree = out / 'backend'
shutil.copytree(root / 'backend', tree, ignore=shutil.ignore_patterns('pentagi', 'ctester', 'etester', 'ftester', '.git', 'docs'), dirs_exist_ok=True)
cases = [
    ('qualified proof', 'pkg/providers/localmodel/binding.go', '!report.FinalAnswerVerified', '(!report.FinalAnswerVerified && false)', './pkg/providers/localmodel', 'TestBinding_LoadBinding_RejectsMismatchedIncompleteAndAmbiguousProof/incomplete'),
    ('configuration digest', 'pkg/providers/localmodel/binding.go', 'report.Connection.ConfigSHA256 != descriptor.ConfigSHA256', '(report.Connection.ConfigSHA256 != descriptor.ConfigSHA256 && false)', './pkg/providers/localmodel', 'TestBinding_LoadBinding_RejectsMismatchedIncompleteAndAmbiguousProof/budget'),
    ('owner scope', 'pkg/providers/localmodel/binding.go', 'scope != b.config.Owner', '(scope != b.config.Owner && false)', './pkg/providers/localmodel', 'TestBinding_LoadBinding_AcceptsOnlyMatchingQualifiedConnection'),
    ('binding revision', 'pkg/providers/localmodel/binding.go', 'revision != b.revision', '(revision != b.revision && false)', './pkg/providers/localmodel', 'TestBinding_LoadBinding_AcceptsOnlyMatchingQualifiedConnection'),
    ('file snapshot', 'pkg/providers/localmodel/binding.go', 'sha256.Sum256(raw) != digest', '(sha256.Sum256(raw) != digest && false)', './pkg/providers/localmodel', 'TestBinding_Check_RefusesChangedConfigurationCredentialsAndProof'),
    ('private permissions', 'pkg/providers/localmodel/private_linux.go', 'info.Mode().Perm()&0077 != 0', 'false', './pkg/providers/localmodel', 'TestPrivate_LoadBinding_RefusesUnsafeFiles/public_mode'),
    ('served roots', 'pkg/providers/localmodel/binding.go', 'if !bindingPathsOutsideRoots(paths, protectedRoots)', 'if !bindingPathsOutsideRoots(paths, protectedRoots) && false', './pkg/providers/localmodel', 'TestPrivate_LoadBinding_KeepsModelFilesOutsideServedRoots'),
    ('flow model selection', 'pkg/controller/mcp_model.go', 'row.Model != descriptor.RequestedModel', '(row.Model != descriptor.RequestedModel && false)', './pkg/controller', 'TestMCPModel_WebRequest_RejectsChangedOrUnconfiguredModelBeforePlanning/selection'),
    ('chat binding gate', 'pkg/controller/mcp_web.go', 'request.ModelBinding == "" || request.ModelBinding != model.BindingRevision', '(request.ModelBinding == "" || request.ModelBinding != model.BindingRevision) && false', './pkg/controller', 'TestMCPWeb_WebRequest'),
    ('raw tool identity', 'pkg/providers/mcp_plan.go', 'tool.RawName + ": " + tool.Description', 'tool.Description', './pkg/providers', 'TestMCPPlan_PlanMCPRequest'),
    ('truncated plan', 'pkg/providers/mcp_plan.go', 'choice.Truncated || choice.StopReason == "length"', '(choice.Truncated || choice.StopReason == "length") && false', './pkg/providers', 'TestMCPPlan_PlanMCPRequest'),
    ('HTTP binding decode', 'pkg/server/services/mcp_web.go', 'err = decoder.Decode(&request.ModelBinding)', 'var ignored string\n err = decoder.Decode(&ignored)', './pkg/server/services', 'TestMCPWeb_WebRequest'),
]

def bounded(command, cwd, logfile, seconds=45):
    with logfile.open('w') as stream:
        process = subprocess.Popen(command, cwd=cwd, stdout=stream, stderr=subprocess.STDOUT, start_new_session=True)
        deadline = time.monotonic() + seconds
        peak = 0
        exceeded = False
        while process.poll() is None:
            rss = 0
            for item in Path('/proc').iterdir():
                if not item.name.isdigit():
                    continue
                try:
                    if os.getpgid(int(item.name)) == process.pid:
                        for line in (item / 'status').read_text().splitlines():
                            if line.startswith('VmRSS:'):
                                rss += int(line.split()[1]) * 1024
                                break
                except (OSError, ProcessLookupError):
                    continue
            peak = max(peak, rss)
            if rss > 1073741824 or time.monotonic() > deadline:
                os.killpg(process.pid, signal.SIGKILL)
                exceeded = True
                break
            time.sleep(0.05)
        return process.wait(timeout=5), peak, exceeded

rows = []
for index, (name, file, old, new, package, test) in enumerate(cases):
    target = tree / file
    original = target.read_text()
    assert old in original, name
    target.write_text(original.replace(old, new, 1))
    try:
        binary = out / f'fault-{index}.test'
        command = f'source "{root}/integrations/x64dbg/.local/web-build/goenv.sh"\ncd "{tree}"\ngo test -race -c -o "{binary}" {package}'
        built = subprocess.run(['/bin/bash', '-c', command], capture_output=True, text=True, timeout=90)
        if built.returncode:
            raise RuntimeError(name + ': ' + built.stderr[-1000:])
        logfile = out / f'fault-{index}.log'
        code, peak, exceeded = bounded([str(binary), '-test.run=' + test, '-test.timeout=30s', '-test.v'], tree, logfile)
        rows.append({'fault': name, 'detected': code != 0 and '--- FAIL:' in logfile.read_text() and not exceeded, 'exit': code, 'peak_process_family_rss': peak})
        print(json.dumps(rows[-1]), flush=True)
    finally:
        target.write_text(original)

frontend = out / 'frontend'
shutil.copytree(root / 'frontend', frontend, ignore=shutil.ignore_patterns('node_modules', 'dist', 'coverage', 'ssl', 'e2e', '*.tsbuildinfo'), dirs_exist_ok=True)
if not (frontend / 'node_modules').exists():
    (frontend / 'node_modules').symlink_to(root / 'frontend/node_modules', target_is_directory=True)
for index, (name, file, old, new, test) in enumerate([
    ('browser model revision', 'src/providers/mcp-provider.tsx', "model_binding: state.model?.binding_revision ?? ''", "model_binding: ''", 'sends a chat request'),
    ('pending intent binding', 'src/providers/mcp-provider.tsx', 'webTicket.current.input !== serialized', '(webTicket.current.input !== serialized && false)', 'rejects a pending intent after the model binding changes'),
]):
    target = frontend / file
    original = target.read_text()
    assert old in original, name
    target.write_text(original.replace(old, new, 1))
    try:
        logfile = out / f'frontend-fault-{index}.log'
        code, peak, exceeded = bounded(['node', str(root / 'frontend/node_modules/vitest/vitest.mjs'), 'run', 'src/features/flows/mcp/flow-mcp-requests.test.tsx', '-t', test, '--maxWorkers=1'], frontend, logfile, 60)
        rows.append({'fault': name, 'detected': code != 0 and 'FAIL ' in logfile.read_text() and not exceeded, 'exit': code, 'peak_process_family_rss': peak})
        print(json.dumps(rows[-1]), flush=True)
    finally:
        target.write_text(original)

result = {'faults': rows, 'workspace_source_mutated': False, 'test_family_memory_limit_bytes': 1073741824, 'test_family_deadline_seconds': {'go': 45, 'frontend': 60}}
(root / 'backend/docs/mcp-local-model-binding-mutations.json').write_text(json.dumps(result, indent=2) + '\n')
if not all(row['detected'] for row in rows):
    raise SystemExit(1)
