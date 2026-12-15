# Scaling only

Autoscaling experiment with fixed placement: all Pods run on the core node and only the number of replicas changes. `cpu-hpa/` uses a CPU-based HPA and `slo-hpa/` the latency-based HPA with L0 = 60 ms. Staircase load over seven phases of 120 s.

## Repetitions

Each method folder holds five repetitions, `r1/` to `r5/`. Cells show SLO violation rate / p90 of the whole run, with failed requests counted as 10 000 ms. **Bold** is the reported repetition: the median of the five by SLO violation rate, chosen per method (ties go to the lowest number). No valid repetition is left out.

| Method | Folder | r1 | r2 | r3 | r4 | r5 |
|---|---|---|---|---|---|---|
| CPU-based HPA | `cpu-hpa/` | 1.19 % / 103.8 ms | 0.58 % / 100.3 ms | 0.55 % / 100.4 ms | 1.21 % / 103.9 ms | **0.62 % / 100.4 ms** |
| Latency-based HPA | `slo-hpa/` | **1.64 % / 106.0 ms** | 1.79 % / 108.2 ms | 4.09 % / 104.3 ms | 1.21 % / 100.8 ms | 1.34 % / 103.9 ms |

`r1` to `r3` are copies of the `L0_60ms/` runs in `../00_preliminary/01_latency_floor_sensitivity/`, because the same data serves both the autoscaling experiment and the L0 sensitivity test. `r4` and `r5` exist only here.
