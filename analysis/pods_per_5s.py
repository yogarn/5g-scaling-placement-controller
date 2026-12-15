"""Pod count at every 5 s snapshot over the whole experiment (time series).

Usage: python3 pods_per_5s.py <arm folder>

Per snapshot: total Pods and Pods on each node (gnb1, gnb-2, gnb-3, core-5g), including the static CN-MEC Pods
with vertical offloading.
"""
import sys
from common import read_metrics, read_phase_starts, NODES, STATIC_CORE_POD_PREFIX, phase_seconds

folder = sys.argv[1]
starts = read_phase_starts(folder)
t0, t1 = starts[1][0], starts[max(starts)][0] + phase_seconds(folder)

print('seconds since start | phase | total | ' + ' | '.join(NODES))
for m in read_metrics(folder):
    t = m['sample_time']
    if not (t0 <= t < t1):
        continue
    per_node = {n: 0 for n in NODES}
    for p in m['pods']:
        if (p['phase'] in ('Running', 'Pending') and 'pedestrian' in p['name']
                and not p['name'].startswith(STATIC_CORE_POD_PREFIX)):
            per_node[p['node']] = per_node.get(p['node'], 0) + 1
    cp = m.get('core_pods', 0) or 0
    per_node['core-5g'] += sum(1 for x in cp if x.get('node')) if isinstance(cp, list) else cp
    phase = min(max(starts), int((t - t0) // phase_seconds(folder)) + 1)
    print(f"{t - t0:.0f} | {phase} | {sum(per_node.values())} | " + ' | '.join(str(per_node[n]) for n in NODES))
