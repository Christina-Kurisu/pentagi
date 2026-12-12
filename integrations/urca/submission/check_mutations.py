import argparse
import hashlib
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def limits():
    resource.setrlimit(resource.RLIMIT_AS, (536870912, 536870912))
    resource.setrlimit(resource.RLIMIT_CPU, (20, 20))


def run(command, root, env):
    child = subprocess.Popen(command, cwd=root, env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, start_new_session=True, preexec_fn=limits)
    try:
        output, _ = child.communicate(timeout=30)
    except subprocess.TimeoutExpired:
        os.killpg(child.pid, signal.SIGKILL)
        child.communicate()
        raise AssertionError('owned proof process timed out')
    return child.returncode, output


def mutations():
    result = [('baseline',None,None,None)]
    codec = [
        ('null_tag', "return b'n'", "return b'N'"),
        ('bool_tag', "return b't' if value else b'f'", "return b'f' if value else b't'"),
        ('integer_range', "require(-9007199254740991 <= value <= 9007199254740991, 'codec_integer_range')", 'pass'),
        ('integer_frame', "return b'i' + str(value).encode('ascii') + b';'", "return b'i' + str(value).encode('ascii') + b':'"),
        ('utf8_length', "str(len(raw)).encode('ascii')", "str(len(value)).encode('ascii')"),
        ('object_order', "sorted(value, key=lambda key: key.encode('utf-8', errors='strict'))", "sorted(value, key=lambda key: key.encode('utf-8', errors='strict'), reverse=True)"),
        ('object_count', "str(len(keys)).encode('ascii')", "str(len(keys) + 1).encode('ascii')"),
        ('domain_separator', "b'URCA-INTENT\\x00v1\\x00'", "b'URCA-INTENTv1'"),
        ('modules_default', "arguments.setdefault('max_items', 128)", "arguments.setdefault('max_items', 1)"),
        ('timeout_default', "'operation_timeout_ms':5000", "'operation_timeout_ms':4999"),
        ('inline_default', "'max_inline_bytes':16384", "'max_inline_bytes':16383"),
        ('origin_subject', "'origin':copy.deepcopy(origin)", "'origin':{**origin, 'subject':'substituted'}"),
        ('delivery_in_intent', "'bounds':bounds}", "'bounds':bounds, 'delivery':request.get('delivery', {})}"),
        ('key_in_intent', "'bounds':bounds}", "'bounds':bounds, 'client_operation_key':request['client_operation_key']}"),
        ('strict_codec_json', 'request = wire.load(raw_request)', "request = __import__('json').loads(raw_request)"),
    ]
    result += [(name,'codec.py',old,new) for name,old,new in codec]
    lines = [
        ('origin_valid', "require(valid('submission', 'VerifiedOrigin', origin), 'origin_invalid')"),
        ('project_access', "require(scene['project_access'] is True, 'project_not_accessible')"),
        ('unique_index', "require(len(rows) <= 1, 'intent_store_inconsistent')"),
        ('current_read', "require(scene['can_read_existing'] is True, 'record_not_accessible')"),
        ('stored_codec', "require(row['intent_codec'] == 'urca-intent-v1', 'existing_codec_unavailable')"),
        ('stored_contract', "require(row['capability']['contract_version'] == '0.1.0', 'existing_contract_unavailable')"),
        ('stored_digest', "require(hashlib.sha256(stored).hexdigest() == row['intent_sha256'], 'existing_intent_corrupt')"),
        ('request_codec', "require(request.get('intent_codec') == row['intent_codec'], 'intent_codec_conflict')"),
        ('request_contract', "require(request['capability'].get('contract_version') == row['capability']['contract_version'], 'intent_conflict')"),
        ('approved_capability', "require(scene['approved_capabilities'].get(request['capability']['capability_id']) == request['capability'], 'capability_not_approved')"),
        ('new_authority', "require(scene['new_admission_eligible'] is True, 'new_admission_denied')"),
        ('capacity', "require(len(scene['intent_rows']) < scene['intent_capacity'], 'intent_capacity_exhausted')"),
    ]
    result += [(name,'reference.py',old,'pass') for name,old in lines]
    for name,field in [('issuer_namespace','issuer'),('subject_namespace','subject'),('project_namespace','project_ref'),('key_namespace','client_operation_key')]:
        result.append((name,'reference.py', "row['key_scope'] == key_scope", "{k:v for k,v in row['key_scope'].items() if k != '" + field + "'} == {k:v for k,v in key_scope.items() if k != '" + field + "'}"))
    result += [
        ('exact_bytes','reference.py', "result['intent_bytes'] == stored and result['intent_sha256'] == row['intent_sha256']", "result['intent_sha256'] == row['intent_sha256']"),
        ('lookup_before_live','reference.py', "lookups.append('issuer_subject_project_key')", "require(scene['new_admission_eligible'] is True, 'new_admission_denied')\n        lookups.append('issuer_subject_project_key')"),
        ('lookup_before_capacity','reference.py', "lookups.append('issuer_subject_project_key')", "require(len(scene['intent_rows']) < scene['intent_capacity'], 'intent_capacity_exhausted')\n        lookups.append('issuer_subject_project_key')"),
        ('state_preservation','reference.py', "return {'decision':'existing_operation'", "row['operation_ref'] = 'overwritten'\n            return {'decision':'existing_operation'"),
    ]
    result += [(name,'schema',name,None) for name in ('unknown_submission_control','required_key','bounds_maximum','modules_maximum','delivery_control','library_root')]
    return result


