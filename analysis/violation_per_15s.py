"""V (SLO violation rate) in every 15 s window inside one phase.

Usage: python3 violation_per_15s.py <arm folder> [phase number] [gnb-1|gnb-2|gnb-3]

A request belongs to the window of its send time (start_time). Without a site name all gNBs are counted.
"""
import sys
from common import read_requests, read_phase_starts, phase_numbers, phase_seconds

folder = sys.argv[1]
phases = [int(sys.argv[2])] if len(sys.argv) > 2 else phase_numbers(folder)
site = sys.argv[3] if len(sys.argv) > 3 else None
for phase in phases:
    print(f'=== phase {phase}')
    start = read_phase_starts(folder)[phase][0]

    n = phase_seconds(folder) // 15
    sent, violated = [0] * n, [0] * n
    for r in read_requests(folder):
        if r['phase_no'] != phase or (site and r['group'] != site):
            continue
        w = int((r['start_time'] - start) // 15)
        if 0 <= w < n:
            sent[w] += 1
            violated[w] += r['violated']

    print('seconds in phase | requests | violating | V (%)')
    for w in range(n):
        v = 100 * violated[w] / sent[w] if sent[w] else float('nan')
        print(f'{w * 15}-{w * 15 + 15} | {sent[w]} | {violated[w]} | {v:.2f}')
