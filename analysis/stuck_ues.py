"""Check for stuck UEs: UEs with a long streak of consecutive failures.

Usage: python3 stuck_ues.py <arm folder>

Per gNB: how many UEs ever failed 25 or more times in a row, and the longest streak.
A stuck UE = only some UEs of one gNB fail continuously while the other UEs of that gNB are normal (test tool fault).
If all UEs of a gNB fail together while its Pods are overloaded, that is method behaviour, not a stuck UE.
"""
import sys
from collections import defaultdict
from common import read_requests

sequence = defaultdict(list)
for r in read_requests(sys.argv[1]):
    sequence[(r['group'], r['ue_index'])].append((r['start_time'], r['ok']))

longest = defaultdict(list)
for (site, ue), s in sequence.items():
    s.sort()
    best = current = 0
    for _, ok in s:
        current = 0 if ok else current + 1
        best = max(best, current)
    longest[site].append(best)

print('site | UEs | UEs with >= 25 consecutive failures | longest streak')
for site in sorted(longest):
    v = longest[site]
    print(f'{site} | {len(v)} | {sum(x >= 25 for x in v)} | {max(v)}')
