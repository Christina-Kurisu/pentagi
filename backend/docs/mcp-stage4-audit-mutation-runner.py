#!/usr/bin/env python3
"""Stage 4 behavioral audit faults, isolated and bounded per process family."""
import hashlib,json,os,shutil,signal,subprocess,sys,tempfile,time
from pathlib import Path
root=Path(__file__).resolve().parents[2]
scratch=root/'.s4-audit-work'
work=Path(tempfile.mkdtemp(prefix='audit-mutants-',dir=scratch))
shutil.copytree(root/'backend',work/'backend',copy_function=os.link)
shutil.copytree(scratch/'rea',work/'rea',copy_function=os.link,ignore=shutil.ignore_patterns('node_modules','dist','.cache','.turbo','.vitest'))
(work/'rea/node_modules').symlink_to(scratch/'rea/node_modules',target_is_directory=True)
(work/'rea/dist').symlink_to(scratch/'rea/dist',target_is_directory=True)
node=str(scratch/'toolchains/node-v24.22.1-linux-x64/bin/node');go=str(scratch/'toolchains/go/bin/go')
env=dict(os.environ,GOTOOLCHAIN='local',GOENV='off',GOMAXPROCS='2',GOMEMLIMIT='192MiB',GOPATH=str(scratch/'go-work'),GOCACHE=str(scratch/'go-cache'),GOTMPDIR=str(scratch/'tmp'),TMPDIR=str(scratch/'tmp'),NODE_OPTIONS='--max-old-space-size=256',HUSKY='0',TURBO_TELEMETRY_DISABLED='1')
for key in list(env):
    if key.startswith('PENTAGI_REA_'):env.pop(key)
output=scratch/'audit-mutation-output';output.mkdir(exist_ok=True)
commands={
'script':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run','^TestMCPREA_','./pkg/providers'],
'admission':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run','TestOperator_PrepareQualification|TestInvocation_InvokeMockTool_Rechecks','./pkg/mcp'],
'profile':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run','^TestProfile_','./internal/reaqual']}
P='backend/pkg/providers/mcp_rea.go';Q='backend/pkg/mcp/qualification.go';I='backend/pkg/mcp/invocation.go'
mutations=[
('graph_check_omitted','script',P,'if err := m.validateGraph(); err != nil {','if err := m.validateGraph(); false && err != nil {'),
('source_raw_not_compared','script',P,'|| !reflect.DeepEqual(record["raw_result"], phase["rawResult"])',''),
('source_context_not_compared','script',P,'!reflect.DeepEqual(record["normalized_result"], expected)','len(expected) == 0'),
('number_tokens_rounded','script',P,'decoder.UseNumber()',''),
('duplicate_record_members_allowed','script',P,'if _, exists := object[name]; exists {','if _, exists := object[name]; exists && depth < 0 {'),
('catalog_schema_guard_omitted','admission',Q,'|| !ValidateREAQualificationSchema(tool.RawName, tool.ProviderSchema)',''),
('incompatible_receive_budget_allowed','admission',Q,'return profile != REAMockProfile || resultBytes >= 10485760','return true'),
('direct_invocation_guard_omitted','admission',I,'if !current || !qualificationCatalog(inventory.DisclosureProfile, catalog) || !qualificationLimits(inventory.DisclosureProfile, config.MaxResultBytes) {','if false && (!current || !qualificationCatalog(inventory.DisclosureProfile, catalog) || !qualificationLimits(inventory.DisclosureProfile, config.MaxResultBytes)) {'),
('opened_file_admission_omitted','native','rea/src/application/JsonInputFile.ts','options.admit?.(stats);',''),
('json_reader_policy_not_forwarded','native','rea/src/application/JsonFiles.ts','        admission,','        undefined,'),
('bundle_policy_not_forwarded','native','rea/src/application/EvidenceBundleFiles.ts','    admission,','    undefined,'),
('wrong_source_profile_returned','profile','backend/internal/reaqual/profile.go','json.Unmarshal(auditProfileJSON, &p)','json.Unmarshal(lifecycleProfileJSON, &p)'),
]
paths=sorted({path for _,_,path,_,_ in mutations}|{'backend/pkg/providers/mcp_rea_test.go','backend/pkg/providers/testdata/mcp_rea.json','backend/pkg/mcp/operator_linux_test.go','backend/pkg/mcp/invocation_linux_test.go','backend/pkg/mcp/fixtures_test.go','backend/internal/reaqual/profile_linux_test.go','rea/src/main/DebuggerObservationRuntime.ts','rea/src/main/DebuggerObservationRuntime.test.ts'})
original={p:hashlib.sha256((work/p).read_bytes()).hexdigest() for p in paths}

def digest(path): return hashlib.sha256(path.read_bytes()).hexdigest()

def run(name, kind):
    log = output / (name + '.log')
    native_report = output / (name + '.json')
    if kind == 'native':
        command = [node,'node_modules/vitest/vitest.mjs','run','--project','adapters','--maxWorkers','1','src/main/DebuggerObservationRuntime.test.ts','--reporter=json','--outputFile',str(native_report)]
    else: command = commands[kind]
    started = time.monotonic(); peak = 0; exceeded = None; known = set()
    with log.open('w') as stream:
        proc = subprocess.Popen(command, cwd=work / ('rea' if kind=='native' else 'backend'), env=env, stdout=stream, stderr=subprocess.STDOUT, start_new_session=True)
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
for kind in ['script','admission','profile','native']:
    result=run('baseline_'+kind,kind);results.append(result)
    if result['returncode'] or not result['passing_tests']:raise SystemExit('baseline failed')
for name,kind,path,old,new in mutations:
    target=work/path;before=target.read_text()
    if before.count(old)!=1:raise SystemExit('nonunique mutation '+name)
    temporary=target.with_suffix('.mutation');temporary.write_text(before.replace(old,new));temporary.replace(target)
    result=run(name,kind);results.append(result)
    temporary.write_text(before);temporary.replace(target)
    if result['returncode']==0 or not result['failing_tests'] or result['limit_exceeded']:raise SystemExit('fault not detected behaviorally: '+name)
for kind in ['script','admission','profile','native']:
    result=run('restored_'+kind,kind);results.append(result)
    if result['returncode'] or not result['passing_tests']:raise SystemExit('restored control failed')
for path,want in original.items():
    source=(scratch/path if path.startswith('rea/') else root/path)
    if digest(source)!=want:raise SystemExit('working source changed '+path)
summary=dict(scope='Stage 4 audit',mutation_limits=dict(seconds=60,family_rss_bytes=1073741824,sequential=True),source_sha256=original,results=results,faults=len(mutations),source_unchanged=True)
(root/'backend/docs/mcp-stage4-audit-mutations.json').write_text(json.dumps(summary,indent=2)+'\n')
with (root/'backend/docs/mcp-stage4-audit-mutation-tests.jsonl').open('w') as stream:
    for result in results:stream.write(json.dumps(result)+'\n')
