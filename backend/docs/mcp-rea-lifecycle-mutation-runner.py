import os,sys,json,time,shutil,tempfile,subprocess,signal,hashlib
from pathlib import Path
repo=Path.cwd();scratch=repo/'.s45-work';runtime=scratch/'rea';work=Path(tempfile.mkdtemp(prefix='mutants-',dir=scratch))
shutil.copytree(runtime,work/'rea',symlinks=True,copy_function=os.link,ignore=shutil.ignore_patterns('node_modules','.cache','.turbo','.vitest'))
(work/'rea/node_modules').symlink_to(runtime/'node_modules',target_is_directory=True)
shutil.copytree(repo/'backend',work/'backend',symlinks=True,copy_function=os.link)
paths=[p for folder in ['backend/internal/reaqual','integrations/rea','backend/internal/mcptest/testdata'] for p in (repo/folder).rglob('*') if p.is_file()]
def hashes():return {str(p.relative_to(repo)):hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
before=hashes();env=os.environ|{'TMPDIR':str(scratch/'tmp'),'GOTMPDIR':str(scratch/'tmp'),'GOCACHE':str(scratch/'go-cache'),'GOPATH':str(scratch/'go-work'), 'GOENV':'off','GOTOOLCHAIN':'local','GOMAXPROCS':'2','PATH':str(scratch/'toolchains/node-v24.22.1-linux-x64/bin')+':'+str(scratch/'toolchains/bin')+':'+os.environ['PATH']}
env.pop('PENTAGI_REA_X64DBG_REPORT',None)
node=str(scratch/'toolchains/node-v24.22.1-linux-x64/bin/node')
go=str(scratch/'toolchains/go/bin/go')
applicationcmd=[node,'node_modules/vitest/vitest.mjs','run','--project','services','--maxWorkers','1','src/application/DebuggerCheckpoint.test.ts','--reporter=json']
runtimecmd=[node,'node_modules/vitest/vitest.mjs','run','--project','adapters','--maxWorkers','1','src/main/DebuggerObservationRuntime.test.ts','--reporter=json']
resourcecmd=[node,'node_modules/vitest/vitest.mjs','run','--project','adapters','--maxWorkers','1','src/server/retainedEvidenceResource.test.ts','--reporter=json']
compiledcmd=[node,'node_modules/vitest/vitest.mjs','run','--project','mcp-boundary','--maxWorkers','1','tests/boundary/mcp/debuggerLifecycle.test.ts','--reporter=json']
gocmd=[go,'test','-p','1','-race','-json','-count=1','-timeout=40s','-run','TestProfile_','./internal/reaqual']
env['NODE_OPTIONS']='--max-old-space-size=384'
for key in ['PENTAGI_REA_LIFECYCLE_REPORT','PENTAGI_REA_SEMANTIC_REPORT','PENTAGI_REA_SEMANTIC_GO_REPORT']:env.pop(key,None)
commands={'application':applicationcmd,'runtime':runtimecmd,'resource':resourcecmd,'compiled':compiledcmd,'go':gocmd};limit=1073741824
outdir=scratch/'mutation-output';outdir.mkdir(exist_ok=True)
def run(name,kind):
 out=outdir/(name+'.log');native=work/'rea/.vitest/json/output.json'
 if kind!='go':native.unlink(missing_ok=True)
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
A='src/application/DebuggerCheckpoint.ts';S='src/application/DebuggerObservationService.ts';R='src/main/DebuggerObservationRuntime.ts';E='src/server/retainedEvidenceResource.ts';C='src/server/EvidenceMcpServerCore.ts'
mutations=[
 ('scope_binding_ignored','application',A,[('!isDeepStrictEqual(scope.normalized_result, { version: 1, binding })','false')]),
 ('source_closure_not_checked','application',A,[('records.some((record) => record.evidence_links.some((id) => !ids.has(id)))','false')]),
 ('checkpoint_original_records_omitted','application',A,[('createImmutableEvidenceBundle([...records, scope], [])','createImmutableEvidenceBundle([scope], [])')]),
 ('nonfresh_restore_allowed','application',S,[('if (this.#used || this.#active !== 0)','if (this.#active !== 0)')]),
 ('active_checkpoint_allowed','application',S,[('if (this.#active !== 0)','if (false && this.#active !== 0)')]),
 ('startup_not_cancelled','runtime',R,[('this.#lifetime.abort(OwnerCancellation.ownerClosed);','void 0;')]),
 ('request_drain_skipped','runtime',R,[('await this.#listener?.prepareShutdown();','void 0;')]),
 ('public_checkpoint_accepted','runtime',R,[('(info.mode & 0o077) !== 0','false')]),
 ('published_receipt_lost_after_cleanup_failure','runtime',R,[('this.#published = {\n              path: this.#checkpointPlan.path,\n              bytes: saved.error.published.bytes,\n            };','this.#published = undefined;')]),
 ('completed_peers_closed_again','runtime',R,[('if (complete) return;','void complete;')]),
 ('receipt_snapshot_aliases_owner','runtime',R,[('checkpoint: this.#published === undefined ? null : { ...this.#published }','checkpoint: this.#published ?? null')]),
 ('checkpoint_publication_skipped','runtime',R,[('if (this.#checkpointPlan !== undefined && this.#published === undefined)','if (false && this.#checkpointPlan !== undefined && this.#published === undefined)')]),
 ('file_scope_sealed_after_failed_save','runtime',R,[('if (!checkpointFailed)','if (true)')]),
 ('checkpoint_selection_not_enforced','runtime',R,[('selected !== undefined &&','false && selected !== undefined &&')]),
 ('closed_state_promoted','runtime',R,[('this.#closed =\n      this.#prepared','this.#closed = true ||\n      this.#prepared')]),
 ('finalization_cancellation_ignored','runtime',R,[('if (signal?.aborted)','if (false && signal?.aborted)')]),
 ('resource_recovery_names_hidden_tool','resource',E,[('recovery?.page(evidenceId) ?? pagingCall(evidenceId)','pagingCall(evidenceId)')]),
 ('resource_recovery_detached_from_owner','resource',C,[('this.evidenceResourceRecovery = recovery','this.evidenceResourceRecovery = undefined')]),
 ('compiled_checkpoint_originals_omitted','compiled','dist/application/DebuggerCheckpoint.js',[('createImmutableEvidenceBundle([...records, scope], [])','createImmutableEvidenceBundle([scope], [])')]),
 ('compiled_startup_observes_without_request','compiled','dist/main/DebuggerObservationRuntime.js',[('const connected = await this.port.connect(joined);','const connected = await this.port.connect(joined); await this.#service.status();')]),
 ('lifecycle_profile_revision_changed','go','internal/reaqual/testdata/lifecycle-profile.json',[('+ debugger-lifecycle-v1','+ debugger-lifecycle-v2')]),
]
results={'scope':'S4.5','date':'2026-12-08','mutation_limits':{'seconds':60,'family_rss_bytes':limit,'sequential':True,'copy_ownership':'throwaway hardlinks with atomic replacement of every edited file','tree':str(work)},'source_sha256':before,'mutations':[]}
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
