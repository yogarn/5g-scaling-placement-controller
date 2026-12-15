"""Number of Pods per node at the end of each phase (r_{n,f} in chapter 3).

Usage: python3 pods_end_of_phase.py <arm folder>

Source: pods-by-ramp.csv (last sample of each phase). With vertical offloading the 3 static CN-MEC Pods are not
in that file; this script adds them from `core_pods` in metrics.jsonl at the same sample time.
"""
import csv
import sys
from collections import defaultdict
from pathlib import Path
from common import read_metrics, read_phase_starts, NODES, phase_numbers

folder = Path(sys.argv[1])
static = {}
for m in read_metrics(folder):
    cp = m.get('core_pods', 0) or 0
    static[round(m['sample_time'], 3)] = sum(1 for x in cp if x.get('node')) if isinstance(cp, list) else cp

pods, sample_time = defaultdict(dict), {}
for row in csv.DictReader(open(folder / 'pods-by-ramp.csv')):
    f = int(row['phase'].split('_')[1])
    sample_time[f] = round(float(row['sample_time']), 3)
    if row['node'] in NODES:
        pods[f][row['node']] = int(row['pod_count'])

ues = read_phase_starts(folder)
print('phase | UEs gNB-1:gNB-2:gNB-3 | gnb-1 | gnb-2 | gnb-3 | core-5g | total')
for f in phase_numbers(folder):
    pods[f]['core-5g'] = pods[f].get('core-5g', 0) + static.get(sample_time[f], 0)
    n = [pods[f].get(x, 0) for x in NODES]
    print(f'{f} | {ues[f][1]} | ' + ' | '.join(map(str, n)) + f' | {sum(n)}')
