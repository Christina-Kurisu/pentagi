"""Run only the owned U5 web host, independently of the native route."""
import json
import os
from pathlib import Path
import sys
ROOT=Path(__file__).resolve().parents[3]
selected=Path(sys.argv[1]).resolve()
configuration=json.loads((selected/'app-env.json').read_text())
assert configuration['TENANT_ID']=='u5lab' and configuration['SERVER_PORT']=='18443'
(selected/'app.pid').write_text(str(os.getpid()));(selected/'app.pid').chmod(0o600)
log=os.open(selected/'app.log',os.O_WRONLY|os.O_APPEND|os.O_CREAT,0o600)
os.dup2(log,1);os.dup2(log,2)
os.execve(ROOT/'integrations/urca/.local/u5/pentagi',[str(ROOT/'integrations/urca/.local/u5/pentagi')],{**os.environ,**configuration})
