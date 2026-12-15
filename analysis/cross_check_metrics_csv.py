"""Cross-check: the result of this folder must equal dataset/metrics.csv of the repository.

Usage: python3 cross_check_metrics_csv.py <data folder> <arm folder>
Example: python3 analysis/cross_check_metrics_csv.py dataset dataset/01_scaling_only/slo-hpa/r1

metrics.csv is written by dataset/compute_metrics.py (a separate script). This script recomputes requests, failures,
V and T90 for each phase from requests.jsonl.gz and compares them line by line.
"""
import csv
import sys
from collections import defaultdict
from pathlib import Path
from common import read_requests, p90

root, arm = Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve()
name = str(arm.relative_to(root))

sent, failed, violating, durations = defaultdict(int), defaultdict(int), defaultdict(int), defaultdict(list)
for r in read_requests(arm):
    for key in (f"phase_{r['phase_no']:02d}", 'all'):
        sent[key] += 1; failed[key] += not r['ok']; violating[key] += r['violated']; durations[key].append(r['duration'])

different = rows = 0
for line in csv.DictReader(open(root / 'metrics.csv')):
    if line['arm_dir'] != name:
        continue
    key = line['phase']
    same = (int(line['attempts']) == sent[key] and int(line['failures']) == failed[key]
            and round(100 * violating[key] / sent[key], 2) == float(line['slo_violation_pct'])
            and round(p90(durations[key]), 1) == float(line['p90_ms']))
    rows += 1
    if not same:
        different += 1
        print('DIFFERENT', key, line)
print(f'{name}: {rows} rows compared, {different} different')
