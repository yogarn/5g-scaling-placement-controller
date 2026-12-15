"""Server-side processing time per phase (lock wait and inference).

Usage: python3 server_timing.py <arm folder>

Where the numbers come from: the detection application (apps/pedestrian-detection/app.py) measures
processing_ms, lock_wait_ms and inference_ms for each request and returns them in its JSON response;
the UE-side test client (benchmark/client.py) copies them into requests.jsonl as server_processing_ms,
server_lock_wait_ms and server_inference_ms. Only successful requests have them.
Output: median and T90 of each field per phase.
"""
import statistics
import sys
from collections import defaultdict
from common import read_requests, read_phase_starts, p90, phase_numbers

FIELDS = ['server_processing_ms', 'server_lock_wait_ms', 'server_inference_ms']
values = defaultdict(lambda: defaultdict(list))
for r in read_requests(sys.argv[1]):
    if r['ok']:
        for f in FIELDS:
            if r.get(f) is not None:
                values[r['phase_no']][f].append(r[f])

ues = read_phase_starts(sys.argv[1])
print('phase | UEs | ' + ' | '.join(f'{f} median / T90' for f in FIELDS))
for phase in phase_numbers(sys.argv[1]):
    cells = [f'{statistics.median(values[phase][f]):.1f} / {p90(values[phase][f]):.1f}' for f in FIELDS]
    print(f'{phase} | {ues[phase][1]} | ' + ' | '.join(cells))
