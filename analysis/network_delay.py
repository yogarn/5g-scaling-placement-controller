"""TCP round-trip time with and without the tc delay.

Usage: python3 network_delay.py <run folder or tc_sweep.csv>
Example: python3 analysis/network_delay.py dataset/00_preliminary/03_functional_testing/01_network_delay/tc_sweep.csv

Per tc_ms setting: min / median / max of the TCP RTT between nodes (remote), within a node (local), and to a local Pod.
"""
import csv
import statistics
import sys
from collections import defaultdict
from common import find_file

COLUMNS = ['tcp_rtt_remote_ms', 'tcp_rtt_local_ms', 'tcp_rtt_local_pod_ms']
values = defaultdict(lambda: defaultdict(list))
for row in csv.DictReader(open(find_file(sys.argv[1], 'tc_sweep.csv'))):
    for c in COLUMNS:
        if row.get(c):
            values[row['tc_ms']][c].append(float(row[c]))

print('tc_ms | ' + ' | '.join(f'{c} min / median / max' for c in COLUMNS))
for tc in sorted(values, key=float):
    cells = []
    for c in COLUMNS:
        v = values[tc][c]
        cells.append(f'{min(v):.2f} / {statistics.median(v):.2f} / {max(v):.2f}' if v else '-')
    print(f'{tc} | ' + ' | '.join(cells))
