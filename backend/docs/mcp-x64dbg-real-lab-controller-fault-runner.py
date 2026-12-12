import hashlib,json,os,shutil,signal,subprocess,time
from pathlib import Path
root=Path(__file__).resolve().parents[2];scratch=root/'.s52-work';work=scratch/'controller-fault';shutil.rmtree(work) if work.exists() else None;shutil.copytree(root/'backend',work,copy_function=os.link)
source=work/'pkg/controller/mcp.go';before=source.read_text();old='if lab {\n\t\t\trunner = providers.RunREALab';assert before.count(old)==1
changed=before.replace(old,'if false && lab {\n\t\t\trunner = providers.RunREALab');temporary=source.with_suffix('.fault');temporary.write_text(changed);temporary.replace(source)
env=dict(os.environ,GOTOOLCHAIN='local',GOENV='off',GOMAXPROCS='2',GOMEMLIMIT='192MiB',GOPATH=str(scratch/'go-work'),GOCACHE=str(scratch/'go-cache'),GOTMPDIR=str(scratch/'tmp'),TMPDIR=str(scratch/'tmp'),PENTAGI_REA_WORKFLOW_ENDPOINT='http://127.0.0.1:19094/mcp',PENTAGI_REA_WORKFLOW_TOKEN_FILE=str(root/'integrations/x64dbg/.local/workflow-validation/northbound.token'),PENTAGI_REA_WORKFLOW_SCENARIO='normal')
go=str(scratch/'toolchains/go/bin/go');results=[]
def run(name,args,limit):
 log=scratch/(name+'.log');started=time.monotonic();peak=0;known=set();exceeded=None
 with log.open('w')as f:
  p=subprocess.Popen(args,cwd=work,env=env,stdout=f,stderr=subprocess.STDOUT,start_new_session=True)
  while p.poll()is None:
   table={}
   for path in Path('/proc').iterdir():
    if not path.name.isdigit():continue
    try:v=(path/'stat').read_text();parts=v[v.rfind(')')+2:].split();table[int(path.name)]=(int(parts[1]),int(parts[2]),int(parts[21])*4096)
    except(OSError,ValueError):pass
   family={p.pid}|(known&table.keys())
   while True:
    expanded=family|{pid for pid,(parent,group,_)in table.items()if parent in family or group==p.pid}
    if expanded==family:break
    family=expanded
   known|=family;rss=sum(v[2]for pid,v in table.items()if pid in family);peak=max(peak,rss)
   if rss>1073741824 or time.monotonic()-started>limit:
    exceeded='family_rss'if rss>1073741824 else'deadline'
    for pid in family:
     try:os.kill(pid,signal.SIGKILL)
     except ProcessLookupError:pass
    break
   time.sleep(.05)
  code=p.wait()
 record={'name':name,'returncode':code,'seconds':round(time.monotonic()-started,3),'peak_family_rss_bytes':peak,'limit_exceeded':exceeded,'output_sha256':hashlib.sha256(log.read_bytes()).hexdigest()}
 results.append(record);print(json.dumps(record),flush=True)
 if exceeded:raise SystemExit('Bound exceeded')
 return code,log.read_text()
testargs=['-test.run=^TestMCP_Investigate_QualifiesRealLabWithUnverifiedIdentity$','-test.v','-test.timeout=40s']
try:
 code,_=run('controller-baseline',[str(root/'integrations/x64dbg/.local/bin/controller-real-lab.test')]+testargs,60);assert code==0
 bad=scratch/'controller-mutant.test';code,_=run('controller-mutant-build',[go,'test','-p','1','-c','-race','-ldflags=-s -w','-tags','rea','-o',str(bad),'./pkg/controller'],180);assert code==0
 code,text=run('controller-misrouted-lab',[str(bad)]+testargs,60);assert code!=0 and '--- FAIL: TestMCP_Investigate_QualifiesRealLabWithUnverifiedIdentity' in text
finally:temporary.write_text(before);temporary.replace(source)
good=scratch/'controller-restored.test';code,_=run('controller-restored-build',[go,'test','-p','1','-c','-race','-ldflags=-s -w','-tags','rea','-o',str(good),'./pkg/controller'],180);assert code==0
code,_=run('controller-restored',[str(good)]+testargs,60);assert code==0
assert (root/'backend/pkg/controller/mcp.go').read_text()==before
(root/'backend/docs/mcp-x64dbg-real-lab-controller-fault.json').write_text(json.dumps({'fault':'real lab workflow routed into the mock-only script','fault_detected_behaviorally':True,'source_unchanged':True,'controls':['baseline','restored'],'limits':{'test_family_seconds':60,'build_family_seconds':180,'family_rss_bytes':1073741824},'results':results},indent=2)+'\n')
