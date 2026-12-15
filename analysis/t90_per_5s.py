"""T90 every 5 s over the whole experiment (time series).

Usage: python3 t90_per_5s.py <arm folder> [gnb-1|gnb-2|gnb-3]

Requests go into 5 s bins by send time; T90 is computed per bin (failed request = 10,000 ms).
Empty bins are shown blank. Without a site name all gNBs are counted.
"""
import sys
from collections import defaultdict
from common import read_requests, read_phase_starts, p90, phase_seconds

folder = sys.argv[1]
site = sys.argv[2] if len(sys.argv) > 2 else None
starts = read_phase_starts(folder)
t0 = starts[1][0]

bins = defaultdict(list)
for r in read_requests(folder):
    if site and r['group'] != site:
        continue
    bins[int((r['start_time'] - t0) // 5)].append(r['duration'])

print('seconds since start | phase | requests | T90 (ms)')
for b in range(168):
    phase = min(max(starts), b * 5 // phase_seconds(folder) + 1)
    d = bins.get(b)
    print(f"{b * 5} | {phase} | {len(d) if d else 0} | {f'{p90(d):.1f}' if d else ''}")
