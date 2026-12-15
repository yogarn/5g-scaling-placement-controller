"""CN-MEC share and V in every 15 s window of every phase, per gNB.

Usage: python3 serving_location_per_15s.py <arm folder> [phase number] [all-gnb|gnb-1|gnb-2|gnb-3]

Without a phase number all seven phases are shown. Without a gNB the aggregate of all gNBs comes first, then each gNB.
For each of them two tables are printed: CN-MEC share (%) and V (%).
A request belongs to the window of its send time (start_time), as in violation_per_15s.py.
Share = successful requests served by a Pod on CN-MEC (server_node = core-5g) / successful requests.
V     = violating requests (failed or slower than 150 ms) / requests sent.
"""
import sys
from collections import defaultdict
from common import SITES, read_requests, read_phase_starts, phase_numbers, phase_seconds

folder = sys.argv[1]
phases = [int(sys.argv[2])] if len(sys.argv) > 2 else phase_numbers(folder)
sites = [sys.argv[3]] if len(sys.argv) > 3 else ['all-gnb'] + SITES
starts = read_phase_starts(folder)
n = phase_seconds(folder) // 15  # windows per phase

c = defaultdict(lambda: [0, 0, 0, 0])  # sent, successful, to CN-MEC, violating
for r in read_requests(folder):
    f = r['phase_no']
    w = int((r['start_time'] - starts[f][0]) // 15)
    if not 0 <= w < n:
        continue
    for key in ((f, r['group'], w), (f, r['group'], 'all'), (f, 'all-gnb', w), (f, 'all-gnb', 'all')):
        x = c[key]
        x[0] += 1
        x[1] += r['ok']
        x[2] += r['ok'] and r.get('server_node') == 'core-5g'
        x[3] += r['violated']


def values(key):
    """(CN-MEC share, V) of one window as text."""
    sent, ok, cn, violated = c[key]
    share = f'{100 * cn / ok:.1f}' if ok else '-'
    v = f'{100 * violated / sent:.2f}' if sent else '-'
    return share, v


def print_row(cells):
    # "a | b | c" lines are what the Tern lens turns into a table; the padding keeps plain terminals aligned
    print(' | '.join(f'{x:<16}' for x in cells).rstrip())


for site in sites:
    for i, (title, prefix) in enumerate((('CN-MEC share (%)', 'CN%'), ('V (%)', 'V%'))):
        print(f'\n=== {site}: {title}')
        print_row(['seconds'] + [f'{prefix} F{f} {starts[f][1]}' for f in phases])
        for w in list(range(n)) + ['all']:
            label = 'phase' if w == 'all' else f'{w * 15}-{w * 15 + 15}'
            print_row([label] + [values((f, site, w))[i] for f in phases])
