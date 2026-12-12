"""Check public U5 artifacts and operational logs without printing private markers."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import urllib.parse
ROOT=Path(__file__).resolve().parents[3]
def main():
    p=argparse.ArgumentParser();p.add_argument('--root',type=Path,required=True);args=p.parse_args();root=args.root;private=[]
    env=json.loads((root/'app-env.json').read_text());private.append(urllib.parse.unquote(urllib.parse.urlparse(env['DATABASE_URL']).password).encode());private.append(json.loads((root/'login.json').read_text())['password'].encode());private.append((root/'issuer.pem').read_bytes().strip())
    for key,value in env.items():
        if any(word in key for word in ['KEY','PASSWORD','SALT','SECRET']) and len(value)>16:private.append(value.encode())
    for file in [Path.home()/'.config/x64dbg-mcp/token',Path(json.loads((root/'model.json').read_text())['credential_file']),Path(json.loads((root/'rea/owner.json').read_text())['credential_file'])]:private.append(file.read_bytes().strip())
    processes=json.loads((root/'processes.json').read_text());gateway_env=Path('/proc/'+str(processes['gateway'])+'/environ').read_bytes().split(b'\0')
    private.extend(entry.split(b'=',1)[1] for entry in gateway_env if entry.startswith(b'SESSION_KEY='))
    published=list((ROOT/'integrations/urca/evidence/u5').rglob('*'))+list((ROOT/'integrations/urca/host').glob('*.py'))+list((ROOT/'backend/pkg/urca').rglob('*'))+list((ROOT/'frontend/src/features/flows/urca').rglob('*'))+list(ROOT.glob('URCA_U5*'))
    scanned=0
    for file in published:
        if not file.is_file():continue
        data=file.read_bytes();assert not any(value and value in data for value in private),'private marker in published U5 artifact';assert not re.search(rb'eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{16,}',data),'compact JWT in published U5 artifact';scanned+=1
    markers=[]
    receipt=json.loads((ROOT/'integrations/urca/evidence/u5/final-browser/first-turn.json').read_text())
    for step in receipt['turns'][0]['steps']:
        for key in ['operation_ref','evidence_ref']:markers.append(step['delivery'][key].encode())
    markers.extend([b'pentagi-rea-observe-x64.exe',b'kernelbase.dll'])
    logs={}
    for name in ['app','domain','gateway','rea']:
        file=root/(name+'.log');data=file.read_bytes();assert not any(value and value in data for value in private),'private marker in operational log';assert not any(value in data for value in markers),'native result content in operational log';logs[name]={'bytes':len(data),'sha256':hashlib.sha256(data).hexdigest(),'native_result_marker_hits':0,'credential_marker_hits':0}
    (ROOT/'integrations/urca/evidence/u5/privacy.json').write_text(json.dumps({'passed':True,'public_files_scanned':scanned,'private_marker_hits':0,'compact_jwt_hits':0,'logs':logs,'scope':'selected private local configuration; no body-bearing telemetry configured; raw private messages and journals not published'},indent=2)+'\n');print('U5 public artifact and operational-log private markers: zero')
if __name__=='__main__':main()
