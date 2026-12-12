import argparse
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT=Path(__file__).resolve().parents[3]
spec=importlib.util.spec_from_file_location('runtime_mutations',ROOT/'integrations/urca/runtime/check_mutations.py');helper=importlib.util.module_from_spec(spec);spec.loader.exec_module(helper)

def main():
 p=argparse.ArgumentParser();p.add_argument('--output',type=Path,required=True);args=p.parse_args();args.output.mkdir(parents=True,exist_ok=False)
 cases=[('baseline',None,None,None),
 ('context_snapshot','client.go','c.Context = contextCopy','c.Context = c.Context'),
 ('owner_snapshot','client.go','c.Headers = headersCopy','c.Headers = c.Headers'),
 ('server_identity','client.go','initialized.ServerInfo.Version != p["server_version"]','false'),
 ('catalog_commitment','client.go','domain.Map(p, "tools")[tool.Name] != domain.Digest(domain.JSON(value))','domain.Map(p, "tools")[tool.Name] != domain.Digest(domain.JSON(value)) && false'),
 ('private_credential','client.go','st.Mode&0077 != 0','false'),
 ('expected_page_offset','client.go','domain.Number(value, "offset", -1) != offset','false'),
 ('utf16_overlap','client.go','part = string(runes[:len(runes)-1])','part = string(runes[:len(runes)])'),
 ('original_consistency','mapping.go','!domain.Equal(parent["raw_result"], domain.Map(normalized, "observation")["rawResult"])','false'),
 ('known_completion','mapping.go','completed = true','completed = false'),
 ('wide_coordinate','mapping.go','"0x" + n.Text(16)','"0x" + n.Text(10)'),
 ('module_size','mapping.go','"size_bytes": n.Text(10)','"size_bytes": n.Text(16)'),
 ('module_bound','mapping.go','if len(rows) > maximum {','if false && len(rows) > maximum {'),
 ('unknown_coverage','mapping.go','coverage := "unknown"','coverage := "complete"'),
 ('changed_validity','mapping.go','facts["context_validity"] = "changed"','facts["context_validity"] = "unchanged"'),
 ('no_target_presence','mapping.go','present = false','present = true'),
 ('native_context','mapping.go','!domain.Equal(request.Context, a.config.Context)','false'),
 ('source_capture','mapping.go','parameters["capture"] != capture','parameters["capture"] != capture && false'),
 ('source_reference','mapping.go','source["operation"]','source["operation"]'),
 ('uncertainty_seal','mapping.go','a.sealed = true','a.sealed = false'),
 ('failure_retention','diagnostics.go','_, writeErr := file.Write(raw)','_, writeErr := file.Write([]byte("{}"))'),
 ]
 # The selected source-reference fault removes the required retained-source count.
 cases=[('source_reference','mapping.go','if len(links) != len(expectedPhases) {','if false && len(links) != len(expectedPhases) {') if row[0]=='source_reference' else row for row in cases]
 rows=[]
 for name,filename,old,new in cases:
  with tempfile.TemporaryDirectory(prefix='urca-u4-mutant-') as tmp:
   module=Path(tmp)/'urca';shutil.copytree(ROOT/'urca',module)
   if filename:
    path=module/'internal/adapters/rea'/filename;s=path.read_text();assert old in s,name;path.write_text(s.replace(old,new))
   env=os.environ.copy();env.update(GOTOOLCHAIN='local',GOPROXY='off',CGO_ENABLED='1',GOMEMLIMIT='512MiB',GOMODCACHE=str(ROOT/'integrations/urca/.local/go-mod'),GOCACHE=str(ROOT/'integrations/urca/.local/go-cache'))
   child=subprocess.Popen([str(helper.GO),'test','-count=1','-timeout=45s','./internal/adapters/rea'],cwd=module,env=env,text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,start_new_session=True,preexec_fn=helper.limits)
   try:output,_=child.communicate(timeout=60)
   except subprocess.TimeoutExpired:helper.kill_session(child.pid);child.communicate();raise AssertionError(name+' timeout')
   finally:helper.kill_session(child.pid)
   if name=='baseline':assert child.returncode==0,output
   else:assert child.returncode!=0 and '--- FAIL:' in output and 'build failed' not in output,name+'\n'+output[-2500:]
   (args.output/(name+'.log')).write_text(output);rows.append({'case':name,'exit_code':child.returncode,'expected_assertion_failure':name!='baseline'});(args.output/'results.json').write_text(json.dumps(rows,indent=2)+'\n');print(name,'passed',flush=True)
 print(len(rows)-1,'REA source faults detected')

if __name__=='__main__':main()
