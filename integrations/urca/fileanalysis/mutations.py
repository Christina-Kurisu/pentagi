"""Prove R2 boundary assertions with isolated, resource-bounded source faults."""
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
FAULTS = [
    ('effects', 'contract', 'if !c.AllowAnalysisProcess || !c.AllowAnalysisWorkspace {', 'if false {', 'TestContract_ParseConfig'),
    ('static vocabulary', 'contract', 'if r.Validate(numbers) != nil {', 'if false && r.Validate(numbers) != nil {', 'TestContract_Normalize'),
    ('intent equality', 'service', 'if !bytes.Equal(previous, commit) {', 'if bytes.Equal(previous, commit) && false {', 'TestService_Submit_RetainsImmutable'),
    ('dispatch fence', 'service', 'op["phase"] = "fenced"', 'op["phase"] = "pending"', 'TestService_Submit_Fences'),
    ('busy provider', 'service', 'if domain.Text(group, "active") != "" {', 'if domain.Text(group, "active") != "" && false {', 'TestService_Submit_Fences'),
    ('quarantine', 'service', 'if group["quarantined"] == true {', 'if group["quarantined"] == true && false {', 'TestService_Submit_Fences'),
    ('fence recovery', 'service', 'unknown := op["phase"] == "fenced"', 'unknown := op["phase"] == "fenced" && false', 'TestService_New_RecoversFence'),
    ('known execution on retention failure', 'service', 'out["execution"] = reply.Execution', 'out["execution"] = "unknown"', 'TestService_Submit_RetainsKnownExecution'),
    ('selected tool schema', 'rea', 'if !bytes.Equal(domain.JSON(schema), domain.JSON(tool.InputSchema)) {', 'if false && !bytes.Equal(domain.JSON(schema), domain.JSON(tool.InputSchema)) {', 'TestREA_Inspect'),
    ('artifact identity', 'rea', 'if opened["path"] != a.config.Path || opened["sha256"] != a.config.SHA256 {', 'if false {', 'TestREA_Inspect'),
    ('changed target cleanup', 'rea', 'state["path"] == owned["path"]', 'true', 'TestREA_Inspect'),
    ('server instance', 'rea', 'return server["name"] == "rea"', 'return true || server["name"] == "rea"', 'TestREA_Inspect'),
    ('retained parent identity', 'rea', 'if normal["parent_evidence_id"] != id || normal["parent_digest"] != id[3:] {', 'if false && (normal["parent_evidence_id"] != id || normal["parent_digest"] != id[3:]) {', 'TestREA_Inspect'),
    ('provider uncertainty through service', 'rea', 'return nil, fmt.Errorf("provider_dispatch_unknown")', 'return nil, fmt.Errorf("unavailable")', 'TestService_Submit_MapsProviderFailures'),
    ('evidence expected digest', 'service', 'if meta["sha256"] != request["expected_sha256"] {', 'if false {', 'TestService_Submit_RetainsImmutable'),
    ('owner boundary', 'service', 'if owner != s.config.Owner {', 'if false && owner != s.config.Owner {', 'TestService_Submit_Fences'),
    ('bearer credential', 'mcp', 'if subtle.ConstantTimeCompare([]byte(supplied), []byte(token)) != 1 {', 'if subtle.ConstantTimeCompare([]byte(supplied), []byte(token)) != 1 && false {', 'TestMCP_Handler_ExposesOnly'),
    ('pending delivery', 'service', '"phase": "pending", "outcomes":', '"phase": "terminal", "outcomes":', 'TestMCP_Handler_ReturnsPending'),
    ('selected listener', 'main', 'if e != nil || host != "127.0.0.1" {', 'if false && (e != nil || host != "127.0.0.1") {', 'TestMain_Run'),
    ('private config', 'main', 'rea.PrivateFile(*configFile)', 'os.ReadFile(*configFile)', 'TestMain_Run'),
]


def limits():
    resource.setrlimit(resource.RLIMIT_CPU, (45, 45))
    resource.setrlimit(resource.RLIMIT_AS, (4 * 1024**3, 4 * 1024**3))


if __name__ == '__main__':
    receipts = []
    for name, component, before, after, test in FAULTS:
        with tempfile.TemporaryDirectory(prefix='urca-r2-mutation-') as directory:
            case = Path(directory)
            shutil.copytree(ROOT / 'urca', case / 'urca', ignore=shutil.ignore_patterns('.local', 'bin', '__pycache__'))
            captured = case / 'integrations/urca/evidence/r1/actual'
            captured.mkdir(parents=True)
            shutil.copyfile(ROOT / 'integrations/urca/evidence/r1/actual/analysis.json', captured / 'analysis.json')
            path = case / ('urca/cmd/urcafile/main.go' if component == 'main' else f'urca/internal/fileanalysis/{component}.go')
            original = path.read_text()
            assert before in original, name
            path.write_text(original.replace(before, after))
            env = {**os.environ, 'GOTOOLCHAIN': 'local', 'GOPROXY': 'off', 'GOMODCACHE': str(ROOT / 'integrations/urca/.local/go-mod'), 'GOCACHE': str(ROOT / 'integrations/urca/.local/go-cache'), 'GOMEMLIMIT': '256MiB'}
            package = './cmd/urcafile' if component == 'main' else './internal/fileanalysis'
            child = subprocess.Popen([str(GO), 'test', '-count=1', '-timeout=15s', '-run', test, package], cwd=case / 'urca', env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
            try:
                output = child.communicate(timeout=60)[0].decode()
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL)
                child.wait()
                raise AssertionError('mutation deadline: ' + name)
            assert child.returncode != 0 and '--- FAIL: ' + test in output and '[build failed]' not in output and 'panic:' not in output, (name, output[-3000:])
            receipts.append({'fault': name, 'component': component, 'test': test, 'assertion_failure': True})
            print('Detected:', name, flush=True)
    result = {'passed': True, 'faults': receipts, 'disposable_copies_only': True, 'per_process_address_space_bytes': 4 * 1024**3, 'go_memory_target_bytes': 256 * 1024**2, 'per_process_cpu_seconds': 45, 'per_process_wall_seconds': 60, 'test_timeout_seconds': 15}
    (ROOT / 'integrations/urca/evidence/r2/source-mutations.json').write_text(json.dumps(result, indent=2) + '\n')
