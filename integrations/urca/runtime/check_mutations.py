import argparse
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import tempfile

ROOT=Path(__file__).resolve().parents[3]
GO=ROOT/'integrations/x64dbg/.local/toolchains/go/bin/go'


def limits():
    resource.setrlimit(resource.RLIMIT_DATA,(2147483648,2147483648))
    resource.setrlimit(resource.RLIMIT_CPU,(60,60))


def kill_session(session):
    for path in Path('/proc').glob('[0-9]*/stat'):
        try:
            tail=path.read_text().rsplit(')',1)[1].split()
            if int(tail[3])==session:os.kill(int(path.parent.name),signal.SIGKILL)
        except (FileNotFoundError,ProcessLookupError,PermissionError,ValueError):pass


def main():
    p=argparse.ArgumentParser();p.add_argument('--output',type=Path,required=True);p.add_argument('--only',default='');args=p.parse_args();out=args.output.resolve();out.mkdir(parents=True,exist_ok=False)
    cases=[
        ('baseline',None,None,None,'./internal/domain','TestIntent_|TestJson_'),
        ('codec_prefix','internal/domain/intent.go','URCA-INTENT\\x00v1\\x00','URCA-INTENTv2','./internal/domain','TestIntent_'),
        ('codec_utf8_bytes','internal/domain/intent.go','len([]byte(v))','len([]rune(v))','./internal/domain','TestIntent_'),
        ('codec_order','internal/domain/intent.go','sort.Strings(keys)','sort.Sort(sort.Reverse(sort.StringSlice(keys)))','./internal/domain','TestIntent_'),
        ('codec_default','internal/domain/intent.go','json.Number("128")','json.Number("127")','./internal/domain','TestIntent_'),
        ('strict_duplicates','internal/domain/json.go','if _, ok := out[k]; ok {','if _, ok := out[k]; ok && false {','./internal/domain','TestJson_'),
        ('writer_lock','internal/adapters/sqlite/store.go','e = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); e != nil','e = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); e != nil && false','./internal/adapters/sqlite','TestStore_'),
        ('durable_commit','internal/adapters/sqlite/store.go','return tx.Commit()','return nil','./internal/adapters/sqlite','TestStore_'),
        ('signature','internal/application/authority.go','if a.Signature == nil || a.Signature(token, public) != nil {','if false && (a.Signature == nil || a.Signature(token, public) != nil) {','./internal/application','TestAuthority_Authenticate_Rejects'),
        ('audience','internal/application/authority.go','domain.Text(c, "aud") == "urn:urca:research-domain:"+a.Installation','true','./internal/application','TestAuthority_Authenticate_Rejects'),
        ('grant_revision','internal/application/authority.go','grant["grant_revision"] != c["grant_revision"]','false','./internal/application','TestAuthority_Authenticate_Rejects'),
        ('key_revocation','internal/application/authority.go','domain.Text(r, "state") != "active"','false','./internal/application','TestAuthority_Authenticate_Rejects'),
        ('principal_namespace','internal/application/operations.go','domain.Text(p.Claims, "iss"), domain.Text(p.Claims, "sub"), domain.Text(c, "project_ref"), key','domain.Text(p.Claims, "iss"), domain.Text(c, "project_ref"), key','./internal/application','TestOperations_Submit_Principal'),
        ('fence_revalidation','internal/application/operations.go','_, _, e = a.Resolve(tx, j.Principal, request)','e = func()error{_ = request;return nil}()','./internal/application','TestOperations_Submit_Queued'),
        ('current_right','internal/application/authority.go','domain.Map(scope, "rights")[right] != true','false','./internal/application','TestOperations_Submit_Narrowed'),
        ('intent_capacity','internal/application/operations.go','len(rows) >= 64','len(rows) >= 65','./internal/application','TestEvidence_'),
        ('retention_quota','internal/application/operations.go','total+int64(len(result.Raw)) > 67108864','total+int64(len(result.Raw)) > 671088640','./internal/application','TestEvidence_'),
        ('historical_digest','internal/application/evidence.go','digest != "" && digest != ev["content_sha256"]','false && digest != "" && digest != ev["content_sha256"]','./internal/application','TestEvidence_'),
        ('restart_quarantine','internal/application/app.go','if phase == "fenced" {','if phase == "pending" {','./internal/application','TestApp_New_'),
        ('new_key_quarantine','internal/application/operations.go','if state["quarantined"] == true {','if false && state["quarantined"] == true {','./internal/application','TestOperations_Submit_Unknown'),
        ('provider_normalization','internal/adapters/providers/fixture.go','"0x" + n.Text(16)','"0x" + n.Text(10)','./internal/adapters/providers','TestFixture_'),
        ('schema_number_boundary','internal/platform/schema.go','resolved.Validate(schemaNumbers(value))','resolved.Validate(value)','./internal/application','TestAuthority_Authenticate_Rejects'),
        ('management_cas','internal/application/management.go','old != nil && old["revision"] != command["expected_revision"]','false && old != nil && old["revision"] != command["expected_revision"]','./internal/application','TestManagement_'),
        ('management_audit','internal/application/management.go','tx.Put("audit", ref,','tx.Put("audit_suppressed", ref,','./internal/application','TestManagement_'),
        ('original_headers','internal/platform/listener.go','return &boundedListener{listener}','return listener','./internal/platform','TestManagement_'),
        ('provider_result_schema','internal/application/operations.go','a.Validator.Valid(component, "Result", result.Facts)','func()error{return nil}()','./internal/application','TestOperations_Submit_Malformed'),
        ('durable_fence','internal/application/operations.go','return tx.Put("operation", j.Ref, op)','return nil','./internal/application','TestApp_New_'),
        ('pending_cancel','internal/application/operations.go','if op["phase"] == "pending" {','if false && op["phase"] == "pending" {','./internal/application','TestOperations_Get_Cancellation'),
        ('terminal_failure','internal/application/operations.go','a.failures.Store(j.Ref, result)','a.failures.Store("unreachable", result)','./internal/application','TestOperations_Submit_Terminal'),
        ('known_key_replay','internal/application/operations.go','if saved != nil {','if saved != nil && false {','./internal/adapters/mcp','TestServer_New_Lost'),
        ('catalog_identity','internal/adapters/mcp/server.go','Meta: mcp.Meta{"urca": meta}','Meta: mcp.Meta{"missing_identity": meta}','./internal/adapters/mcp','TestServer_New_Generic'),
        ('clock_watermark','internal/application/authority.go','watermark != nil && now < domain.Number(watermark, "seconds", 0)','false && watermark != nil && now < domain.Number(watermark, "seconds", 0)','./internal/application','TestAuthority_Authenticate_ExpiredQueue'),
        ('fenced_effects','internal/application/operations.go','op["known_effects"] = "unknown"','op["known_effects"] = "none"','./internal/application','TestOperations_Get_Cancellation'),
        ('recovery_shape','internal/application/app.go','a.Validator.Valid("operation", "OperationRecord", op)','func()error{return nil}()','./internal/application','TestApp_New_Rejects'),
    ]
    if args.only:cases=[case for case in cases if case[0]=='baseline' or case[0] in args.only.split(',')]
    rows=[]
    for name,filename,old,new,package,pattern in cases:
        with tempfile.TemporaryDirectory(prefix='urca-u2-mutant-') as tmp:
            module=Path(tmp)/'urca';shutil.copytree(ROOT/'urca',module)
            if filename:
                path=module/filename;text=path.read_text();assert old in text,name;path.write_text(text.replace(old,new))
            env=os.environ.copy();env.update(GOTOOLCHAIN='local',GOPROXY='off',CGO_ENABLED='1',GOMEMLIMIT='512MiB',GOMODCACHE=str(ROOT/'integrations/urca/.local/go-mod'),GOCACHE=str(ROOT/'integrations/urca/.local/go-cache'))
            child=subprocess.Popen([str(GO),'test','-count=1','-timeout=45s','-run',pattern,package],cwd=module,env=env,text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,start_new_session=True,preexec_fn=limits)
            try:output,_=child.communicate(timeout=60)
            except subprocess.TimeoutExpired:
                kill_session(child.pid);child.communicate();raise AssertionError(name+' timed out')
            finally:kill_session(child.pid)
            if name=='baseline':assert child.returncode==0,output
            else:assert child.returncode!=0 and '--- FAIL:' in output and 'build failed' not in output,name+'\n'+output[-4000:]
            (out/(name+'.log')).write_text(output);rows.append({'case':name,'exit_code':child.returncode,'expected_assertion_failure':name!='baseline','baseline_passed':name=='baseline'})
            (out/'results.json').write_text(json.dumps(rows,indent=2)+'\n');print(name,'passed',flush=True)
    print('baseline and',len(rows)-1,'deliberate runtime faults detected')


if __name__=='__main__':main()
