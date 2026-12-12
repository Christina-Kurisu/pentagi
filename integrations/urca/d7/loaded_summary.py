"""Summarize the loaded-server run without opening any service connections."""
from pathlib import Path
import json
import sys

folder=Path(__file__).resolve().parents[1]/'evidence/d7-loaded'
name=sys.argv[1] if len(sys.argv)>1 else '64k-soak'
if name not in ('samples','64k-soak'):raise SystemExit("Select samples or 64k-soak")
rows=[json.loads(line) for line in (folder/(name+'.jsonl')).read_text().splitlines()]
if name=='samples':
    rows=[r for r in rows if r['seconds']<570]
else:
    rows[0]['context']=65536
    rows[0]['slots']=1
requests=[r for r in rows if 'correct' in r]
resources=[r['resources'] for r in rows if 'resources' in r]
summary={
    "seconds":rows[-1]['seconds'],
    "completed":rows[-1].get('finished',False) and rows[-1]['seconds']>=1800,
    "context":rows[0]['context'],
    "slots":rows[0]['slots'],
    "errors":[r for r in rows if any('error' in k for k in r)],
    "skipped_busy":[r['skipped_busy'] for r in rows if 'skipped_busy' in r],
    "cancellation":[r for r in rows if 'cancelled' in r],
    "samples":len(resources),
    "peak_gpu_MiB":max(r[0] for r in resources),
    "min_available_KiB":min(r[1] for r in resources),
    "swap_in_pages":resources[-1][2]-resources[0][2],
    "swap_out_pages":resources[-1][3]-resources[0][3],
    "system_io_full_us":resources[-1][4]-resources[0][4],
    "guest_mcp_seconds":[r['latency'] for r in rows if r.get('port')==8765],
}
for name,parity in [('short',1),('long',0)]:
    group=[r for r in requests if r['case']%2==parity]
    summary[name]=dict(total=len(group),incorrect=[r['case'] for r in group if not r['correct']],
        first_over_5s=[r['case'] for r in group if r['first'] is None or r['first']>=5],
        visible_over_5s=[r['case'] for r in group if r['visible'] is None or r['visible']>=5],
        duration_over_target=[r['case'] for r in group if r['elapsed']>=(10 if parity else 60)],
        max_duration=max((r['elapsed'] for r in group),default=None))
print(json.dumps(summary,indent=2))
