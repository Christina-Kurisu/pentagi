"""One compiling source fault at a time in a bounded disposable module."""
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
ROOT=Path(__file__).resolve().parents[3]
spec=importlib.util.spec_from_file_location('bounds',ROOT/'integrations/urca/runtime/check_mutations.py');helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(helper)
CASES=[
 ('configured_native_scope','cmd/urcaextend/main.go','!domainjson.Equal(inside, outside)','false','./cmd/urcaextend','TestMain_Run_RejectsDifferentConfiguredNativeScopesBeforeStartup'),
 ('registered_identity','internal/adapters/registration/registration.go','["realization_ref"] = a.reference','["realization_ref"] = "implementation-family"','./internal/adapters/registration','TestRegistration_'),
 ('original_producer','internal/adapters/registration/registration.go','"original_source": original','"original_source": func()any{_ = original;return facts["source"]}()','./internal/adapters/registration','TestRegistration_'),
 ('component_context','internal/adapters/component/component.go','!domain.Equal(request.Context, a.config.Context)','false','./internal/adapters/component','TestComponent_Observe_Denies'),
 ('component_completion','internal/adapters/component/component.go','completed = true','completed = false','./internal/adapters/component','TestComponent_Observe_Seals'),
 ('component_seal','internal/adapters/component/component.go','a.sealed = true','a.sealed = false','./internal/adapters/component','TestComponent_Observe_Seals'),
 ('component_parent','internal/adapters/component/component.go','id != reply["parent_evidence_id"]','false','./internal/adapters/component','TestComponent_Observe_Seals'),
 ('component_sources','internal/adapters/component/component.go','len(links) != len(entries)-1','len(links) != len(entries)-1 && false','./internal/adapters/component','TestComponent_Observe_Seals'),
 ('component_source_guard','internal/adapters/component/component.go','if a.source != nil {','if false && a.source != nil {','./internal/adapters/component','TestComponent_Observe_Denies'),
 ('credential_snapshot','internal/adapters/component/component.go','domain.Digest(raw) != a.credentialDigest','domain.Digest(raw) != a.credentialDigest && false','./internal/adapters/component','TestComponent_Observe_Denies'),
 ('mapping_context','internal/adapters/rea/component.go','!domain.Equal(config.Context, request.Context)','false','./internal/adapters/rea','TestComponent_ComponentFacts_'),
 ('producer_provenance','internal/adapters/rea/component.go','"capture_kind": "normalized_json"','"capture_kind": "provider_wire"','./internal/adapters/rea','TestComponent_ComponentFacts_'),
 ('aggregate_effects','internal/adapters/composition/composition.go','if value == true {','if value == true && name != "read_retained_evidence" {','./internal/adapters/composition','TestComposition_Observe_Unions'),
 ('shared_effect_admission','internal/adapters/composition/composition.go','if value == true {','if value == true && name != "read_retained_evidence" {','./cmd/urcaextend','TestMain_CanonicalEntry_Pending'),
 ('contributor_retention','internal/adapters/composition/composition.go','file.Write(result.Raw)','file.Write([]byte("changed"))','./internal/adapters/composition','TestComposition_Observe_Unions'),
 ('partial_validity','internal/adapters/composition/composition.go','facts["context_validity"] = "unknown"','facts["context_validity"] = "unchanged"','./internal/adapters/composition','TestComposition_Observe_Keeps'),
 ('partial_coverage','internal/adapters/composition/composition.go','coverage["completeness"] = "partial"','coverage["completeness"] = "complete"','./internal/adapters/composition','TestComposition_Observe_Keeps'),
 ('changed_snapshot','internal/adapters/composition/composition.go','status[0]["instruction_pointer"] != status[1]["instruction_pointer"]','false','./internal/adapters/composition','TestComposition_Observe_Keeps'),
 ('unknown_execution','internal/adapters/composition/composition.go','execution = "unknown"','execution = "completed"','./internal/adapters/composition','TestComposition_Observe_Keeps'),
 ('unknown_effects','internal/adapters/composition/composition.go','result.Effects != "none" && result.Effects != "occurred"','false','./internal/adapters/composition','TestComposition_Observe_Keeps'),
 ('native_scope','internal/adapters/composition/composition.go','!domain.Equal(left.NativeIdentity, right.NativeIdentity)','false','./internal/adapters/composition','TestComposition_New_'),
]
def main():
    out=ROOT/'integrations/urca/evidence/u6/mutations';out.mkdir(exist_ok=True);rows=[]
    with tempfile.TemporaryDirectory(prefix='urca-u6-faults-') as temporary:
        tree=Path(temporary)/'urca';shutil.copytree(ROOT/'urca',tree)
        env={**os.environ,'GOTOOLCHAIN':'local','GOPROXY':'off','CGO_ENABLED':'1','GOMODCACHE':str(ROOT/'integrations/urca/.local/go-mod'),'GOCACHE':str(ROOT/'integrations/urca/.local/go-cache'),'GOMEMLIMIT':'512MiB'}
        for name,file,before,after,pkg,selected in CASES:
            path=tree/file;original=path.read_text();assert before in original,name;path.write_text(original.replace(before,after,1));child=subprocess.Popen([str(helper.GO),'test','-count=1','-timeout=35s',pkg,'-run',selected],cwd=tree,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,start_new_session=True,preexec_fn=helper.limits)
            try:raw=child.communicate(timeout=50)[0]
            except subprocess.TimeoutExpired:helper.kill_session(child.pid);child.communicate();raise AssertionError('fault timeout '+name)
            finally:helper.kill_session(child.pid)
            path.write_text(original);(out/(name+'.log')).write_bytes(raw);killed=child.returncode!=0 and b'--- FAIL:' in raw and b'build failed' not in raw;rows.append({'case':name,'assertion_failure':killed,'exit_code':child.returncode});assert killed,(name,raw.decode()[-1800:]);print(name,'detected',flush=True)
    (out/'results.json').write_text(json.dumps(rows,indent=2)+'\n')
if __name__=='__main__':main()
