"""U5 UI behavior faults in a disposable copy; never mutate the shared checkout."""
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import tempfile
ROOT=Path(__file__).resolve().parents[3]
SOURCE=ROOT/'frontend'
OUT=ROOT/'integrations/urca/evidence/u5'
CASES=[('active_external_content',"disallowedElements={['img', 'a']}",'disallowedElements={[]}'),('changed_binding','conversation?.binding === status.binding','true'),('refresh_writes','setConversations(list);','setConversations(list); void api.post(root, {});'),('target_selection',"target === 'urca' ?",'false ?')]
def main():
    results=[]
    with tempfile.TemporaryDirectory(prefix='pentagi-u5-ui-faults-') as temporary:
        tree=Path(temporary)/'frontend';shutil.copytree(SOURCE,tree,symlinks=True,ignore=shutil.ignore_patterns('node_modules','dist','test-results','playwright-report','.git'));(tree/'node_modules').symlink_to(SOURCE/'node_modules',target_is_directory=True);file=tree/'src/features/flows/urca/flow-urca-assistant.tsx';original=file.read_text()
        for name,before,after in CASES:
            assert before in original,name;file.write_text(original.replace(before,after,1));child=subprocess.Popen([str(SOURCE/'node_modules/.bin/vitest'),'run','src/features/flows/urca/flow-urca-assistant.test.tsx'],cwd=tree,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,start_new_session=True,env={**os.environ,'NODE_OPTIONS':'--max-old-space-size=512'})
            try:raw=child.communicate(timeout=30)[0]
            except subprocess.TimeoutExpired:os.killpg(child.pid,signal.SIGKILL);child.wait();raise AssertionError('UI fault timeout')
            (OUT/('frontend-mutation-'+name+'.log')).write_bytes(raw);killed=child.returncode!=0 and b'FAIL ' in raw and b'flow-urca-assistant.test.tsx:' in raw and b'Test Files' in raw and (b'AssertionError' in raw or b'expect(' in raw);results.append({'fault':name,'assertion_failure':killed,'exit_code':child.returncode});assert killed,(name,raw.decode()[-1000:]);file.write_text(original)
    (OUT/'frontend-mutations.json').write_text(json.dumps({'scope':'disposable frontend copy, bounded process groups','faults':results},indent=2)+'\n');print('U5 UI assertion-reaching faults:',len(results))
if __name__=='__main__':main()
