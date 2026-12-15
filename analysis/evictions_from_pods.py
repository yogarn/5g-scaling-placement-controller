"""Pods that were moved (evicted), reconstructed from the Pod snapshots (cross-check of the descheduler log).

Usage: python3 evictions_from_pods.py <arm folder>

In the placement experiment the replica count is fixed, so a dynamic Pod that disappears from the 5 s snapshots
was moved. For each vanished Pod the script prints the last time it was seen and its node, then the replacement
(the Pod created closest after it) with its node and its time to ready. Static CN-MEC Pods are ignored.
The authoritative record of evictions is the descheduler log; see descheduler_evictions.py.
"""
import sys
from datetime import datetime, timezone
from common import read_metrics, read_phase_starts, STATIC_CORE_POD_PREFIX

folder = sys.argv[1]
snapshots = read_metrics(folder)
t0 = read_phase_starts(folder)[1][0]


def seconds(t):
    return datetime.strptime(t, '%Y-%m-%dT%H:%M:%SZ').replace(tzinfo=timezone.utc).timestamp()


seen = {}   # uid -> [first seen, last seen, node, created, ready]
for m in snapshots:
    for p in m['pods']:
        if 'pedestrian' not in p['name'] or p['name'].startswith(STATIC_CORE_POD_PREFIX) or p['phase'] != 'Running':
            continue
        e = seen.setdefault(p['uid'], [m['sample_time'], m['sample_time'], p['node'],
                                       seconds(p['created_at']) if p.get('created_at') else None,
                                       seconds(p['ready_at']) if p.get('ready_at') else None])
        e[1] = m['sample_time']
        e[4] = seconds(p['ready_at']) if p.get('ready_at') else e[4]

last = snapshots[-1]['sample_time']
vanished = sorted((e for e in seen.values() if e[1] < last - 10), key=lambda e: e[1])
created = sorted((e for e in seen.values() if e[3] and e[3] > t0 - 1), key=lambda e: e[3])

print('no | seconds since start | source node | replacement node | seconds to ready')
for i, e in enumerate(vanished, 1):
    repl = next((c for c in created if c[3] >= e[1] - 30 and c is not e), None)
    if repl:
        wait = (repl[4] - repl[3]) if repl[4] else float('nan')
        print(f'{i} | {e[1] - t0:.0f} | {e[2]} | {repl[2]} | {wait:.0f}')
        created.remove(repl)
    else:
        print(f'{i} | {e[1] - t0:.0f} | {e[2]} | - | -')
print(f'Pods moved: {len(vanished)}')
