"""Shared helpers for all analysis scripts.

One "arm folder" holds the result of one method in one repetition, for example
dataset/01_scaling_only/slo-hpa/r1. The scripts read these files from it:

  requests.jsonl(.gz)  one line per UE request, plus a phase_start line at the start of each phase
  metrics.jsonl        Pod list of the cluster, sampled every 5 s (written by utils/monitor_resources.py)
  pods-by-ramp.csv     number of Pods per node at the last sample of each phase
  hpa-status.jsonl     HPA replicas (current_replicas, desired_replicas), sampled every 5 s

Definitions used by every script (thesis chapter 3):
  - a failed request counts as 10,000 ms (the client timeout)
  - a request violates the SLO if it failed or took more than 150 ms
"""
import gzip
import json
import math
import sys
from pathlib import Path

SLO_MS = 150.0        # response time target
TIMEOUT_MS = 10000.0  # response time assigned to a failed request
SITES = ['gnb-1', 'gnb-2', 'gnb-3']  # gNB a UE is attached to
NODES = ['gnb1', 'gnb-2', 'gnb-3', 'core-5g']  # nodes where Pods run
STATIC_CORE_POD_PREFIX = 'mec-placement-pedestrian-detection-core'  # separate core Deployment; not used in the reported runs


def open_text(folder, name):
    """Open a text file; also accepts the gzip-compressed version (.gz)."""
    path = Path(folder) / name
    if path.exists():
        return open(path, 'rt')
    return gzip.open(str(path) + '.gz', 'rt')


def find_file(path, *names):
    """Accept a file, or a run folder that contains one of the given file names."""
    path = Path(path)
    if not path.is_dir():
        return path
    for name in names:
        if (path / name).exists():
            return path / name
    # not directly in the folder: look in its subfolders
    found = sorted(p for name in names for p in path.rglob(name))
    if len(found) == 1:
        return found[0]
    if found:
        sys.exit('more than one file found, pass one of these folders:\n' + '\n'.join(f'  {p.parent}' for p in found))
    sys.exit(f'no {" or ".join(names)} in {path}')


def read_requests(folder):
    """Yield every request as a dict, with phase as a number 1..7 and the derived fields below.

    duration  response time in ms (failed request = 10,000)
    ok        request succeeded
    late      request succeeded but took more than 150 ms
    violated  request failed or was late
    """
    for line in open_text(folder, 'requests.jsonl'):
        if '"event": "request"' not in line and '"event":"request"' not in line:
            continue
        r = json.loads(line)
        r['phase_no'] = int(r['phase'].split('_')[1])
        r['ok'] = bool(r['success'])
        r['duration'] = r['duration_ms'] if r['ok'] else TIMEOUT_MS
        r['late'] = r['ok'] and r['duration_ms'] > SLO_MS
        r['violated'] = (not r['ok']) or r['late']
        yield r


def read_phase_starts(folder):
    """{phase: (start time, 'UEs gNB-1:gNB-2:gNB-3', total UEs)} from the phase_start lines."""
    result = {}
    for line in open_text(folder, 'requests.jsonl'):
        if '"phase_start"' in line:
            r = json.loads(line)
            result[int(r['phase'].split('_')[1])] = (
                r['start_time'], f"{r['gnb1_ues']}:{r['gnb2_ues']}:{r['gnb3_ues']}",
                r['gnb1_ues'] + r['gnb2_ues'] + r['gnb3_ues'])
    return result


def phase_numbers(folder):
    """Phases of this run: 1..7 in the experiments, fewer in some functional tests."""
    return sorted(read_phase_starts(folder))


def phase_seconds(folder):
    """Length of one phase (120 s in the experiments, longer in some functional tests)."""
    for line in open_text(folder, 'requests.jsonl'):
        if '"phase_start"' in line:
            return int(json.loads(line)['duration_s'])


def p90(values):
    """90th percentile by nearest rank: value number ceil(0.9 n) of the sorted data (same as the HPA code)."""
    ordered = sorted(values)
    return ordered[math.ceil(0.9 * len(ordered)) - 1]


def read_metrics(folder):
    """Cluster snapshots (every 5 s)."""
    return [json.loads(line) for line in open_text(folder, 'metrics.jsonl') if line.strip()]


def count_pods(snapshot):
    """Application Pods in one snapshot: dynamic Pods (Running or Pending) plus the static CN-MEC Pods."""
    dynamic = [p for p in snapshot['pods']
               if p['phase'] in ('Running', 'Pending') and 'pedestrian' in p['name']
               and not p['name'].startswith(STATIC_CORE_POD_PREFIX)]
    static = snapshot.get('core_pods', 0) or 0
    if isinstance(static, list):
        static = sum(1 for x in static if x.get('node'))
    return len(dynamic) + static
