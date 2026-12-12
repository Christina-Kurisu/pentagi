import argparse
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT=Path(__file__).resolve().parents[3]
spec=importlib.util.spec_from_file_location('runtime_mutations',ROOT/'integrations/urca/runtime/check_mutations.py')
helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(helper)


def main():
    p=argparse.ArgumentParser();p.add_argument('--output',required=True,type=Path);args=p.parse_args();args.output.mkdir(parents=True,exist_ok=False)
    source='internal/adapters/gateway/ingress.go'
    cases=[
        ('baseline',None,None),
        ('composition_topology','*edge == *domain','false'),
        ('original_json','request, e = domain.Decode(raw)','e = json.Unmarshal(raw, &request)'),
        ('original_body_bound','len(raw) > 16384','len(raw) > 16385'),
        ('session_owner','return ok && value.owner == origin','return ok && value.owner != ""'),
        ('session_expiry','if !now.Before(value.until) {','if false && !now.Before(value.until) {'),
        ('session_capacity','len(g.sessions) >= 256','len(g.sessions) >= 257'),
        ('current_delivery','if _, e = g.authenticate(r.Context(), token); e != nil {','if _, e = g.authenticate(r.Context(), token); false {'),
        ('schema_commitment','!domain.Equal(tool["inputSchema"], expected["inputSchema"])','false'),
        ('unique_catalog','expected == nil || seen[name] ||','expected == nil ||'),
        ('current_visibility','if allowed[name] {','if true {'),
        ('approved_metadata','out = append(out, domain.Copy(expected))','out = append(out, domain.Copy(tool))'),
        ('private_catalog','result["cacheScope"] = "private"','result["cacheScope"] = "public"'),
        ('zero_ttl','result["ttlMs"] = json.Number("0")','result["ttlMs"] = json.Number("1000")'),
        ('response_bound','65536','655360'),
        ('empty_reply','if len(body) == 0 && request["id"] != nil {','if false && len(body) == 0 && request["id"] != nil {'),
        ('compression','r.Header.Get("Content-Encoding") != ""','false'),
    ]
    rows=[]
    for name,old,new in cases:
        with tempfile.TemporaryDirectory(prefix='urca-u3-mutant-') as tmp:
            module=Path(tmp)/'urca';shutil.copytree(ROOT/'urca',module)
            if old is not None:
                path=module/('cmd/urcaroute/main.go' if name=='composition_topology' else source);s=path.read_text();assert old in s,name;s=s.replace(old,new)
                if name=='response_bound':s=s.replace('65537','655361')
                path.write_text(s)
            env=os.environ.copy();env.update(GOTOOLCHAIN='local',GOPROXY='off',CGO_ENABLED='1',GOMEMLIMIT='512MiB',GOMODCACHE=str(ROOT/'integrations/urca/.local/go-mod'),GOCACHE=str(ROOT/'integrations/urca/.local/go-cache'))
            pattern='TestMain_Run_' if name=='composition_topology' else 'TestIngress_ServeHTTP_Original|TestIngress_ServeHTTP_Session'
            package='./cmd/urcaroute' if name=='composition_topology' else './internal/adapters/gateway'
            child=subprocess.Popen([str(helper.GO),'test','-count=1','-timeout=45s','-run',pattern,package],cwd=module,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,start_new_session=True,preexec_fn=helper.limits)
            try:output,_=child.communicate(timeout=60)
            except subprocess.TimeoutExpired:helper.kill_session(child.pid);child.communicate();raise AssertionError(name+' timeout')
            finally:helper.kill_session(child.pid)
            if name=='baseline':assert child.returncode==0,output
            else:assert child.returncode!=0 and '--- FAIL:' in output and 'build failed' not in output,name+'\n'+output[-3000:]
            (args.output/(name+'.log')).write_text(output);rows.append({'case':name,'exit_code':child.returncode,'expected_assertion_failure':name!='baseline'})
            (args.output/'results.json').write_text(json.dumps(rows,indent=2)+'\n');print(name,'passed',flush=True)
    print(len(rows)-1,'deliberate ingress faults detected')

if __name__=='__main__':main()
