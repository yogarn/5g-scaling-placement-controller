# Cluster-wide routing with kube-proxy (preliminary)

The placement experiment without Envoy. UEs send requests to the application NodePort Service with `externalTrafficPolicy: Cluster` and no `trafficDistribution`, so kube-proxy (iptables) picks any ready Pod in the cluster for each new connection, wherever the request entered. The client opens a new connection per request.

Pods: 3 static Pods at the edge (one per gNB node), 3 static Pods on `core-5g` that the Service also selects, and 3 dynamic Pods on the gNB nodes, 9 in total. Same UE schedule as `02_placement_fixed_replicas/` (24 UEs, 1:11:12 to 1:1:22). One run per method; this data was collected to answer questions about the routing choice and is not used in the thesis.

| Folder | Link delay (one way) | Date (UTC) |
|---|---|---|
| `tc5_ms/` | 5 ms between every pair of nodes (`tc_verify.json`: +10 ms round trip) | 2026-12-15 |
| `tc10_ms/` | 10 ms between every pair of nodes | 2026-12-16 |

| Method folder | Runner name inside the files |
|---|---|
| `default-scheduler/` | `baseline` |
| `mobility-scheduler/` | `proposed` |

SLO violation rate of the whole run (failed requests count as violations):

| | `default-scheduler` | `mobility-scheduler` |
|---|---|---|
| `tc5_ms` | 10.97 % | 11.05 % |
| `tc10_ms` | 23.51 % | 20.43 % |

Almost all violations come from the single Pod on `gnb1` (4 cores, inference about 72 ms): kube-proxy sends it about 1/9 of all requests and about 96 % of those violate the SLO. Requests from gNB-1 are served on `gnb1` only about 12 % of the time, so there is no local preference. The mobility scheduler doubles the share of requests served at their own site (16 % to 31 %), which lowers the violation rate only when remote serving itself breaks the SLO (10 ms).

Code: branch `clusterwide-core-anchors` (`155610d`, flag `--core-anchors 3 --cluster-wide`). Workload and controller manifests of each run are next to the method folders (`baseline-*`, `proposed-*`); `runner-SUMMARY.md` is the runner's own summary of the 5 ms run. Each run folder keeps only the files needed to recompute its numbers and the configuration it ran with: `requests.jsonl.gz`, `metrics.jsonl`, `pods-by-ramp.csv`, `hpa-status.jsonl`, `telemetry-prometheus.json`, `resources-prometheus.json`, `controller-decisions.log`, `run.json`, and `placement-configmap.yaml` (mobility scheduler); the workload and controller manifests are one level up. The runner's other summaries and event dumps were left out because this data is not used in the thesis; the full output is on the testbed. `controller-decisions.log` keeps only the `scheduler bound` and `descheduler evicted` lines.
