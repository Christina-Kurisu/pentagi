"""Measure two server starts with the single existing guest and synthetic evidence."""
import argparse
import http.client
import json
import os
from pathlib import Path
import secrets
import signal
import subprocess
import tempfile
import threading
import time

root = Path(__file__).resolve().parents[3]
parser = argparse.ArgumentParser()
parser.add_argument("model", type=Path)
args = parser.parse_args()
if args.model.name != "Qwen4-35B-A3B-Uncensored-Q4_K_M.gguf" or not args.model.is_file():
    raise SystemExit("Select the Q4_K_M model file")
os.umask(0o077)
env = dict(os.environ, GOMODCACHE=str(root/"integrations/x64dbg/.local/go-work/pkg/mod"), GOCACHE=str(root/"integrations/urca/.local/go-cache"), GOPROXY="off", GOTOOLCHAIN="local")
go = root/"integrations/x64dbg/.local/toolchains/go/bin/go"
def sample():
    gpu = int(subprocess.check_output(["nvidia-smi","--query-gpu=memory.used","--format=csv,noheader,nounits"],timeout=4))
    ram = int(Path("/proc/meminfo").read_text().split("MemAvailable:")[1].split()[0])
    swap = [int(v.split()[1]) for v in Path("/proc/vmstat").read_text().splitlines() if v.startswith("pswp")]
    io = int(Path("/proc/pressure/io").read_text().split("full ")[1].split("total=")[1])
    return [gpu,ram,*swap,io]

def first_token(key):
    content = "Reference value in tags <id>sample-42</id>\n" + "Historical observation. " * 590 + "Copy only the characters inside the id tags, without tags, labels, or punctuation after the value."
    conn = http.client.HTTPConnection("127.0.0.1",18757,timeout=60)
    started = time.monotonic()
    conn.request("POST","/v1/chat/completions",json.dumps({"model":"urca-q4","messages":[{"role":"user","content":content}],"stream":True,"stream_options":{"include_usage":True},"temperature":0,"max_tokens":768}),{"Authorization":"Bearer "+key.read_text().strip(),"Content-Type":"application/json"})
    response=conn.getresponse()
    if response.status!=200:
        raise RuntimeError("stream refused")
    answer=""
    usage={}
    for line in response:
        if not line.startswith(b"data: "):
            continue
        if line.strip()==b"data: [DONE]":
            break
        event=json.loads(line[6:])
        usage=event.get("usage") or usage
        for choice in event.get("choices",[]):
            text=choice.get("delta",{}).get("content")
            if text:
                if not answer:
                    print("first content seconds",round(time.monotonic()-started,3))
                answer+=text
    conn.close()
    print("sample",repr(answer[:100]),"stream seconds",round(time.monotonic()-started,3),"prompt tokens",usage.get("prompt_tokens"),"completion tokens",usage.get("completion_tokens"),"reference correct",answer.strip()=="sample-42",flush=True)
    if answer.strip()!="sample-42" or not 0<usage.get("prompt_tokens",0)<=3328:
        raise RuntimeError("stream did not qualify")

def run(d):
    key = d/"key"
    key.write_text(secrets.token_hex(32))
    env["URCA_D7_PROBE_DIR"]=str(d)
    def command(parts,**kwargs):
        subprocess.run([go,*parts],cwd=root/"backend",env=env,check=True,timeout=180,**kwargs)
    def monitor():
        while not stop.wait(.5):
            readings.append(sample())
    for i in range(2):
        readings=[sample()]
        print("baseline MiB GPU, KiB available, swap in/out, io full us",readings[0],flush=True)
        stop=threading.Event()
        worker=threading.Thread(target=monitor,daemon=True)
        start=time.monotonic()
        with (d/"log").open("w") as log:
            server=subprocess.Popen(["llama-server","-m",str(args.model),"--alias","urca-q4","--host","127.0.0.1","--port","18757","--api-key-file",str(key),"--load-mode","mmap","--lazy-mode","on","--parallel","1","--ctx-size","4096","--cache-ram","0","--fit","on","--fit-target","1536","--no-mmproj","--reasoning-budget","0"],stdout=log,stderr=log)
            worker.start()
            try:
                while True:
                    if server.poll() is not None or time.monotonic()-start>120:
                        raise RuntimeError("model startup failed")
                    try:
                        conn=http.client.HTTPConnection("127.0.0.1",18757,timeout=2)
                        conn.request("GET","/health")
                        if conn.getresponse().status==200:
                            break
                    except OSError:
                        pass
                    finally:
                        conn.close()
                    time.sleep(.4)
                print("loaded seconds",round(time.monotonic()-start,2),"resources",sample(),flush=True)
                with (d/"proof").open("w") as proof:
                    command(["run","./cmd/localmodelqual","-endpoint","http://127.0.0.1:18757/v1","-model","urca-q4","-token-file",str(key),"-max-tokens","768","-timeout","60s","-probe"],stdout=proof)
                print("protocol",json.loads((d/"proof").read_text())["status"],flush=True)
                command(["test","-race","-count=1","-v","./pkg/urca","-run","^TestAssisted_"])
                first_token(key)
            finally:
                stop.set()
                worker.join(6)
                if server.poll() is None:
                    server.send_signal(signal.SIGINT)
                    try:
                        server.wait(timeout=15)
                    except subprocess.TimeoutExpired:
                        server.kill()
                        server.wait()
                print("samples, peak GPU MiB, minimum available KiB, swap in/out delta, io full us delta",len(readings),max(v[0] for v in readings),min(v[1] for v in readings),*[readings[-1][j]-readings[0][j] for j in (2,3,4)],flush=True)
                for line in (d/"log").read_text().splitlines():
                    if "prompt eval time" in line:
                        print(line.split("prompt eval time")[1])
with tempfile.TemporaryDirectory() as folder:
    run(Path(folder))
