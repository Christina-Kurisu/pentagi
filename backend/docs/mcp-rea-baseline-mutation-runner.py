import os,sys,json,time,shutil,tempfile,subprocess,signal,hashlib
from pathlib import Path
repo=Path('/home/awkwardly/Projects/modified_source/pentagi')
work=Path(tempfile.mkdtemp(prefix='pentagi-s41-mutants-'))
shutil.copytree(repo/'backend',work/'backend',symlinks=True,ignore=shutil.ignore_patterns('log.json'))
paths=[p for d in ['internal/reaqual','pkg/mcp','internal/mcptest'] for p in (repo/'backend'/d).rglob('*') if p.is_file()]
def hashes():return {str(p.relative_to(repo)):hashlib.sha256(p.read_bytes()).hexdigest() for p in paths}
before=hashes()
env=os.environ|{'GOTOOLCHAIN':'local','GOCACHE':'/tmp/pentagi-go-cache','GOPATH':'/tmp/pentagi-go-work','PENTAGI_REA_NODE':'/tmp/pentagi-rea-node/node-v24.22.1-linux-x64/bin/node','PENTAGI_REA_RUNTIME_ROOT':'/tmp/pentagi-rea-s41'}
env.pop('PENTAGI_REA_REPORT',None)
cmd=['/tmp/pentagi-go-toolchain/go/bin/go','test','-p','1','-race','-tags','rea','-json','-count=1','-timeout=40s','-run','TestProfile_|TestHost_|TestQualifier_|TestHTTP_CallTool_ContainsTransportFailuresWithoutReplay']
packages=['./internal/reaqual','./pkg/mcp']
limit=1073741824
outdir=Path('/tmp/pentagi-s41-mutation-output');outdir.mkdir(exist_ok=True)
def run(name,selected):
 out=outdir/(name+'.jsonl');start=time.monotonic();peak=0;reason=None
 with out.open('w') as f:
  proc=subprocess.Popen(selected,cwd=work/'backend',env=env,stdout=f,stderr=subprocess.STDOUT,start_new_session=True)
  while proc.poll() is None:
   processes={}
   for p in Path('/proc').iterdir():
    if not p.name.isdigit():continue
    try:
     stat=(p/'stat').read_text();items=stat[stat.rfind(')')+2:].split()
     processes[int(p.name)]=(int(items[1]),int(items[2]),int(items[21])*4096)
    except (FileNotFoundError,ProcessLookupError,PermissionError,ValueError):pass
   family={proc.pid}
   while True:
    enlarged=family|{pid for pid,(ppid,pgid,rss) in processes.items() if ppid in family or pgid==proc.pid}
    if enlarged==family:break
    family=enlarged
   rss=sum(values[2] for pid,values in processes.items() if pid in family)
   peak=max(peak,rss)
   if rss>limit or time.monotonic()-start>60:
    reason='rss' if rss>limit else 'timeout'
    for pid in family:
     try:os.kill(pid,signal.SIGKILL)
     except ProcessLookupError:pass
    break
   time.sleep(.05)
  rc=proc.wait()
 events=[]
 for line in out.read_text().splitlines():
  try:events.append(json.loads(line))
  except ValueError:pass
 fails=[e.get('Test') for e in events if e.get('Action')=='fail' and e.get('Test')]
 result={'name':name,'command':selected,'returncode':rc,'seconds':round(time.monotonic()-start,3),'peak_family_rss_bytes':peak,'limit_exceeded':reason,'failing_tests':fails,'output_sha256':hashlib.sha256(out.read_bytes()).hexdigest()}
 print(json.dumps({k:v for k,v in result.items() if k not in ['command','output_sha256']}),flush=True)
 return result
