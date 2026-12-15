"""Sensitivity test of the SLO-HPA lower bound L0: V, highest phase T90, and Pods for each L0 value.

Usage: python3 l0_sensitivity.py <L0 folder> [method folder, default slo-hpa]
Example: python3 l0_sensitivity.py dataset/00_preliminary/01_latency_floor_sensitivity

For every folder L0_<value>ms/r<n>/<arm> the script prints V over the whole run, the highest T90 of the seven
phases, the time-weighted mean Pod count, and the maximum Pod count.
"""
import sys
from collections import defaultdict
from pathlib import Path
from common import read_requests, read_metrics, read_phase_starts, count_pods, p90

root = Path(sys.argv[1])
arm = sys.argv[2] if len(sys.argv) > 2 else 'slo-hpa'

print('L0 | repetition | V (%) | highest phase T90 (ms) | time-weighted mean Pods | max Pods')
for folder in sorted(root.glob(f'L0_*ms/r*/{arm}')):
    durations, violating, n = defaultdict(list), 0, 0
    for r in read_requests(folder):
        durations[r['phase_no']].append(r['duration'])
        violating += r['violated']; n += 1
    starts = read_phase_starts(folder)
    t_start, t_end = starts[1][0], starts[7][0] + 120
    snapshots = read_metrics(folder)
    pod_seconds, pod_max = 0.0, 0
    for i, m in enumerate(snapshots):
        nxt = snapshots[i + 1]['sample_time'] if i + 1 < len(snapshots) else t_end
        duration = min(nxt, t_end) - max(m['sample_time'], t_start)
        if duration > 0:
            pod_seconds += count_pods(m) * duration
            pod_max = max(pod_max, count_pods(m))
    highest = max(p90(v) for v in durations.values())
    print(f"{folder.parts[-3]} | {folder.parts[-2]} | {100 * violating / n:.2f} | {highest:.1f} | {pod_seconds / (t_end - t_start):.2f} | {pod_max}")
