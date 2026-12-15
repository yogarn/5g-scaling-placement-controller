"""Scheduled requests that the UEs never sent (missed slots).

Usage: python3 unsent_requests.py <arm folder>

Each UE is scheduled to send 5 requests/s for 120 s = 600 requests per phase.
Scheduled = UEs x 600. Unsent = scheduled - requests present in the log.
V is computed over the requests that were sent; this script shows how large the unsent part is.
"""
import sys
from collections import Counter
from common import read_requests, read_phase_starts, phase_numbers, phase_seconds

RPS, SECONDS = 5, phase_seconds(sys.argv[1])
sent = Counter(r['phase_no'] for r in read_requests(sys.argv[1]))
ues = read_phase_starts(sys.argv[1])

print('phase | UEs | scheduled | sent | unsent | unsent (%)')
total_s = total_k = 0
for f in phase_numbers(sys.argv[1]):
    scheduled = ues[f][2] * RPS * SECONDS
    total_s += scheduled; total_k += sent[f]
    print(f'{f} | {ues[f][2]} | {scheduled} | {sent[f]} | {scheduled - sent[f]} | {100 * (scheduled - sent[f]) / scheduled:.2f}')
print(f'total | - | {total_s} | {total_k} | {total_s - total_k} | {100 * (total_s - total_k) / total_s:.2f}')
