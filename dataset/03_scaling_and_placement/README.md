# Scaling and placement together

Two methods: Kubernetes default scheduler with CPU-based HPA, and mobility scheduler with latency-based HPA, both RAN-only. Seven phases of 120 s with a hotspot growing on gNB-2 (UEs gNB-1:gNB-2:gNB-3 = 1:1:1, 1:6:1, 1:12:1, 1:18:1, 1:22:1, 1:5:6, 1:1:1).

| Name part | Meaning |
|---|---|
| `default-scheduler` | Kubernetes default scheduler |
| `mobility-scheduler` | traffic-aware scheduler, with descheduler (threshold 0.05) |
| `cpu-hpa` | CPU-based HPA, 80 % of requests |
| `slo-hpa` | latency-based HPA (floor 60 ms, internal target 120 ms) |
| `-local` | RAN-only: each UE is served through the Envoy ingress of its own site, which forwards only to Pods on that node |

## Repetitions

Each method folder holds five repetitions, `r1/` to `r5/`. Cells show SLO violation rate / p90 of the whole run, with failed requests counted as 10 000 ms. **Bold** is the reported repetition: the median of the five by SLO violation rate, chosen per method (ties go to the lowest number). No valid repetition is left out.

| Method | Folder | r1 | r2 | r3 | r4 | r5 |
|---|---|---|---|---|---|---|
| Default scheduler, CPU HPA, RAN-only | `default-scheduler-cpu-hpa-local/` | 67.35 % / timeout | 66.87 % / timeout | 67.32 % / timeout | 66.08 % / timeout | **66.95 % / timeout** |
| Mobility scheduler, latency HPA, RAN-only | `mobility-scheduler-slo-hpa-local/` | 5.10 % / 76.9 ms | 6.80 % / 77.7 ms | 3.63 % / 78.5 ms | 6.47 % / 77.2 ms | **6.16 % / 77.1 ms** |

In `default-scheduler-cpu-hpa-local` the CPU autoscaler does not scale during the hotspot: the Pod on gNB-2 is pinned at its 1-CPU limit while the other three Pods are nearly idle, so the average utilisation stays near 75 %, below the 80 % target. Most requests from gNB-2 then time out.
