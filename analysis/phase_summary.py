"""Worst phase, number of phases that meet the SLO, and the longest streak of violating windows.

Usage: python3 phase_summary.py <arm folder>

- worst phase = phase with the highest V (all gNBs)
- phase meets the SLO = V <= 10% (equivalent to T90 <= 150 ms)
- longest violation streak = longest run of consecutive 15 s windows with V > 10%
  (windows start at the beginning of the experiment; a coarse measure of recovery time, not an exact one)
"""
import sys
from collections import defaultdict
from common import read_requests, read_phase_starts, phase_numbers

folder = sys.argv[1]
t0 = read_phase_starts(folder)[1][0]
sent_p, viol_p = defaultdict(int), defaultdict(int)
sent_w, viol_w = defaultdict(int), defaultdict(int)
for r in read_requests(folder):
    sent_p[r['phase_no']] += 1; viol_p[r['phase_no']] += r['violated']
    w = int((r['start_time'] - t0) // 15)
    sent_w[w] += 1; viol_w[w] += r['violated']

v_phase = {f: 100 * viol_p[f] / sent_p[f] for f in phase_numbers(folder)}
worst = max(v_phase, key=v_phase.get)
print(f'worst phase: {worst} (V = {v_phase[worst]:.2f}%)')
print(f"phases meeting the SLO (V <= 10%): {sum(v <= 10 for v in v_phase.values())} of {len(v_phase)}")

longest = running = end = 0
for w in range(56):
    if sent_w[w] and 100 * viol_w[w] / sent_w[w] > 10:
        running += 1
        if running > longest:
            longest, end = running, w
    else:
        running = 0
print(f'longest streak of consecutive 15 s windows with V > 10%: {longest} windows = {longest * 15} s'
      + (f' (ends {(end + 1) * 15} s after the start)' if longest else ''))
