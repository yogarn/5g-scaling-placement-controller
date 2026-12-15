"""V (SLO violation rate) per phase, per gNB and overall, with absolute counts.

Usage: python3 violation_per_phase.py <arm folder>

V = (failed requests + successful requests slower than 150 ms) / requests sent x 100%
The SLO is met in a phase and site when V <= 10% (equivalent to T90 <= 150 ms).
"""
import sys
from collections import defaultdict
from common import read_requests, read_phase_starts, SITES, phase_numbers

sent, violated = defaultdict(int), defaultdict(int)
for r in read_requests(sys.argv[1]):
    for s in (r['group'], 'all'):
        sent[(r['phase_no'], s)] += 1
        violated[(r['phase_no'], s)] += r['violated']

ues = read_phase_starts(sys.argv[1])
print('phase | UEs gNB-1:gNB-2:gNB-3 | V gNB-1 | V gNB-2 | V gNB-3 | V all (%) | violating / requests (all)')
for f in phase_numbers(sys.argv[1]):
    v = [100 * violated[(f, s)] / sent[(f, s)] for s in SITES + ['all']]
    print(f'{f} | {ues[f][1]} | ' + ' | '.join(f'{x:.2f}' for x in v) + f" | {violated[(f, 'all')]} / {sent[(f, 'all')]}")
