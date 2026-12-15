"""HPA replicas at every 15 s evaluation inside one phase.

Usage: python3 hpa_replicas_per_15s.py <arm folder> [phase number]

The HPA evaluates every 15 s. For each 15 s window the script takes the last HPA record before the window ends
(hpa-status.jsonl, every 5 s) and prints:
  desired = replica target computed by the HPA, current = replicas that are running.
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

for phase in phases:
    print(f'=== phase {phase}')
    start = read_phase_starts(folder)[phase][0]
    print('seconds in phase | desired replicas | current replicas')
    for offset in range(0, phase_seconds(folder), 15):
        end = start + offset + 15
        record = [h for h in hpa if h['sample_time'] <= end][-1]
        print(f"{offset}-{offset + 15} | {record['desired_replicas']} | {record['current_replicas']}")
