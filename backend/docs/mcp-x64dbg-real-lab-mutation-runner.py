#!/usr/bin/env python3
"""Run bounded real-lab regressions against isolated source faults."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[2]
SCRATCH = ROOT/'.s52-work'
WORK = Path(tempfile.mkdtemp(prefix='lab-faults-', dir=SCRATCH))
RUNTIME = ROOT/'integrations/x64dbg/.local/rea-lab'
shutil.copytree(ROOT/'backend', WORK/'backend', copy_function=os.link)
shutil.copytree(RUNTIME, WORK/'rea', copy_function=os.link, symlinks=True, ignore=shutil.ignore_patterns('node_modules','dist','.turbo','coverage'))
(WORK/'rea/node_modules').symlink_to(RUNTIME/'node_modules', target_is_directory=True)
(WORK/'rea/dist').symlink_to(RUNTIME/'dist', target_is_directory=True)
shutil.copytree(ROOT/'frontend', WORK/'frontend', copy_function=os.link, symlinks=True, ignore=shutil.ignore_patterns('node_modules','dist','coverage','test-results','.turbo'))
(WORK/'frontend/node_modules').symlink_to(ROOT/'frontend/node_modules', target_is_directory=True)
(WORK/'integrations/x64dbg').mkdir(parents=True)
shutil.copyfile(ROOT/'integrations/x64dbg/lab.pending.json', WORK/'integrations/x64dbg/lab.pending.json')
logs=SCRATCH/'fault-output';logs.mkdir(exist_ok=True)
env=dict(os.environ,GOTOOLCHAIN='local',GOENV='off',GOMAXPROCS='2',GOMEMLIMIT='384MiB',GOPATH=str(SCRATCH/'go-work'),GOCACHE=str(SCRATCH/'go-cache'),GOTMPDIR=str(SCRATCH/'tmp'),TMPDIR=str(SCRATCH/'tmp'))
go=str(SCRATCH/'toolchains/go/bin/go')
selection='Test(Operator_PrepareQualification|Invocation_InvokeMockTool_DeniesRealLab|Deployment_OpenDeployment_AdmitsExplicitRealLab|Policy_Restrict|MCP_GetCustomExecutor_RejectsConstructor|MCPREA_RunREALab|Main_Run|Profile_PinnedProfile|Manifest_Inspect)'
commands={
 'go_mcp':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run',selection,'./pkg/mcp/...'],
 'go_tools':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run',selection,'./pkg/tools'],
 'go_providers':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run',selection,'./pkg/providers'],
 'go_state':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run',selection,'./cmd/mcpstate'],
 'go_profile':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run',selection,'./internal/reaqual'],
 'go_manifest':[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run',selection,'./internal/x64dbgqual'],
 'rea':['node','node_modules/vitest/vitest.mjs','run','src/providers/x64dbg/parseX64dbgObservation.test.ts','src/providers/x64dbg/X64dbgObservationAdapter.test.ts','src/main/X64dbgLabRuntime.test.ts','--reporter=json'],
 'frontend':['node','node_modules/vitest/vitest.mjs','run','src/features/flows/mcp/flow-mcp.test.tsx','--reporter=json'],
 'prepare':['python3','integrations/x64dbg/prepare_lab_test.py'],
}
shutil.copytree(ROOT/'integrations/rea',WORK/'integrations/rea',symlinks=True,copy_function=os.link)
for name in ['prepare_lab.py','prepare_lab_test.py','catalog-approvals.json']:
 shutil.copyfile(ROOT/'integrations/x64dbg'/name,WORK/'integrations/x64dbg'/name)
(WORK/'integrations/x64dbg/.local').symlink_to(ROOT/'integrations/x64dbg/.local',target_is_directory=True)
M='backend/pkg/mcp/qualification.go';D='backend/pkg/mcp/disclosure/policy.go';P='backend/pkg/providers/mcp_rea.go';T='backend/pkg/tools/mcp.go';I='backend/pkg/mcp/invocation.go';S='rea/src/providers/x64dbg/parseX64dbgObservation.ts';L='rea/src/main/X64dbgLabRuntime.ts'
faults=[
 ('run_lock_blocked','rea',S,[('running ? "running" : "paused"','running ? "running" : status === "LOCKED" ? "locked" : "paused"')]),
 ('contradictory_running_flag_allowed','rea',S,[('if (values.get("isRunning") !== String(running))','if (false && values.get("isRunning") !== String(running))')]),
 ('appended_state_conflict_ignored','rea',S,[('extra.state !== null && extra.state !== state','false && extra.state !== null && extra.state !== state')]),
 ('plaintext_ack_optional','rea',L,[('acknowledge_plaintext_lab: z.literal(true)','acknowledge_plaintext_lab: z.boolean()')]),
 ('shared_hop_credential_allowed','rea',L,[('=== token','=== token && false')]),
 ('readable_private_credential_allowed','rea',L,[('(info.mode & 0o077) !== 0','false')]),
 ('lab_profile_not_recognized','go_mcp',M,[('profile == REAMockProfile || profile == REALabProfile','profile == REAMockProfile')]),
 ('lab_disclosure_denied','go_mcp',D,[(' || profile == "rea_lab"','')]),
 ('foreign_profile_accepted_by_lab_runner','go_providers',P,[('policy.Profile() != profile ||','')]),
 ('lab_report_labeled_mock','go_providers',P,[('Scope: profile','Scope: mcp.REAMockProfile')]),
 ('lab_execution_uses_mock_flag','go_tools',T,[('cfg.MockExecution && inventory.DisclosureProfile == mcp.REALabProfile','false && cfg.MockExecution && inventory.DisclosureProfile == mcp.REALabProfile')]),
 ('mock_entry_dispatches_lab','go_mcp',I,[('if lab {','if false && lab {')]),
 ('wrong_lab_source_profile_selected','go_profile','backend/internal/reaqual/profile.go',[('json.Unmarshal(labProfileJSON, &p)','json.Unmarshal(auditProfileJSON, &p)')]),
 ('wrong_northbound_path_accepted','go_manifest','backend/internal/x64dbgqual/manifest.go',[('[]string{"/mcp", "/"}[i]','"/"')]),
 ('invalid_state_initializer_exits_zero','go_state','backend/cmd/mcpstate/main.go',[('return 2','return 0')]),
 ('mock_readiness_accepted_for_real_ui','frontend','frontend/src/features/flows/mcp/flow-mcp.tsx',[("lab ? 'rea_lab_ready'", "lab ? 'rea_mock_ready'")]),
]
faults.extend([
 ('preparation_uses_wrong_route','prepare','integrations/x64dbg/prepare_lab.py',[("f'http://127.0.0.1:{args.port}/mcp'","f'http://127.0.0.1:{args.port}/'")]),
 ('preparation_widens_roles','prepare','integrations/x64dbg/prepare_lab.py',[("'roles': ['pentester']","'roles': ['pentester', 'coder']")]),
])
source_paths=[ROOT/p for p in sorted({path.replace('rea/','integrations/x64dbg/.local/rea-lab/',1) if path.startswith('rea/') else path for _,_,path,_ in faults})]
original={str(p.relative_to(ROOT)):hashlib.sha256(p.read_bytes()).hexdigest() for p in source_paths}

def run(name,kind):
 path=logs/(name+'.log');start=time.monotonic();peak=0;exceeded=None;known=set()
 with path.open('w')as output:
  command=commands[kind].copy()
  if kind in ['rea','frontend']:command.append('--outputFile='+str(logs/(name+'.json')))
  process=subprocess.Popen(command,cwd=WORK/('backend' if kind.startswith('go_') else (kind if kind!='prepare' else '.')),env=env,stdout=output,stderr=subprocess.STDOUT,start_new_session=True)
  while process.poll()is None:
   table={}
   for entry in Path('/proc').iterdir():
    if not entry.name.isdigit():continue
    try:
     value=(entry/'stat').read_text();fields=value[value.rfind(')')+2:].split();table[int(entry.name)]=(int(fields[1]),int(fields[2]),int(fields[21])*4096)
    except (OSError,ValueError):pass
   family={process.pid}|(known&table.keys())
   while True:
    found=family|{pid for pid,(parent,group,_)in table.items()if parent in family or group==process.pid}
    if found==family:break
    family=found
   known|=family;rss=sum(value[2]for pid,value in table.items()if pid in family);peak=max(peak,rss)
   if rss>1073741824 or time.monotonic()-start>60:
    exceeded='family_rss'if rss>1073741824 else'deadline'
    for pid in family:
     try:os.kill(pid,signal.SIGKILL)
     except ProcessLookupError:pass
    break
   time.sleep(.05)
  code=process.wait()
 text=path.read_text();failed=[];passed=0
 if kind.startswith('go_'):
  for line in text.splitlines():
   try:e=json.loads(line)
   except ValueError:continue
   if e.get('Test')and e.get('Action')=='fail':failed.append(e['Test'])
   if e.get('Test')and e.get('Action')=='pass':passed+=1
 elif kind=='prepare':
  import re
  failed=re.findall(r'(?:FAIL|ERROR): (test_[^ ]+)',text)
  passed=1 if '\nOK\n' in text else 0
 else:
  json_start=text.find('{"numTotalTestSuites"')
  report_file=logs/(name+'.json')
  if report_file.exists() or json_start>=0:
   try:
    data=json.loads(report_file.read_text()) if report_file.exists() else json.JSONDecoder().raw_decode(text[json_start:])[0]
    passed=data['numPassedTests']
    for suite in data['testResults']:
     for case in suite['assertionResults']:
      if case['status']=='failed':failed.append(case['fullName'])
   except (ValueError,KeyError):pass
 result={'name':name,'kind':kind,'returncode':code,'seconds':round(time.monotonic()-start,3),'peak_family_rss_bytes':peak,'limit_exceeded':exceeded,'failing_tests':failed,'passing_tests':passed,'output_sha256':hashlib.sha256(path.read_bytes()).hexdigest()}
 print(json.dumps(result),flush=True);return result

results=[]
for kind in commands:
 r=run('baseline_'+kind,kind);results.append(r)
 if r['returncode']or not r['passing_tests']:raise SystemExit('Baseline failed: '+kind)
for name,kind,relative,edits in faults:
 target=WORK/relative;before=target.read_text();modified=before
 for old,new in edits:
  count=modified.count(old)
  if count!=1 and not(name=='invalid_state_initializer_exits_zero'and count>0):raise SystemExit('Ambiguous fault: '+name+' '+str(count))
  modified=modified.replace(old,new,1)
 replacement=target.with_suffix('.fault');replacement.write_text(modified);replacement.replace(target)
 try:r=run(name,kind);results.append(r)
 finally:replacement.write_text(before);replacement.replace(target)
 if not r['returncode']or not r['failing_tests']or r['limit_exceeded']:raise SystemExit('Fault not detected behaviorally: '+name)
for kind in commands:
 r=run('restored_'+kind,kind);results.append(r)
 if r['returncode']or not r['passing_tests']:raise SystemExit('Restored control failed: '+kind)
for name,want in original.items():
 if hashlib.sha256((ROOT/name).read_bytes()).hexdigest()!=want:raise SystemExit('Working source changed: '+name)
summary={'faults':len(faults),'results':results,'source_unchanged':True,'source_sha256':original,'limits':{'sequential':True,'seconds':60,'family_rss_bytes':1073741824}}
(ROOT/'backend/docs/mcp-x64dbg-real-lab-mutations.json').write_text(json.dumps(summary,indent=2)+'\n')
