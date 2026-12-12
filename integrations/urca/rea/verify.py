import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess

ROOT=Path(__file__).resolve().parents[3]
HERE=Path(__file__).resolve().parent

def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()
def load(path):return json.loads(path.read_text())
def commitments(entries):
 for name,item in entries.items():
  path=ROOT/name;expected=item if isinstance(item,str) else item['sha256'];assert sha(path)==expected,'identity changed: '+name
  if isinstance(item,dict) and 'bytes'in item:assert path.stat().st_size==item['bytes'],name

def main():
 p=argparse.ArgumentParser();p.add_argument('--record',type=Path,default=ROOT/'URCA_U4_COMPLETION_VALIDATION.json');args=p.parse_args();record=load(args.record)
 assert record['status']=='complete_for_external_rea_local_lab'
 assert record['real_native']['identity']=='unverified' and record['real_native']['expected_pid']=='8480' and record['real_native']['independent_native_effect_counter'] is None and record['real_native']['native_control_calls']==0
 assert record['units_complete']==['U4.'+str(i) for i in range(1,9)]
 commitments(record['input_sha256']);commitments(record['artifact_sha256'])
 evidence=ROOT/'integrations/urca/evidence/u4';entry=load(evidence/'entry-inputs.json');commitments(entry['files']);assert sha(evidence/'plan-at-entry.md')==entry['plan_sha256'];commitments(load(evidence/'source-inputs.json')['files'])
 previous=subprocess.run(['python3',str(ROOT/'integrations/urca/gateway/verify.py')],capture_output=True,text=True,timeout=40);assert previous.returncode==0,previous.stderr
 spec=importlib.util.spec_from_file_location('rea_evidence',HERE/'check_evidence.py');checker=importlib.util.module_from_spec(spec);spec.loader.exec_module(checker)
 accepted=[]
 for mode,directory in record['acceptance']['routes'].items():
  result=checker.check(ROOT/directory);assert result['mode']==mode;accepted.append(result)
 assert {row['mode'] for row in accepted}=={'normal','partial','changed','no-target','wrong-pid','real'}
 assert sum(row['cases'] for row in accepted)==84
 rows=[json.loads(line) for line in (ROOT/record['acceptance']['race']['file']).read_text().splitlines()]
 assert not any(row['Action']=='fail' or 'DATA RACE'in row.get('Output','') for row in rows)
 assert not any(row['Action']=='skip' and 'Test'in row for row in rows)
 packages={row['Package'] for row in rows if row['Action']=='pass' and 'Test'not in row};tests={row['Package']+'/'+row['Test'] for row in rows if row['Action']=='pass' and 'Test'in row and '/'not in row['Test']}
 assert len(packages)==record['acceptance']['race']['packages']==10 and len(tests)==record['acceptance']['race']['primary_tests']==34
 actual_gateway={row['Test'] for row in rows if row['Action']=='pass' and row.get('Test','').startswith('TestIngress_ServeHTTP_ActualGatewayContinuity/')};assert len(actual_gateway)==7
 mutations=ROOT/record['acceptance']['mutations']['file'];cases=load(mutations);assert len(cases)==21 and cases[0]['case']=='baseline' and cases[0]['exit_code']==0 and len({row['case'] for row in cases})==21
 for row in cases[1:]:
  text=(mutations.parent/(row['case']+'.log')).read_text();assert row['exit_code']!=0 and row['expected_assertion_failure']is True and '--- FAIL:'in text and 'build failed'not in text
 assert record['acceptance']['mutations']['detected']==20
 controls=load(ROOT/record['acceptance']['evidence_controls']);assert len(controls)==10 and sum(row['expected_assertion_failure'] for row in controls)==9 and all(row['expected_result_observed'] for row in controls)
 for row in load(evidence/'timezones.json'):
  assert row['exit_code']==0;text=(ROOT/row['file']).read_text();assert 'FAIL'not in text and 'urca/internal/adapters/rea'in text and 'urca/cmd/urcaread'in text
 assert (evidence/'qualified-vet.log').read_text()=='' and record['acceptance']['vet']['exit_code']==0
 protected=load(ROOT/'integrations/urca/evidence/u14/protected-inputs.json')['files'];assert len(protected)==record['protected_application_files']==43;commitments({row['path']:row['sha256'] for row in protected})
 binary=ROOT/record['binary']['file']
 if binary.exists():assert sha(binary)==record['binary']['sha256']
 for directory in record['acceptance']['routes'].values():assert load(ROOT/directory/'result.json')['composition_sha256']==record['binary']['sha256']
 runtime=load(evidence/'rea-compiled-artifacts.json');runtime_path=ROOT/runtime['runtime']
 if runtime_path.exists():
  for name,identity in runtime['compiled_files'].items():assert sha(runtime_path/name)==identity['sha256'],name
  spec=importlib.util.spec_from_file_location('rea_source',ROOT/'integrations/rea/apply.py');source=importlib.util.module_from_spec(spec);spec.loader.exec_module(source);source.verify(runtime_path,load(ROOT/'backend/internal/reaqual/testdata/lab-profile.json'))
 assert (ROOT/'URCA_U4_MILESTONES.md').read_text().count('| Complete:')==8
 print(json.dumps({'status':'passed_saved_u4_acceptance','units':8,'route_modes':6,'route_checks':84,'real_native_pid':'8480','real_native_identity':'unverified','race_packages':10,'primary_tests':34,'source_faults_detected':20,'evidence_controls':9,'protected_files':43,'scope':'external source-pinned REA and explicitly local native lab; no observations replayed by verifier'},indent=2))

if __name__=='__main__':main()
