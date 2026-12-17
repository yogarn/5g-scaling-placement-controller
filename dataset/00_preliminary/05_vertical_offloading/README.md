# Vertical offloading (preliminary)

The placement experiment and the combined experiment, run a second time with vertical offloading: 3 static Pods on the core node (CN-MEC) besides the edge Pods, and an Envoy ingress on each gNB node whose route list came from `offloader/`. When the p90 of a site passed the SLO, the offloader moved part of that site's requests to the core Pods. The thesis first reported these runs next to the local-only runs, then dropped vertical offloading from its scope, so they are kept here as preliminary data and are not used for the conclusions.

Same schedule, repetitions, code revision and settings as `02_placement_fixed_replicas/` and `03_scaling_and_placement/`. Only the two main methods are kept.

| Folder | Method | Runner name inside the files | Repetitions |
|---|---|---|---|
| `02_placement_fixed_replicas/default-scheduler-vertical/` | default scheduler, 9 fixed replicas | `baseline-vertical` | r1 to r5 |
| `02_placement_fixed_replicas/mobility-scheduler-vertical/` | mobility scheduler and descheduler, 9 fixed replicas | `proposed-vertical` | r1 to r5 |
| `03_scaling_and_placement/default-scheduler-cpu-hpa-vertical/` | CPU-based HPA with the default scheduler | `baseline-vertical` | r1 to r5 |
| `03_scaling_and_placement/mobility-scheduler-slo-hpa-vertical/` | SLO-based HPA with the mobility scheduler | `proposed-vertical` | r1 to r5 |

SLO violation rate of the whole run (failed requests count as violations), r1 to r5:

| Folder | r1 | r2 | r3 | r4 | r5 |
|---|---|---|---|---|---|
| `02_.../default-scheduler-vertical` | 8.67 | 11.81 | 11.27 | 10.73 | 9.29 |
| `02_.../mobility-scheduler-vertical` | 2.35 | 3.61 | 2.29 | 3.13 | 2.19 |
| `03_.../default-scheduler-cpu-hpa-vertical` | 7.90 | 6.91 | 6.82 | 6.27 | 8.97 |
| `03_.../mobility-scheduler-slo-hpa-vertical` | 3.76 | 2.86 | 4.28 | 4.64 | 2.36 |

Each run folder keeps only the files needed to recompute its numbers and the configuration it ran with: `requests.jsonl.gz`, `metrics.jsonl`, `pods-by-ramp.csv`, `hpa-status.jsonl`, `telemetry-prometheus.json`, `resources-prometheus.json`, `controller-decisions.log`, `run.json`, and the manifests that were present (`campaign.yaml`, `hpa.yaml`, `floor-adapter-configmap.yaml`, `placement-configmap.yaml`, `workload.yaml`). The runner's other summaries and event dumps were left out because this data is not used in the thesis; the full output is on the testbed.

Pod counts: `pods-by-ramp.csv` does not list the 3 static core Pods; they are in `core_pods` of `metrics.jsonl`. Which node served each request is in `server_node` of `requests.jsonl`.
