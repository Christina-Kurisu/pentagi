#!/usr/bin/env bash
cd "$(dirname "$0")/../../.." || exit 1
set -e
export PATH="$PWD/integrations/x64dbg/.local/toolchains/go/bin:$PATH" GOMODCACHE="$PWD/integrations/x64dbg/.local/go-work/pkg/mod" GOCACHE="$PWD/integrations/urca/.local/go-cache" GOPROXY=off GOTOOLCHAIN=local
cd backend
umask 077
python3 - <<'PY'
import os,subprocess,tempfile,secrets,json,http.client
for path in ['/props','/slots']:
 c=http.client.HTTPConnection('127.0.0.1',8080,timeout=5)
 c.request('GET',path)
 v=json.loads(c.getresponse().read())
 if path=='/props':
  if v['model_alias']!='qwen-reasoning' or v['total_slots']!=1 or v['default_generation_settings']['n_ctx']!=65536:raise SystemExit("Expected one qwen-reasoning slot of 65536 tokens")
 elif v[0]['is_processing']:raise SystemExit('Model busy')
from pathlib import Path
with tempfile.TemporaryDirectory() as tmp:
 d=Path(tmp)
 (d/'key').write_text(secrets.token_hex(32))
 with (d/'proof').open('w') as f:
  subprocess.run(['go','run','./cmd/localmodelqual','-endpoint','http://127.0.0.1:8080/v1','-model','qwen-reasoning','-token-file',str(d/'key'),'-max-tokens','4096','-timeout','240s','-probe'],stdout=f,check=True)
 print(json.loads((d/'proof').read_text())['status'],flush=True)
 subprocess.run(['go','test','-race','-count=1','-timeout=11m','-v','./pkg/urca','-run','^TestAssisted_'],env=dict(os.environ,URCA_D7_PROBE_DIR=tmp,URCA_D7_WIDE='1'),check=True)
PY
