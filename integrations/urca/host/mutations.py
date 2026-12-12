"""Assertion-reaching source faults, one at a time in an owned disposable copy."""
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import tempfile

ROOT=Path(__file__).resolve().parents[3]
BACKEND=ROOT/'backend'
GO=ROOT/'integrations/x64dbg/.local/toolchains/go/bin/go'
OUT=ROOT/'integrations/urca/evidence/u5'
CASES=[
 ('live_authority','pkg/urca/runtime.go','if e = r.Gateway.Discover(ctx); e != nil {','if e = error(nil); e != nil {','./pkg/urca','TestRuntime_Submit_RechecksDiscovery'),
 ('offline_history','pkg/controller/urca_assistant.go','result.Runtime.ReadOnly = true','result.Runtime.ReadOnly = false','./pkg/controller','TestURCAAssistant_'),
 ('revision','pkg/urca/runtime.go','c.Revision != input.ExpectedRevision','false','./pkg/urca','TestRuntime_Submit_Denies'),
 ('intent','pkg/urca/runtime.go','t.Input != input.Message','false','./pkg/urca','TestRuntime_Submit_Continues'),
 ('binding','pkg/urca/runtime.go','c.Binding != r.Binding.Revision','false','./pkg/urca','TestRuntime_Submit_Denies'),
 ('lookup_replays','pkg/urca/runtime.go','r.Gateway.Lookup(ctx, s)','r.Gateway.Observe(ctx, s)','./pkg/urca','TestRuntime_Submit_KeepsUncertain'),
 ('known_completion','pkg/urca/runtime.go','t.Steps[i].Operation = op','t.Steps[i].Operation = nil','./pkg/urca','TestRuntime_Submit_RetainsCompletion'),
 ('cancel','pkg/urca/runtime.go','if t.CancelRequested {\n\t\t\tstate =','if false {\n\t\t\tstate =','./pkg/urca','TestRuntime_Cancel_'),
 ('truncated','pkg/urca/runtime.go','if reply.Truncated {','if false {','./pkg/urca','TestRuntime_Submit_Rejects'),
 ('arguments','pkg/urca/runtime.go','len(args) != 0','false','./pkg/urca','TestRuntime_Submit_Rejects'),
 ('recovery','pkg/urca/store.go','t.State = "interrupted"','t.State = "completed"','./pkg/urca','TestStore_OpenStore_Recovers'),
 ('catalog','pkg/urca/client.go','!reflect.DeepEqual(actual, projection)','false && !reflect.DeepEqual(actual, projection)','./pkg/urca','TestClient_Observe_'),
 ('unicode','pkg/urca/json.go','} else if n >= 0xdc00 && n <= 0xdfff {','} else if false {','./pkg/urca','TestJSON_'),
 ('model_identity','pkg/providers/localmodel/conversation.go','value.Model != g.expected','false','./pkg/providers/localmodel','TestConversation_GeneratePrivate_'),
 ('disclosure','pkg/providers/custom/private.go','!disclosure.ForModel(ctx)','false','./pkg/providers/localmodel','TestConversation_GeneratePrivate_'),
 ('body','pkg/server/services/urca.go','urca.DecodeRequest(raw, target) != nil','false && urca.DecodeRequest(raw, target) != nil','./pkg/server/services','TestURCA_Submit_'),
]
def limits():
    resource.setrlimit(resource.RLIMIT_AS,(8*1024**3,8*1024**3))
    resource.setrlimit(resource.RLIMIT_CPU,(60,60))
def run(cmd,cwd):
    p=subprocess.Popen(cmd,cwd=cwd,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,start_new_session=True,preexec_fn=limits)
    try:out=p.communicate(timeout=75)[0]
    except subprocess.TimeoutExpired:os.killpg(p.pid,signal.SIGKILL);out=p.communicate()[0];raise AssertionError('fault test timed out')
    return p.returncode,out

def main():
    results=[]
    with tempfile.TemporaryDirectory(prefix='pentagi-u5-faults-') as temporary:
        tree=Path(temporary)/'backend';shutil.copytree(BACKEND,tree,symlinks=True,ignore=shutil.ignore_patterns('pentagi','data','.env'))
        for name,file,before,after,pkg,selected in CASES:
            target=tree/file;original=target.read_text();assert before in original,name;target.write_text(original.replace(before,after,1))
            code,output=run([str(GO),'test','-count=1','-timeout=45s',pkg,'-run',selected],tree);target.write_text(original)
            (OUT/('mutation-'+name+'.log')).write_bytes(output)
            killed=code!=0 and b'--- FAIL:' in output and b'[build failed]' not in output
            results.append({'fault':name,'source':file,'test':selected,'assertion_failure':killed,'exit_code':code});assert killed,(name,output.decode()[-1000:])
    (OUT/'mutations.json').write_text(json.dumps({'scope':'disposable source copy, bounded isolated process groups','faults':results},indent=2)+'\n');print('U5 assertion-reaching source faults:',len(results))
if __name__=='__main__':main()
