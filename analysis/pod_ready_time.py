"""Time for a Pod to become ready after it was created.

Usage: python3 pod_ready_time.py <arm folder>

Where the numbers come from: the resource monitor (utils/monitor_resources.py) reads the Pods from the Kubernetes
API every 5 s and stores creationTimestamp (created_at) and the Ready condition time (ready_at) of each Pod
in metrics.jsonl (fields from utils/control_overhead.py).
Each Pod (by uid) is counted once: ready_at - created_at in seconds, grouped by the node the Pod runs on.
"""
import statistics
import sys
from collections import defaultdict
from datetime import datetime, timezone
from common import read_metrics


def seconds(t):
    return datetime.strptime(t, '%Y-%m-%dT%H:%M:%SZ').replace(tzinfo=timezone.utc).timestamp()


ready = {}
for m in read_metrics(sys.argv[1]):
    for p in m['pods']:
        if 'pedestrian' in p['name'] and p.get('created_at') and p.get('ready_at'):
            ready[p['uid']] = (p['node'], seconds(p['ready_at']) - seconds(p['created_at']))

per_node = defaultdict(list)
for node, t in ready.values():
    per_node[node].append(t)

print('node | Pods | min | median | max (seconds)')
for node, v in sorted(per_node.items()):
    print(f'{node} | {len(v)} | {min(v):.0f} | {statistics.median(v):.0f} | {max(v):.0f}')
