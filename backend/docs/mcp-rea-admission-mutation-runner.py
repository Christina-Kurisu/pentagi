import os,sys,json,time,shutil,tempfile,subprocess,signal,hashlib
from pathlib import Path
repo=Path('/home/awkwardly/Projects/modified_source/pentagi');runtime=repo/'.s42-work/rea'
work=Path(tempfile.mkdtemp(prefix='mutants-',dir=repo/'.s42-work'))
shutil.copytree(repo/'backend',work/'backend',symlinks=True,copy_function=os.link)
shutil.copytree(runtime,work/'rea',symlinks=True,copy_function=os.link,ignore=shutil.ignore_patterns('node_modules','dist','skills','.cache','.turbo'))
(work/'rea/node_modules').symlink_to(runtime/'node_modules',target_is_directory=True)
paths=[p for d in ['backend/internal/reaqual','backend/pkg/mcp','integrations/rea'] for p in (repo/d).rglob('*') if p.is_file()]
def hashes():return {str(p.relative_to(repo)):hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
before=hashes()
env=os.environ|{'GOTOOLCHAIN':'local','GOMAXPROCS':'2','GOCACHE':str(repo/'.s42-work/go-cache'),'GOPATH':'/tmp/pentagi-go-work','PENTAGI_REA_NODE':'/tmp/pentagi-rea-node/node-v24.22.1-linux-x64/bin/node','PENTAGI_REA_INTEGRATED_ROOT':str(runtime),'PENTAGI_REA_RUNTIME_ROOT':'/tmp/pentagi-rea-s41','TMPDIR':str(repo/'.s42-work/tmp'),'GOTMPDIR':str(repo/'.s42-work/tmp'),'PATH':'/tmp/pentagi-rea-npm/node_modules/.bin:/tmp/pentagi-rea-node/node-v24.22.1-linux-x64/bin:'+os.environ['PATH']}
for key in ['PENTAGI_REA_REPORT','PENTAGI_REA_INTEGRATED_REPORT']:env.pop(key,None)
gocmd=['/tmp/pentagi-go-toolchain/go/bin/go','test','-p','1','-race','-tags','rea','-json','-count=1','-timeout=40s','./internal/reaqual']
nodecmd=[env['PENTAGI_REA_NODE'],'node_modules/vitest/vitest.mjs','run','--project','adapters','--maxWorkers','1','src/server/http/integratedAdmission.test.ts','--reporter=json']
limit=1073741824;outdir=repo/'.s42-work/mutation-output';outdir.mkdir(exist_ok=True)
def run(name,kind):
 out=outdir/(name+'.log');start=time.monotonic();peak=0;reason=None
 cmd=nodecmd if kind=='rea' else gocmd
 native_report=work/'rea/.vitest/json/output.json'
 if kind=='rea':native_report.unlink(missing_ok=True)
 with out.open('w') as f:
  proc=subprocess.Popen(cmd,cwd=work/('rea' if kind=='rea' else 'backend'),env=env,stdout=f,stderr=subprocess.STDOUT,start_new_session=True)
  while proc.poll() is None:
   processes={}
   for p in Path('/proc').iterdir():
    if not p.name.isdigit():continue
    try:
     stat=(p/'stat').read_text();items=stat[stat.rfind(')')+2:].split();processes[int(p.name)]=(int(items[1]),int(items[2]),int(items[21])*4096)
    except (FileNotFoundError,ProcessLookupError,PermissionError,ValueError):pass
   family={proc.pid}
   while True:
    enlarged=family|{pid for pid,(ppid,pgid,rss) in processes.items() if ppid in family or pgid==proc.pid}
    if enlarged==family:break
    family=enlarged
   rss=sum(values[2] for pid,values in processes.items() if pid in family);peak=max(peak,rss)
   if rss>limit or time.monotonic()-start>60:
    reason='rss' if rss>limit else 'timeout'
    for pid in family:
     try:os.kill(pid,signal.SIGKILL)
     except ProcessLookupError:pass
    break
   time.sleep(.05)
  rc=proc.wait()
 failures=[];passes=[]
 raw=out.read_text()
 if kind=='rea':
  try:
   data=json.loads(native_report.read_text())
   shutil.copyfile(native_report,outdir/(name+'.json'))
   for suite in data['testResults']:
    for test in suite['assertionResults']:
     if test['status']=='failed':failures.append(test['fullName'])
     if test['status']=='passed':passes.append(test['fullName'])
  except (ValueError,KeyError):pass
 else:
  for line in raw.splitlines():
   try:x=json.loads(line)
   except ValueError:continue
   if x.get('Test') and x.get('Action')=='fail':failures.append(x['Test'])
   if x.get('Test') and x.get('Action')=='pass':passes.append(x['Test'])
 result={'name':name,'kind':kind,'command':cmd,'returncode':rc,'seconds':round(time.monotonic()-start,3),'peak_family_rss_bytes':peak,'limit_exceeded':reason,'failing_tests':failures,'passing_tests':passes,'output_sha256':hashlib.sha256(out.read_bytes()).hexdigest(),'native_report_sha256':hashlib.sha256(native_report.read_bytes()).hexdigest() if kind=='rea' and native_report.exists() else None}
 print(json.dumps({k:v for k,v in result.items() if k not in ['command','passing_tests','output_sha256']}),flush=True);return result
mutations=[
 ('exact_64bit_ids_refused','rea','src/server/http/integratedAdmission.ts','BigInt(value) <= maximum','Number.isSafeInteger(Number(value)) && BigInt(value) <= maximum'),
 ('integrated_bind_guard_omitted','rea','src/server/http/serveStreamableHttp.ts','!isLoopbackAddress(normalizeHttpHostname(host) ?? "")','false'),
 ('tenant_contract_widened','rea','src/server/http/integratedAdmission.ts','/^[a-z][a-z0-9_]{0,31}$/u','/^[A-Za-z][A-Za-z0-9_-]{0,31}$/u'),
 ('credential_comparison_bypassed','rea','src/server/http/integratedAdmission.ts','!timingSafeEqual(received, this.credentialDigest)','false && !timingSafeEqual(received, this.credentialDigest)'),
 ('flow_binding_bypassed','rea','src/server/http/integratedAdmission.ts','if (request.headers.get(name) !== value)','if (name !== "X-Pentagi-Flow" && request.headers.get(name) !== value)'),
 ('generation_binding_bypassed','rea','src/server/http/integratedAdmission.ts','if (request.headers.get(name) !== value)','if (name !== "X-Pentagi-Generation" && request.headers.get(name) !== value)'),
 ('listener_admission_bypassed','rea','src/server/http/serveStreamableHttp.ts','if (denied !== undefined) return local(denied);','if (false && denied !== undefined) return local(denied);'),
 ('response_attestation_omitted','rea','src/server/http/integratedAdmission.ts','headers.set(name, value);','headers.delete(name);'),
 ('duplicate_credentials_collapsed','rea','src/server/http/serveStreamableHttp.ts','joinDuplicateHeaders: admission !== undefined','joinDuplicateHeaders: false'),
 ('file_privacy_ignored','rea','src/server/http/integratedAdmission.ts','(stat.mode & 0o077) !== 0','false && (stat.mode & 0o077) !== 0'),
 ('blank_configuration_disables_gate','rea','src/server/http/integratedAdmission.ts','if (path === undefined) return ok(undefined);','if (path === undefined || path === "") return ok(undefined);'),
 ('integrated_source_gate_ignored','go','internal/reaqual/integrated_linux.go','if err := p.VerifyInputs(ctx, root); err != nil {','if err := p.VerifyInputs(ctx, root); false && err != nil {'),
 ('relative_configuration_accepted','go','internal/reaqual/host_linux.go','if !filepath.IsAbs(configuration) {','if false && !filepath.IsAbs(configuration) {'),
 ('integrated_profile_revision_corrupted','go','internal/reaqual/testdata/integrated-profile.json','+ fixed-owner-v1','+ fixed-owner-v2'),
 ('integrated_mode_not_forwarded','go','internal/reaqual/host_linux.go','REA_MCP_INTEGRATED_FILE=','UNKNOWN_MCP_INTEGRATED_FILE='),
 ('application_activation_claimed','go','internal/reaqual/integrated_linux.go','report.Activation, report.NativeReadiness = "disabled", "unverified"','report.Activation, report.NativeReadiness = "enabled", "unverified"'),
]
results={'scope':'S4.2','date':'2026-12-08','mutation_limits':{'seconds':60,'family_rss_bytes':limit,'sequential':True,'process_family':'test group and recursive descendants, including separately owned REA process groups','copy_ownership':'throwaway hardlink copies; edited files are replaced atomically to preserve original inodes','tree':str(work)},'source_sha256':before,'mutations':[]}
report=repo/'.s42-work/mutations.json'
def save():report.write_text(json.dumps(results,indent=2)+'\n')
for kind in ['rea','go']:
 results[kind+'_baseline']=run(kind+'_baseline',kind);save()
 if results[kind+'_baseline']['returncode']!=0 or not results[kind+'_baseline']['passing_tests']:sys.exit('baseline failed')
for name,kind,rel,old,new in mutations:
 p=work/('rea' if kind=='rea' else 'backend')/rel;s=p.read_text();count=s.count(old)
 if count!=1:sys.exit(f'{name}: expected 1 site, found {count}')
 def write(text):
  tmp=p.with_name(p.name+'.replacement');tmp.write_text(text);os.replace(tmp,p)
 try:
  write(s.replace(old,new));r=run(name,kind);r['mutated_source']=rel;r['edit']={'old':old,'new':new};results['mutations'].append(r)
 finally:write(s)
 save()
 if r['returncode']==0 or not r['failing_tests'] or r['limit_exceeded']:sys.exit(f'{name}: no bounded failing test proof')
for kind in ['rea','go']:
 results[kind+'_restored']=run(kind+'_restored',kind)
results['sources_unchanged']=before==hashes();save()
if not results['sources_unchanged'] or any(results[k+'_restored']['returncode']!=0 for k in ['rea','go']):sys.exit('restored/integrity failed')
print('SWEEP PASSED',flush=True)
