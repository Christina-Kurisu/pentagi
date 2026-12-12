import os,sys,json,time,shutil,tempfile,subprocess,signal,hashlib
from pathlib import Path
repo=Path.cwd();scratch=repo/'.s44-work';runtime=scratch/'rea';work=Path(tempfile.mkdtemp(prefix='mutants-',dir=scratch))
shutil.copytree(runtime,work/'rea',symlinks=True,copy_function=os.link,ignore=shutil.ignore_patterns('node_modules','.cache','.turbo','.vitest'))
(work/'rea/node_modules').symlink_to(runtime/'node_modules',target_is_directory=True)
shutil.copytree(repo/'backend',work/'backend',symlinks=True,copy_function=os.link)
paths=[p for folder in ['backend/internal/reaqual','integrations/rea','backend/internal/mcptest/testdata'] for p in (repo/folder).rglob('*') if p.is_file()]
def hashes():return {str(p.relative_to(repo)):hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
before=hashes();env=os.environ|{'TMPDIR':str(scratch/'tmp'),'GOTMPDIR':str(scratch/'tmp'),'GOCACHE':str(scratch/'go-cache'),'GOPATH':'/tmp/pentagi-go-work','GOTOOLCHAIN':'local','GOMAXPROCS':'2','PATH':'/tmp/pentagi-rea-npm/node_modules/.bin:/tmp/pentagi-rea-node/node-v24.22.1-linux-x64/bin:'+os.environ['PATH']}
env.pop('PENTAGI_REA_X64DBG_REPORT',None)
node='/tmp/pentagi-rea-node/node-v24.22.1-linux-x64/bin/node'
applicationcmd=[node,'node_modules/vitest/vitest.mjs','run','--project','services','--maxWorkers','1','src/application/DebuggerObservationService.test.ts','--reporter=json']
servercmd=[node,'node_modules/vitest/vitest.mjs','run','--project','adapters','--maxWorkers','1','src/server/createDebuggerObservationServer.test.ts','src/server/contractToolBindings.test.ts','--reporter=json']
compiledcmd=[node,'node_modules/vitest/vitest.mjs','run','--project','mcp-boundary','--maxWorkers','1','tests/boundary/mcp/debuggerSemantic.test.ts','--reporter=json']
go='/tmp/pentagi-go-toolchain/go/bin/go'
gocmd=[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run','TestProfile_','./internal/reaqual']
env['PENTAGI_REA_SEMANTIC_GO_TEST']=str(work/'semantic.test')
env['NODE_OPTIONS']='--max-old-space-size=384'
env.pop('PENTAGI_REA_SEMANTIC_GO_REPORT',None)
env.pop('PENTAGI_REA_SEMANTIC_REPORT',None)
golivecmd=['/bin/bash','-c',go+' test -p 1 -race -tags rea -c -o "$PENTAGI_REA_SEMANTIC_GO_TEST" ./internal/reaqual && cd ../rea && '+ ' '.join(compiledcmd)]
commands={'application':applicationcmd,'server':servercmd,'compiled':compiledcmd,'go':gocmd,'golive':golivecmd};limit=1073741824
outdir=scratch/'mutation-output';outdir.mkdir(exist_ok=True)
def run(name,kind):
 out=outdir/(name+'.log');native=work/'rea/.vitest/json/output.json'
 if kind!='go':native.unlink(missing_ok=True)
 if kind=='compiled':shutil.copy2(scratch/'semantic.test',work/'semantic.test')
 start=time.monotonic();peak=0;reason=None
 with out.open('w') as f:
  proc=subprocess.Popen(commands[kind],cwd=work/('backend' if kind in ['go','golive'] else 'rea'),env=env,stdout=f,stderr=subprocess.STDOUT,start_new_session=True)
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
 failed=[];passed=[]
 if kind=='go':
  for line in out.read_text().splitlines():
   try:event=json.loads(line)
   except ValueError:continue
   if event.get('Test') and event.get('Action')=='fail':failed.append(event['Test'])
   if event.get('Test') and event.get('Action')=='pass':passed.append(event['Test'])
 else:
  if native.exists():
   data=json.loads(native.read_text());shutil.copyfile(native,outdir/(name+'.json'))
   for suite in data['testResults']:
    for test in suite['assertionResults']:
     if test['status']=='failed':failed.append(test['fullName'])
     if test['status']=='passed':passed.append(test['fullName'])
 result={'name':name,'kind':kind,'command':commands[kind],'returncode':rc,'seconds':round(time.monotonic()-start,3),'peak_family_rss_bytes':peak,'limit_exceeded':reason,'failing_tests':failed,'passing_tests':passed,'output_sha256':hashlib.sha256(out.read_bytes()).hexdigest(),'native_report_sha256':hashlib.sha256(native.read_bytes()).hexdigest() if kind!='go' and native.exists() else None}
 print(json.dumps({k:v for k,v in result.items() if k not in ['passing_tests','command']}),flush=True);return result
A='src/application/DebuggerObservationService.ts';C='src/contracts/debuggerObservationContracts.ts';B='src/server/contractToolBindings.ts';S='src/server/serviceToolBindings.ts'
mutations=[
 ('original_raw_discarded','application',A,[('rawResult: scoped.observation.rawResult','rawResult: null')]),
 ('authority_promoted','application',A,[('authority: "external-service"','authority: "shipped-artifact"')]),
 ('parent_sources_discarded','application',A,[('evidenceLinks: sources','evidenceLinks: []')]),
 ('parent_confidence_promoted','application',A,[('confidence: "derived"','confidence: "observed"')]),
 ('source_raw_discarded','application',A,[('rawResult: observation.rawResult','rawResult: null')]),
 ('capture_occurrence_collapsed','application',A,[('const capture = randomUUID();','const capture = "one-capture";')]),
 ('partial_failure_not_retained','application',A,[('error.retainPartialObservation(evidence)','error.retainPartialObservation({ kind: "omitted-observation", reason: "recovery-input-invalid" })')]),
 ('failure_original_diagnostics_lost','application',A,[('rawResult: error.diagnostics ?? null','rawResult: null')]),
 ('paging_skips_code_unit','application',A,[('part.slice(start, start + remaining)','part.slice(start + 1, start + remaining)')]),
 ('paging_continuation_ends_early','application',A,[('next_offset: more ? offset + text.length : null','next_offset: null')]),
 ('tool_inputs_not_strict','server',C,[('const inputSchema = z.strictObject({});','const inputSchema = z.object({});')]),
 ('paging_id_bounds_ignored','server',C,[('value.length >= 1 && value.length <= 128','true')]),
 ('paging_offset_bounds_ignored','server',C,[('Number.isSafeInteger(value) && value >= 0','true')]),
 ('paging_limit_bounds_ignored','server',C,[('Number.isSafeInteger(value) && value >= 1 && value <= 16384','true')]),
 ('event_drain_marked_idempotent','server',C,[('idempotent: false','idempotent: true')]),
 ('named_status_routes_to_modules','server',S,[('service.status(options.signal)','service.modules(options.signal)')]),
 ('local_registry_ignored','server',B,[('localEntries.get(name)','toolContractEntry(name)')]),
 ('duplicate_local_names_accepted','server',B,[('if (localEntries !== undefined && localEntries.size !== contracts?.length)','if (false && localEntries !== undefined && localEntries.size !== contracts?.length)')]),
 ('unbound_local_name_accepted','server',B,[('if (unbound.length > 0)','if (false && unbound.length > 0)')]),
 ('compiled_original_raw_discarded','compiled','dist/application/DebuggerObservationService.js',[('rawResult: scoped.observation.rawResult','rawResult: null')]),
 ('semantic_profile_revision_changed','go','internal/reaqual/testdata/semantic-profile.json',[('+ debugger-semantic-v1','+ debugger-semantic-v2')]),
 ('go_native_readiness_promoted','golive','internal/reaqual/semantic_linux.go',[('"disabled", "unverified"','"disabled", "verified"')]),
 ('go_denial_audit_lost','golive','internal/reaqual/semantic_linux.go',[('report.Denied = append(report.Denied, label)','report.Denied = append(report.Denied, "wrong-denial")')]),
]
results={'scope':'S4.4','date':'2026-12-08','mutation_limits':{'seconds':60,'family_rss_bytes':limit,'sequential':True,'copy_ownership':'throwaway hardlinks with atomic replacement of every edited file','tree':str(work)},'source_sha256':before,'mutations':[]}
report=scratch/'mutations.json'
def save():report.write_text(json.dumps(results,indent=2)+'\n')
for kind in commands:
 results[kind+'_baseline']=run(kind+'_baseline',kind);save()
 if results[kind+'_baseline']['returncode']!=0 or not results[kind+'_baseline']['passing_tests']:sys.exit('baseline failed')
for name,kind,relative,edits in mutations:
 path=work/('backend' if kind in ['go','golive'] else 'rea')/relative;original=path.read_text();changed=original;sites=[]
 for old,new in edits:
  count=changed.count(old)
  if count==0:sys.exit(f'{name}: mutation site missing: {old}')
  sites.append(count);changed=changed.replace(old,new)
 def write(text):
  temp=path.with_name(path.name+'.replacement');temp.write_text(text);os.replace(temp,path)
 try:
  write(changed);r=run(name,kind);r['mutated_source']=relative;r['edits']=[{'old':a,'new':b,'sites':n} for (a,b),n in zip(edits,sites)];results['mutations'].append(r)
 finally:write(original)
 save()
 if r['returncode']==0 or not r['failing_tests'] or r['limit_exceeded']:sys.exit(f'{name}: no bounded behavioral failure proof')
for kind in commands:results[kind+'_restored']=run(kind+'_restored',kind)
results['sources_unchanged']=before==hashes();save()
if not results['sources_unchanged'] or any(results[k+'_restored']['returncode']!=0 for k in commands):sys.exit('integrity/restored failed')
print('SWEEP PASSED',flush=True)
