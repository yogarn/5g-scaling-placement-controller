"""Scheduler decisions: the score of every candidate node and the node chosen for each Pod.

Usage: python3 scheduler_decisions.py <run folder or controller log>

Source: the controller log. Each line `scheduler bound pod=... node=... score=... scores=map[node:score ...]`
is one binding. A node missing from the map was not a candidate. The score is the share of requests of a node
minus its share of dynamic replicas (chapter 3).
"""
import re
import sys
from common import find_file

LINE = re.compile(r'^(\S+ \S+) scheduler bound pod=(\S+) uid=(\S+) node=(\S+) score=(\S+) scores=map\[(.*)\]')

log = open(find_file(sys.argv[1], 'controller-decisions.log', 'controller.log'))
print('time | Pod | chosen node | chosen score | candidate scores')
for line in log:
    m = LINE.match(line)
    if not m:
        continue
    time, pod, uid, node, score, scores = m.groups()
    candidates = ', '.join(f"{n}={float(s):.3f}" for n, s in (kv.split(':') for kv in scores.split()))
    print(f'{time} | ...{pod[-5:]} | {node} | {float(score):.3f} | {candidates}')
