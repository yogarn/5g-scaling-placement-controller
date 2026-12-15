"""HPA scale-up and scale-down test: replicas and p90 around one phase.

Usage: python3 hpa_scaling_test.py <arm folder> [phase number]

Per HPA record (every 5 s) within the phase: seconds since the phase start, current replicas, desired replicas,
and the p90 reported by the UE telemetry service (telemetry-prometheus.json, results.p90_seconds, in ms).
"""
import json
import os
import sys
from common import read_phase_starts, open_text, phase_numbers, phase_seconds

folder = sys.argv[1]
phases = [int(sys.argv[2])] if len(sys.argv) > 2 else phase_numbers(folder)

if not (os.path.exists(f'{folder}/hpa-status.jsonl') or os.path.exists(f'{folder}/hpa-status.jsonl.gz')):
    print('no hpa-status.jsonl in this folder: this arm has no HPA (fixed replicas), nothing to show')
    sys.exit(0)
hpa = [json.loads(line) for line in open_text(folder, 'hpa-status.jsonl') if line.strip()]

telemetry = json.load(open(f'{folder}/telemetry-prometheus.json'))
p90_series = sorted((float(t), float(v)) for t, v in telemetry['results']['p90_seconds'][0]['values'])


def p90_at(t):
    return min(p90_series, key=lambda x: abs(x[0] - t))[1] * 1000


for phase in phases:
    print(f'=== phase {phase}')
    start = read_phase_starts(folder)[phase][0]
    print('seconds in phase | current replicas | desired replicas | p90 (ms)')
    for h in hpa:
        t = h['sample_time'] - start
        if 0 <= t < phase_seconds(folder):
            print(f"{t:.0f} | {h['current_replicas']} | {h['desired_replicas']} | {p90_at(h['sample_time']):.0f}")
