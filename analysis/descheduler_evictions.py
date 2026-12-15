"""Descheduler evictions: source and destination node, scores, and time until the replacement is ready.

Usage: python3 descheduler_evictions.py <run folder or controller log> [<arm folder with metrics.jsonl>]

Source: lines `descheduler evicted pod=... source=... candidate_dest=... delta=... source_score=... destination_score=...`
of the controller log. The replacement is the next `scheduler bound` line after the eviction. If an arm folder is given,
the time to ready = ready_at of the replacement Pod (metrics.jsonl) minus the eviction time.
"""
import re
import sys
from datetime import datetime, timezone
from pathlib import Path
from common import find_file, read_metrics

EVICT = re.compile(r'^(\S+ \S+) descheduler evicted pod=(\S+) source=(\S+) candidate_dest=(\S+) delta=(\S+) source_score=(\S+) destination_score=(\S+)')
BOUND = re.compile(r'^(\S+ \S+) scheduler bound pod=(\S+) uid=(\S+) node=(\S+)')


def log_time(text):
    return datetime.strptime(text, '%Y/%m/%d %H:%M:%S.%f').replace(tzinfo=timezone.utc).timestamp()


def iso_time(text):
    return datetime.strptime(text, '%Y-%m-%dT%H:%M:%SZ').replace(tzinfo=timezone.utc).timestamp()


# a run folder supplies both the log and metrics.jsonl
metrics_folder = sys.argv[2] if len(sys.argv) > 2 else (find_file(sys.argv[1], 'controller-decisions.log', 'controller.log').parent if Path(sys.argv[1]).is_dir() else None)
ready_at = {}
if metrics_folder:
    for m in read_metrics(metrics_folder):
        for p in m['pods']:
            if p.get('ready_at'):
                ready_at[p['uid']] = iso_time(p['ready_at'])

lines = open(find_file(sys.argv[1], 'controller-decisions.log', 'controller.log')).read().splitlines()
print('time | source | destination (candidate) | delta | source score | destination score | replacement node | seconds to ready')
for i, line in enumerate(lines):
    e = EVICT.match(line)
    if not e:
        continue
    time, pod, source, dest, delta, s_score, d_score = e.groups()
    replacement_node, wait = '-', '-'
    for later in lines[i + 1:]:
        b = BOUND.match(later)
        if b:
            replacement_node = b.group(4)
            uid = b.group(3)
            if uid in ready_at:
                wait = f'{ready_at[uid] - log_time(time):.1f}'
            break
    print(f'{time} | {source} | {dest} | {float(delta):.3f} | {float(s_score):.3f} | {float(d_score):.3f} | {replacement_node} | {wait}')
