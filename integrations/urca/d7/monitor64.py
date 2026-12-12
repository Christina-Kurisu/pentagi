"""Record system-wide pressure and the single guest's host-side memory use."""
from pathlib import Path
import json
import subprocess
import sys
import time

from loaded import sample

def read_guest():
    guests = subprocess.run(["pgrep", "-x", "qemu-system-x86"], text=True, capture_output=True).stdout.split()
    if len(guests) != 1:
        return None
    fields = Path("/proc", guests[0], "status").read_text().splitlines()
    return {row.split(":")[0]:int(row.split()[1]) for row in fields if row.startswith(("VmRSS:", "VmSwap:"))}

def run():
    start=time.monotonic()
    initial=sample()
    lowest=initial[1]
    peak=initial[0]
    before=read_guest()
    count=1
    with subprocess.Popen(["bash",str(Path(__file__).with_name("qualify64.sh"))]) as process:
        while True:
            try:
                result=process.wait(timeout=2)
                break
            except subprocess.TimeoutExpired:
                current=sample()
                count+=1
                lowest=min(lowest,current[1])
                peak=max(peak,current[0])
    last=sample()
    print(json.dumps(dict(samples=count,elapsed=round(time.monotonic()-start,2),
        peak_gpu_mib=max(peak,last[0]),min_available_kib=min(lowest,last[1]),
        swap_in_pages=last[2]-initial[2],swap_out_pages=last[3]-initial[3],
        io_full_us=last[4]-initial[4],guest_host_kib_before=before,
        guest_host_kib_after=read_guest(),exit_code=result)))
    return result

if __name__=="__main__":
    sys.exit(run())
