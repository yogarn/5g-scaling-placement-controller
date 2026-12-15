"""Background load of the nodes before the runs (kubectl top nodes).

Usage: python3 background_load.py <run folder or node_load_before_run.csv>
Example: python3 analysis/background_load.py dataset/00_preliminary/03_functional_testing/02_background_load/node_load_before_run.csv

Per node: number of measurements and min / median / max of CPU (millicores) and memory (MiB).
"""
import csv
import statistics
import sys
from collections import defaultdict
from common import find_file

cpu, memory = defaultdict(list), defaultdict(list)
for row in csv.DictReader(open(find_file(sys.argv[1], 'node_load_before_run.csv'))):
    cpu[row['node']].append(float(row['cpu_millicores']))
    memory[row['node']].append(float(row['memory_mib']))

print('node | measurements | CPU min / median / max (m) | memory min / median / max (MiB)')
for node in sorted(cpu):
    c, m = cpu[node], memory[node]
    print(f'{node} | {len(c)} | {min(c):.0f} / {statistics.median(c):.0f} / {max(c):.0f} | {min(m):.0f} / {statistics.median(m):.0f} / {max(m):.0f}')
