# Analysis scripts

Each script computes one kind of result from the raw data of one arm (one method in one repetition) and prints the table. Plain Python 3, no extra packages. `common.py` holds the shared definitions (SLO 150 ms, timeout 10,000 ms, file readers, T90).

Run from the repository root:

```bash
python3 analysis/violation_per_phase.py dataset/01_scaling_only/slo-hpa/r1
bash analysis/run_all.sh dataset/01_scaling_only/slo-hpa/r1
```

## Definitions (same as chapter 3)

- **V** = (failed requests + successful requests slower than 150 ms) / requests sent x 100%. A failed request counts as 10,000 ms. The SLO is met when V <= 10% (equivalent to T90 <= 150 ms).
- **T90** = 90th percentile by nearest rank (value number ceil(0.9 n) of the sorted data), the same rule as the UE Collector code that the HPA reads.
- **Pods**: application Pods that are Running or Pending, dynamic and static (one static Pod per AN-MEC node in the placement and joint experiments). Pods of the separate core Deployment are added if present; there are none in the reported runs. r(n,f) = Pods at the end of phase f; R_f = mean of the 5 s snapshots inside phase f; R = mean of the seven R_f.

## Where the raw data comes from

| File | Written by |
|---|---|
| `requests.jsonl(.gz)` | UE-side test client (`benchmark/client.py`): one line per request and a `phase_start` line per phase |
| `server_*_ms` fields in `requests.jsonl` | measured by the application (`apps/pedestrian-detection/app.py`, `processing_ms`, `lock_wait_ms`, `inference_ms` in its JSON response) and copied by the client |
| `metrics.jsonl` | resource monitor (`utils/monitor_resources.py`), Kubernetes API every 5 s; Pod `created_at`, `scheduled_at`, `ready_at` come from Pod metadata and conditions (`utils/control_overhead.py`) |
| `hpa-status.jsonl` | HPA monitor, every 5 s |
| `controller-decisions.log` | placement controller (scheduler and descheduler decisions) |
| `resource-by-ramp.csv`, `telemetry-prometheus.json` | Prometheus queries after each run |

## Script map

| Script | Result | Used for |
|---|---|---|
| `violation_total.py` | V over the whole run, per gNB | performance table (Total row) |
| `violation_per_phase.py` | V per phase and gNB, with absolute counts | performance table |
| `t90_total.py`, `t90_per_phase.py` | T90 over the whole run, per phase and gNB | performance table |
| `failed_requests.py` | failed requests per phase by HTTP status | failure types |
| `unsent_requests.py` | scheduled requests that were never sent | load check |
| `pods_end_of_phase.py` | r(n,f), Pods per node at the end of each phase | Pod table |
| `pods_mean_per_phase.py` | R_f and R | Pod table |
| `pod_minutes.py` | Pod-minutes | Pod cost |
| `hpa_replicas_per_15s.py`, `violation_per_15s.py` | replicas and V per 15 s window in one phase | phase 4 spike |
| `t90_per_5s.py`, `pods_per_5s.py` | T90 and Pods every 5 s | appendix C |
| `serving_location.py`, `offload_share_per_phase.py` | share, T90, V by the node that served each request; share served on `core-5g` with denominators | data check: in the placement and joint runs every request is served on an AN-MEC node (CN-MEC share 0) |
| `serving_location_per_15s.py` | share served on `core-5g` and V per 15 s window, all phases, aggregate of all gNBs and each gNB | data check (same as above, per 15 s window) |
| `phase_summary.py` | worst phase, phases meeting the SLO, longest violation streak | summary table |
| `server_timing.py` | lock wait and inference time per phase | queueing discussion |
| `pod_ready_time.py` | time for a Pod to become ready | descheduler test |
| `evictions_from_pods.py` | evicted Pods reconstructed from snapshots (cross-check) | appendix F |
| `scheduler_decisions.py` | scores of all candidate nodes per bound Pod | scheduler test |
| `descheduler_evictions.py` | evictions with scores and time to ready | descheduler test |
| `hpa_scaling_test.py` | HPA replicas and p90 in one phase | HPA test |
| `cpu_throttling.py` | CPU use and CFS throttling per phase | baseline explanation |
| `background_load.py`, `network_delay.py`, `telemetry_mapping.py` | node load before runs, tc delay RTT, unmapped request share | functional tests |
| `results_per_repetition.py` | V, T90, Pods of every repetition | appendix B |
| `l0_sensitivity.py` | V, highest phase T90, Pods for each L0 | appendix D |
| `select_repetition.py` | median repetition of an arm | data selection rule |
| `stuck_ues.py` | UEs with long failure streaks | data quality check |
| `cross_check_metrics_csv.py` | compares with `dataset/metrics.csv` | verification |

## Verification

`cross_check_metrics_csv.py` recomputes requests, failures, V and T90 for every phase and compares them with `dataset/metrics.csv`, which `dataset/compute_metrics.py` builds separately:

```bash
python3 analysis/cross_check_metrics_csv.py dataset dataset/01_scaling_only/slo-hpa/r1
```

## Optional: native tables in the Tern terminal

`tern-lens/` is a Tern plugin that shows the output of these scripts as native tables (numbers right-aligned, V above 10% in the warning color; the raw output stays one click away). A native table hides its right-most columns when the pane is narrow, so the badge **Text (scrolls sideways)** switches to aligned monospaced text that scrolls horizontally, and hovering a row shows the whole row. Install once:

```bash
tern plugin link analysis/tern-lens
```

It claims commands of the form `python3 analysis/<script>.py ...` and `bash analysis/run_all.sh ...` (no pipelines). Remove it with `tern plugin unlink analysis-table`.
