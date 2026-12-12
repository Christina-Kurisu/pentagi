import argparse
import importlib.util
import json
from pathlib import Path
import shutil
import tempfile

HERE=Path(__file__).resolve().parent
spec=importlib.util.spec_from_file_location('rea_evidence',HERE/'check_evidence.py');checker=importlib.util.module_from_spec(spec);spec.loader.exec_module(checker)

def main():
 p=argparse.ArgumentParser();p.add_argument('--evidence',type=Path,required=True);p.add_argument('--output',type=Path,required=True);args=p.parse_args();rows=[]
 for case in ['baseline','extra_native_read','source_byte_change','missing_source','false_native_identity','false_cleanup','body_logging','promoted_coverage','missing_checkpoint','native_control']:
  with tempfile.TemporaryDirectory(prefix='urca-u4-control-') as tmp:
   root=Path(tmp)/'evidence';shutil.copytree(args.evidence,root)
   if case=='extra_native_read':
    with (root/'native-ledger.jsonl').open('a') as f:f.write('{"sequence":5,"tool":"GetDebugState"}\n')
   if case in ['source_byte_change','missing_source']:
    path=root/'representation-1.json';value=json.loads(path.read_text())
    if case=='source_byte_change':value['records'][0]['utf8_base64']='e30='
    else:value['records'].pop()
    path.write_text(json.dumps(value))
   if case in ['false_native_identity','promoted_coverage']:
    path=root/'operation-1.json';value=json.loads(path.read_text())
    if case=='false_native_identity':value['result']['native_identity']['verification']='verified'
    else:value['result']['coverage']['completeness']='complete'
    path.write_text(json.dumps(value))
   if case=='false_cleanup':
    path=root/'cleanup.json';value=json.loads(path.read_text());value['native_stop']='verified';path.write_text(json.dumps(value))
   if case=='body_logging':(root/'gateway.log').write_text('u4-0')
   if case=='missing_checkpoint':(root/'rea-checkpoint.json').unlink()
   if case=='native_control':
    path=root/'result.json';value=json.loads(path.read_text());value['native_control_calls']=1;path.write_text(json.dumps(value))
   refused=False
   try:checker.check(root)
   except AssertionError:refused=True
   assert refused==(case!='baseline'),case
   rows.append({'case':case,'expected_assertion_failure':case!='baseline','expected_result_observed':True})
 args.output.write_text(json.dumps(rows,indent=2)+'\n');print('baseline and',len(rows)-1,'altered-evidence controls passed')

if __name__=='__main__':main()
