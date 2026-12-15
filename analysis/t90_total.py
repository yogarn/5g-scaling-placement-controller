"""T90 (90th percentile response time) over the whole run, per gNB and overall, in ms.

Usage: python3 t90_total.py <arm folder>

A failed request counts as 10,000 ms. T90 = value number ceil(0.9 n) of the sorted data (nearest rank).
"""
import sys
from collections import defaultdict
from common import read_requests, p90, SITES

durations = defaultdict(list)
for r in read_requests(sys.argv[1]):
    durations[r['group']].append(r['duration'])
    durations['all'].append(r['duration'])

print('site | requests | T90 (ms)')
for s in SITES + ['all']:
    print(f'{s} | {len(durations[s])} | {p90(durations[s]):.1f}')
