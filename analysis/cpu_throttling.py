"""CPU use and CFS throttling of the application Pods per phase.

Usage: python3 cpu_throttling.py <arm folder>

Source: resource-by-ramp.csv of the arm folder, built from cAdvisor counters in Prometheus
(container_cpu_usage_seconds_total and container_cpu_cfs_throttled_periods_total).
Per phase: CPU (millicores), memory (MiB), and throttled periods / periods (%).
This is not one of the three reported metrics; it supports the explanation of why the CPU-based HPA does not scale.
"""
import csv
import sys
from pathlib import Path

print('phase | CPU (millicores) | memory (MiB) | throttled periods | periods | throttled (%)')
for row in csv.DictReader(open(Path(sys.argv[1]) / 'resource-by-ramp.csv')):
    periods = float(row['cfs_periods'] or 0)
    throttled = float(row['cfs_throttled_periods'] or 0)
    ratio = 100 * throttled / periods if periods else 0.0
    print(f"{row['phase']} | {float(row['cpu_millicores']):.0f} | {float(row['memory_mib']):.0f} | {throttled:.0f} | {periods:.0f} | {ratio:.1f}")
