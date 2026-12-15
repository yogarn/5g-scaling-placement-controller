"""V (SLO violation rate) over the whole run, per gNB and overall.

Usage: python3 violation_total.py <arm folder>

V = (failed requests + successful requests slower than 150 ms) / requests sent x 100%
"""
import sys
from common import read_requests, SITES

count = {s: dict(sent=0, failed=0, late=0) for s in SITES + ['all']}
for r in read_requests(sys.argv[1]):
    for s in (r['group'], 'all'):
        count[s]['sent'] += 1
        count[s]['failed'] += not r['ok']
        count[s]['late'] += r['late']

print('site | requests | failed | late | V (%)')
for s, c in count.items():
    v = 100 * (c['failed'] + c['late']) / c['sent']
    print(f"{s} | {c['sent']} | {c['failed']} | {c['late']} | {v:.2f}")