mutations=[
 ('source_digest_ignored','internal/reaqual/profile.go','hex.EncodeToString(digest.Sum(nil)) != pin.SHA256','false && hex.EncodeToString(digest.Sum(nil)) != pin.SHA256','./internal/reaqual'),
 ('tree_digest_ignored','internal/reaqual/profile.go','hex.EncodeToString(sum[:]) != pin.SHA256','false && hex.EncodeToString(sum[:]) != pin.SHA256','./internal/reaqual'),
 ('source_gate_ignored','internal/reaqual/qualifier_linux.go','if err := p.VerifyInputs(ctx, root); err != nil {','if err := p.VerifyInputs(ctx, root); false && err != nil {','./internal/reaqual'),
 ('foreign_endpoint_accepted','internal/reaqual/host_linux.go','ip.IsLoopback()','ip.IsValid()','./internal/reaqual'),
 ('reaping_omitted','internal/reaqual/host_linux.go','_ = h.command.Wait()','_ = error(nil)','./internal/reaqual'),
 ('activation_claimed','internal/reaqual/qualifier_linux.go','report.Activation = "disabled"','report.Activation = "enabled"','./internal/reaqual'),
 ('wrong_fixture_size','internal/reaqual/qualifier_linux.go','node.Size == 61','node.Size == 62','./internal/reaqual'),
 ('catalog_failure_admitted','internal/reaqual/qualifier_linux.go','if _, err := client.RefreshCatalog(ctx, mcp.CatalogOptions{Profile: mcp.PortableObjectV1}); err != nil {','if _, err := client.RefreshCatalog(ctx, mcp.CatalogOptions{Profile: mcp.PortableObjectV1}); false && err != nil {','./internal/reaqual'),
 ('anonymous_auth_granted','internal/reaqual/qualifier_linux.go','Gate{Reason: "anonymous_initialize_accepted"}','Gate{Qualified: true, Reason: "anonymous_initialize_accepted"}','./internal/reaqual'),
 ('profile_revision_corrupted','internal/reaqual/testdata/profile.json','e77c419922491173d9566151d8a949d2f3a12a97','e77c419922491173d9566151d8a949d2f3a12a90','./internal/reaqual'),
 ('operation_replayed','pkg/mcp/http.go','response, err := t.base.RoundTrip(clone)','if sent.Method == "tools/call" {\n extra := clone.Clone(ctx); extra.Body, _ = request.GetBody(); reply, _ := t.base.RoundTrip(extra); if reply != nil { reply.Body.Close() }\n}\nresponse, err := t.base.RoundTrip(clone)','./pkg/mcp'),
]
results={'date':'2026-12-08','scope':'S4.1 real REA qualification baseline','mutation_limits':{'seconds':60,'family_rss_bytes':limit,'sequential':True,'throwaway_tree':str(work),'note':'RSS includes the Go process group and recursively discovered descendants, including separately owned REA process groups.'},'source_sha256':before,'mutations':[]}
report=Path('/tmp/pentagi-s41-mutations.json')
def save():report.write_text(json.dumps(results,indent=2)+'\n')
results['baseline']=run('baseline',cmd+packages)
if results['baseline']['returncode']!=0:save();sys.exit('baseline failed')
for name,rel,old,new,package in mutations:
 p=work/'backend'/rel;s=p.read_text();count=s.count(old)
 if count!=1:sys.exit(f'{name}: expected 1 site, found {count}')
 try:
  p.write_text(s.replace(old,new));r=run(name,cmd+[package]);r['mutated_source']=rel;r['sites']=count;r['edit']={'old':old,'new':new};results['mutations'].append(r)
 finally:p.write_text(s)
 save()
 if r['returncode']==0 or not r['failing_tests'] or r['limit_exceeded']:sys.exit(f'{name}: no bounded failing test proof')
results['restored']=run('restored',cmd+packages)
results['sources_unchanged']=before==hashes()
save()
if results['restored']['returncode']!=0 or not results['sources_unchanged']:sys.exit('restored/integrity failed')
print('SWEEP PASSED',flush=True)
