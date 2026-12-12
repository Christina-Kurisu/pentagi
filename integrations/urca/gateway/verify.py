import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess

ROOT=Path(__file__).resolve().parents[3]
HERE=Path(__file__).resolve().parent


def digest(path):return hashlib.sha256(path.read_bytes()).hexdigest()
def load(path):return json.loads(path.read_text())
def commitments(entries):
    for name,item in entries.items():
        path=ROOT/name;expected=item if isinstance(item,str) else item['sha256']
        assert digest(path)==expected,'identity changed: '+name
        if isinstance(item,dict) and 'bytes' in item:assert path.stat().st_size==item['bytes'],name


def main():
    p=argparse.ArgumentParser();p.add_argument('--record',type=Path,default=ROOT/'URCA_U3_COMPLETION_VALIDATION.json');args=p.parse_args();record=load(args.record)
    assert record['status']=='complete_for_private_gateway_domain_route'
    assert record['units_complete']==['U3.'+str(i) for i in range(1,9)]
    commitments(record['input_sha256']);commitments(record['artifact_sha256'])
    evidence=ROOT/'integrations/urca/evidence/u3'
    entry=load(evidence/'entry-inputs.json');commitments(entry['files'])
    assert digest(evidence/'plan-at-entry.md')==entry['plan_sha256']
    commitments(load(evidence/'acceptance-source-inputs.json')['files'])
    prior=subprocess.run(['python3',str(ROOT/'integrations/urca/runtime/verify.py')],capture_output=True,text=True,timeout=30)
    assert prior.returncode==0,prior.stderr
    spec=importlib.util.spec_from_file_location('u3_evidence',HERE/'check_evidence.py');checker=importlib.util.module_from_spec(spec);spec.loader.exec_module(checker)
    route=ROOT/record['acceptance']['route']['directory'];observation=checker.check(route)
    assert observation['runtime_cases']==record['acceptance']['route']['cases']==62
    rows=[json.loads(line) for line in (ROOT/record['acceptance']['race']['file']).read_text().splitlines()]
    assert rows and not any(row['Action']=='fail' or 'DATA RACE' in row.get('Output','') for row in rows)
    assert not any(row['Action']=='skip' and 'Test' in row for row in rows)
    packages={row['Package'] for row in rows if row['Action']=='pass' and 'Test' not in row}
    primary={row['Package']+'/'+row['Test'] for row in rows if row['Action']=='pass' and 'Test' in row and '/' not in row['Test']}
    assert len(packages)==record['acceptance']['race']['packages']==8
    assert len(primary)==record['acceptance']['race']['primary_tests']==27
    expected={'dropped_receipt','gateway_timeout','gateway_interrupted','unknown_completion','provider_timeout','pending_cancellation','fenced_cancellation'}
    actual={row['Test'].split('/',1)[1] for row in rows if row['Action']=='pass' and row.get('Test','').startswith('TestIngress_ServeHTTP_ActualGatewayContinuity/')}
    assert actual==expected
    mutations=ROOT/record['acceptance']['mutations']['file'];cases=load(mutations)
    assert len(cases)==17 and cases[0]['case']=='baseline' and cases[0]['exit_code']==0
    assert len({row['case'] for row in cases})==17
    for row in cases[1:]:
        assert row['exit_code']!=0 and row['expected_assertion_failure'] is True
        output=(mutations.parent/(row['case']+'.log')).read_text();assert '--- FAIL:' in output and 'build failed' not in output
    assert record['acceptance']['mutations']['detected']==16
    controls=load(ROOT/record['acceptance']['evidence_controls']);assert len(controls)==11 and all(row['expected_result_observed'] is True for row in controls)
    assert sum(row['expected_assertion_failure'] for row in controls)==10
    for row in load(evidence/'timezones.json'):
        assert row['exit_code']==0
        text=(ROOT/row['file']).read_text();assert 'FAIL' not in text and 'urca/internal/adapters/gateway' in text and 'urca/cmd/urcaroute' in text
    assert (evidence/'vet.log').read_text()=='' and record['acceptance']['vet']['exit_code']==0
    observed=load(route/'runtime-identities.json')
    assert observed['gateway']==record['gateway']['binary_sha256']
    assert observed['route']==record['binary_identity']['urcaroute']['sha256']
    assert observed['client']==record['binary_identity']['gateway-probe']['sha256']
    assert observed['gateway_version']==record['gateway']['version']
    available=[]
    for name,item in record['binary_identity'].items():
        path=ROOT/item['file']
        if path.exists():assert digest(path)==item['sha256'];available.append(name)
    gateway=ROOT/record['gateway']['binary_file']
    if gateway.exists():assert digest(gateway)==record['gateway']['binary_sha256'];available.append('agentgateway')
    protected=load(ROOT/'integrations/urca/evidence/u14/protected-inputs.json')['files']
    assert len(protected)==record['protected_application_files']==43
    commitments({row['path']:row['sha256'] for row in protected})
    assert (ROOT/'URCA_U3_MILESTONES.md').read_text().count('| Complete:')==8
    print(json.dumps({'status':'passed_saved_u3_acceptance','units':8,'actual_route_cases':62,'race_packages':8,'primary_tests':27,'actual_gateway_continuity_cases':7,'source_faults_detected':16,'altered_evidence_controls':10,'protected_files':43,'local_binaries_verified':available,'scope':'saved private loopback gateway/domain route; no provider observation replayed'},indent=2))

if __name__=='__main__':main()
