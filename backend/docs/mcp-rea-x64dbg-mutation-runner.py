import os,sys,json,time,shutil,tempfile,subprocess,signal,hashlib
from pathlib import Path
repo=Path.cwd();scratch=repo/'.s43-work';runtime=scratch/'rea';work=Path(tempfile.mkdtemp(prefix='mutants-',dir=scratch))
shutil.copytree(runtime,work/'rea',symlinks=True,copy_function=os.link,ignore=shutil.ignore_patterns('node_modules','.cache','.turbo','.vitest'))
(work/'rea/node_modules').symlink_to(runtime/'node_modules',target_is_directory=True)
shutil.copytree(repo/'backend',work/'backend',symlinks=True,copy_function=os.link)
paths=[p for folder in ['backend/internal/reaqual','integrations/rea','backend/internal/mcptest/testdata'] for p in (repo/folder).rglob('*') if p.is_file()]
def hashes():return {str(p.relative_to(repo)):hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
before=hashes();env=os.environ|{'TMPDIR':str(scratch/'tmp'),'GOTMPDIR':str(scratch/'tmp'),'GOCACHE':str(scratch/'go-cache'),'GOPATH':'/tmp/pentagi-go-work','GOTOOLCHAIN':'local','GOMAXPROCS':'2','PATH':'/tmp/pentagi-rea-npm/node_modules/.bin:/tmp/pentagi-rea-node/node-v24.22.1-linux-x64/bin:'+os.environ['PATH']}
env.pop('PENTAGI_REA_X64DBG_REPORT',None)
node='/tmp/pentagi-rea-node/node-v24.22.1-linux-x64/bin/node'
sourcecmd=[node,'node_modules/vitest/vitest.mjs','run','--project','adapters','--maxWorkers','1','src/providers/x64dbg/parseX64dbgObservation.test.ts','src/providers/x64dbg/X64dbgMcpConnection.test.ts','src/providers/x64dbg/X64dbgObservationAdapter.test.ts','--reporter=json']
compiledcmd=[node,'node_modules/vitest/vitest.mjs','run','--project','mcp-boundary','--maxWorkers','1','tests/boundary/mcp/x64dbgObservationAdapter.test.ts','--reporter=json']
gocmd=['/tmp/pentagi-go-toolchain/go/bin/go','test','-p','1','-race','-json','-count=1','-timeout=40s','-run','TestProfile_','./internal/reaqual']
commands={'source':sourcecmd,'compiled':compiledcmd,'go':gocmd};limit=1073741824
outdir=scratch/'mutation-output';outdir.mkdir(exist_ok=True)
def run(name,kind):
 out=outdir/(name+'.log');native=work/'rea/.vitest/json/output.json'
 if kind!='go':native.unlink(missing_ok=True)
 start=time.monotonic();peak=0;reason=None
 with out.open('w') as f:
  proc=subprocess.Popen(commands[kind],cwd=work/('backend' if kind=='go' else 'rea'),env=env,stdout=f,stderr=subprocess.STDOUT,start_new_session=True)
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
P='src/providers/x64dbg/parseX64dbgObservation.ts';C='src/providers/x64dbg/X64dbgMcpConnection.ts';A='src/providers/x64dbg/X64dbgObservationAdapter.ts'
mutations=[
 ('running_reported_paused','source',P,[('running ? "running" : status === "LOCKED" ? "locked" : "paused"','running ? "paused" : status === "LOCKED" ? "locked" : "paused"')]),
 ('tool_error_flag_ignored','source',P,[('if (parsed.data.isError === true)','if (false && parsed.data.isError === true)')]),
 ('duplicate_status_fields_accepted','source',P,[('if (values.has(key))','if (false && values.has(key))')]),
 ('unknown_inventory_claimed_partial','source',P,[('coverage: partial ? "partial" : "unknown"','coverage: "partial"')]),
 ('partial_rows_unmarked','source',P,[('partial = true;','partial = false;')]),
 ('wide_addresses_refused','source',P,[('BigInt(value) <= 0xffffffffffffffffn','Number.isSafeInteger(Number(value)) && BigInt(value) <= 0xffffffffffffffffn')]),
 ('original_replies_discarded','source',P,[('rawResult: raw','rawResult: null')]),
 ('native_allowlist_expanded','source',C,[('const READ_TOOLS = ["GetDebugState", "ListModules"]','const READ_TOOLS = ["GetDebugState", "ListModules", "ExecuteCommand"]')]),
 ('catalog_pagination_omitted','source',C,[('cursor = page.nextCursor;','cursor = undefined;')]),
 ('server_version_unchecked','source',C,[('server.version !== "1.9"','false')]),
 ('protocol_unchecked','source',C,[('this.#transport.protocolVersion !== "2024-11-05"','false')]),
 ('required_reads_unchecked','source',C,[('!names.has("GetDebugState")','false'),('!names.has("ListModules")','false')]),
 ('cursor_cycle_unchecked','source',C,[('cursors.has(cursor)','false && cursors.has(cursor)')]),
 ('read_schema_unchecked','source',C,[('Object.keys(schema.properties ?? {}).length !== 0','false')]),
 ('uncertain_connection_not_sealed','source',C,[('this.seal();','void 0;')]),
 ('transport_credential_not_redacted','source',C,[('.split(token)','.split("not-the-credential")')]),
 ('caller_cancellation_not_forwarded','source',C,[(': AbortSignal.any([this.#lifetime.signal, caller])',': this.#lifetime.signal')]),
 ('cleanup_failure_ignored','source',C,[('if (failures.length !== 0)','if (false && failures.length !== 0)')]),
 ('operator_input_gate_ignored','source',C,[('throw new AnalysisInputError(\n        "The x64dbg observation profile requires','void new AnalysisInputError(\n        "The x64dbg observation profile requires')]),
 ('deadline_multiplied','source',C,[('this.#timeoutMs = options.timeoutMs;','this.#timeoutMs = options.timeoutMs * 10;')]),
 ('paused_state_gate_ignored','source',A,[('before.value.data.state !== "paused"','false')]),
 ('expected_pid_gate_ignored','source',A,[('before.value.data.pid !== this.#expectedPid','false')]),
 ('native_identity_promoted','source',A,[('identity: "unverified"','identity: "verified" as "unverified"')]),
 ('changed_observation_marked_stable','source',A,[('disposition: changed ? "changed" : "observed_unverified"','disposition: "observed_unverified"')]),
 ('normalization_failure_not_sealed','source',A,[('if (!parsed.ok && parsed.error instanceof AnalysisProtocolError)','if (false && !parsed.ok && parsed.error instanceof AnalysisProtocolError)')]),
 ('returned_inventory_lost_on_failure','source',A,[('retained_modules: inventory.value.rawResult','retained_modules: null')]),
 ('compiled_identity_promoted','compiled','dist/providers/x64dbg/X64dbgObservationAdapter.js',[('identity: "unverified"','identity: "verified"')]),
 ('source_profile_revision_corrupted','go','internal/reaqual/testdata/x64dbg-profile.json',[('+ x64dbg-observation-v1','+ x64dbg-observation-v2')]),
]
results={'scope':'S4.3','date':'2026-12-08','mutation_limits':{'seconds':60,'family_rss_bytes':limit,'sequential':True,'copy_ownership':'throwaway hardlinks with atomic replacement of every edited file','tree':str(work)},'source_sha256':before,'mutations':[]}
report=scratch/'mutations.json'
def save():report.write_text(json.dumps(results,indent=2)+'\n')
for kind in commands:
 results[kind+'_baseline']=run(kind+'_baseline',kind);save()
 if results[kind+'_baseline']['returncode']!=0 or not results[kind+'_baseline']['passing_tests']:sys.exit('baseline failed')
for name,kind,relative,edits in mutations:
 path=work/('backend' if kind=='go' else 'rea')/relative;original=path.read_text();changed=original;sites=[]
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
