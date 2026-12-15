"""Whole-run results of every repetition: V, T90, failures and mean Pods.

Usage: python3 results_per_repetition.py <arm folder r1> <arm folder r2> <arm folder r3> ...
"""
import sys
from collections import defaultdict
from common import read_requests, read_metrics, read_phase_starts, count_pods, p90, phase_numbers, phase_seconds

print('repetition | requests | failed | V (%) | T90 (ms) | mean Pods (R, chapter 3)')
for i, folder in enumerate(sys.argv[1:], 1):
    durations, violating, failed = [], 0, 0
    for r in read_requests(folder):
        durations.append(r['duration']); violating += r['violated']; failed += not r['ok']
    starts = read_phase_starts(folder)
    t_start = [starts[f][0] for f in phase_numbers(folder)]
    snapshots = defaultdict(list)
    for m in read_metrics(folder):
        t = m['sample_time']
        if t_start[0] <= t < t_start[-1] + phase_seconds(folder):
            snapshots[max(k for k, s in enumerate(t_start) if s <= t)].append(count_pods(m))
    R = sum(sum(v) / len(v) for v in snapshots.values()) / len(snapshots)
    print(f'r{i} | {len(durations)} | {failed} | {100 * violating / len(durations):.2f} | {p90(durations):.1f} | {R:.2f}')
