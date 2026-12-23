# Experiment dataset (2026-12-09 to 2026-12-12)

Runner output of the thesis runs, lightly tidied to make it easier to use: sorted by experiment, method and repetition, request logs compressed, other users' objects removed, and summary tables (`metrics.csv`, `runs.csv`) added. Measured values are not edited.

The data comes from a thesis testbed on SLO-aware autoscaling and traffic-aware Pod placement in a 5G MEC Kubernetes cluster (one core node, three gNB nodes).

| Folder | Content | Status |
|---|---|---|
| `01_scaling_only/` | Autoscaling experiment with fixed placement, 2 methods x 5 repetitions | valid |
| `02_placement_fixed_replicas/` | Placement experiment, 2 methods x 5 repetitions | valid |
| `03_scaling_and_placement/` | Combined experiment, 2 methods x 5 repetitions | valid |
| `00_preliminary/01_latency_floor_sensitivity/` | Latency floor L0 sensitivity (9 runs); L0 = 60 ms selected | valid |
| `00_preliminary/02_mobility_gnb1_saturation/` | Mobility run whose first phase overloads the smallest node (gNB-1) | not used for conclusions |
| `00_preliminary/03_functional_testing/` | Functional tests: network delay, background load, telemetry mapping, HPA, scheduler and descheduler | valid |
| `00_preliminary/04_eviction_threshold_sensitivity/` | Descheduler eviction threshold 0.05, 0.10 and none (0.00) | valid |
| `00_preliminary/05_vertical_offloading/` | Experiments 02 and 03 with vertical offloading to the core node, 2 methods x 5 repetitions each | preliminary, not used for conclusions |
| `00_preliminary/06_cluster_wide_routing/` | Experiment 02 routed by kube-proxy across the cluster (no Envoy), 5 ms and 10 ms link delay, 1 run per method | preliminary, not used in the thesis |
| `00_preliminary/07_mirrored_hotspot/` | Experiment 03 with the hotspot at gNB-3 instead of gNB-2, 1 run per method | preliminary, not used in the thesis |

Request logs are stored as `requests.jsonl.gz`. The three experiments are laid out as `experiment/method/repetition/`. Method folders are named after what runs, like the manifest folders in [deploy/final/README.md](../deploy/final/README.md). Files inside a run folder are unedited runner output, so they still use the runner's internal names:

| Method folder | Runner name inside the files |
|---|---|
| `cpu-hpa` | `baseline` |
| `slo-hpa` | `proposed` |
| `default-scheduler-local` (experiment 02), `default-scheduler-cpu-hpa-local` | `baseline-local` |
| `mobility-scheduler-local` (experiment 02), `mobility-scheduler-slo-hpa-local` | `proposed-local` |

`runs.csv` lists every repetition of the three experiments and marks the median one. The dataset holds only the methods reported in the thesis.

In experiments 02 and 03, UEs reach the application through an Envoy ingress on each gNB node (NodePorts 31801-31803). Its route list came from `offloader/` running in `local-only` mode, so Envoy forwarded only to ready Pods on its own node; the offloading logic was never active. That is why run folders contain files such as `vertical-readiness.json` (mode `local-only`). The code that produced the data is revision `c1b1793`. `deployments-after.json` and `workload-events.json` are limited to this experiment's objects.

## Reading the numbers

Use `metrics.csv` (rebuild with `python3 compute_metrics.py`). It counts a failed request as 10 000 ms in p90 and as an SLO violation (failed or slower than 150 ms).

**Do not take p90 from `ramp-summary.csv`, `summary*.csv`, `vertical-phases.csv` or the generated plots: those compute p90 over successful requests only.** When most requests fail they show a low p90 (for example 78 ms in a phase where 90 % of the requests timed out). The SLO violation rate in `vertical-phases.csv` does include failures.

Resource files (`resource-by-ramp.csv`, `resources-prometheus.json`) are labelled with a 5 s scrape interval and 45 s rate window from the sampler; the monitoring system scraped cAdvisor every 15 s.

## Common settings

5 ms one-way link delay, SLO p90 <= 150 ms, 5 requests/s per UE, one image per request. L0 sensitivity and `01_scaling_only` used controller revision `1d1a246`; folders `00_preliminary/02_`, `02_` and `03_` used `d0a6d90` (`c1b1793` for `r2` to `r5` of `02_` and `03_`, and `r3` to `r5` of `01_`).
