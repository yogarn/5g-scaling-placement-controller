# Placement with a fixed number of replicas

No autoscaler; 9 Pods in every method; 24 UEs moving between gNB sites over seven phases of 120 s (gNB-1:gNB-2:gNB-3 = 1:11:12, 1:17:6, 1:22:1, 1:16:7, 1:11:12, 1:6:17, 1:1:22). `default-scheduler-*` uses the Kubernetes default scheduler. `mobility-scheduler-*` uses the traffic-aware scheduler and descheduler (eviction threshold 0.05). `-local` is RAN-only: Pods stay on the gNB nodes and each UE is served through the Envoy ingress of its own site, which forwards only to Pods on that node.

## Repetitions

Each method folder holds five repetitions, `r1/` to `r5/`. Cells show SLO violation rate / p90 of the whole run, with failed requests counted as 10 000 ms. **Bold** is the reported repetition: the median of the five by SLO violation rate, chosen per method (ties go to the lowest number). No valid repetition is left out.

| Method | Folder | r1 | r2 | r3 | r4 | r5 |
|---|---|---|---|---|---|---|
| Default scheduler, RAN-only | `default-scheduler-local/` | **9.74 % / 146.7 ms** | 10.15 % / 151.9 ms | 5.22 % / 116.4 ms | 3.74 % / 106.8 ms | 10.45 % / 155.6 ms |
| Mobility scheduler, RAN-only | `mobility-scheduler-local/` | **0.01 % / 62.3 ms** | 0.01 % / 61.0 ms | 0.00 % / 60.5 ms | 0.01 % / 61.1 ms | 0.00 % / 61.0 ms |

**Note on re-runs:** occasionally a simulated UE loses its radio link and the gNB rejects its reconnection, so all of its later requests time out while the other UEs on the same gNB stay normal. This is a fault of the load generator. `mobility-scheduler-local/r3` was affected and have been replaced by clean re-runs of the same configuration.
