"""Read-only service probes and a bounded synthetic inference workload."""
import http.client,json,time,subprocess,threading
from pathlib import Path

def request(port,path,data=None,headers=None,timeout=5):
    conn=http.client.HTTPConnection('127.0.0.1',port,timeout=timeout)
    try:
        conn.request('GET' if data is None else 'POST',path,None if data is None else json.dumps(data),headers or {})
        r=conn.getresponse()
        body=r.read(1048576)
        if r.status!=200: raise RuntimeError(r.status)
        if body.startswith(b'event:') or body.startswith(b'data:'):
            body=next(line[5:] for line in body.splitlines() if line.startswith(b'data:'))
        return json.loads(body)
    finally: conn.close()

def sample():
    gpu=int(subprocess.check_output(['nvidia-smi','--query-gpu=memory.used','--format=csv,noheader,nounits'],timeout=5))
    available=int(Path('/proc/meminfo').read_text().split('MemAvailable:')[1].split()[0])
    swap=[int(v.split()[1]) for v in Path('/proc/vmstat').read_text().splitlines() if v.startswith('pswp')]
    pressure=int(Path('/proc/pressure/io').read_text().split('full ')[1].split('total=')[1])
    return [gpu,available,*swap,pressure]

def log(**values):
    print(json.dumps(dict(seconds=round(time.monotonic()-start,2),**values)),flush=True)

def watch():
    while not done.is_set():
        try:
            s=sample()
            log(resources=s)
            if s[1]<2097152: done.set()
        except Exception as e: log(monitor_error=type(e).__name__)
        done.wait(2)

def probe():
    token=Path('integrations/urca/.local/d5-runtime/domain-token').read_text().strip()
    status=request(18750,'/ready',headers={'Authorization':'Bearer '+token})
    log(domain=status.get('admission'))
    for port in [8765,18752]:
        t=time.monotonic()
        headers={'Content-Type':'application/json','Accept':'application/json, text/event-stream'}
        if port==18752: headers['Authorization']='Bearer '+token
        r=request(port,'/mcp',dict(jsonrpc='2.0',id=1,method='initialize',params=dict(protocolVersion='2025-11-25',capabilities={},clientInfo=dict(name='d7-check',version='1'))),headers)
        log(port=port,server=r['result']['serverInfo']['name'],latency=round(time.monotonic()-t,3))

def generate(i):
    ref='sample-'+str(120+i)
    cancel=i==0
    question='Count from 1 to 300 in words.' if cancel else 'Reference value in tags <id>'+ref+'</id>\n'+'Historical observation. '*(590 if i%2==0 else 5)+'Copy only the characters inside the id tags, without tags, labels, or punctuation after the value.'
    body=dict(model='qwen-reasoning',messages=[dict(role='user',content=question)],temperature=0,max_tokens=768,stream=True,stream_options=dict(include_usage=True))
    conn=http.client.HTTPConnection('127.0.0.1',8080,timeout=65)
    t=time.monotonic()
    first=visible=None
    answer=''
    usage={}
    try:
        conn.request('POST','/v1/chat/completions',json.dumps(body),{'Content-Type':'application/json'})
        response=conn.getresponse()
        if response.status!=200:raise RuntimeError(response.status)
        for line in response:
            if not line.startswith(b'data: '): continue
            if line.strip()==b'data: [DONE]':break
            event=json.loads(line[6:])
            usage=event.get('usage') or usage
            for choice in event.get('choices',[]):
                delta=choice.get('delta',{})
                if delta.get('content') or delta.get('reasoning_content'):
                    first=first or round(time.monotonic()-t,3)
                if delta.get('content'):
                    visible=visible or round(time.monotonic()-t,3)
                    answer+=delta['content']
            if done.is_set() or (first and cancel):break
        response.close()
    finally: conn.close()
    if cancel:
        end=time.monotonic()
        while time.monotonic()-end<10:
            if not request(8080,'/slots')[0]['is_processing']:break
            time.sleep(.15)
        log(cancelled=bool(first),idle=not request(8080,'/slots')[0]['is_processing'],recovery=round(time.monotonic()-end,3))
    else:
        log(case=i,first=first,visible=visible,elapsed=round(time.monotonic()-t,3),correct=answer.strip()==ref,prompt=usage.get('prompt_tokens'),output=usage.get('completion_tokens'))

if __name__=='__main__':
    start=time.monotonic()
    done=threading.Event()
    props=request(8080,'/props')
    assert Path(props['model_path']).name=='Qwen4-35B-A3B-Uncensored-Q4_K_M.gguf' and props['total_slots']==1
    log(context=props['default_generation_settings']['n_ctx'],slots=props['total_slots'])
    threading.Thread(target=watch,daemon=True).start()
    for i in range(61):
        if done.wait(max(0,start+30*i-time.monotonic())):break
        if i%10==0:
            try:probe()
            except Exception as e:log(probe_error=type(e).__name__)
        try:
            if not request(8080,'/slots')[0]['is_processing']:generate(i)
            else:log(skipped_busy=i)
        except Exception as e:log(error=type(e).__name__,case=i)
    log(finished=True,low_memory=done.is_set())
    done.set()
