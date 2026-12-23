# Combined experiment with the hotspot at gNB-3 (preliminary)

The combined experiment of `03_scaling_and_placement/` with the UE counts of gNB-2 and gNB-3 swapped, so the hotspot forms at gNB-3 instead of gNB-2. Everything else is the same: controller revision `c1b1793`, manifests, Envoy ingress in `local-only` mode, 5 ms one-way link delay and phase length. It checks whether the result depends on which gNB is overloaded, because the default scheduler put its first dynamic Pod on `gnb-3`.

One run per method on 2026-12-15 (UTC), against 5 repetitions in the thesis experiments. This data is not used in the thesis.

| Method folder | Runner name inside the files |
|---|---|
| `default-scheduler-cpu-hpa-local/` | `baseline-local` |
| `mobility-scheduler-slo-hpa-local/` | `proposed-local` |

SLO violation rate (%) and p90 response time (ms) per phase. A failed request counts as a violation and as 10 000 ms.

| Phase | UEs gNB-1:gNB-2:gNB-3 | Violations, default scheduler + CPU HPA | p90 | Violations, mobility scheduler + SLO HPA | p90 |
|---|---|---|---|---|---|
| 1 | 1:1:1 | 0.00 | 77.1 | 0.00 | 77.1 |
| 2 | 1:1:6 | 0.00 | 75.4 | 0.00 | 75.5 |
| 3 | 1:1:12 | 0.00 | 75.3 | 0.00 | 74.9 |
| 4 | 1:1:18 | 87.82 | 10000.0 | 28.15 | 3989.3 |
| 5 | 1:1:22 | 91.64 | 10000.0 | 0.00 | 43.5 |
| 6 | 1:6:5 | 35.14 | 10000.0 | 0.00 | 66.9 |
| 7 | 1:1:1 | 0.17 | 77.4 | 0.00 | 77.2 |
| all | - | 52.31 | 10000.0 | 6.69 | 77.1 |

Both methods miss the 10 % limit in phase 4. The default scheduler with the CPU HPA meets the SLO until phase 3, because its first dynamic Pod happened to be on the hotspot node, and fails in phases 4 to 6. The mobility scheduler with the SLO HPA fails only in phase 4, before its new Pods are ready, as in the thesis runs.

Each run folder keeps only the files needed to recompute its numbers and the configuration it ran with, as in `05_vertical_offloading/`. The full output is on the testbed.
