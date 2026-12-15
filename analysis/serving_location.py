"""Requests by the location of the Pod that served them (AN-MEC or CN-MEC): share, T90 and V.

Usage: python3 serving_location.py <arm folder>

Only successful requests have a serving location (field server_node, written by the application).
'CN-MEC' = node core-5g, everything else is AN-MEC. T90 and V are computed separately for each location.
"""
import sys
from common import read_requests, p90

durations = {'AN-MEC': [], 'CN-MEC': []}
violating = {'AN-MEC': 0, 'CN-MEC': 0}
for r in read_requests(sys.argv[1]):
    if not r['ok']:
        continue
    place = 'CN-MEC' if r.get('server_node') == 'core-5g' else 'AN-MEC'
    durations[place].append(r['duration'])
    violating[place] += r['late']

total = sum(len(v) for v in durations.values())
print('serving location | successful requests | share (%) | T90 (ms) | V (% of successful)')
for place, d in durations.items():
    if d:
        print(f'{place} | {len(d)} | {100 * len(d) / total:.1f} | {p90(d):.1f} | {100 * violating[place] / len(d):.2f}')