def change_schema(contract, name):
    path = contract / 'submission.schema.json'
    schema = json.loads(path.read_text())
    defs = schema['$defs']
    if name == 'unknown_submission_control': defs['StatusSubmission']['additionalProperties'] = True
    elif name == 'required_key': defs['StatusSubmission']['required'].remove('client_operation_key')
    elif name == 'bounds_maximum': defs['RequestedBounds']['properties']['operation_timeout_ms']['maximum'] = 6000
    elif name == 'modules_maximum': defs['ModulesArguments']['properties']['max_items']['maximum'] = 512
    elif name == 'delivery_control': defs['DeliveryPreference']['additionalProperties'] = True
    elif name == 'library_root': schema['not'] = False
    path.write_text(json.dumps(schema))


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--output',type=Path,required=True)
    p.add_argument('--packages',action='store_true')
    args = p.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True,exist_ok=False)
    controls = [('schema_whitespace','artifact drift: submission.schema.json'),('vector_whitespace','artifact drift: fixtures/intent-vectors.json'),('common_import','raw artifact digest: common.schema.json'),('context_import','artifact drift: context.schema.json'),('authority_import','artifact drift: authority.schema.json'),('authority_payload','artifact drift: management.schema.json'),('remote_reference','unapproved submission reference'),('reference_cycle','cyclic common reference'),('duplicate_identity','duplicate_key')]
    rows=[]
    for entry in controls if args.packages else mutations():
        name = entry[0]
        with tempfile.TemporaryDirectory(prefix='urca-u14-proof-') as tmp:
            root = Path(tmp)
            source = root / 'integrations/urca/submission'
            shutil.copytree(HERE,source,ignore=shutil.ignore_patterns('__pycache__'))
            vocabulary = root / 'integrations/urca/vocabulary'
            vocabulary.mkdir()
            for filename in ('wire.py','check.py'):
                shutil.copyfile(ROOT / 'integrations/urca/vocabulary' / filename,vocabulary / filename)
            contract = root / 'urca/contracts/v0'
            shutil.copytree(ROOT / 'urca/contracts/v0',contract)
            if args.packages:
                if name in ('schema_whitespace','vector_whitespace','common_import','context_import','authority_import','authority_payload'):
                    filename={'schema_whitespace':'submission.schema.json','vector_whitespace':'fixtures/intent-vectors.json','common_import':'common.schema.json','context_import':'context.schema.json','authority_import':'authority.schema.json','authority_payload':'management.schema.json'}[name]
                    path=contract / filename
                    path.write_bytes(path.read_bytes()+b'\n')
                else:
                    path=contract / 'submission.schema.json'
                    schema=json.loads(path.read_text())
                    if name=='remote_reference':schema['$defs']['VerifiedOrigin']['properties']['subject']={'$ref':'https://urca.invalid/other#/$defs/Subject'}
                    elif name=='reference_cycle':schema['$defs']['VerifiedOrigin']['properties']['subject']={'$ref':'#/$defs/VerifiedOrigin'}
                    path.write_text(json.dumps(schema))
                    if name=='duplicate_identity':path.write_text(path.read_text().replace('"$id":','"$id":"urn:discarded", "$id":',1))
                    manifest_path=contract / 'submission-manifest.json'
                    manifest=json.loads(manifest_path.read_text())
                    manifest['artifacts']['submission.schema.json']={'bytes':path.stat().st_size,'sha256':hashlib.sha256(path.read_bytes()).hexdigest()}
                    manifest_path.write_text(json.dumps(manifest))
                command=[sys.executable,str(source / 'check.py'),'--check-package-only']
            else:
                _,filename,old,new=entry
                if filename=='schema':change_schema(contract,old)
                elif filename:
                    path=source / filename
                    text=path.read_text()
                    assert text.count(old)==1,name
                    path.write_text(text.replace(old,new))
                command=[sys.executable,'-m','unittest','discover','-s',str(source),'-p','*_test.py']
            env=os.environ.copy()
            env['URCA_U14_CONTRACT_DIR']=str(contract)
            code,output=run(command,root,env)
            if args.packages:assert code!=0 and entry[1] in output,name+'\n'+output[-2000:]
            else:assert code==0 if name=='baseline' else code!=0 and 'FAIL:' in output,name+'\n'+output[-2500:]
            (out / (name+'.log')).write_text(output)
            rows.append({'case':name,'exit_code':code,'baseline_passed' if name=='baseline' else 'expected_failure_observed':True})
            (out / 'results.json').write_text(json.dumps(rows,indent=2)+'\n')
            print(name,'passed',flush=True)


if __name__ == '__main__':
    main()
