#!/usr/bin/env python3
"""Bounded offline x64dbg qualification faults in a throwaway backend copy."""
import hashlib,json,os,shutil,signal,subprocess,sys,tempfile,time
from pathlib import Path
root=Path(__file__).resolve().parents[2];scratch=root/'.s51-work'
work=Path(tempfile.mkdtemp(prefix='s51-mutants-',dir=scratch));shutil.copytree(root/'backend',work/'backend',copy_function=os.link)
(work/'integrations/x64dbg').mkdir(parents=True);shutil.copyfile(root/'integrations/x64dbg/lab.pending.json',work/'integrations/x64dbg/lab.pending.json')
go=str(scratch/'toolchains/go/bin/go');output=scratch/'mutation-output';output.mkdir(exist_ok=True)
env=dict(os.environ,GOTOOLCHAIN='local',GOENV='off',GOMAXPROCS='2',GOMEMLIMIT='192MiB',GOPATH=str(scratch/'go-work'),GOCACHE=str(scratch/'go-cache'),GOTMPDIR=str(scratch/'tmp'),TMPDIR=str(scratch/'tmp'),PENTAGI_X64DBG_SOURCE_ROOT=str(scratch/'source'),PENTAGI_X64DBG_PLUGIN_FILE=str(scratch/'plugin.dp64'),PENTAGI_X64DBG_FIXTURE_FILE=str(scratch/'fixture-a/pentagi-rea-observe-x64.exe'),PENTAGI_X64DBG_COMPLETE_MANIFEST=str(scratch/'control-lab.json'),PENTAGI_X64DBG_ARTIFACT_ROOT=str(scratch/'control-artifacts'))
commands={'go':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','./internal/x64dbgqual','./cmd/x64dbgqual']}
M='backend/internal/x64dbgqual/manifest.go';A='backend/internal/x64dbgqual/artifacts.go';S='backend/internal/x64dbgqual/baseline.go';F='backend/internal/x64dbgqual/files_linux.go';C='backend/cmd/x64dbgqual/main.go'
mutations=[
('unapproved_tool_allowed',M,[('if tool != "GetDebugState" && tool != "ListModules" {','if false && tool != "GetDebugState" && tool != "ListModules" {')]),
('duplicate_members_ignored',M,[('|| seen[name]','')]),
('native_identity_promoted',M,[('NativeIdentity: "unverified"','NativeIdentity: "verified"')]),
('unencrypted_channel_allowed',M,[('e.Protection == "encrypted_tunnel" &&','')]),
('source_verification_optional',M,[('|| !r.SourceVerified','')]),
('artifact_verification_optional',M,[('|| !r.ArtifactsVerified','')]),
('plugin_pin_not_required',M,[('if i == 0 && (a.SHA256 != p.Plugin.SHA256 || a.Bytes != p.Plugin.Bytes) {','if false && i == 0 && (a.SHA256 != p.Plugin.SHA256 || a.Bytes != p.Plugin.Bytes) {')]),
('source_hashes_not_enforced',S,[('|| digest != pin.SHA256',''),('|| hex.EncodeToString(sum[:]) != p.SourceTree.SHA256','|| hex.EncodeToString(sum[:]) == ""')]),
('pe_architecture_not_checked',A,[('|| binary.LittleEndian.Uint16(header[4:6]) != 0x8664','')]),
('dll_role_not_checked',A,[('|| (flags&0x2000 != 0) != wantDLL','')]),
('artifact_hash_not_checked',A,[('hex.EncodeToString(sum[:]) != artifact.SHA256','len(sum) != 32')]),
('artifact_symlink_followed',F,[('|syscall.O_NOFOLLOW','')]),
('artifact_fifo_can_block',F,[('|syscall.O_NONBLOCK|syscall.O_NOFOLLOW','|syscall.O_NOFOLLOW')]),
('blocked_cli_exits_zero',C,[('return 3','return 0')]),
('private_manifest_echoed',C,[(r'io.WriteString(stderr, "Invalid lab manifest.\n")',r'io.WriteString(stderr, "Invalid lab manifest.\n"+string(raw))')]),
]
paths=sorted(str(p.relative_to(root)) for p in (root/'backend/internal/x64dbgqual').glob('*.go'))+sorted(str(p.relative_to(root)) for p in (root/'backend/cmd/x64dbgqual').glob('*.go'))+['backend/internal/x64dbgqual/testdata/baseline.json']
original={p:hashlib.sha256((root/p).read_bytes()).hexdigest() for p in paths}

def digest(path): return hashlib.sha256(path.read_bytes()).hexdigest()

def run(name, kind):
    log = output / (name + '.log')
    native_report = output / (name + '.json')
    command = commands[kind]
    started = time.monotonic(); peak = 0; exceeded = None; known = set()
    with log.open('w') as stream:
        proc = subprocess.Popen(command, cwd=work/'backend', env=env, stdout=stream, stderr=subprocess.STDOUT, start_new_session=True)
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

results=[]
for name in ['baseline']:
    r=run(name,'go');results.append(r)
    if r['returncode'] or not r['passing_tests']:raise SystemExit('baseline failed')
for name,path,edits in mutations:
    target=work/path;before=target.read_text();modified=before
    for old,new in edits:
        if modified.count(old)!=1:raise SystemExit('nonunique mutation '+name+': '+old)
        modified=modified.replace(old,new)
    temporary=target.with_suffix('.mutation');temporary.write_text(modified);temporary.replace(target)
    r=run(name,'go');results.append(r);temporary.write_text(before);temporary.replace(target)
    if r['returncode']==0 or not r['failing_tests'] or r['limit_exceeded']:raise SystemExit('fault not detected behaviorally: '+name)
r=run('restored','go');results.append(r)
if r['returncode'] or not r['passing_tests']:raise SystemExit('restored control failed')
for p,want in original.items():
    if digest(root/p)!=want:raise SystemExit('working source changed '+p)
summary=dict(scope='S5.1 offline baseline and lab manifest',faults=len(mutations),results=results,source_sha256=original,source_unchanged=True,limits=dict(seconds=60,family_rss_bytes=1073741824,sequential=True))
(root/'backend/docs/mcp-x64dbg-baseline-mutations.json').write_text(json.dumps(summary,indent=2)+'\n')
with (root/'backend/docs/mcp-x64dbg-baseline-mutation-tests.jsonl').open('w') as stream:
    for r in results:stream.write(json.dumps(r)+'\n')
