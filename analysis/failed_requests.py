"""Failed requests per phase and the kind of failure (HTTP status or timeout).

Usage: python3 failed_requests.py <arm folder>

A request failed if its `success` field in the log is false (recorded by the UE-side test client).
"""
import sys
from collections import Counter, defaultdict
from common import read_requests, phase_numbers

per_phase = defaultdict(Counter)
for r in read_requests(sys.argv[1]):
    if not r['ok']:
        per_phase[r['phase_no']][str(r.get('http_status'))] += 1

print('phase | failed | breakdown by HTTP status (None = no response, e.g. timeout)')
for f in phase_numbers(sys.argv[1]):
    c = per_phase[f]
    print(f'{f} | {sum(c.values())} | ' + (', '.join(f'{k}: {v}' for k, v in sorted(c.items())) or '-'))
