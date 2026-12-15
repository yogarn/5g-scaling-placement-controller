"""Pod-minutes: total Pod usage over the experiment (Pods x minutes).

Usage: python3 pod_minutes.py <arm folder>

Each snapshot's Pod count is assumed to hold until the next snapshot. Pod-minutes = sum(Pods x duration) / 60.
"""
import sys
from common import read_metrics, read_phase_starts, count_pods, phase_seconds

folder = sys.argv[1]
starts = read_phase_starts(folder)
t_start, t_end = starts[1][0], starts[max(starts)][0] + phase_seconds(folder)

snapshots = read_metrics(folder)
pod_seconds = 0.0
for i, m in enumerate(snapshots):
    nxt = snapshots[i + 1]['sample_time'] if i + 1 < len(snapshots) else t_end
    duration = min(nxt, t_end) - max(m['sample_time'], t_start)
    if duration > 0:
        pod_seconds += count_pods(m) * duration

print(f'pod-minutes: {pod_seconds / 60:.1f}')
print(f'time-weighted mean Pods: {pod_seconds / (t_end - t_start):.2f}')
