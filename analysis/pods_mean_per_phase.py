"""Mean number of Pods per phase (R_f) and over the whole experiment (R), as defined in chapter 3.

Usage: python3 pods_mean_per_phase.py <arm folder>

R_f = mean Pod count over all cluster snapshots (every 5 s) that fall inside phase f.
R   = mean of R_f over the seven phases.
"""
import sys
from collections import defaultdict
from common import read_metrics, read_phase_starts, count_pods, phase_numbers, phase_seconds

folder = sys.argv[1]
starts = read_phase_starts(folder)
t_start = [starts[f][0] for f in phase_numbers(folder)]
t_end = t_start[-1] + phase_seconds(folder)

snapshots = defaultdict(list)
for m in read_metrics(folder):
    t = m['sample_time']
    if t_start[0] <= t < t_end:
        phase = max(i for i, s in enumerate(t_start) if s <= t) + 1
        snapshots[phase].append(count_pods(m))

print('phase | UEs gNB-1:gNB-2:gNB-3 | snapshots | R_f (Pods)')
mean = []
for f in phase_numbers(folder):
    mean.append(sum(snapshots[f]) / len(snapshots[f]))
    print(f'{f} | {starts[f][1]} | {len(snapshots[f])} | {mean[-1]:.2f}')
print(f'mean R | - | - | {sum(mean) / len(mean):.2f}')
