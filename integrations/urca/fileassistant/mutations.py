"""Detect R3 authority, tool and retention faults in disposable source copies."""
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[3]
GO = ROOT / 'integrations/x64dbg/.local/toolchains/go/bin/go'
CASES = [
    ('static context', 'file.go', 'len(f.Context) != 5', 'false', 'TestFile_HistoryConfig'),
    ('model disclosure permission', 'file.go', '!c.AllowModelResults', 'false', 'TestFile_HistoryConfig'),
    ('selected catalog schema', 'file.go', '!bytes.Equal(encode(tool.InputSchema), encode(schemas[tool.Name]))', 'false && !bytes.Equal(encode(tool.InputSchema), encode(schemas[tool.Name]))', 'TestFile_Client'),
    ('selected catalog profile', 'file.go', 'meta["profile_id"] != fileProfile', 'false', 'TestFile_Client'),
    ('domain owner', 'file.go', 'op["owner_ref"] != f.DomainOwner', 'false', 'TestFile_Client'),
    ('result context', 'file.go', '!bytes.Equal(encode(op["context"]), encode(f.Context))', 'false', 'TestFile_Client'),
    ('result capability', 'file.go', '!bytes.Equal(encode(op["capability"]), encode(fileIdentity()))', 'false', 'TestFile_Client'),
    ('retained tool removal', 'file.go', 'if len(turn.Steps) > 0 {', 'if len(turn.Steps) > 0 && false {', 'TestFile_Runtime'),
    ('actual citation guard', 'runtime.go', '!fileAnswerCites(c, reply.Text)', 'false', 'TestFile_Runtime'),
    ('multiple analysis guard', 'runtime.go', '(r.Binding.Config.File != nil && calls+len(reply.Calls) > 1)', 'false', 'TestFile_Runtime'),
    ('unoffered tool guard', 'runtime.go', '!toolOffered(tools, call.Name)', 'false && !toolOffered(tools, call.Name)', 'TestFile_Runtime'),
    ('file turn deadline', 'runtime.go', 'budget = 450 * time.Second', 'budget = 180 * time.Second', 'TestFile_Runtime'),
    ('static prompt selection', 'runtime.go', 'messages[0].Text = r.filePrompt()', 'messages[0].Text = systemPrompt', 'TestFile_Runtime'),
]


def limits():
    resource.setrlimit(resource.RLIMIT_AS, (8 * 1024**3, 8 * 1024**3))
    resource.setrlimit(resource.RLIMIT_CPU, (60, 60))


if __name__ == '__main__':
    rows = []
    with tempfile.TemporaryDirectory(prefix='pentagi-r3-mutations-') as directory:
        tree = Path(directory) / 'backend'
        shutil.copytree(ROOT / 'backend', tree, symlinks=True, ignore=shutil.ignore_patterns('pentagi', 'data', '.env'))
        env = {**os.environ, 'GOTOOLCHAIN': 'local', 'GOPROXY': 'off', 'GOMODCACHE': str(ROOT / 'integrations/x64dbg/.local/go-work/pkg/mod'), 'GOCACHE': str(ROOT / 'integrations/urca/.local/go-cache'), 'GOMEMLIMIT': '768MiB'}
        for name, source, before, after, test in CASES:
            path = tree / 'pkg/urca' / source
            original = path.read_text()
            assert before in original, name
            path.write_text(original.replace(before, after))
            child = subprocess.Popen([str(GO), 'test', '-count=1', '-timeout=25s', '-run', test, './pkg/urca'], cwd=tree, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
            try:
                output = child.communicate(timeout=75)[0].decode()
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL)
                child.wait()
                raise AssertionError('mutation deadline: ' + name)
            finally:
                path.write_text(original)
            assert child.returncode != 0 and '--- FAIL: ' + test in output and '[build failed]' not in output and 'panic:' not in output, (name, output[-2500:])
            rows.append({'fault': name, 'source': source, 'test': test, 'assertion_failure': True})
            print('Detected:', name, flush=True)
    (ROOT / 'integrations/urca/evidence/r3/source-mutations.json').write_text(json.dumps({'passed': True, 'faults': rows, 'disposable_copies_only': True, 'per_process_address_space_bytes': 8 * 1024**3, 'go_memory_target_bytes': 768 * 1024**2, 'per_process_cpu_seconds': 60, 'per_process_wall_seconds': 75}, indent=2) + '\n')
