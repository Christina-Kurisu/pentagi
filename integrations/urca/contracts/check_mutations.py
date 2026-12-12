import argparse
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import sys
import tempfile

ROOT=Path(__file__).resolve().parents[3]


def limits():
    resource.setrlimit(resource.RLIMIT_AS,(536870912,536870912))
    resource.setrlimit(resource.RLIMIT_CPU,(10,10))


def main():
    p=argparse.ArgumentParser();p.add_argument('--output',type=Path,required=True);out=p.parse_args().output
    out.mkdir(parents=True,exist_ok=False)
    cases=[('baseline',None,None),('restart_fenced',"execution='unknown',quarantined=True,error='continuity_failed'","execution='not_started',quarantined=False,error='continuity_failed'"),('pending_cancel',"if phase=='pending':value.update(phase='terminal',execution='not_started',error='cancelled')","if phase=='pending':value.update(phase='fenced',execution='unknown',error='cancelled')"),('retention_axis',"retention='retained' if event=='complete' else 'failed'","retention='retained'"),('delivery_axis',"if event=='delivery_lost':return value","if event=='delivery_lost':return {**value,'execution':'not_started'}"),('unsafe_fence',"if phase!='pending' or value['cancel_requested'] or value['quarantined']:","if False:"),('page_digest',"if expected is not None and expected!=actual:","if False:"),('page_offset',"data[offset:end]","data[:end]"),('eof',"None if end==len(data) else str(end)","str(end)")]
    rows=[]
    for name,old,new in cases:
        with tempfile.TemporaryDirectory(prefix='urca-close-mutant-') as tmp:
            root=Path(tmp);source=root/'integrations/urca/contracts';source.mkdir(parents=True)
            for file in ('reference.py','reference_test.py'):shutil.copyfile(Path(__file__).parent/file,source/file)
            shutil.copytree(ROOT/'urca/contracts/v0',root/'urca/contracts/v0')
            if old:
                path=source/'reference.py';text=path.read_text();assert old in text,name;path.write_text(text.replace(old,new))
            child=subprocess.Popen([sys.executable,'-m','unittest','discover','-s',str(source),'-p','*_test.py'],text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,start_new_session=True,preexec_fn=limits)
            try:output,_=child.communicate(timeout=20)
            except subprocess.TimeoutExpired:
                os.killpg(child.pid,signal.SIGKILL);child.communicate();raise AssertionError(name+' timed out')
            assert child.returncode==0 if old is None else child.returncode!=0 and 'FAIL:' in output,name+'\n'+output
            (out/(name+'.log')).write_text(output);rows.append({'case':name,'exit_code':child.returncode,'passed':True})
    (out/'results.json').write_text(json.dumps(rows,indent=2)+'\n');print('baseline and eight mutation assertions passed')


if __name__=='__main__':main()
