# Latency floor (L0) sensitivity

Staircase load, autoscaling only, fixed placement. Every run contains a `cpu-hpa/` run (default scheduler, CPU-based HPA) and an `slo-hpa/` run (latency-based HPA). The CPU-based HPA does not read L0, so its nine runs are repetitions of the same configuration. Internal target 120 ms (0.8 x SLO).

One directory per L0 value, one subdirectory per repetition.

| Directory | Repetitions |
|---|---|
| `L0_00ms/` | r1 |
| `L0_60ms/` | r1, r2, r3 (**selected value**; also used in `01_scaling_only/`) |
| `L0_80ms/` | r1, r2 |
| `L0_90ms/` | r1, r2 |
| `L0_96ms/` | r1 |
