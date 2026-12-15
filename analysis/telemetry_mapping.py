"""Share of request samples that could not be mapped to a UPF node (unassociated).

Usage: python3 telemetry_mapping.py <run folder or unassociated_share.csv>
Example: python3 analysis/telemetry_mapping.py dataset/00_preliminary/03_functional_testing/03_telemetry_mapping/unassociated_share.csv

Prints the number of runs, the mean and the maximum share (percent), and the run with the maximum.
"""
import csv
import sys
from common import find_file

rows = [(float(r['unassociated_percent']), r['run']) for r in csv.DictReader(open(find_file(sys.argv[1], 'unassociated_share.csv')))]
share = [v for v, _ in rows]
print(f'runs: {len(rows)}')
print(f'mean share: {sum(share) / len(share):.4f}%')
print(f'max share: {max(rows)[0]:.4f}% ({max(rows)[1]})')
