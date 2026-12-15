"""Share of requests served by CN-MEC (offloading) per phase, with the denominators.

Usage: python3 offload_share_per_phase.py <arm folder>

Per phase and gNB: requests sent, successful, failed, and how many of the successful ones were served by a Pod
on CN-MEC (server_node = core-5g). Failed requests have no serving location, so they are not in the share.
Share = served by CN-MEC / successful.
"""
import sys
from collections import defaultdict
from common import read_requests, read_phase_starts, phase_numbers

c = defaultdict(lambda: [0, 0, 0, 0])  # sent, successful, failed, to CN-MEC
for r in read_requests(sys.argv[1]):
    for key in ((r['phase_no'], r['group']), (r['phase_no'], 'all')):
        x = c[key]
        x[0] += 1
        x[1] += r['ok']
        x[2] += not r['ok']
        x[3] += r['ok'] and r.get('server_node') == 'core-5g'

ues = read_phase_starts(sys.argv[1])
print('phase | UEs | site | sent | successful | failed | to CN-MEC | CN-MEC share of successful (%)')
for f in phase_numbers(sys.argv[1]):
    for s in ('gnb-1', 'gnb-2', 'gnb-3', 'all'):
        sent, ok, failed, cn = c[(f, s)]
        print(f'{f} | {ues[f][1]} | {s} | {sent} | {ok} | {failed} | {cn} | {100 * cn / ok if ok else 0:.1f}')
