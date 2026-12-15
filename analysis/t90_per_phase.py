"""T90 (90th percentile response time) per phase, per gNB and overall, in ms.

Usage: python3 t90_per_phase.py <arm folder>

A failed request counts as 10,000 ms. T90 = value number ceil(0.9 n) of the sorted data (nearest rank).
"""
import sys
from collections import defaultdict
from common import read_requests, read_phase_starts, p90, SITES, phase_numbers

durations = defaultdict(list)
for r in read_requests(sys.argv[1]):
    for s in (r['group'], 'all'):
        durations[(r['phase_no'], s)].append(r['duration'])

ues = read_phase_starts(sys.argv[1])
print('phase | UEs gNB-1:gNB-2:gNB-3 | T90 gNB-1 | T90 gNB-2 | T90 gNB-3 | T90 all (ms)')
for f in phase_numbers(sys.argv[1]):
    t = [p90(durations[(f, s)]) for s in SITES + ['all']]
    print(f'{f} | {ues[f][1]} | ' + ' | '.join(f'{x:.1f}' for x in t))
