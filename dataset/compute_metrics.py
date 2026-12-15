#!/usr/bin/env python3
"""Rebuild metrics.csv from the raw request logs.

Definitions: a failed request counts as 10 000 ms (the client timeout) in p90 and as an SLO
violation. SLO violation = failed, or slower than 150 ms.
runs.csv has one row per repetition of the three experiments. The reported repetition of a method
is the median by whole-run SLO violation rate (two decimals), ties to the lowest repetition number.
Pods are the end-of-phase snapshot from pods-by-ramp.csv; the 3 static core Pods of the
vertical runs are not listed in that file.
"""
import collections, csv, gzip, json, math, pathlib

ROOT = pathlib.Path(__file__).resolve().parent
SKIP = ('00_supporting_measurements',)
out = []
for req in sorted(ROOT.rglob('requests.jsonl.gz')):
    arm = req.parent
    rel = arm.relative_to(ROOT)
    if rel.parts[0] in SKIP or any(p in ('failed_attempts', 'plan_only') for p in rel.parts):
        continue
    phases = collections.defaultdict(list)
    ues = {}
    with gzip.open(req, 'rt') as fh:
        for line in fh:
            r = json.loads(line)
            if r['event'] == 'phase_start':
                ues[r['phase']] = f"{r['gnb1_ues']}:{r['gnb2_ues']}:{r['gnb3_ues']}"
            elif r['event'] == 'request':
                phases[r['phase']].append((r['duration_ms'] if r['success'] else 10000.0, r['success']))
    pods = collections.defaultdict(dict)
    pf = arm / 'pods-by-ramp.csv'
    if pf.exists():
        for row in csv.DictReader(pf.open()):
            pods[row['phase']][row['node']] = int(row['pod_count'])
    every = []
    for name in sorted(phases) + ['all']:
        v = every if name == 'all' else phases[name]
        if name != 'all':
            every.extend(v)
        times = sorted(d for d, _ in v)
        fails = sum(1 for _, ok in v if not ok)
        viol = sum(1 for d, ok in v if not ok or d > 150)
        p = pods.get(name, {})
        out.append({'arm_dir': str(rel), 'phase': name, 'ues_gnb1_gnb2_gnb3': ues.get(name, ''),
                    'attempts': len(v), 'failures': fails,
                    'p90_ms': round(times[math.ceil(.9 * len(times)) - 1], 1),
                    'slo_violation_pct': round(100 * viol / len(v), 2),
                    'pods_core_gnb1_gnb2_gnb3': ':'.join(str(p.get(n, 0)) for n in ('core-5g', 'gnb1', 'gnb-2', 'gnb-3')) if p else ''})
with (ROOT / 'metrics.csv').open('w', newline='') as fh:
    w = csv.DictWriter(fh, fieldnames=out[0].keys())
    w.writeheader()
    w.writerows(out)
print(len(out), 'rows')

runs = collections.defaultdict(list)
for row in out:
    parts = pathlib.PurePath(row['arm_dir']).parts
    if row['phase'] == 'all' and parts[0] != '00_preliminary':
        runs[parts[:2]].append({'experiment': parts[0], 'method': parts[1], 'repetition': parts[2],
                                'attempts': row['attempts'], 'failures': row['failures'], 'p90_ms': row['p90_ms'],
                                'slo_violation_pct': row['slo_violation_pct'], 'median': ''})
for reps in runs.values():
    value = sorted(r['slo_violation_pct'] for r in reps)[(len(reps) - 1) // 2]
    min((r for r in reps if r['slo_violation_pct'] == value), key=lambda r: r['repetition'])['median'] = 'yes'
flat = [r for key in sorted(runs) for r in sorted(runs[key], key=lambda r: r['repetition'])]
with (ROOT / 'runs.csv').open('w', newline='') as fh:
    w = csv.DictWriter(fh, fieldnames=flat[0].keys())
    w.writeheader()
    w.writerows(flat)
print(len(flat), 'runs')
