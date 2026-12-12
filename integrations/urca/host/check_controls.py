"""U5 evidence validation must reject altered receipts and commitments."""
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
ROOT=Path(__file__).resolve().parents[3]
spec=importlib.util.spec_from_file_location('u5verify',Path(__file__).with_name('verify.py'));module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
report=json.loads((ROOT/'URCA_U5_COMPLETION_VALIDATION.json').read_text());results=[]
with tempfile.TemporaryDirectory(prefix='pentagi-u5-evidence-controls-') as directory:
    for name in ['stage','milestone','source commitment','browser receipt commitment','model fault receipt commitment']:
        changed=copy.deepcopy(report)
        if name=='stage':changed['status']='planned'
        elif name=='milestone':changed['milestones'].pop()
        else:
            selected={'source commitment':'backend/pkg/urca/runtime.go','browser receipt commitment':'integrations/urca/evidence/u5/final-browser/browser.json','model fault receipt commitment':'integrations/urca/evidence/u5/final-offline/offline.json'}[name];changed['files'][selected]='0'*64
        path=Path(directory)/'control.json';path.write_text(json.dumps(changed))
        try:module.verify(path)
        except AssertionError:results.append({'case':name,'rejected':True})
        else:raise AssertionError('altered U5 evidence accepted: '+name)
(ROOT/'integrations/urca/evidence/u5/controls.json').write_text(json.dumps({'scope':'altered manifests in disposable files, no live observations','cases':results},indent=2)+'\n');print('U5 altered-evidence controls rejected:',len(results))
