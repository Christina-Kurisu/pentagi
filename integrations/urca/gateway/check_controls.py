import argparse
import importlib.util
import json
from pathlib import Path
import shutil
import tempfile

HERE=Path(__file__).resolve().parent
spec=importlib.util.spec_from_file_location('u3_evidence',HERE/'check_evidence.py');checker=importlib.util.module_from_spec(spec);spec.loader.exec_module(checker)


def main():
    parser=argparse.ArgumentParser();parser.add_argument('--evidence',required=True,type=Path);parser.add_argument('--output',required=True,type=Path);args=parser.parse_args();rows=[]
    for case in ['baseline','false_original_bound','false_cleanup','extra_effect','schema_drift','public_catalog','log_body_leak','log_bearer_leak','concealed_marker_hit','changed_actual_bytes','changed_public_jwks']:
        with tempfile.TemporaryDirectory(prefix='urca-u3-evidence-control-') as tmp:
            out=Path(tmp)/'evidence';shutil.copytree(args.evidence,out)
            if case in ['false_original_bound','extra_effect']:
                p=out/'result.json';v=json.loads(p.read_text())
                if case=='extra_effect':v['durable_counts']['operation']=4
                else:next(x for x in v['cases'] if x['case']=='original_size_16385')['status']=200
                p.write_text(json.dumps(v))
            if case in ['false_cleanup','concealed_marker_hit']:
                p=out/'cleanup-and-sinks.json';v=json.loads(p.read_text());v['owned_processes_stopped' if case=='false_cleanup' else 'marker_hits']=False if case=='false_cleanup' else 1;p.write_text(json.dumps(v))
            if case in ['schema_drift','public_catalog']:
                p=out/'first-catalog.json';v=json.loads(p.read_text());r=v['result']
                if case=='schema_drift':r['tools'][0]['inputSchema']={'type':'object'}
                else:r['cacheScope']='public'
                p.write_text(json.dumps(v))
            if case in ['log_body_leak','log_bearer_leak']:(out/'gateway.log').write_text('u3-smoke-0' if case=='log_body_leak' else 'eyJaaaaaaaaaaaaa.bbbbbbbbbbbbbbbbb.ccccccccccccccccc')
            if case=='changed_actual_bytes':
                p=out/'sdk-result.json';v=json.loads(p.read_text());v['decoded_evidence_sha256']='0'*64;p.write_text(json.dumps(v))
            if case=='changed_public_jwks':(out/'jwks-public.json').write_text('{"keys":[]}')
            refused=False
            try:checker.check(out)
            except AssertionError:refused=True
            assert refused==(case!='baseline'),case
            rows.append({'case':case,'expected_assertion_failure':case!='baseline','expected_result_observed':True})
    args.output.write_text(json.dumps(rows,indent=2)+'\n');print('baseline and',len(rows)-1,'altered-evidence controls passed')

if __name__=='__main__':main()
