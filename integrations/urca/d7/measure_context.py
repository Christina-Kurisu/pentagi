"""Measure a running single-slot model with synthetic inputs and periodic resource samples."""
import sys,time,threading
from context_bench import api,speed,retrieve,sample,emit
from loaded import probe
import loaded

ctx=int(sys.argv[1])
port=int(sys.argv[2])
key=None
start=time.monotonic()
loaded.start=start
def monitor():
    while not stop.wait(3):
        emit(seconds=round(time.monotonic()-start,2),resources=sample())
stop=threading.Event()
loaded.done=stop
thread=threading.Thread(target=monitor,daemon=True)
thread.start()
try:
    if 'resume' not in sys.argv: speed(port,key,ctx)
    for n in ([] if 'resume' in sys.argv else [8192,ctx-512]):
        if api(port,'/slots')[0]['is_processing']:raise RuntimeError("busy")
        retrieve(port,key,ctx,n)
    if len(sys.argv)>3:
        i=0
        while time.monotonic()-start<1800:
            t=time.monotonic()
            if i%10==0:
                try:probe()
                except Exception as e:emit(probe_error=type(e).__name__)
            if api(port,'/props')['default_generation_settings']['n_ctx']!=ctx:raise RuntimeError("context changed")
            if not api(port,'/slots')[0]['is_processing']:loaded.generate(i)
            else:emit(skipped_busy=i)
            i+=1
            time.sleep(max(0,min(30+t,1800+start)-time.monotonic()))
    emit(finished=True,seconds=round(time.monotonic()-start,2))
finally:
    stop.set()
    thread.join(6)
