"""Compare generation and retrieval at fixed prompt lengths on a single idle llama.cpp slot."""
import http.client
import json
import time
from loaded import sample

def emit(**row):
    print(json.dumps(row),flush=True)

def api(port,path,body=None,key=None,timeout=10):
    conn=http.client.HTTPConnection("127.0.0.1",port,timeout=timeout)
    try:
        headers={"Content-Type":"application/json"}
        if key:headers['Authorization']='Bearer '+key
        conn.request("POST" if body else "GET",path,json.dumps(body) if body else None,headers)
        response=conn.getresponse()
        if response.status!=200: raise RuntimeError((path,response.status))
        return json.loads(response.read())
    finally:
        conn.close()

def speed(port,key,ctx):
    props=api(port,'/props',key=key)
    actual=props['default_generation_settings']['n_ctx']
    if actual!=ctx or props['total_slots']!=1:raise RuntimeError(("unexpected allocation",actual))
    emit(context=ctx,build=props['build_info'],gpu=sample()[0])
    for i in range(3):
        if api(port,'/slots',key=key)[0]['is_processing']:
            raise RuntimeError("busy")
        result=api(port,'/completion',dict(prompt=f"Test {i}. "+'Historical observation. '*590+" List the integers from one to one hundred.",temperature=0,n_predict=96,ignore_eos=True,cache_prompt=False),key,90)
        timing=result['timings']
        emit(context=ctx,trial=i,prompt=timing['prompt_n'],generated=timing['predicted_n'],prefill=round(timing['prompt_per_second'],2),decode=round(timing['predicted_per_second'],2),prompt_ms=timing['prompt_ms'])

def retrieve(port,key,ctx,n):
    ref="iris-7284"
    filler=" Archived sample."
    per=len(api(port,'/tokenize',dict(content=filler*100,add_special=False),key)['tokens'])/100
    count=int((n-150)/per)
    text=filler*(count//3)+"\nThe only reference is <id>"+ref+"</id>\n"+filler*(count-count//3)+"\nCopy only the value inside the id tags. No explanation or extra punctuation."
    start=time.monotonic()
    result=api(port,'/v1/chat/completions',dict(model='qwen-reasoning',messages=[dict(role='user',content=text)],temperature=0,max_tokens=256,cache_prompt=False),key,1800)
    answer=result['choices'][0]['message']['content'] or ''
    emit(context=ctx,target=n,seconds=round(time.monotonic()-start,2),correct=answer.strip()==ref,tokens=result['usage']['prompt_tokens'],output=result['usage']['completion_tokens'],finish=result['choices'][0]['finish_reason'])
